//go:build unit

package service

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func pricingSyncExistingForRebuild(t *testing.T) (*PricingSyncService, *pricingSyncTestRepo, *pricingSyncTestFetcher) {
	s, r, f := pricingSyncTestSetup(t)
	r.channels.channels = []Channel{{ID: 10, Name: "existing", Status: StatusActive, GroupIDs: []int64{1}, ModelPricing: []ChannelModelPricing{
		{Platform: PlatformOpenAI, Models: []string{"test-official", "gone"}, BillingMode: BillingModeToken, InputPrice: pricingSyncFloat(8e-6), OutputPrice: pricingSyncFloat(9e-6), AllowAutoPricing: true},
	}}}
	return s, r, f
}

func TestPricingSyncRebuildRemovesMissingMappingWithoutRevivingIt(t *testing.T) {
	for _, preview := range []bool{true, false} {
		t.Run(map[bool]string{true: "preview", false: "apply"}[preview], func(t *testing.T) {
			s, r, _ := pricingSyncExistingForRebuild(t)
			accounts := s.accounts.(*pricingSyncTestAccounts)
			accounts.byGroup[1][0].Credentials = map[string]any{"model_mapping": map[string]any{"test-official": "test-official", "gone": "gone", "valid-alias": "test-official", "dead-alias": "gone"}}
			r.channels.channels[0].ModelPricing = append(r.channels.channels[0].ModelPricing, ChannelModelPricing{Platform: PlatformOpenAI, Models: []string{"dead-alias"}, InputPrice: pricingSyncFloat(5e-6), AllowAutoPricing: true})
			r.managed[10] = map[string]PricingSyncManagedModel{PlatformOpenAI + "\x00gone": {Model: "gone"}}
			runPricingSyncTest(s, preview, DefaultPricingSyncConfig())
			require.Equal(t, 2, r.last.Removed)
			require.True(t, r.last.Rebuilds[0].Complete)
			for _, d := range r.last.Details {
				if d.Model == "gone" && d.Kind == "model" {
					require.NotNil(t, d.Before)
					require.Equal(t, 8e-6, *d.Before.InputPrice)
					require.Nil(t, d.After)
					require.Equal(t, map[bool]string{true: "planned_remove", false: "removed"}[preview], d.Status)
				}
			}
			for _, d := range r.last.Details {
				if d.Kind == "account" {
					for _, m := range d.Models {
						if m.Model == "gone" || m.Model == "dead-alias" {
							require.Equal(t, "upstream_missing", m.Status)
						}
					}
				}
			}
			if preview {
				require.Zero(t, r.applies)
				require.Len(t, r.channels.channels[0].ModelPricing[0].Models, 2)
			} else {
				require.Equal(t, 1, r.applies)
				require.Len(t, r.channels.channels[0].ModelPricing, 2)
				require.NotContains(t, r.managed[10], PlatformOpenAI+"\x00gone")
				require.Equal(t, "valid-alias", r.channels.channels[0].ModelPricing[1].Models[0])
				require.Equal(t, PricingSyncAccountState(&accounts.byGroup[1][0]), r.lastPlan.AccountStates[1][1])
			}
			require.Equal(t, "gone", accounts.byGroup[1][0].GetModelMapping()["gone"], "unproven manual mapping is preserved for diagnostics")
		})
	}
}

func TestPricingSyncRebuildIncompleteCoverageNeverDeletes(t *testing.T) {
	for _, state := range []string{"fetch_failed", "empty", "disabled", "unschedulable", "oauth_filter", "rate_limited"} {
		t.Run(state, func(t *testing.T) {
			s, r, f := pricingSyncExistingForRebuild(t)
			a := Account{ID: 2, Name: "unchecked", Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}
			c := DefaultPricingSyncConfig()
			switch state {
			case "fetch_failed":
				f.failures[2] = errors.New("offline")
			case "empty":
				f.ids[2] = []string{}
			case "disabled":
				a.Status = "disabled"
			case "unschedulable":
				a.Schedulable = false
			case "oauth_filter":
				a.Type = AccountTypeOAuth
			case "rate_limited":
				future := time.Now().Add(time.Hour)
				a.RateLimitResetAt = &future
			}
			accounts := s.accounts.(*pricingSyncTestAccounts)
			accounts.byGroup[1] = append(accounts.byGroup[1], a)
			if state == "oauth_filter" {
				s.execute(&PricingSyncRun{ID: 1, Status: "running", Scope: &PricingSyncScope{AccountTypes: []string{AccountTypeAPIKey}}}, c)
			} else {
				runPricingSyncTest(s, false, c)
			}
			require.Zero(t, r.last.Removed)
			require.False(t, r.last.Rebuilds[0].Complete)
			require.NotEmpty(t, r.last.Rebuilds[0].Blocked)
			require.Equal(t, 1, r.last.Rebuilds[0].Undetermined)
			require.Len(t, r.channels.channels[0].ModelPricing, 2)
			require.Equal(t, "completed_with_warnings", r.last.Status)
			if state != "fetch_failed" && state != "empty" {
				require.NotContains(t, f.calls, int64(2))
			}
		})
	}
}

func TestPricingSyncRebuildSharedModelAndUnknownReferenceAreRetained(t *testing.T) {
	s, r, f := pricingSyncExistingForRebuild(t)
	accounts := s.accounts.(*pricingSyncTestAccounts)
	accounts.byGroup[1] = append(accounts.byGroup[1], Account{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true})
	f.ids[2] = []string{"gone"}
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	require.Zero(t, r.last.Removed)
	require.True(t, r.last.Rebuilds[0].Complete)
	require.Len(t, r.channels.channels[0].ModelPricing, 2)
	for _, p := range r.channels.channels[0].ModelPricing {
		if p.Models[0] == "gone" {
			require.Equal(t, 8e-6, *p.InputPrice)
		}
	}
	for _, d := range r.last.Details {
		if d.Kind == "model" && d.Model == "gone" {
			require.Equal(t, "warning", d.Status)
			require.Contains(t, d.Message, "保留现有定价")
			require.NotNil(t, d.Before)
		}
	}
}

func TestPricingSyncRebuildRespectsCardAndModelProtection(t *testing.T) {
	for _, protection := range []string{"card", "lock", "updates_off"} {
		t.Run(protection, func(t *testing.T) {
			s, r, _ := pricingSyncExistingForRebuild(t)
			c := DefaultPricingSyncConfig()
			switch protection {
			case "card":
				r.channels.channels[0].ModelPricing[0].AllowAutoPricing = false
			case "lock":
				c.LockedModels = []string{"gone"}
			case "updates_off":
				c.UpdateExisting = false
			}
			runPricingSyncTest(s, false, c)
			require.Zero(t, r.last.Removed)
			require.GreaterOrEqual(t, r.last.Rebuilds[0].Protected, 1)
			require.Len(t, r.channels.channels[0].ModelPricing, 2)
		})
	}
}

func TestPricingSyncRebuildEmptyPriceResultAndFailedApplyKeepOldPrices(t *testing.T) {
	for _, mode := range []string{"no_priced_models", "failed_apply"} {
		t.Run(mode, func(t *testing.T) {
			s, r, f := pricingSyncExistingForRebuild(t)
			if mode == "no_priced_models" {
				f.ids[1] = []string{"unknown"}
			} else {
				r.applyErr = ErrPricingSyncConflict
			}
			runPricingSyncTest(s, false, DefaultPricingSyncConfig())
			require.Zero(t, r.last.Removed)
			require.Len(t, r.channels.channels[0].ModelPricing, 1)
			require.Len(t, r.channels.channels[0].ModelPricing[0].Models, 2)
			for _, d := range r.last.Details {
				require.NotEqual(t, "removed", d.Status)
				require.NotEqual(t, "planned_remove", d.Status)
			}
			if mode == "no_priced_models" {
				require.False(t, r.last.Rebuilds[0].Complete)
			}
		})
	}
}

func TestPricingSyncPrunesOnlyOwnedUnmodifiedAccountMappings(t *testing.T) {
	for _, preview := range []bool{true, false} {
		t.Run(map[bool]string{true: "preview", false: "apply"}[preview], func(t *testing.T) {
			s, r, _ := pricingSyncExistingForRebuild(t)
			accounts := s.accounts.(*pricingSyncTestAccounts)
			a := &accounts.byGroup[1][0]
			a.Credentials = map[string]any{"model_mapping": map[string]any{"test-official": "test-official", "gone": "gone", "manual": "missing-target", "edited": "new-target"}}
			a.Extra = map[string]any{PricingSyncManagedRangeKey: map[string]any{"gone": "gone", "edited": "old-target"}}
			runPricingSyncTest(s, preview, DefaultPricingSyncConfig())
			stored := &accounts.byGroup[1][0]
			require.Equal(t, "missing-target", stored.GetModelMapping()["manual"])
			require.Equal(t, "new-target", stored.GetModelMapping()["edited"])
			if preview {
				require.Zero(t, accounts.rangePrunes)
				require.Equal(t, "gone", stored.GetModelMapping()["gone"])
			} else {
				require.Equal(t, 1, accounts.rangePrunes)
				require.NotContains(t, stored.GetModelMapping(), "gone")
				require.Equal(t, "removed", r.last.RangeUpdates[0].Status)
			}
		})
	}
}

func TestPricingSyncProbeFailureDoesNotMeanModelDelisted(t *testing.T) {
	s, r, f := pricingSyncExistingForRebuild(t)
	s.accounts.(*pricingSyncTestAccounts).byGroup[1][0].Credentials = map[string]any{"model_mapping": map[string]any{"gone": "test-official", "test-official": "test-official"}}
	f.probeErr = errors.New("probe failed")
	c := DefaultPricingSyncConfig()
	c.ProbeEnabled = true
	runPricingSyncTest(s, false, c)
	require.Zero(t, r.last.Removed)
	require.Len(t, r.channels.channels[0].ModelPricing[0].Models, 2)
}

func TestPricingSyncAccountStateIsStableAndNeverLeaksInRunJSON(t *testing.T) {
	utc := time.Date(2026, 12, 1, 4, 0, 0, 0, time.UTC)
	local := utc.In(time.FixedZone("CST", 8*3600))
	a := Account{ID: 1, Credentials: map[string]any{"api_key": "secret"}, ExpiresAt: &utc}
	b := a
	b.ExpiresAt = &local
	require.Equal(t, PricingSyncAccountState(&a), PricingSyncAccountState(&b))
	b.Credentials = map[string]any{"api_key": "changed"}
	require.NotEqual(t, PricingSyncAccountState(&a), PricingSyncAccountState(&b))
	raw, err := json.Marshal(PricingSyncRun{Rebuilds: []PricingSyncRebuild{{Name: "channel"}}})
	require.NoError(t, err)
	require.NotContains(t, string(raw), "secret")
}

func TestPricingSyncRejectsPartialModelListAsDelistingEvidence(t *testing.T) {
	for _, body := range []string{`{"has_more":true}`, `{"next_page_token":"cursor"}`, `{"total":100,"data":[{"id":"one"}]}`, `{"next":"https://example.test/models?page=2"}`} {
		require.False(t, pricingSyncModelListComplete([]byte(body), 1), body)
	}
	for _, body := range []string{`{"has_more":false}`, `{"next_page_token":"","next":null}`, `{"total":1}`, `[{"id":"one"}]`, ``} {
		require.True(t, pricingSyncModelListComplete([]byte(body), 1), body)
	}
}

func TestPricingSyncIncompletePaginationNeverDeletesExistingPrices(t *testing.T) {
	s, r, f := pricingSyncExistingForRebuild(t)
	accounts := s.accounts.(*pricingSyncTestAccounts)
	accounts.byGroup[1] = append(accounts.byGroup[1], Account{ID: 2, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true})
	f.ids[2] = []string{"other"}
	f.completeFailures = map[int64]error{2: errors.New("upstream response has another page")}
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	require.Zero(t, r.last.Removed)
	require.False(t, r.last.Rebuilds[0].Complete)
	require.Len(t, r.channels.channels[0].ModelPricing, 2)
	require.Contains(t, r.last.Rebuilds[0].Blocked[0].Reason, "非空实时列表")
}
