//go:build unit

package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type pricingSyncFXTestRepo struct {
	PricingSyncRepository
	last   *PricingSyncFXRate
	writes int
}

func (r *pricingSyncFXTestRepo) GetFXRate(context.Context) (*PricingSyncFXRate, error) {
	return r.last, nil
}
func (r *pricingSyncFXTestRepo) SaveFXRate(_ context.Context, rate PricingSyncFXRate) error {
	r.last = &rate
	r.writes++
	return nil
}

func TestPricingSyncFXSnapshotFallbackAndPreview(t *testing.T) {
	repo := &pricingSyncFXTestRepo{}
	s := &PricingSyncService{repo: repo, fetchFX: func(context.Context) (*PricingSyncFXRate, error) {
		return &PricingSyncFXRate{Rate: 7.2, Source: "test", RateDate: "2026-12-01", FetchedAt: time.Now()}, nil
	}}
	rate, err := s.resolveFXRate(context.Background(), true)
	require.NoError(t, err)
	require.Equal(t, 7.2, rate.Rate)
	require.Zero(t, repo.writes, "preview must not update persistent FX state")
	_, err = s.resolveFXRate(context.Background(), false)
	require.NoError(t, err)
	require.Equal(t, 1, repo.writes)
	s.fetchFX = func(context.Context) (*PricingSyncFXRate, error) { return nil, errors.New("timeout") }
	rate, err = s.resolveFXRate(context.Background(), false)
	require.Error(t, err)
	require.Equal(t, 7.2, rate.Rate)
	require.Contains(t, rate.Message, "上次有效汇率")
	repo.last = nil
	rate, err = s.resolveFXRate(context.Background(), false)
	require.Error(t, err)
	require.Equal(t, pricingSyncFXFloor, rate.Rate)
	require.Contains(t, rate.Message, "保护下限")
}

func TestPricingSyncClassifiesChineseModelsAcrossAccountPlatforms(t *testing.T) {
	for _, tc := range []struct{ platform, model, ref, provider, want string }{
		{PlatformOpenAI, "deepseek-v4.1-flash", "deepseek-flash", "openai", "deepseek"},
		{PlatformOpenAI, "alias", "deepseek/deepseek-flash", "deepseek", "deepseek"},
		{PlatformDeepseek, "alias", "alias", "", "deepseek"},
		{PlatformOpenAI, "alias", "k3.1-pro", "moonshot", "moonshot"},
		{PlatformOpenAI, "Qwen/Qwen3-32B", "Qwen/Qwen3-32B", "openai", "qwen"},
		{PlatformOpenAI, "gpt-5", "gpt-5", "openai", ""},
	} {
		require.Equal(t, tc.want, pricingSyncChineseManufacturer(tc.platform, tc.model, tc.ref, &LiteLLMModelPricing{LiteLLMProvider: tc.provider}))
	}
}

func TestPricingSyncRecalculatesFromOriginalReferenceWithoutMutatingIt(t *testing.T) {
	price := ChannelModelPricing{InputPrice: pricingSyncFloat(1.5e-7), Intervals: []PricingInterval{{InputPrice: pricingSyncFloat(3e-7)}}}
	first := calculatePricingSyncPrice(price, "deepseek", &PricingSyncFXRate{Rate: 7.2}, nil, nil)
	second := calculatePricingSyncPrice(price, "deepseek", &PricingSyncFXRate{Rate: 7.3}, nil, nil)
	require.InDelta(t, 1.5e-7*7.2, *first.InputPrice, 1e-15)
	require.InDelta(t, 1.5e-7*7.3, *second.InputPrice, 1e-15)
	require.Equal(t, 1.5e-7, *price.InputPrice)
	require.Equal(t, 3e-7, *price.Intervals[0].InputPrice)
	require.InDelta(t, 3e-7*7.3, *second.Intervals[0].InputPrice, 1e-15)
}
