package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http/httptest"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// A narrow, fenced repository operation preserves concurrent credential edits.
type PricingSyncModelRangeWriter interface {
	MergePricingSyncModels(context.Context, *Account, map[string]string, int64, int64) error
}

type PricingSyncModelRangePruner interface {
	PrunePricingSyncModels(context.Context, *Account, map[string]string, int64, int64) error
}

const PricingSyncManagedRangeKey = "pricing_sync_managed_models"

// Return only mappings proven to have been inserted by this task, whose values
// have not subsequently been changed by an administrator.
func pricingSyncStaleRange(a *Account, live map[string]bool) map[string]string {
	stale := map[string]string{}
	raw, _ := json.Marshal(a.Extra[PricingSyncManagedRangeKey])
	var owned map[string]string
	_ = json.Unmarshal(raw, &owned)
	for public, target := range owned {
		if !live[target] && a.GetModelMapping()[public] == target {
			stale[public] = target
		}
	}
	return stale
}

// Keep the worker's snapshot in step with a successful atomic range write.
func ApplyPricingSyncRange(a *Account, models map[string]string, remove bool) {
	credentials, extra := map[string]any{}, map[string]any{}
	for k, v := range a.Credentials {
		credentials[k] = v
	}
	for k, v := range a.Extra {
		extra[k] = v
	}
	mapping := map[string]string{}
	data, _ := json.Marshal(a.Credentials["model_mapping"])
	_ = json.Unmarshal(data, &mapping)
	owned := map[string]string{}
	data, _ = json.Marshal(a.Extra[PricingSyncManagedRangeKey])
	_ = json.Unmarshal(data, &owned)
	if mapping == nil {
		mapping = map[string]string{}
	}
	if owned == nil {
		owned = map[string]string{}
	}
	for k, v := range models {
		if remove {
			delete(mapping, k)
			delete(owned, k)
		} else {
			mapping[k] = v
			owned[k] = v
		}
	}
	rawMapping := map[string]any{}
	for k, v := range mapping {
		rawMapping[k] = v
	}
	credentials["model_mapping"], extra[PricingSyncManagedRangeKey] = rawMapping, owned
	a.Credentials, a.Extra = credentials, extra
}

type pricingSyncProber interface {
	ProbePricingSyncModel(context.Context, int64, string) error
}

type PricingSyncRangeUpdate struct {
	AccountID int64             `json:"account_id"`
	Models    map[string]string `json:"models"`
	Status    string            `json:"status"`
}

func (s *AccountTestService) ProbePricingSyncModel(ctx context.Context, accountID int64, model string) error {
	// Reuse the protocol-specific account tester rather than probing with another
	// account selected by the public gateway. Never persist raw test output.
	w := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(w)
	c.Request = httptest.NewRequest("POST", "/pricing-sync/probe", nil).WithContext(ctx)
	if err := s.TestAccountConnection(c, accountID, model, "Reply OK only.", ""); err != nil {
		return errors.New("探活调用失败，请查看账号调用日志")
	}
	for _, line := range strings.Split(w.Body.String(), "\n") {
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		var e TestEvent
		if json.Unmarshal([]byte(strings.TrimSpace(strings.TrimPrefix(line, "data:"))), &e) == nil && e.Type == "test_complete" && e.Success {
			return nil
		}
	}
	return errors.New("未收到探活成功结果；未采用此模型，请查看账号测试或调用日志")
}

func (s *PricingSyncService) syncDiscoveredRange(ctx context.Context, a *Account, models map[string]string, checks []PricingSyncModelDiagnostic, c PricingSyncConfig, run *PricingSyncRun, fresh bool) string {
	rangeMessage := ""
	if fresh {
		live := map[string]bool{}
		for _, d := range checks {
			if strings.Contains(d.Origin, "upstream") {
				live[d.Model] = true
			}
		}
		stale := pricingSyncStaleRange(a, live)
		if len(stale) > 0 {
			if !run.Preview {
				writer, ok := s.accounts.(PricingSyncModelRangePruner)
				if !ok || writer.PrunePricingSyncModels(ctx, a, stale, run.ID, c.Revision) != nil {
					for i := range checks {
						if !mappingSupportsRequestedModel(a.GetModelMapping(), checks[i].Model) {
							delete(models, checks[i].Model)
							checks[i].Status, checks[i].RangeAction, checks[i].Reason = "account_filtered", "failed", "账号范围清理失败或配置已变化，未采用新增模型，请重试"
						}
					}
					return "过期账号范围未保存：清理失败或配置已变化，本轮不删除旧定价或补齐新范围。"
				}
				ApplyPricingSyncRange(a, stale, true)
				run.RangeUpdates = append(run.RangeUpdates, PricingSyncRangeUpdate{AccountID: a.ID, Models: stale, Status: "removed"})
			}
			for i := range checks {
				if _, ok := stale[checks[i].Model]; ok {
					checks[i].RangeAction = map[bool]string{true: "planned_remove", false: "removed"}[run.Preview]
				}
			}
			rangeMessage = fmt.Sprintf("%s %d 个过期自动账号映射；手工映射保留。", map[bool]string{true: "预览将清理", false: "已清理"}[run.Preview], len(stale))
		}
	}
	additions := map[string]string{}
	mapping := a.GetModelMapping()
	for i := range checks {
		d := &checks[i]
		d.ProbeStatus = "not_requested"
		// Only a fresh upstream response can enlarge the configured account range.
		if !strings.Contains(d.Origin, "upstream") || d.Status == "account_filtered" || d.Status == "upstream_missing" {
			continue
		}
		if !mappingSupportsRequestedModel(mapping, d.Model) {
			// OAuth platform exclusions are not a stale whitelist and cannot be
			// converted into cross-vendor capability by an automatic discovery.
			if a.IsOpenAIOAuthLike() && !isOpenAIOAuthServableModel(d.Model) {
				continue
			}
			additions[d.Model] = d.Model
			models[d.Model] = d.Model
			d.Status = "checking"
			d.Reason = "上游已列出，账号模型范围将自动补齐；等待价格匹配"
			d.RangeAction = "planned_add"
		} else {
			d.RangeAction = "unchanged"
		}
	}
	// Probe only on explicit opt-in, once per unique account/model per run.
	if c.ProbeEnabled {
		for i := range checks {
			d := &checks[i]
			if _, ok := models[d.Model]; !ok {
				continue
			}
			if stop, err := s.repo.ShouldStop(ctx, run.ID, c.Revision, run.Preview); err != nil || stop || ctx.Err() != nil {
				return "任务已停止，未继续探活或保存新增账号范围。"
			}
			d.ProbeStatus = "failed"
			p, ok := s.fetcher.(pricingSyncProber)
			var err error
			if ok {
				probeCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
				err = p.ProbePricingSyncModel(probeCtx, a.ID, d.Model)
				cancel()
			} else {
				err = errors.New("该账号类型尚未提供探活接口")
			}
			if err != nil {
				d.Status = "probe_failed"
				d.ProbeReason = err.Error()
				d.Reason = err.Error()
				delete(models, d.Model)
				delete(additions, d.Model)
				if d.RangeAction == "planned_add" {
					d.RangeAction = "probe_blocked"
				}
			} else {
				d.ProbeStatus = "passed"
				d.ProbeReason = "实际调用探活通过"
			}
		}
	}
	if len(additions) == 0 {
		return rangeMessage
	}
	if !run.Preview {
		writer, ok := s.accounts.(PricingSyncModelRangeWriter)
		var err error
		if !ok {
			err = errors.New("账号存储不支持模型范围同步")
		} else {
			err = writer.MergePricingSyncModels(ctx, a, additions, run.ID, c.Revision)
		}
		if err != nil {
			for i := range checks {
				if checks[i].RangeAction == "planned_add" {
					delete(models, checks[i].Model)
					checks[i].RangeAction = "failed"
					checks[i].Status = "account_filtered"
					checks[i].Reason = "账号模型范围保存失败或配置已变化，本轮未采用新增模型"
				}
			}
			return "账号模型范围未保存：请重新预览；原账号配置未被覆盖。"
		}
		for i := range checks {
			if checks[i].RangeAction == "planned_add" {
				checks[i].RangeAction = "added"
			}
		}
		ApplyPricingSyncRange(a, additions, false)
		run.RangeUpdates = append(run.RangeUpdates, PricingSyncRangeUpdate{AccountID: a.ID, Models: additions, Status: "added"})
	}
	return rangeMessage + fmt.Sprintf("%s %d 个上游模型到账号范围；已有映射保留。", map[bool]string{true: "预览将补齐", false: "已补齐"}[run.Preview], len(additions))
}
