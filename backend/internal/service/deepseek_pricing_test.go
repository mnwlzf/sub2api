//go:build unit

package service

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------
// deepseekPeakMultiplierAt：官方峰谷口径（2026-08-23 起生效）
// 高峰时段 01:00–04:00 与 06:00–10:00 UTC（半开区间，仅工作日）；
// 北京时间周六/周日全天低谷；高峰价 = 2× 低谷价。
// 2026-08-24 为周一（工作日），2026-08-22 周六、2026-08-23 周日。
// ---------------------------------------------------------------------------

func TestDeepseekPeakMultiplierAt(t *testing.T) {
	mon := func(hour, min int) time.Time { return time.Date(2026, 8, 24, hour, min, 0, 0, time.UTC) }
	sat := func(hour, min int) time.Time { return time.Date(2026, 8, 22, hour, min, 0, 0, time.UTC) }
	sun := func(hour, min int) time.Time { return time.Date(2026, 8, 23, hour, min, 0, 0, time.UTC) }

	tests := []struct {
		name string
		now  time.Time
		want float64
	}{
		// 工作日高峰窗口边界（半开区间）
		{"weekday 01:00 peak start", mon(1, 0), 2.0},
		{"weekday 03:59 peak upper bound", mon(3, 59), 2.0},
		{"weekday 04:00 peak end", mon(4, 0), 1.0},
		{"weekday 06:00 peak start", mon(6, 0), 2.0},
		{"weekday 09:59 peak upper bound", mon(9, 59), 2.0},
		{"weekday 10:00 peak end", mon(10, 0), 1.0},
		// 工作日低谷时段
		{"weekday 00:00 off-peak", mon(0, 0), 1.0},
		{"weekday 05:00 off-peak", mon(5, 0), 1.0},
		{"weekday 12:00 off-peak", mon(12, 0), 1.0},
		{"weekday 23:59 off-peak", mon(23, 59), 1.0},
		// 北京时间周末全天低谷（即使 UTC 处于高峰时段）
		{"saturday utc 02:00 beijing sat 10:00", sat(2, 0), 1.0},
		{"sunday utc 07:00 beijing sun 15:00", sun(7, 0), 1.0},
		// 北京时间与 UTC 跨日边界：UTC 周六 16:30 = 北京周日 00:30 → 周末低谷
		{"utc saturday 16:30 = beijing sunday 00:30", sat(16, 30), 1.0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.want, deepseekPeakMultiplierAt(tt.now))
		})
	}
}

func TestIsDeepSeekModel(t *testing.T) {
	deepseek := []string{
		"deepseek-flash", "deepseek-v4-flash", "deepseek-v4-pro", "deepseek-v4-flash-vision-exp",
		"deepseek-chat", "deepseek-reasoner", "deepseek-v3-2-251201",
		"deepseek-coder", "deepseek-foo", "deepseek-v4-pro-0813",
		"DEEPSEEK-V4-PRO", " deepseek-v4-flash ",
	}
	for _, m := range deepseek {
		require.True(t, isDeepSeekModel(m), "model %q should be deepseek", m)
	}

	nonDeepseek := []string{
		"gpt-5.4", "claude-sonnet-4", "deepseekcoder", // 无连字符不算 deepseek- 前缀
		"", " deepseek", // 无连字符后缀
	}
	for _, m := range nonDeepseek {
		require.False(t, isDeepSeekModel(m), "model %q should not be deepseek", m)
	}
}

// pricingSyncDeepseekFlashCatalogCard 复刻远端价格目录里 deepseek-flash 的形状：
// 顶层是官方峰价（$0.30/$1.20/$0.006），off_peak_pricing 才是低谷价，
// windows 声明的低谷时段为工作日 00:00-01:00 / 04:00-06:00 / 10:00-00:00 UTC 加周末全天。
func pricingSyncDeepseekFlashCatalogCard() *LiteLLMModelPricing {
	return &LiteLLMModelPricing{
		InputCostPerToken:       3e-7,
		OutputCostPerToken:      1.2e-6,
		CacheReadInputTokenCost: 6e-9,
		LiteLLMProvider:         "deepseek",
		Mode:                    "chat",
		OffPeakPricing: &OffPeakPricing{
			InputCostPerToken:       pricingSyncFloat(1.5e-7),
			OutputCostPerToken:      pricingSyncFloat(6e-7),
			CacheReadInputTokenCost: pricingSyncFloat(3e-9),
			Windows: []OffPeakWindow{
				{HoursUTC: hourWindowList{"00:00-01:00", "04:00-06:00", "10:00-00:00"}, Weekdays: []int{1, 2, 3, 4, 5}},
				{HoursUTC: hourWindowList{"00:00-00:00"}, Weekdays: []int{6, 7}},
			},
		},
	}
}

func TestPricingSyncCalculationAppliesFXAndSharedDeepSeekSchedule(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	catalog := pricingSyncDeepseekFlashCatalogCard()
	s.pricing.pricingData["deepseek-flash"] = catalog
	price, _, err := s.reference(context.Background(), PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-flash")
	require.NoError(t, err)
	rate := &PricingSyncFXRate{Rate: 7.2, Source: "test", RateDate: "2026-12-01"}
	audit := &PricingSyncMatchAudit{}
	calculated := calculatePricingSyncPrice(price, "deepseek", rate, audit, catalog)
	// 基准归一到官方低谷价（$0.15 / $0.60 per MTok），峰时再由目录倍率还原到官方峰价。
	require.InDelta(t, 1.5e-7*7.2, *calculated.InputPrice, 1e-15)
	require.InDelta(t, 6e-7*7.2, *calculated.OutputPrice, 1e-15)
	require.InDelta(t, 3e-9*7.2, *calculated.CacheReadPrice, 1e-15)
	require.Equal(t, "Asia/Shanghai", calculated.TimePricing.Timezone)
	require.True(t, calculated.TimePricing.WeekdaysOnly)
	// 目录 UTC 时段必须转换为北京时间，并以北京时间判断工作日。
	require.Len(t, calculated.TimePricing.Periods, 2)
	require.Equal(t, "09:00:00", calculated.TimePricing.Periods[0].StartTime)
	require.Equal(t, "12:00:00", calculated.TimePricing.Periods[0].EndTime)
	require.Equal(t, "14:00:00", calculated.TimePricing.Periods[1].StartTime)
	require.Equal(t, "18:00:00", calculated.TimePricing.Periods[1].EndTime)
	require.Contains(t, audit.Calculation.PeakRule, "北京时间 UTC+8")
	require.Equal(t, 2.0, calculated.TimePricing.MultiplierAt(time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)))
	require.Equal(t, 1.0, calculated.TimePricing.MultiplierAt(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)))
	require.Equal(t, 1.0, calculated.TimePricing.MultiplierAt(time.Date(2026, 12, 5, 2, 0, 0, 0, time.UTC)))
	require.NotNil(t, audit.Calculation)
	require.InDelta(t, 7.2, audit.Calculation.AppliedFX, 1e-9)
	require.InDelta(t, 1.08, audit.Calculation.OffPeak["input"], 1e-9)
	require.InDelta(t, 2.16, audit.Calculation.Peak["input"], 1e-9)
	// 计费层已把 DeepSeek 目录峰价强制归一为官方低谷价，原值即 1.5e-7，不能再降一档。
	require.InDelta(t, 1.5e-7, *audit.Calculation.OriginalPrice.InputPrice, 1e-15)
}

func TestPricingSyncCalculationUsesExchangeRateFloor(t *testing.T) {
	catalog := pricingSyncDeepseekFlashCatalogCard()
	got := calculatePricingSyncPrice(ChannelModelPricing{InputPrice: pricingSyncFloat(3e-7)}, "deepseek", &PricingSyncFXRate{Rate: 6.1}, nil, catalog)
	require.InDelta(t, 1.5e-7*6.6667, *got.InputPrice, 1e-15)
}

func TestPricingSyncGeneratedDeepSeekCardBillsPeakExactlyOnce(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	catalog := pricingSyncDeepseekFlashCatalogCard()
	s.pricing.pricingData["deepseek-flash"] = catalog
	base, _, err := s.reference(context.Background(), PlatformOpenAI, "deepseek-v4.1-flash", "deepseek-flash")
	require.NoError(t, err)
	card := calculatePricingSyncPrice(base, "deepseek", &PricingSyncFXRate{Rate: 7.2}, nil, catalog)
	bs, resolver := newTokenCostTestEnv(t, PlatformOpenAI, []ChannelModelPricing{card}, s.pricing)
	gid := int64(100)
	for _, tc := range []struct {
		at   time.Time
		want float64
	}{
		{time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC), 0.648},
		{time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), 0.324},
		{time.Date(2026, 12, 5, 2, 0, 0, 0, time.UTC), 0.324},
	} {
		cost, err := bs.CalculateCostUnified(CostInput{Ctx: context.Background(), Model: "deepseek-v4.1-flash", GroupID: &gid, Tokens: UsageTokens{InputTokens: 100_000, OutputTokens: 50_000}, RateMultiplier: 1, Resolver: resolver, PricingAt: tc.at})
		require.NoError(t, err)
		require.InDelta(t, tc.want, cost.TotalCost, 1e-10)
	}
}

func TestPricingSyncPeakWindowsFollowCatalogDeclaration(t *testing.T) {
	// 换一组低谷窗口，峰时必须变成北京时间 10:00-16:00，证明时段不是硬编码。
	catalog := &LiteLLMModelPricing{
		InputCostPerToken: 1e-6, OutputCostPerToken: 4e-6, LiteLLMProvider: "deepseek", Mode: "chat",
		OffPeakPricing: &OffPeakPricing{
			InputCostPerToken:  pricingSyncFloat(4e-7),
			OutputCostPerToken: pricingSyncFloat(1.6e-6),
			Windows: []OffPeakWindow{
				{HoursUTC: hourWindowList{"00:00-02:00", "08:00-00:00"}, Weekdays: []int{1, 2, 3, 4, 5}},
			},
		},
	}
	got := calculatePricingSyncPrice(ChannelModelPricing{InputPrice: pricingSyncFloat(1e-6), OutputPrice: pricingSyncFloat(4e-6)}, "deepseek", &PricingSyncFXRate{Rate: 7.2}, nil, catalog)
	require.InDelta(t, 4e-7*7.2, *got.InputPrice, 1e-15)
	require.NotNil(t, got.TimePricing)
	require.Len(t, got.TimePricing.Periods, 1)
	require.Equal(t, "10:00:00", got.TimePricing.Periods[0].StartTime)
	require.Equal(t, "16:00:00", got.TimePricing.Periods[0].EndTime)
	require.InDelta(t, 2.5, got.TimePricing.Periods[0].Multiplier, 1e-12)
}

func TestPricingSyncPeakWindowsUseBeijingWeekdayAndSplitMidnight(t *testing.T) {
	// UTC 15:00–18:00 crosses midnight after conversion: Beijing 23:00–02:00.
	periods := pricingSyncPeakPeriods([]OffPeakWindow{{
		HoursUTC: hourWindowList{"00:00-15:00", "18:00-00:00"}, Weekdays: []int{1, 2, 3, 4, 5},
	}}, 2)
	rule := &ChannelTimePricing{Timezone: pricingSyncPeakTimezone, WeekdaysOnly: true, Periods: periods}
	require.NoError(t, validateChannelTimePricing(rule))
	require.Len(t, periods, 2)
	require.Equal(t, "00:00:00", periods[0].StartTime)
	require.Equal(t, "02:00:00", periods[0].EndTime)
	require.Equal(t, "23:00:00", periods[1].StartTime)
	require.Equal(t, "00:00:00", periods[1].EndTime)
	// Sunday UTC 17:00 is Monday 01:00 in Beijing; Friday UTC 17:00 is Saturday.
	require.Equal(t, 2.0, rule.MultiplierAt(time.Date(2026, 12, 6, 17, 0, 0, 0, time.UTC)))
	require.Equal(t, 1.0, rule.MultiplierAt(time.Date(2026, 12, 4, 17, 0, 0, 0, time.UTC)))
}

func TestPricingSyncKeepsDefaultScheduleWhenCatalogDeclaresNoOffPeak(t *testing.T) {
	// 目录里没有 off_peak_pricing 的模型（如 deepseek-v3.2）：基准价来自计费层强制
	// 归一的内置低谷常量，仍需保留官方时段 ×2，且不得凭空改动基准价。
	s, _, _ := pricingSyncTestSetup(t)
	catalog := &LiteLLMModelPricing{InputCostPerToken: 2.8e-7, OutputCostPerToken: 4.2e-7, LiteLLMProvider: "deepseek", Mode: "chat"}
	s.pricing.pricingData["deepseek-v3.2"] = catalog
	price, _, err := s.reference(context.Background(), PlatformDeepseek, "deepseek-v3.2", "deepseek-v3.2")
	require.NoError(t, err)
	got := calculatePricingSyncPrice(price, "deepseek", &PricingSyncFXRate{Rate: 7.2}, nil, catalog)
	require.NotNil(t, got.TimePricing)
	require.InDelta(t, *price.InputPrice*7.2, *got.InputPrice, 1e-15)
	require.Equal(t, 2.0, got.TimePricing.MultiplierAt(time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)))
	require.Equal(t, 1.0, got.TimePricing.MultiplierAt(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)))
}

func TestPricingSyncIgnoresInconsistentOffPeakDeclaration(t *testing.T) {
	// off_peak 高于顶层价是脏数据：不生成时段价，价格保持目录原值。
	catalog := &LiteLLMModelPricing{
		InputCostPerToken: 1e-7, LiteLLMProvider: "deepseek", Mode: "chat",
		OffPeakPricing: &OffPeakPricing{
			InputCostPerToken: pricingSyncFloat(2e-7),
			Windows:           []OffPeakWindow{{HoursUTC: hourWindowList{"00:00-01:00"}, Weekdays: []int{1, 2, 3, 4, 5}}},
		},
	}
	got := calculatePricingSyncPrice(ChannelModelPricing{InputPrice: pricingSyncFloat(1e-7)}, "deepseek", &PricingSyncFXRate{Rate: 7.2}, nil, catalog)
	require.Nil(t, got.TimePricing)
	require.InDelta(t, 1e-7*7.2, *got.InputPrice, 1e-15)
}

func TestPricingSyncBuiltinDeepSeekKeepsOfficialPeakSchedule(t *testing.T) {
	// 目录缺该模型、基准价来自内置低谷常量时，仍需按官方时段还原峰价，否则高峰少收一半。
	s, _, _ := pricingSyncTestSetup(t)
	delete(s.pricing.pricingData, "deepseek-v4-flash")
	price, source, err := s.reference(context.Background(), PlatformDeepseek, "deepseek-v4-flash", "deepseek-v4-flash")
	require.NoError(t, err)
	require.Equal(t, "builtin", source)
	require.NotNil(t, price.TimePricing)
	got := calculatePricingSyncPrice(price, "deepseek", &PricingSyncFXRate{Rate: 7.2}, nil, nil)
	require.NotNil(t, got.TimePricing)
	require.InDelta(t, 1.5e-7*7.2, *got.InputPrice, 1e-15)
	require.Equal(t, 2.0, got.TimePricing.MultiplierAt(time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)))
	require.Equal(t, 1.0, got.TimePricing.MultiplierAt(time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)))
}

// ---------------------------------------------------------------------------
// 默认价卡（Source=LiteLLM）按官方峰谷倍率计费；分组/渠道自定义定价不叠加
// ---------------------------------------------------------------------------

func TestCalculateCostUnified_DeepseekDefaultCardPeakMultiplier(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	// 低谷成本（2026-09-10 官方新价）：1000*1.5e-7 + 500*6e-7 + 1000*3e-9 = 4.53e-4
	offPeakTotal := 1000*1.5e-7 + 500*6e-7 + 1000*3e-9

	offPeak, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC), // 周一低谷
	})
	require.NoError(t, err)
	require.InDelta(t, offPeakTotal, offPeak.TotalCost, 1e-10)

	peak, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC), // 周一高峰
	})
	require.NoError(t, err)
	require.InDelta(t, offPeakTotal*2, peak.TotalCost, 1e-10)
}

func TestCalculateCostUnified_DeepseekProDefaultCardPeakMultiplier(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	offPeakTotal := 1000*6.6e-7 + 500*1.98e-6 + 1000*2.2e-8

	offPeak, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, offPeakTotal, offPeak.TotalCost, 1e-10)

	peak, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 6, 30, 0, 0, time.UTC), // 周一高峰
	})
	require.NoError(t, err)
	require.InDelta(t, offPeakTotal*2, peak.TotalCost, 1e-10)
}

func TestCalculateCostUnified_DeepseekVersionedNamePeakMultiplier(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	offPeakTotal := 1000*1.5e-7 + 500*6e-7 + 1000*3e-9

	offPeak, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash-0731", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC), // 周一低谷
	})
	require.NoError(t, err)
	require.InDelta(t, offPeakTotal, offPeak.TotalCost, 1e-10)

	peak, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash-0731", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC), // 周一高峰
	})
	require.NoError(t, err)
	require.InDelta(t, offPeakTotal*2, peak.TotalCost, 1e-10)
}

func TestCalculateCostUnified_DeepseekGroupPricingNotScaledByPeak(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	inputPrice := 1e-6
	outputPrice := 2e-6
	group := &Group{
		ID: 1, Name: "ds-group", Platform: PlatformDeepseek, Status: StatusActive,
		ModelPricing: []ChannelModelPricing{{
			Models: []string{"deepseek-v4-flash"}, BillingMode: BillingModeToken,
			InputPrice: &inputPrice, OutputPrice: &outputPrice,
		}},
	}
	resolved := resolver.Resolve(context.Background(), PricingInput{Model: "deepseek-v4-flash", Group: group})
	require.Equal(t, PricingSourceGroup, resolved.Source)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	// 分组自定义价：1000*1e-6 + 500*2e-6 + 1000*3e-9（缓存读沿用官方 flash 价）
	groupTotal := 1000*1e-6 + 500*2e-6 + 1000*3e-9

	for _, pricingAt := range []time.Time{
		time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC), // 低谷
		time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC),  // 高峰
	} {
		cost, err := bs.CalculateCostUnified(CostInput{
			Ctx: context.Background(), Model: "deepseek-v4-flash", Group: group,
			Tokens: tokens, RateMultiplier: 1.0, Resolver: resolver, PricingAt: pricingAt,
		})
		require.NoError(t, err)
		require.InDelta(t, groupTotal, cost.TotalCost, 1e-10,
			"分组自定义定价不应叠加官方峰谷倍率（pricingAt=%v）", pricingAt)
	}
}

func TestCalculateCostUnified_NonDeepseekDefaultCardNotScaledByPeak(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500}
	total := 1000*3e-6 + 500*15e-6 // claude-sonnet-4 fallback

	for _, pricingAt := range []time.Time{
		time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC),
		time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC),
	} {
		cost, err := bs.CalculateCostUnified(CostInput{
			Ctx: context.Background(), Model: "claude-sonnet-4", Tokens: tokens,
			RateMultiplier: 1.0, Resolver: resolver, PricingAt: pricingAt,
		})
		require.NoError(t, err)
		require.InDelta(t, total, cost.TotalCost, 1e-10,
			"非 DeepSeek 模型不应受官方峰谷倍率影响（pricingAt=%v）", pricingAt)
	}
}

func TestCalculateCostUnified_DeepseekPricingAtZeroFallsBackToNow(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500}
	base := CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-flash", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
	}

	// PricingAt 零值 → 回退 timezone.Now()，与显式传入当前时刻结果一致。
	costZero, err := bs.CalculateCostUnified(base)
	require.NoError(t, err)

	costNow, err := bs.CalculateCostUnified(CostInput{
		Ctx: base.Ctx, Model: base.Model, Tokens: base.Tokens,
		RateMultiplier: base.RateMultiplier, Resolver: base.Resolver,
		PricingAt: timezone.Now(),
	})
	require.NoError(t, err)
	require.Equal(t, costZero.TotalCost, costNow.TotalCost)
}

// ---------------------------------------------------------------------------
// 官方价强制覆盖（远端旧价兜底）与未知 deepseek-* flash 兜底
// ---------------------------------------------------------------------------

func TestGetModelPricing_DeepseekForcesOfficialRatesOverJSON(t *testing.T) {
	// JSON 给任意价（模拟远端旧价/占位价），deepseek-* 必须被强制覆盖为官方低谷价。
	pricingSvc := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"deepseek-flash":               {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-v4-flash":            {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-v4-pro":              {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-v4-flash-vision-exp": {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-chat":                {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
		"deepseek-reasoner":            {InputCostPerToken: 1e-6, OutputCostPerToken: 2e-6, CacheReadInputTokenCost: 1e-8},
	}}
	bs := NewBillingService(&config.Config{}, pricingSvc)

	tests := []struct {
		model                    string
		input, output, cacheRead float64
	}{
		// 2026-09-10 官方降价后：deepseek-flash（V4.1-Flash 新名）与旧名
		// deepseek-v4-flash 同按 Flash 新价。
		{"deepseek-flash", 1.5e-7, 6e-7, 3e-9},
		{"deepseek-v4-flash", 1.5e-7, 6e-7, 3e-9},
		{"deepseek-v4-flash-vision-exp", 1.5e-7, 6e-7, 3e-9},
		// 已停服的 chat/reasoner：即使 JSON 有旧条目也按 flash 价兜底。
		{"deepseek-chat", 1.5e-7, 6e-7, 3e-9},
		{"deepseek-reasoner", 1.5e-7, 6e-7, 3e-9},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			// Flash 默认价格不随日期切换。
			pricing, err := bs.GetModelPricing(tt.model)
			require.NoError(t, err)
			require.InDelta(t, tt.input, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, tt.output, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, tt.cacheRead, pricing.CacheReadPricePerToken, 1e-15)
			// 固定时点 2026-10-01 复核：仍走 Flash 新价。
			atPricing, err := bs.getModelPricingAt(tt.model, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
			require.NoError(t, err)
			require.InDelta(t, tt.input, atPricing.InputPricePerToken, 1e-15)
			require.InDelta(t, tt.output, atPricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, tt.cacheRead, atPricing.CacheReadPricePerToken, 1e-15)
			require.True(t, bs.HasIdentifiedTokenPricing(tt.model))
		})
	}

	// pro 档（含版本化名称）：断言经固定时点的 getModelPricingAt，不依赖墙上时钟。
	// 官方确认 2026-09-14 后继续提供 Pro，计费方式保持不变。
	for _, model := range []string{"deepseek-v4-pro", "deepseek-v4-pro-0813"} {
		t.Run(model+"/after-september-14", func(t *testing.T) {
			pricing, err := bs.getModelPricingAt(model, time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC))
			require.NoError(t, err)
			require.InDelta(t, 6.6e-7, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, 1.98e-6, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, 2.2e-8, pricing.CacheReadPricePerToken, 1e-15)
		})
	}

	// 原计划切换时点前后均保持 Pro 价。
	proBefore, err := bs.getModelPricingAt("deepseek-v4-pro", time.Date(2026, 9, 14, 3, 59, 59, 0, time.UTC))
	require.NoError(t, err)
	require.InDelta(t, 6.6e-7, proBefore.InputPricePerToken, 1e-15)
	require.InDelta(t, 1.98e-6, proBefore.OutputPricePerToken, 1e-15)
	require.InDelta(t, 2.2e-8, proBefore.CacheReadPricePerToken, 1e-15)
	proAtCutoff, err := bs.getModelPricingAt("deepseek-v4-pro", time.Date(2026, 9, 14, 4, 0, 0, 0, time.UTC))
	require.NoError(t, err)
	require.InDelta(t, 6.6e-7, proAtCutoff.InputPricePerToken, 1e-15)
	require.InDelta(t, 1.98e-6, proAtCutoff.OutputPricePerToken, 1e-15)
	require.InDelta(t, 2.2e-8, proAtCutoff.CacheReadPricePerToken, 1e-15)

	// 版本化名称（不在 JSON / fallbackPrices 精确表中）：按子串归档计价。
	// flash-0731 归 flash 档，GetModelPricing 断言稳定。
	versioned := []struct {
		model                    string
		input, output, cacheRead float64
	}{
		{"deepseek-v4-flash-0731", 1.5e-7, 6e-7, 3e-9},
	}
	for _, tt := range versioned {
		t.Run(tt.model, func(t *testing.T) {
			pricing, err := bs.GetModelPricing(tt.model)
			require.NoError(t, err)
			require.InDelta(t, tt.input, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, tt.output, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, tt.cacheRead, pricing.CacheReadPricePerToken, 1e-15)
		})
	}
}

func TestGetModelPricing_UnknownDeepseekMapsToFlash(t *testing.T) {
	// JSON 含 $0 占位条目（如旧 deepseek-v3-2-251201）：未知 deepseek-* 不再
	// fail-closed，统一按 flash 价兜底（1.5e-7/6e-7/3e-9），不得按 $0 计费。
	pricingSvc := &PricingService{pricingData: map[string]*LiteLLMModelPricing{
		"deepseek-v3-2-251201": {InputCostPerToken: 0, OutputCostPerToken: 0},
	}}
	bs := NewBillingService(&config.Config{}, pricingSvc)

	for _, m := range []string{"deepseek-v3-2-251201", "deepseek-chat", "deepseek-reasoner", "deepseek-foo"} {
		t.Run(m, func(t *testing.T) {
			pricing, err := bs.GetModelPricing(m)
			require.NoError(t, err)
			require.InDelta(t, 1.5e-7, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, 6e-7, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, 3e-9, pricing.CacheReadPricePerToken, 1e-15)
		})
	}
}

// ---------------------------------------------------------------------------
// 本地兜底 JSON：无 $0 占位条目，官方模型价格为官方低谷价
// ---------------------------------------------------------------------------

func TestDeepseekPricingFileMatchesOfficialRates(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "resources", "model-pricing", "model_prices_and_context_window.json"))
	require.NoError(t, err)

	pricingSvc := &PricingService{}
	pricingData, err := pricingSvc.parsePricingData(data)
	require.NoError(t, err)

	_, ok := pricingData["deepseek-v3-2-251201"]
	require.False(t, ok, "deepseek-v3-2-251201（$0 占位条目）必须从价格表中移除")
	for _, discontinued := range []string{"deepseek-chat", "deepseek-reasoner"} {
		_, ok := pricingData[discontinued]
		require.False(t, ok, "%s 已停止服务，必须从价格表中移除", discontinued)
	}

	tests := []struct {
		model                    string
		input, output, cacheRead float64
	}{
		{"deepseek-flash", 1.5e-7, 6e-7, 3e-9},
		{"deepseek-v4-flash", 1.5e-7, 6e-7, 3e-9},
		{"deepseek-v4-flash-vision-exp", 1.5e-7, 6e-7, 3e-9},
		{"deepseek-v4-pro", 6.6e-7, 1.98e-6, 2.2e-8},
	}
	for _, tt := range tests {
		t.Run(tt.model, func(t *testing.T) {
			entry, ok := pricingData[tt.model]
			require.True(t, ok, "model %s must exist in pricing file", tt.model)
			require.InDelta(t, tt.input, entry.InputCostPerToken, 1e-15)
			require.InDelta(t, tt.output, entry.OutputCostPerToken, 1e-15)
			require.InDelta(t, tt.cacheRead, entry.CacheReadInputTokenCost, 1e-15)
		})
	}
}

// ---------------------------------------------------------------------------
// 2026-09-10 官方降价：deepseek-flash（V4.1-Flash 新名）与旧名同价；
// 官方确认 2026-09-14 后 deepseek-v4-pro 继续按 Pro 价计费
// ---------------------------------------------------------------------------

func TestCalculateCostUnified_DeepseekFlashAndLegacyFlashShareNewRates(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	// 2026-09-10 官方新低谷价：1000*1.5e-7 + 500*6e-7 + 1000*3e-9 = 4.53e-4
	offPeakTotal := 1000*1.5e-7 + 500*6e-7 + 1000*3e-9

	// deepseek-flash 与 deepseek-v4-flash 都取 Flash 新价。
	// 时点取 2026-09-14（周一）12:00 UTC 低谷，峰谷倍率不影响断言。
	for _, model := range []string{"deepseek-flash", "deepseek-v4-flash"} {
		cost, err := bs.CalculateCostUnified(CostInput{
			Ctx: context.Background(), Model: model, Tokens: tokens,
			RateMultiplier: 1.0, Resolver: resolver,
			PricingAt: time.Date(2026, 9, 14, 12, 0, 0, 0, time.UTC),
		})
		require.NoError(t, err)
		require.InDelta(t, offPeakTotal, cost.TotalCost, 1e-10, "model %s must use new flash rates", model)
	}
}

func TestCalculateCostUnified_DeepseekProRetainsRatesAfterSeptember14(t *testing.T) {
	bs := newTestBillingService()
	resolver := NewModelPricingResolver(nil, bs)

	tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 1000}
	proTotal := 1000*6.6e-7 + 500*1.98e-6 + 1000*2.2e-8

	// 原计划切换时点之前（2026-09-13 周日，北京周末全天低谷）：按 Pro 价。
	before, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 9, 13, 12, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, proTotal, before.TotalCost, 1e-10,
		"deepseek-v4-pro must use Pro rates before September 14")

	// 到达原计划切换时点（2026-09-14 04:00 UTC 整，周一低谷）：仍按 Pro 价。
	after, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 9, 14, 4, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, proTotal, after.TotalCost, 1e-10,
		"deepseek-v4-pro must retain Pro rates on September 14")

	// 版本化名称同口径：deepseek-v4-pro-0813 也保持 Pro 价。
	versioned, err := bs.CalculateCostUnified(CostInput{
		Ctx: context.Background(), Model: "deepseek-v4-pro-0813", Tokens: tokens,
		RateMultiplier: 1.0, Resolver: resolver,
		PricingAt: time.Date(2026, 9, 14, 4, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	require.InDelta(t, proTotal, versioned.TotalCost, 1e-10,
		"versioned pro names must retain Pro rates on September 14")
}

// Explicit override-file token prices are final operator rates, including zero.
// Fields absent from that patch still use the official default and peak policy.
func TestDeepseekOverrideFileTokenPrices(t *testing.T) {
	type prices struct{ input, output, cacheRead float64 }
	official := prices{1.5e-7, 6e-7, 3e-9}
	officialPeak := prices{3e-7, 1.2e-6, 6e-9}
	custom := prices{2e-6, 3e-6, 4e-7}
	fullPatch := `{"input_cost_per_token":0.000002,"output_cost_per_token":0.000003,"cache_read_input_token_cost":0.0000004}`
	cases := []struct {
		name, model, layer, patch string
		offPeak, peak             prices
	}{
		{"flash full", "deepseek-flash", "catalog", fullPatch, custom, custom},
		{"pro full", "deepseek-v4-pro", "catalog", fullPatch, custom, custom},
		{"versioned pro full", "deepseek-v4-pro-0813", "catalog", fullPatch, custom, custom},
		{"fallback full", "deepseek-flash", "fallback", fullPatch, custom, custom},
		{"custom model override only", "deepseek-custom", "override", fullPatch, custom, custom},
		{"override only", "deepseek-flash", "override", fullPatch, custom, custom},
		{"input only", "deepseek-flash", "catalog", `{"input_cost_per_token":0.000002}`, prices{2e-6, 6e-7, 3e-9}, prices{2e-6, 1.2e-6, 6e-9}},
		{"zero input", "deepseek-flash", "catalog", `{"input_cost_per_token":0}`, prices{0, 6e-7, 3e-9}, prices{0, 1.2e-6, 6e-9}},
		{"zero output", "deepseek-flash", "catalog", `{"output_cost_per_token":0}`, prices{1.5e-7, 0, 3e-9}, prices{3e-7, 0, 6e-9}},
		{"zero cache read", "deepseek-flash", "catalog", `{"cache_read_input_token_cost":0}`, prices{1.5e-7, 6e-7, 0}, prices{3e-7, 1.2e-6, 0}},
		{"metadata only", "deepseek-flash", "catalog", `{"supports_prompt_caching":true}`, official, officialPeak},
		{"null input", "deepseek-flash", "catalog", `{"input_cost_per_token":null}`, official, officialPeak},
		{"negative input", "deepseek-flash", "catalog", `{"input_cost_per_token":-0.000002}`, official, officialPeak},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			cfg := &config.Config{}
			cfg.Pricing.DataDir = dir
			cfg.Pricing.OverrideFile = filepath.Join(dir, "overrides.json")
			require.NoError(t, os.WriteFile(cfg.Pricing.OverrideFile, []byte(`{"`+tc.model+`":`+tc.patch+`}`), 0644))
			// Deliberately stale catalog rates must still be corrected for every
			// field that the operator did not explicitly override.
			catalog := []byte(`{"` + tc.model + `":{"input_cost_per_token":0.00001,"output_cost_per_token":0.00002,"cache_read_input_token_cost":0.000001}}`)
			if tc.layer == "fallback" {
				cfg.Pricing.FallbackFile = filepath.Join(dir, "fallback.json")
				require.NoError(t, os.WriteFile(cfg.Pricing.FallbackFile, catalog, 0644))
			}
			if tc.layer != "catalog" {
				catalog = []byte(`{"other-model":{"input_cost_per_token":0.000001}}`)
			}
			svc := &PricingService{cfg: cfg}
			require.NoError(t, os.WriteFile(svc.getPricingFilePath(), catalog, 0644))
			require.NoError(t, svc.loadPricingData(svc.getPricingFilePath()))
			billing := NewBillingService(cfg, svc)
			resolver := NewModelPricingResolver(nil, billing)
			tokens := UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 2000}
			for _, slot := range []struct {
				name string
				at   time.Time
				want prices
			}{
				{"off peak", time.Date(2026, 8, 24, 12, 0, 0, 0, time.UTC), tc.offPeak},
				{"peak", time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC), tc.peak},
			} {
				t.Run(slot.name, func(t *testing.T) {
					cost, err := billing.CalculateCostUnified(CostInput{
						Ctx: context.Background(), Model: tc.model, Tokens: tokens, RateMultiplier: 1.25,
						Resolver: resolver, PricingAt: slot.at,
					})
					require.NoError(t, err)
					require.InDelta(t, 1000*slot.want.input, cost.InputCost, 1e-12)
					require.InDelta(t, 500*slot.want.output, cost.OutputCost, 1e-12)
					require.InDelta(t, 2000*slot.want.cacheRead, cost.CacheReadCost, 1e-12)
					want := 1000*slot.want.input + 500*slot.want.output + 2000*slot.want.cacheRead
					require.InDelta(t, want, cost.TotalCost, 1e-12)
					require.InDelta(t, want*1.25, cost.ActualCost, 1e-12)
					stats := tryModelFilePricing(billing, tc.model, tokens, "", slot.at, false)
					require.NotNil(t, stats)
					require.InDelta(t, want, *stats, 1e-12, "account statistics use the same override rates")
				})
			}
			// Catalog lookup and legacy estimates also retain the override.
			pricing, err := billing.GetModelPricing(tc.model)
			require.NoError(t, err)
			require.InDelta(t, tc.offPeak.input, pricing.InputPricePerToken, 1e-15)
			require.InDelta(t, tc.offPeak.output, pricing.OutputPricePerToken, 1e-15)
			require.InDelta(t, tc.offPeak.cacheRead, pricing.CacheReadPricePerToken, 1e-15)
			estimate, err := billing.CalculateCost(tc.model, tokens, 1)
			require.NoError(t, err)
			want := 1000*tc.offPeak.input + 500*tc.offPeak.output + 2000*tc.offPeak.cacheRead
			require.InDelta(t, want, estimate.TotalCost, 1e-12)
		})
	}
}

func TestDeepseekOverrideFileReloadRestoresOfficialPolicy(t *testing.T) {
	svc := newHotReloadPricingService(t, `{"deepseek-flash":{"input_cost_per_token":0.00001,"output_cost_per_token":0.00002}}`,
		`{"deepseek-flash":{"input_cost_per_token":0.000002,"output_cost_per_token":0.000003,"cache_read_input_token_cost":0}}`)
	billing := NewBillingService(svc.cfg, svc)
	resolver := NewModelPricingResolver(nil, billing)
	check := func(wantInput, wantOutput, wantCacheRead float64) {
		t.Helper()
		cost, err := billing.CalculateCostUnified(CostInput{Ctx: context.Background(), Model: "deepseek-flash",
			Tokens: UsageTokens{InputTokens: 1000, OutputTokens: 500, CacheReadTokens: 2000}, RateMultiplier: 1,
			Resolver: resolver, PricingAt: time.Date(2026, 8, 24, 2, 0, 0, 0, time.UTC)})
		require.NoError(t, err)
		require.InDelta(t, wantInput, cost.InputCost, 1e-12)
		require.InDelta(t, wantOutput, cost.OutputCost, 1e-12)
		require.InDelta(t, wantCacheRead, cost.CacheReadCost, 1e-12)
	}
	check(0.002, 0.0015, 0)
	require.NoError(t, os.WriteFile(svc.cfg.Pricing.OverrideFile, []byte(`{"deepseek-flash":{"output_cost_per_token":0}}`), 0644))
	svc.reloadIfCustomFilesChanged()
	check(0.0003, 0, 0.000012)
	require.NoError(t, os.Remove(svc.cfg.Pricing.OverrideFile))
	svc.reloadIfCustomFilesChanged()
	check(0.0003, 0.0006, 0.000012)
}
