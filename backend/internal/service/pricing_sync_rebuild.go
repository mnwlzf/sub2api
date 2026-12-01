package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"
)

// Unlike the scheduling repository method, this includes disabled accounts.
// They are never fetched, but prevent an incomplete scan from deleting prices.
type PricingSyncAccountReader interface {
	ListPricingSyncGroupAccounts(context.Context, int64) ([]Account, error)
}

type PricingSyncCoverageAccount struct {
	GroupID   int64  `json:"group_id"`
	AccountID int64  `json:"account_id"`
	Name      string `json:"name"`
	Reason    string `json:"reason,omitempty"`
}

type PricingSyncRebuild struct {
	ChannelID    int64                        `json:"channel_id"`
	Name         string                       `json:"name"`
	Complete     bool                         `json:"complete"`
	Status       string                       `json:"status"`
	Checked      int                          `json:"checked"`
	Blocked      []PricingSyncCoverageAccount `json:"blocked,omitempty"`
	Message      string                       `json:"message"`
	Removed      int                          `json:"removed"`
	Protected    int                          `json:"protected"`
	Undetermined int                          `json:"undetermined"`
}

// Stored in the same transaction as price deletion. Survives worker crashes and
// later progress saves; it contains display data only, never credentials.
type PricingSyncChannelCommit struct {
	ChannelID int64                 `json:"channel_id"`
	At        time.Time             `json:"at"`
	Before    []ChannelModelPricing `json:"before"`
	After     []ChannelModelPricing `json:"after"`
	Removed   []PricingSyncDetail   `json:"removed"`
	Rebuild   *PricingSyncRebuild   `json:"rebuild"`
}

// Internal comparison only. Credential contents never enter run/audit JSON.
func PricingSyncAccountState(a *Account) string {
	utc := func(t *time.Time) *time.Time {
		if t == nil {
			return nil
		}
		value := t.UTC()
		return &value
	}
	raw, _ := json.Marshal([]any{a.ID, a.Platform, a.Type, a.Credentials, a.Extra,
		a.Status, a.Schedulable, a.ProxyID, utc(a.ExpiresAt), utc(a.RateLimitResetAt),
		utc(a.OverloadUntil), utc(a.TempUnschedulableUntil)})
	h := sha256.Sum256(raw)
	return hex.EncodeToString(h[:])
}

func pricingSyncPrunePrices(prices []ChannelModelPricing, present map[string]bool, c PricingSyncConfig, rebuild *PricingSyncRebuild) ([]ChannelModelPricing, []PricingSyncDetail) {
	kept := make([]ChannelModelPricing, 0, len(prices))
	var details []PricingSyncDetail
	for _, p := range prices {
		model := p.Models[0]
		if present[p.Platform+"\x00"+normalizeChannelPricingModelName(model)] {
			kept = append(kept, p)
			continue
		}
		old := p.Clone()
		d := PricingSyncDetail{Kind: "model", ChannelID: rebuild.ChannelID, Name: rebuild.Name, Platform: p.Platform, Model: model, Before: &old, Source: "upstream"}
		switch {
		case !p.AllowAutoPricing || pricingSyncLocked(c.LockedModels, model) || !c.UpdateExisting:
			d.Status, d.Message = "protected", "上游本轮未列出；自动覆盖关闭、模型锁定或更新已有价格关闭，保留原定价"
			rebuild.Protected++
		case !rebuild.Complete:
			d.Status, d.Message = "undetermined", "未完整检查该渠道的全部关联账号，不能判断模型已下架，保留原定价；请查看渠道重建检查"
			rebuild.Undetermined++
		default:
			d.Status, d.Message = "planned_remove", "已完整获取渠道全部关联账号的非空实时列表，均未提供该模型或其有效映射目标，将删除旧定价"
			rebuild.Removed++
		}
		if d.Status != "planned_remove" {
			kept = append(kept, p)
		}
		details = append(details, d)
	}
	// Never turn a potentially incomplete/unknown catalog into a deny-all channel.
	if len(kept) == 0 && rebuild.Removed > 0 {
		kept = prices
		rebuild.Complete = false
		rebuild.Message = "移除旧价后没有可发布的定价，保留原价格；请先补齐现有模型的参考价或手工价格"
		for i := range details {
			if details[i].Status == "planned_remove" {
				details[i].Status, details[i].Message = "undetermined", rebuild.Message
				rebuild.Undetermined++
			}
		}
		rebuild.Removed = 0
	}
	return kept, details
}
