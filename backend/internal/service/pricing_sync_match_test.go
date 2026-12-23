//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type pricingSyncAIKeys struct {
	APIKeyRepository
	key *APIKey
	err error
}

func (r *pricingSyncAIKeys) GetByID(context.Context, int64) (*APIKey, error) { return r.key, r.err }

func pricingSyncAITestSetup(t *testing.T, answer string) (*PricingSyncService, PricingSyncConfig, *int, *pricingSyncAIKeys) {
	t.Helper()
	s, _, _ := pricingSyncTestSetup(t)
	s.pricing.pricingData["deepseek-flash"] = &LiteLLMModelPricing{InputCostPerToken: 1.5e-7, OutputCostPerToken: 6e-7, Mode: "chat", LiteLLMProvider: "deepseek"}
	s.pricing.pricingData["deepseek-v4-pro"] = &LiteLLMModelPricing{InputCostPerToken: 6.6e-7, OutputCostPerToken: 1.98e-6, Mode: "chat", LiteLLMProvider: "deepseek"}
	g := int64(3)
	keys := &pricingSyncAIKeys{key: &APIKey{ID: 7, UserID: 11, Name: "My matching key", Key: "secret-do-not-record", Status: StatusActive, User: &User{ID: 11, Role: "admin", Status: StatusActive}, GroupID: &g, Group: &Group{ID: g, Status: StatusActive}}}
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		require.Equal(t, "Bearer secret-do-not-record", r.Header.Get("Authorization"))
		require.Equal(t, "/v1/chat/completions", r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("x-request-id", "test-request")
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": map[string]string{"content": answer}}}, "usage": map[string]int{"total_tokens": 12}})
	}))
	t.Cleanup(server.Close)
	s.ai = NewPricingSyncAI(keys, server.URL)
	c := DefaultPricingSyncConfig()
	c.AIEnabled = true
	c.AIRetryCount = 0 // Most cases test a single semantic decision, not retries.
	c.AIOwnerID = 11
	c.AIAPIKeyID = 7
	c.AIModel = "judge-model"
	return s, c, &calls, keys
}

func TestPricingSyncExactDoesNotAskAIAndKeepsPriceAudit(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{}`)
	cards := s.pricing.exactPricingSnapshot()
	p, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4-pro", "deepseek-v4-pro", cards, pricingSyncCatalogHash(cards), map[string]*PricingSyncMatchAudit{}, nil)
	require.NoError(t, err)
	require.Zero(t, *calls)
	require.Equal(t, "exact", a.Method)
	require.Equal(t, "matched", a.Status)
	require.Equal(t, *p.InputPrice, *a.Price.InputPrice)
	require.NotEmpty(t, a.CatalogHash)
	require.Empty(t, a.Request)
}

func TestPricingSyncVersionNameRequiresAIInsteadOfFuzzyPrice(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{"reference_model":"deepseek-flash","reason":"Flash 名称变体"}`)
	cards := s.pricing.exactPricingSnapshot()
	cache := map[string]*PricingSyncMatchAudit{}
	p, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", cards, "snapshot", cache, nil)
	require.ErrorContains(t, err, "待人工审核")
	require.Empty(t, p.Models)
	require.Equal(t, 1, *calls)
	require.Equal(t, "ai", a.Method)
	require.Equal(t, "deepseek-flash", a.ReferenceModel)
	require.Equal(t, "snapshot", a.CatalogHash)
	require.NotEmpty(t, a.Request)
	require.Contains(t, a.Response, "deepseek-flash")
	require.Equal(t, "test-request", a.RequestID)
	require.Equal(t, "pending_review", a.Status)
	p2, _, a2, err := s.matchReference(context.Background(), c, PlatformDeepseek, "another-public-alias", "deepseek-v4.1-flash", cards, "snapshot", cache, nil)
	require.ErrorContains(t, err, "待人工审核")
	require.Equal(t, 1, *calls)
	require.True(t, a2.Reused)
	require.Empty(t, p2.Models)
	require.Nil(t, a.Price)
}

func TestPricingSyncAIRejectsInventedCrossVendorAndWrongTier(t *testing.T) {
	for _, answer := range []string{`{"reference_model":"imaginary-free-model","reason":"guess"}`, `{"reference_model":"test-official","reason":"guess"}`, `{"reference_model":"deepseek-v4-pro","reason":"guess"}`, `{"reference_model":"","reason":"not sure"}`, `not-json`} {
		t.Run(answer, func(t *testing.T) {
			s, c, calls, _ := pricingSyncAITestSetup(t, answer)
			_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
			require.Error(t, err)
			require.Equal(t, 1, *calls)
			require.Equal(t, "failed", a.Status)
			require.Nil(t, a.Price)
			require.NotEmpty(t, a.Response)
		})
	}
}

func TestPricingSyncNoAIWhenDisabledAndNoSubstringFallback(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{}`)
	c.AIEnabled = false
	_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
	require.Error(t, err)
	require.Zero(t, *calls)
	require.Equal(t, "unmatched", a.Status)
}

func TestPricingSyncVideoVariantDoesNotUseBuiltinPrefixPrice(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{}`)
	c.AIEnabled = false
	for _, model := range []string{"grok-imagine-video-unknown", "grok-imagine-video-1.5-custom"} {
		_, _, audit, err := s.matchReference(context.Background(), c, PlatformGrok, model, model, s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
		require.Error(t, err)
		require.Equal(t, "unmatched", audit.Status)
		require.Nil(t, audit.Price)
	}
	require.Zero(t, *calls)
}

func TestPricingSyncAIRevalidatesOwnershipAndAvailability(t *testing.T) {
	for _, mutate := range []func(*APIKey){func(k *APIKey) { k.UserID = 99 }, func(k *APIKey) { k.Status = "disabled" }, func(k *APIKey) { past := time.Now().Add(-time.Hour); k.ExpiresAt = &past }, func(k *APIKey) { k.Quota = 1; k.QuotaUsed = 1 }, func(k *APIKey) { k.User.Role = "user" }, func(k *APIKey) { k.GroupID = nil }} {
		s, c, calls, keys := pricingSyncAITestSetup(t, `{}`)
		mutate(keys.key)
		_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
		require.Error(t, err)
		require.Zero(t, *calls)
		require.Equal(t, "failed", a.Status)
	}
}

func TestPricingSyncAIAuditRedactsKeyFromReturnedText(t *testing.T) {
	s, c, _, _ := pricingSyncAITestSetup(t, `{"reference_model":"deepseek-flash","reason":"secret-do-not-record"}`)
	_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
	require.ErrorContains(t, err, "待人工审核")
	raw, _ := json.Marshal(a)
	require.NotContains(t, string(raw), "secret-do-not-record")
	require.Contains(t, string(raw), "[REDACTED]")
}

func TestPricingSyncDefaultRangeMergeAndProbeOptIn(t *testing.T) {
	s, repo, f := pricingSyncTestSetup(t)
	accounts := s.accounts.(*pricingSyncTestAccounts)
	accounts.byGroup[1][0].Credentials = map[string]any{"model_mapping": map[string]any{"old-alias": "test-official"}}
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	require.Equal(t, 1, accounts.rangeWrites)
	require.Empty(t, f.probes)
	require.Equal(t, "test-official", accounts.byGroup[1][0].GetModelMapping()["test-official"])
	require.Equal(t, "test-official", accounts.byGroup[1][0].GetModelMapping()["old-alias"])
	require.Len(t, repo.last.RangeUpdates, 1)
	c := DefaultPricingSyncConfig()
	c.ProbeEnabled = true
	runPricingSyncTest(s, true, c)
	require.Len(t, f.probes, 2)
	require.Equal(t, 1, accounts.rangeWrites)
}

func TestPricingSyncPreviewAndFailedMergeNeverPublishNewRange(t *testing.T) {
	s, repo, _ := pricingSyncTestSetup(t)
	accounts := s.accounts.(*pricingSyncTestAccounts)
	accounts.byGroup[1][0].Credentials = map[string]any{"model_mapping": map[string]any{"old": "unpriced"}}
	runPricingSyncTest(s, true, DefaultPricingSyncConfig())
	require.Zero(t, accounts.rangeWrites)
	require.Empty(t, repo.last.RangeUpdates)
	require.Empty(t, repo.channels.channels)
	accounts.rangeErr = errors.New("conflict")
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	require.Zero(t, repo.applies)
	require.Empty(t, accounts.byGroup[1][0].GetModelMapping()["test-official"])
	require.True(t, strings.Contains(repo.last.Details[0].Message, "未保存"))
}

func TestPricingSyncFailedProbeNotPricedOrAddedToAccount(t *testing.T) {
	s, repo, f := pricingSyncTestSetup(t)
	f.probeErr = errors.New("request failed")
	c := DefaultPricingSyncConfig()
	c.ProbeEnabled = true
	runPricingSyncTest(s, false, c)
	require.Equal(t, []string{"test-official"}, f.probes)
	require.Zero(t, s.accounts.(*pricingSyncTestAccounts).rangeWrites)
	require.Zero(t, repo.applies)
	require.Positive(t, repo.last.Warnings)
}

// 内容完全相同、仅大小写不同 → 视为同一个模型：目录键 "minimax-m4" 必须能被
// "MiniMax-M4" 精确命中，且追溯里记下目录的原始拼写。
func TestPricingSyncReferenceCardMatchesWhenOnlyLetterCaseDiffers(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{}`)
	c.AIEnabled = false
	s.pricing.pricingData["minimax-m4"] = &LiteLLMModelPricing{
		InputCostPerToken: 8e-7, OutputCostPerToken: 3.1e-6, CacheReadInputTokenCost: 5e-8,
		LiteLLMProvider: "minimax", Mode: "chat",
	}
	cards := s.pricing.exactPricingSnapshot()
	p, source, a, err := s.matchReference(context.Background(), c, PlatformMiniMax, "MiniMax-M4", "MiniMax-M4", cards, pricingSyncCatalogHash(cards), map[string]*PricingSyncMatchAudit{}, nil)
	require.NoError(t, err)
	require.Zero(t, *calls, "只差大小写属于精确命中，不应触发 AI")
	require.Equal(t, "exact", a.Method)
	require.Equal(t, "matched", a.Status)
	require.Equal(t, "catalog", source)
	require.Equal(t, "minimax-m4", a.ReferenceModel)
	require.Contains(t, a.Reason, "仅大小写不同")
	require.NotNil(t, p.InputPrice)
	require.InDelta(t, 8e-7, *p.InputPrice, 1e-15)
	require.InDelta(t, 3.1e-6, *p.OutputPrice, 1e-15)
}

// 字面命中的那张价卡必须优先：目录同时存在两种拼写时，不能被大小写归一抢走价格。
func TestPricingSyncLiteralCaseVariantWinsOverCaseFoldedKey(t *testing.T) {
	s, c, _, _ := pricingSyncAITestSetup(t, `{}`)
	c.AIEnabled = false
	s.pricing.pricingData["minimax-m4"] = &LiteLLMModelPricing{InputCostPerToken: 8e-7, OutputCostPerToken: 3.1e-6, Mode: "chat", LiteLLMProvider: "minimax"}
	s.pricing.pricingData["MiniMax-M4"] = &LiteLLMModelPricing{InputCostPerToken: 1e-6, OutputCostPerToken: 4e-6, Mode: "chat", LiteLLMProvider: "minimax"}
	cards := s.pricing.exactPricingSnapshot()
	p, _, a, err := s.matchReference(context.Background(), c, PlatformMiniMax, "MiniMax-M4", "MiniMax-M4", cards, pricingSyncCatalogHash(cards), map[string]*PricingSyncMatchAudit{}, nil)
	require.NoError(t, err)
	require.Equal(t, "MiniMax-M4", a.ReferenceModel)
	require.InDelta(t, 1e-6, *p.InputPrice, 1e-15)
	// 第三种拼写只能拿到确定性的同一张卡（字典序最小者），不能随机摇摆。
	p2, _, a2, err := s.matchReference(context.Background(), c, PlatformMiniMax, "MINIMAX-M4", "MINIMAX-M4", cards, pricingSyncCatalogHash(cards), map[string]*PricingSyncMatchAudit{}, nil)
	require.NoError(t, err)
	require.Equal(t, "MiniMax-M4", a2.ReferenceModel)
	require.InDelta(t, 1e-6, *p2.InputPrice, 1e-15)
}

// 归一只有大小写这一步：带不同后缀的模型不能被借用别家的价格。
func TestPricingSyncCaseFoldingDoesNotWidenToSuffixedVariant(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{}`)
	c.AIEnabled = false
	s.pricing.pricingData["minimax-m4"] = &LiteLLMModelPricing{InputCostPerToken: 8e-7, OutputCostPerToken: 3.1e-6, Mode: "chat", LiteLLMProvider: "minimax"}
	// 上游 v0.2.32 已为 minimax-m4-highspeed 提供官方兜底价，这里改用同族但不存在的后缀，
	// 仍然验证「只忽略大小写、不借用带后缀变体的价格」。
	_, _, a, err := s.matchReference(context.Background(), c, PlatformMiniMax, "minimax-m4-highspeed-plus", "minimax-m4-highspeed-plus", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
	require.Error(t, err)
	require.Equal(t, "unmatched", a.Status)
	require.Empty(t, a.Price)
	require.Zero(t, *calls)
}

// 仅大小写不同的别名是空操作，拒绝时必须说明"已按同一个模型处理"。
func TestPricingSyncAliasRejectsCaseOnlyDifferenceAsRedundant(t *testing.T) {
	_, err := validatePricingSyncAlias(PricingSyncAlias{SourceModel: "MiniMax-M4", ReferenceModel: "minimax-m4", Enabled: true})
	require.ErrorContains(t, err, "仅大小写不同")
	_, err = validatePricingSyncAlias(PricingSyncAlias{SourceModel: "minimax-m4", ReferenceModel: "minimax-m4", Enabled: true})
	require.ErrorContains(t, err, "不能相同")
}

// 同一公开模型在多账号下映射成不同大小写的目标时，仍应视为同一个模型而不是"多目标"。
func TestPricingSyncDistinctTargetsFoldsLetterCaseOnly(t *testing.T) {
	got := pricingSyncDistinctTargets(map[string]bool{"MiniMax-M4": true, "minimax-m4": true, "  ": true})
	require.Equal(t, map[string]string{"minimax-m4": "MiniMax-M4"}, got, "大小写归并后取字典序最小拼写")
	require.Len(t, pricingSyncDistinctTargets(map[string]bool{"MiniMax-M4": true, "MiniMax-M4-Highspeed": true}), 2, "内容不同的目标仍算两个")
	require.Empty(t, pricingSyncDistinctTargets(map[string]bool{" ": true}))
}

// 归一函数的边界：字面键优先、只有大小写被忽略、绝不扩展到带后缀的变体。
func TestPricingSyncFoldKeysPreferLiteralAndIgnoreOnlyCase(t *testing.T) {
	cards := map[string]*LiteLLMModelPricing{}
	cards["minimax-m4"] = &LiteLLMModelPricing{InputCostPerToken: 8e-7}
	cards["MiniMax-M4"] = &LiteLLMModelPricing{InputCostPerToken: 1e-6}
	cards["minimax-m3"] = &LiteLLMModelPricing{InputCostPerToken: 6e-7}
	key, ok := pricingSyncFoldCatalogKey(cards, "MiniMax-M4")
	require.True(t, ok)
	require.Equal(t, "MiniMax-M4", key, "字面命中的拼写优先")
	key, ok = pricingSyncFoldCatalogKey(cards, "MINIMAX-M4")
	require.True(t, ok)
	require.Equal(t, "MiniMax-M4", key, "多种变体并存时取字典序最小者，结果确定")
	_, ok = pricingSyncFoldCatalogKey(cards, "minimax-m4-highspeed")
	require.False(t, ok, "带后缀的变体不得借用小写卡")
	_, ok = pricingSyncFoldCatalogKey(cards, "")
	require.False(t, ok)

	fallback := map[string]*ModelPricing{}
	fallback["minimax-m4"] = &ModelPricing{InputPricePerToken: 8e-7}
	key, ok = pricingSyncFoldFallbackKey(fallback, "MiniMax-M4")
	require.True(t, ok)
	require.Equal(t, "minimax-m4", key)
	_, ok = pricingSyncFoldFallbackKey(fallback, "minimax-m4-pro")
	require.False(t, ok)
}
