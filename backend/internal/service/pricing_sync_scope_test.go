//go:build unit

package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPricingSyncTemporaryScopeIntersectsDimensionsBeforeDiscovery(t *testing.T) {
	for _, preview := range []bool{true, false} {
		t.Run(map[bool]string{true: "preview", false: "apply"}[preview], func(t *testing.T) {
			s, repo, fetcher := pricingSyncTestSetup(t)
			s.groups.(*pricingSyncTestGroups).groups = append(s.groups.(*pricingSyncTestGroups).groups, Group{ID: 2, Platform: PlatformAnthropic, Status: StatusActive}, Group{ID: 3, Platform: PlatformOpenAI, Status: StatusActive})
			accounts := s.accounts.(*pricingSyncTestAccounts)
			accounts.byGroup[1] = []Account{
				{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true, Credentials: map[string]any{"base_url": "https://relay.example.test"}},
				{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeOAuth, Status: StatusActive, Schedulable: true},
				{ID: 3, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true},
				{ID: 4, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: false, Credentials: map[string]any{"base_url": "https://relay.example.test"}},
			}
			accounts.byGroup[2] = []Account{{ID: 5, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}}
			accounts.byGroup[3] = []Account{{ID: 6, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}}
			c := DefaultPricingSyncConfig()
			c.ProbeEnabled = true
			c.GroupIDs = []int64{3} // A temporary scope replaces saved execution dimensions only.
			scope := &PricingSyncScope{GroupIDs: []int64{1, 2}, Platforms: []string{PlatformOpenAI}, AccountTypes: []string{AccountTypeAPIKey}, ConnectionTypes: []string{"relay_api"}}
			s.execute(&PricingSyncRun{ID: 1, Preview: preview, Status: "running", StartedAt: time.Now(), Scope: scope, ScopeOverridden: true}, c)
			require.Equal(t, []int64{1}, fetcher.calls)
			require.Equal(t, []string{"test-official"}, fetcher.probes)
			require.Equal(t, 1, repo.last.AccountsTotal)
			require.Equal(t, 1, repo.last.GroupsTotal)
			require.Equal(t, scope, repo.last.Scope)
			require.True(t, repo.last.ScopeOverridden)
			require.Equal(t, []int64{3}, c.GroupIDs)
			skipped := 0
			for _, detail := range repo.last.Details {
				if detail.Kind == "account" && detail.Status == "skipped" {
					skipped++
					require.NotEmpty(t, detail.Message)
					require.Empty(t, detail.Models)
				}
			}
			require.Equal(t, 3, skipped)
			if preview {
				require.Zero(t, repo.applies)
				require.Zero(t, accounts.rangeWrites)
			} else {
				require.Equal(t, 1, repo.applies)
			}
		})
	}
}

func TestPricingSyncEmptyFilteredChannelDoesNotWritePricesOrRestrictions(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	repo.channels.channels = []Channel{{ID: 10, Name: "existing", Status: StatusActive, GroupIDs: []int64{1}, ModelPricing: []ChannelModelPricing{{Platform: PlatformOpenAI, Models: []string{"test-official"}, InputPrice: pricingSyncFloat(9e-6)}}}}
	s.execute(&PricingSyncRun{ID: 1, Status: "running", StartedAt: time.Now(), Scope: &PricingSyncScope{AccountTypes: []string{AccountTypeOAuth}}}, DefaultPricingSyncConfig())
	require.Empty(t, fetcher.calls)
	require.Zero(t, repo.applies)
	require.False(t, repo.channels.channels[0].RestrictModels)
	require.Equal(t, 9e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice)
}

func TestPricingSyncRunScopeRejectsInvalidFiltersAndNormalizesMultipleValues(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	for _, scope := range []PricingSyncScope{
		{GroupIDs: []int64{-1}}, {GroupIDs: []int64{999}},
		{AccountTypes: []string{"typo"}}, {ConnectionTypes: []string{"typo"}},
		{AccountTypes: []string{" "}}, {Platforms: []string{""}},
	} {
		_, err := s.validateRunScope(context.Background(), scope)
		require.Error(t, err)
	}
	scope, err := s.validateRunScope(context.Background(), PricingSyncScope{GroupIDs: []int64{1, 1}, Platforms: []string{" OpenAI "}, AccountTypes: []string{" OAUTH ", "apikey", "oauth"}, ConnectionTypes: []string{"relay_api", "official_oauth"}})
	require.NoError(t, err)
	require.Equal(t, []int64{1}, scope.GroupIDs)
	require.Equal(t, []string{"openai"}, scope.Platforms)
	require.ElementsMatch(t, []string{"oauth", "apikey"}, scope.AccountTypes)
	require.Empty(t, pricingSyncAccountScopeReason(&Account{Type: AccountTypeOAuth}, scope))
	require.Empty(t, pricingSyncAccountScopeReason(&Account{Type: AccountTypeAPIKey, Credentials: map[string]any{"base_url": "https://relay.test"}}, scope))
	s.groups.(*pricingSyncTestGroups).groups[0].Status = "inactive"
	_, err = s.validateRunScope(context.Background(), PricingSyncScope{GroupIDs: []int64{1}})
	require.ErrorContains(t, err, "停用")
}
