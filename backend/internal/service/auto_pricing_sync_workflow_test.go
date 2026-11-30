//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/stretchr/testify/require"
)

type pricingSyncTestGroups struct {
	GroupRepository
	groups []Group
}

func (r *pricingSyncTestGroups) ListActive(context.Context) ([]Group, error) { return r.groups, nil }

type pricingSyncTestAccounts struct {
	AccountRepository
	byGroup map[int64][]Account
}

func (r *pricingSyncTestAccounts) ListByGroup(_ context.Context, id int64) ([]Account, error) {
	return r.byGroup[id], nil
}

type pricingSyncTestChannels struct {
	ChannelRepository
	channels []Channel
}

func (r *pricingSyncTestChannels) ListAll(context.Context) ([]Channel, error) { return r.channels, nil }

type pricingSyncTestFetcher struct {
	ids      map[int64][]string
	failures map[int64]error
}

func (r *pricingSyncTestFetcher) FetchUpstreamSupportedModels(_ context.Context, a *Account) ([]string, error) {
	return r.ids[a.ID], r.failures[a.ID]
}

type pricingSyncTestRepo struct {
	PricingSyncRepository
	channels *pricingSyncTestChannels
	last     PricingSyncRun
	applies  int
	managed  map[int64]map[string]PricingSyncManagedModel
	stop     bool
}

func (r *pricingSyncTestRepo) SaveRun(_ context.Context, run *PricingSyncRun) error {
	raw, _ := json.Marshal(run)
	return json.Unmarshal(raw, &r.last)
}
func (r *pricingSyncTestRepo) Heartbeat(context.Context, int64) error { return nil }
func (r *pricingSyncTestRepo) ShouldStop(context.Context, int64, int64, bool) (bool, error) {
	return r.stop, nil
}
func (r *pricingSyncTestRepo) GetAccountSnapshot(context.Context, int64, string) (*PricingSyncAccountSnapshot, error) {
	return nil, nil
}
func (r *pricingSyncTestRepo) SaveAccountSnapshot(context.Context, PricingSyncAccountSnapshot) error {
	return nil
}
func (r *pricingSyncTestRepo) ManagedModels(_ context.Context, id int64) (map[string]PricingSyncManagedModel, error) {
	return r.managed[id], nil
}
func (r *pricingSyncTestRepo) Apply(_ context.Context, plan PricingSyncApply) (int64, error) {
	r.applies++
	id := plan.ChannelID
	if id == 0 {
		id = int64(len(r.channels.channels) + 1)
		r.channels.channels = append(r.channels.channels, Channel{ID: id, Name: plan.Name, Status: StatusActive, GroupIDs: plan.GroupIDs})
	}
	for i := range r.channels.channels {
		if r.channels.channels[i].ID == id {
			r.channels.channels[i].ModelPricing = plan.Pricing
			r.channels.channels[i].RestrictModels = true
		}
	}
	if r.managed[id] == nil {
		r.managed[id] = map[string]PricingSyncManagedModel{}
	}
	for _, m := range plan.ManagedModels {
		r.managed[id][m.Platform+"\x00"+m.Model] = m
	}
	return id, nil
}

func pricingSyncTestSetup(t *testing.T) (*PricingSyncService, *pricingSyncTestRepo, *pricingSyncTestFetcher) {
	t.Helper()
	cfg := &config.Config{}
	pricing := NewPricingService(cfg, nil)
	data, err := pricing.parsePricingData([]byte(`{"test-official":{"input_cost_per_token":0.000001,"output_cost_per_token":0.000002,"litellm_provider":"openai","mode":"chat"}}`))
	require.NoError(t, err)
	pricing.pricingData = data
	billing := NewBillingService(cfg, pricing)
	channels := &pricingSyncTestChannels{}
	repo := &pricingSyncTestRepo{channels: channels, managed: map[int64]map[string]PricingSyncManagedModel{}}
	fetcher := &pricingSyncTestFetcher{ids: map[int64][]string{1: {"test-official"}}, failures: map[int64]error{}}
	service := &PricingSyncService{repo: repo, groups: &pricingSyncTestGroups{groups: []Group{{ID: 1, Name: "Test group", Platform: PlatformOpenAI, Status: StatusActive}}}, accounts: &pricingSyncTestAccounts{byGroup: map[int64][]Account{1: {{ID: 1, Name: "Test account", Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}}}}, channels: channels, fetcher: fetcher, pricing: pricing, billing: billing, ctx: context.Background()}
	return service, repo, fetcher
}

func runPricingSyncTest(s *PricingSyncService, preview bool, c PricingSyncConfig) {
	s.execute(&PricingSyncRun{ID: 1, Preview: preview, Status: "running", StartedAt: time.Now()}, c)
}

func TestPricingSyncCreatesChannelWithPricesAndRestriction(t *testing.T) {
	s, repo, _ := pricingSyncTestSetup(t)
	c := DefaultPricingSyncConfig()
	c.Enabled = true
	runPricingSyncTest(s, false, c)
	require.Equal(t, "completed", repo.last.Status)
	require.Equal(t, 1, repo.last.Created)
	require.Equal(t, 1, repo.last.Added)
	require.Len(t, repo.channels.channels, 1)
	ch := repo.channels.channels[0]
	require.True(t, ch.RestrictModels)
	require.Len(t, ch.ModelPricing, 1)
	require.Equal(t, 1e-6, *ch.ModelPricing[0].InputPrice)
	cache := populateChannelCache(repo.channels.channels, map[int64]string{1: PlatformOpenAI})
	lk := &channelLookup{cache: cache, channel: cache.channelByGroupID[1], platform: PlatformOpenAI}
	require.False(t, checkRestricted(lk, 1, "test-official"))
	require.True(t, checkRestricted(lk, 1, "unpriced-model"))
	// A second run reuses the group/channel link and does not duplicate models.
	runPricingSyncTest(s, false, c)
	require.Len(t, repo.channels.channels, 1)
	require.Len(t, repo.channels.channels[0].ModelPricing, 1)
	require.Zero(t, repo.last.Added)
}

func TestPricingSyncPreviewNeverWritesChannels(t *testing.T) {
	s, repo, _ := pricingSyncTestSetup(t)
	runPricingSyncTest(s, true, DefaultPricingSyncConfig())
	require.Zero(t, repo.applies)
	require.Empty(t, repo.channels.channels)
	require.Equal(t, 1, repo.last.Added)
}

func TestPricingSyncUnknownPriceDoesNotPublishEmptyChannel(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	fetcher.ids[1] = []string{"unknown-official-model"}
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	require.Zero(t, repo.applies)
	require.Empty(t, repo.channels.channels)
	require.Positive(t, repo.last.Warnings)
}

func TestPricingSyncFallsBackToMappingWithoutPublishingTargetAsAlias(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	fetcher.failures[1] = errors.New("network unavailable")
	fetcher.ids[1] = nil
	accounts := s.accounts.(*pricingSyncTestAccounts)
	accounts.byGroup[1][0].Credentials = map[string]any{"model_mapping": map[string]any{"public-alias": "test-official"}}
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	require.Len(t, repo.channels.channels, 1)
	prices := repo.channels.channels[0].ModelPricing
	require.Len(t, prices, 1)
	require.Equal(t, []string{"public-alias"}, prices[0].Models)
	require.Equal(t, 1e-6, *prices[0].InputPrice)
	require.Positive(t, repo.last.Warnings)
}

func TestPricingSyncPreservesManualChangesAndLockedModels(t *testing.T) {
	s, repo, _ := pricingSyncTestSetup(t)
	c := DefaultPricingSyncConfig()
	runPricingSyncTest(s, false, c)
	repo.channels.channels[0].ModelPricing[0].InputPrice = pricingSyncFloat(9e-6)
	runPricingSyncTest(s, false, c)
	require.Equal(t, 9e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice)
	require.Zero(t, repo.last.Updated)
	c.LockedModels = []string{"test-official"}
	runPricingSyncTest(s, false, c)
	require.Equal(t, 9e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice)
}

func TestPricingSyncRespectsCancellationBeforeDiscovery(t *testing.T) {
	s, repo, _ := pricingSyncTestSetup(t)
	repo.stop = true
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	require.Equal(t, "cancelled", repo.last.Status)
	require.Zero(t, repo.applies)
}

func TestPricingSyncMediaReferencesKeepTheirBillingModes(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	image, _, err := s.reference(context.Background(), PlatformGrok, "grok-imagine-image-2.0", "grok-imagine-image-2.0")
	require.NoError(t, err)
	require.Equal(t, BillingModeImage, image.BillingMode)
	require.NoError(t, validateChannelConfig([]ChannelModelPricing{image}, nil))
	video, _, err := s.reference(context.Background(), PlatformGrok, "grok-imagine-video", "grok-imagine-video")
	require.NoError(t, err)
	require.Equal(t, BillingModeVideo, video.BillingMode)
	require.NoError(t, validateChannelConfig([]ChannelModelPricing{video}, nil))
}

func TestPricingSyncUpdatesOnlyManagedPricesAndCanAdoptManualPrices(t *testing.T) {
	s, repo, _ := pricingSyncTestSetup(t)
	c := DefaultPricingSyncConfig()
	runPricingSyncTest(s, false, c)
	s.pricing.pricingData["test-official"].InputCostPerToken = 3e-6
	runPricingSyncTest(s, false, c)
	require.Equal(t, 3e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice)
	require.Equal(t, 1, repo.last.Updated)
	delete(repo.managed, int64(1))
	repo.channels.channels[0].ModelPricing[0].InputPrice = pricingSyncFloat(8e-6)
	runPricingSyncTest(s, false, c)
	require.Equal(t, 8e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice)
	c.AdoptExisting = true
	runPricingSyncTest(s, false, c)
	require.Equal(t, 3e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice)
	require.Equal(t, 1, repo.last.Updated)
}

func TestPricingSyncSkipsChannelWithGroupsOutsideScope(t *testing.T) {
	s, repo, _ := pricingSyncTestSetup(t)
	groups := s.groups.(*pricingSyncTestGroups)
	groups.groups = append(groups.groups, Group{ID: 2, Platform: PlatformOpenAI, Status: StatusActive})
	repo.channels.channels = []Channel{{ID: 1, Name: "shared", Status: StatusActive, GroupIDs: []int64{1, 2}}}
	c := DefaultPricingSyncConfig()
	c.GroupIDs = []int64{1}
	runPricingSyncTest(s, false, c)
	require.Zero(t, repo.applies)
	require.Positive(t, repo.last.Warnings)
}

func TestPricingSyncChannelNameKeepsUniqueGroupSuffix(t *testing.T) {
	group := &Group{ID: 123, Name: strings.Repeat("长名称", 60)}
	name := pricingSyncChannelName(group)
	require.LessOrEqual(t, len([]rune(name)), 100)
	require.True(t, strings.HasSuffix(name, " [123]"))
}

type pricingSyncTickRepo struct {
	PricingSyncRepository
	config   PricingSyncConfig
	triggers []string
}

func (r *pricingSyncTickRepo) GetConfig(context.Context) (PricingSyncConfig, error) {
	return r.config, nil
}
func (r *pricingSyncTickRepo) StartRun(_ context.Context, trigger string, _, _ bool) (*PricingSyncRun, PricingSyncConfig, error) {
	r.triggers = append(r.triggers, trigger)
	return nil, r.config, ErrPricingSyncBusy
}
func TestPricingSyncSchedulerIsOffByDefaultAndDetectsNewGroups(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	r := &pricingSyncTickRepo{config: DefaultPricingSyncConfig()}
	s.repo = r
	s.knownGroups = map[int64]bool{}
	s.tick()
	require.Empty(t, r.triggers)
	r.config.Enabled = true
	next := time.Now().Add(time.Hour)
	r.config.NextRunAt = &next
	s.tick()
	require.Equal(t, []string{"new_group"}, r.triggers)
	r.triggers = nil
	s.knownGroups[1] = true
	s.tick()
	require.Empty(t, r.triggers)
	due := time.Now().Add(-time.Minute)
	r.config.NextRunAt = &due
	s.tick()
	require.Equal(t, []string{"scheduled"}, r.triggers)
}
