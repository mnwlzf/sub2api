//go:build unit

package service

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPricingSyncDefaultsAreSafe(t *testing.T) {
	config := DefaultPricingSyncConfig()
	require.False(t, config.Enabled)
	require.Equal(t, 360, config.IntervalMinutes)
	require.True(t, config.AutoCreate)
	require.False(t, config.AdoptExisting)
}

func TestPricingSyncFingerprintIgnoresPersistenceMetadata(t *testing.T) {
	input, output := 1e-6, 2e-6
	first := ChannelModelPricing{ID: 1, ChannelID: 5, Platform: PlatformOpenAI, Models: []string{"gpt-example"}, InputPrice: &input, OutputPrice: &output, BillingMode: BillingModeToken}
	second := first.Clone()
	second.ID = 99
	second.ChannelID = 42
	second.InputPrice = pricingSyncFloat(input + 1e-17)
	require.Equal(t, pricingSyncFingerprint(first), pricingSyncFingerprint(second))
	second.InputPrice = pricingSyncFloat(3e-6)
	require.NotEqual(t, pricingSyncFingerprint(first), pricingSyncFingerprint(second))
}

func TestPricingSyncConnectionClassifiesOAuthAndRelaySeparately(t *testing.T) {
	accounts := []struct {
		account Account
		want    string
	}{
		{Account{Type: AccountTypeOAuth, Platform: PlatformAnthropic}, "official_oauth"},
		{Account{Type: AccountTypeAPIKey, Platform: PlatformOpenAI}, "official_api"},
		{Account{Type: AccountTypeAPIKey, Platform: PlatformOpenAI, Credentials: map[string]any{"base_url": "https://relay.example/v1"}}, "relay_api"},
	}
	for _, tc := range accounts {
		require.Equal(t, tc.want, pricingSyncConnection(&tc.account))
	}
}

func TestPricingSyncLockedModelsUseNormalizedNames(t *testing.T) {
	require.True(t, pricingSyncLocked([]string{" Claude-4.5 "}, "claude-4-5"))
	require.False(t, pricingSyncLocked([]string{"gpt-example"}, "gpt-other"))
}

func TestPricingSyncFingerprintMatchesDatabasePriceScales(t *testing.T) {
	generated := ChannelModelPricing{ImageOutputPrice: pricingSyncFloat(0.00000123456789), PerRequestPrice: pricingSyncFloat(0.0123456789123)}
	persisted := generated.Clone()
	persisted.ImageOutputPrice = pricingSyncFloat(0.00000123)
	persisted.PerRequestPrice = pricingSyncFloat(0.0123456789)
	require.Equal(t, pricingSyncFingerprint(generated), pricingSyncFingerprint(persisted))
}
