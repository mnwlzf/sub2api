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

func (s *PricingSyncService) syncDiscoveredRange(ctx context.Context, a *Account, models map[string]string, checks []PricingSyncModelDiagnostic, c PricingSyncConfig, run *PricingSyncRun) string {
	additions := map[string]string{}
	mapping := a.GetModelMapping()
	for i := range checks {
		d := &checks[i]
		d.ProbeStatus = "not_requested"
		// Only a fresh upstream response can enlarge the configured account range.
		if !strings.Contains(d.Origin, "upstream") || d.Status == "account_filtered" {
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
		return ""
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
		run.RangeUpdates = append(run.RangeUpdates, PricingSyncRangeUpdate{AccountID: a.ID, Models: additions, Status: "added"})
	}
	return fmt.Sprintf("%s %d 个上游模型到账号范围；已有映射保留。", map[bool]string{true: "预览将补齐", false: "已补齐"}[run.Preview], len(additions))
}
