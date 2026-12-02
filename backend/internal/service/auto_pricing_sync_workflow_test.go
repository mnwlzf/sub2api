//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync/atomic"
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
func (r *pricingSyncTestGroups) GetByIDLite(_ context.Context, id int64) (*Group, error) {
	for i := range r.groups {
		if r.groups[i].ID == id {
			return &r.groups[i], nil
		}
	}
	return nil, errors.New("group not found")
}

type pricingSyncTestAccounts struct {
	AccountRepository
	byGroup     map[int64][]Account
	rangeWrites int
	rangeErr    error
	rangePrunes int
}

func (r *pricingSyncTestAccounts) MergePricingSyncModels(_ context.Context, a *Account, additions map[string]string, _ int64, _ int64) error {
	if r.rangeErr != nil {
		return r.rangeErr
	}
	r.rangeWrites++
	for group, accounts := range r.byGroup {
		for i := range accounts {
			if accounts[i].ID == a.ID {
				credentials := map[string]any{}
				for k, v := range accounts[i].Credentials {
					credentials[k] = v
				}
				mapping := map[string]any{}
				if old, ok := credentials["model_mapping"].(map[string]any); ok {
					for k, v := range old {
						mapping[k] = v
					}
				}
				for k, v := range additions {
					mapping[k] = v
				}
				credentials["model_mapping"] = mapping
				accounts[i].Credentials = credentials
				ApplyPricingSyncRange(&accounts[i], additions, false)
			}
		}
		r.byGroup[group] = accounts
	}
	return nil
}

func (r *pricingSyncTestAccounts) ListPricingSyncGroupAccounts(_ context.Context, id int64) ([]Account, error) {
	return r.byGroup[id], nil
}

func (r *pricingSyncTestAccounts) PrunePricingSyncModels(_ context.Context, a *Account, removals map[string]string, _, _ int64) error {
	if r.rangeErr != nil {
		return r.rangeErr
	}
	r.rangePrunes++
	for group, accounts := range r.byGroup {
		for i := range accounts {
			if accounts[i].ID == a.ID {
				ApplyPricingSyncRange(&accounts[i], removals, true)
			}
		}
		r.byGroup[group] = accounts
	}
	return nil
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
	ids              map[int64][]string
	failures         map[int64]error
	calls            []int64
	probes           []string
	probeErr         error
	completeFailures map[int64]error
}

func (r *pricingSyncTestFetcher) ProbePricingSyncModel(_ context.Context, id int64, model string) error {
	r.probes = append(r.probes, model)
	return r.probeErr
}

func (r *pricingSyncTestFetcher) FetchUpstreamSupportedModels(_ context.Context, a *Account) ([]string, error) {
	r.calls = append(r.calls, a.ID)
	return r.ids[a.ID], r.failures[a.ID]
}

func (r *pricingSyncTestFetcher) FetchPricingSyncSupportedModels(ctx context.Context, a *Account) ([]string, error) {
	if err := r.completeFailures[a.ID]; err != nil {
		r.calls = append(r.calls, a.ID)
		return nil, err
	}
	return r.FetchUpstreamSupportedModels(ctx, a)
}

type pricingSyncTestRepo struct {
	PricingSyncRepository
	channels *pricingSyncTestChannels
	last     PricingSyncRun
	applies  int
	managed  map[int64]map[string]PricingSyncManagedModel
	stop     bool
	applyErr error
	fx       *PricingSyncFXRate
	fxWrites int
	lastPlan PricingSyncApply
}

func (r *pricingSyncTestRepo) GetFXRate(context.Context) (*PricingSyncFXRate, error) {
	return r.fx, nil
}
func (r *pricingSyncTestRepo) SaveFXRate(_ context.Context, rate PricingSyncFXRate) error {
	r.fx = &rate
	r.fxWrites++
	return nil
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
	r.lastPlan = plan
	r.applies++
	if r.applyErr != nil {
		return 0, r.applyErr
	}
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
	for _, d := range plan.RemovedModels {
		delete(r.managed[id], d.Platform+"\x00"+normalizeChannelPricingModelName(d.Model))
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

func TestPricingSyncPublishesFXAndDeepSeekScheduleWithoutCompounding(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	fetcher.ids[1] = []string{"deepseek-flash"}
	s.pricing.pricingData["deepseek-flash"] = &LiteLLMModelPricing{InputCostPerToken: 1.5e-7, OutputCostPerToken: 6e-7, CacheReadInputTokenCost: 3e-9, LiteLLMProvider: "deepseek", Mode: "chat"}
	calls := 0
	s.fetchFX = func(context.Context) (*PricingSyncFXRate, error) {
		calls++
		return &PricingSyncFXRate{Rate: 7.2, Source: "test", RateDate: "2026-12-01", FetchedAt: time.Now()}, nil
	}
	c := DefaultPricingSyncConfig()
	runPricingSyncTest(s, true, c)
	require.Zero(t, repo.applies)
	require.Zero(t, repo.fxWrites)
	runPricingSyncTest(s, false, c)
	require.Len(t, repo.channels.channels, 1)
	price := repo.channels.channels[0].ModelPricing[0]
	require.True(t, price.AllowAutoPricing)
	require.InDelta(t, 1.08e-6, *price.InputPrice, 1e-15)
	require.NotNil(t, price.TimePricing)
	require.Equal(t, 7.2, repo.last.ExchangeRate.Rate)
	runPricingSyncTest(s, false, c)
	require.InDelta(t, 1.08e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice, 1e-15)
	require.Zero(t, repo.last.Updated)
	require.Equal(t, 3, calls)
	for _, detail := range repo.last.Details {
		if detail.Kind == "model" {
			require.NotNil(t, detail.Match.Calculation)
			require.InDelta(t, 1.5e-7, *detail.Match.Calculation.OriginalPrice.InputPrice, 1e-15)
		}
	}
}

func TestPricingSyncUnknownPriceDoesNotPublishEmptyChannel(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	fetcher.ids[1] = []string{"unknown-official-model"}
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	require.Zero(t, repo.applies)
	require.Empty(t, repo.channels.channels)
	require.Positive(t, repo.last.Warnings)
}

func TestPricingSyncDiagnosesEveryDiscoveredModelPerAccount(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	fetcher.ids[1] = []string{"test-official", "blocked-model", "unknown-official-model"}
	groups := s.groups.(*pricingSyncTestGroups)
	groups.groups[0].ModelAllowlist = GroupModelAllowlist{Enabled: true, Models: []string{"test-official", "unknown-official-model"}}
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())

	var account *PricingSyncDetail
	for i := range repo.last.Details {
		if repo.last.Details[i].Kind == "account" {
			account = &repo.last.Details[i]
			break
		}
	}
	require.NotNil(t, account)
	require.Len(t, account.Models, 3)
	byModel := map[string]PricingSyncModelDiagnostic{}
	for _, model := range account.Models {
		byModel[model.Model] = model
	}
	require.Equal(t, "ready", byModel["test-official"].Status)
	require.Equal(t, "skipped", byModel["blocked-model"].Status)
	require.Contains(t, byModel["blocked-model"].Reason, "分组模型白名单")
	require.Equal(t, "no_price", byModel["unknown-official-model"].Status)
	require.Contains(t, byModel["unknown-official-model"].Reason, "参考价")
}

func TestPricingSyncDiagnosticsKeepFilteredAndConfiguredAliases(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	fetcher.ids[1] = []string{"test-official", "not-in-account-allowlist"}
	a := &s.accounts.(*pricingSyncTestAccounts).byGroup[1][0]
	a.Credentials = map[string]any{"model_mapping": map[string]any{"test-official": "test-official", "configured-alias": "test-official", "wildcard-*": "test-official"}}
	runPricingSyncTest(s, true, DefaultPricingSyncConfig())
	var models []PricingSyncModelDiagnostic
	for _, d := range repo.last.Details {
		if d.Kind == "account" {
			models = d.Models
		}
	}
	require.Len(t, models, 4)
	byModel := map[string]PricingSyncModelDiagnostic{}
	for _, d := range models {
		byModel[d.Model] = d
	}
	require.Equal(t, "no_price", byModel["not-in-account-allowlist"].Status)
	require.Equal(t, "planned_add", byModel["not-in-account-allowlist"].RangeAction)
	require.Equal(t, "upstream", byModel["not-in-account-allowlist"].Origin)
	require.Equal(t, "configured", byModel["configured-alias"].Origin)
	require.Equal(t, "test-official", byModel["configured-alias"].PriceModel)
	require.Equal(t, "preview", byModel["configured-alias"].Status)
	require.Equal(t, "upstream+configured", byModel["test-official"].Origin)
	require.Equal(t, "account_filtered", byModel["wildcard-*"].Status)
	require.Zero(t, repo.applies)
}

func TestPricingSyncDiagnosticsReflectFailedChannelWrite(t *testing.T) {
	s, repo, _ := pricingSyncTestSetup(t)
	repo.applyErr = errors.New("conflicting write")
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	for _, d := range repo.last.Details {
		for _, m := range d.Models {
			require.Equal(t, "not_written", m.Status)
			require.Contains(t, m.Reason, "保存失败")
			require.Contains(t, m.Reason, "批次 #1")
			require.Contains(t, m.Reason, "存储服务写入失败")
		}
	}
	require.Empty(t, repo.channels.channels)
}

func TestPricingSyncDiagnosticsAreIndependentForSharedChannelGroups(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	groups := s.groups.(*pricingSyncTestGroups)
	groups.groups = append(groups.groups, Group{ID: 2, Name: "Second group", Platform: PlatformOpenAI, Status: StatusActive, ModelAllowlist: GroupModelAllowlist{Enabled: true, Models: []string{"other-model"}}})
	s.accounts.(*pricingSyncTestAccounts).byGroup[2] = s.accounts.(*pricingSyncTestAccounts).byGroup[1]
	repo.channels.channels = []Channel{{ID: 1, Name: "shared", Status: StatusActive, GroupIDs: []int64{1, 2}}}
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	statuses := map[int64]string{}
	for _, d := range repo.last.Details {
		if d.Kind == "account" {
			statuses[d.GroupID] = d.Models[0].Status
		}
	}
	require.Equal(t, "ready", statuses[1])
	require.Equal(t, "skipped", statuses[2])
	require.Equal(t, []int64{1}, fetcher.calls)
}

func TestPricingSyncNeverFetchesUnhealthyAccounts(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	accounts := s.accounts.(*pricingSyncTestAccounts)
	base := accounts.byGroup[1][0]
	future, past := time.Now().Add(time.Hour), time.Now().Add(-time.Hour)
	changes := []func(*Account){
		func(a *Account) { a.Status = "error" },
		func(a *Account) { a.Schedulable = false },
		func(a *Account) { a.ExpiresAt = &past },
		func(a *Account) { a.RateLimitResetAt = &future },
		func(a *Account) { a.OverloadUntil = &future },
		func(a *Account) { a.TempUnschedulableUntil = &future },
	}
	for i, change := range changes {
		a := base
		a.ID = int64(i + 2)
		change(&a)
		accounts.byGroup[1] = append(accounts.byGroup[1], a)
	}
	runPricingSyncTest(s, false, DefaultPricingSyncConfig())
	require.Equal(t, []int64{1}, fetcher.calls)
	require.Equal(t, 1, repo.last.AccountsTotal)
	skipped := 0
	for _, d := range repo.last.Details {
		if d.Kind == "account" && d.Status == "skipped" {
			skipped++
			require.NotEmpty(t, d.Message)
			require.Empty(t, d.Models)
		}
	}
	require.Equal(t, len(changes), skipped)
}

func TestPricingSyncScopesGroupsAndPlatformsBeforeFetchingAccounts(t *testing.T) {
	s, repo, fetcher := pricingSyncTestSetup(t)
	groups := s.groups.(*pricingSyncTestGroups)
	groups.groups = append(groups.groups, Group{ID: 2, Name: "Other platform", Platform: PlatformAnthropic, Status: StatusActive}, Group{ID: 3, Name: "Other group", Platform: PlatformOpenAI, Status: StatusActive})
	accounts := s.accounts.(*pricingSyncTestAccounts)
	accounts.byGroup[2] = []Account{{ID: 2, Platform: PlatformAnthropic, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}}
	accounts.byGroup[3] = []Account{{ID: 3, Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: true}}
	c := DefaultPricingSyncConfig()
	c.GroupIDs = []int64{1, 2}
	c.Platforms = []string{PlatformOpenAI}
	runPricingSyncTest(s, false, c)
	require.Equal(t, []int64{1}, fetcher.calls)
	require.Equal(t, 1, repo.last.GroupsTotal)
	require.Len(t, repo.channels.channels, 1)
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
	repo.channels.channels[0].ModelPricing[0].AllowAutoPricing = false
	runPricingSyncTest(s, false, c)
	require.Equal(t, 9e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice)
	require.Zero(t, repo.last.Updated)
	c.LockedModels = []string{"test-official"}
	repo.channels.channels[0].ModelPricing[0].AllowAutoPricing = true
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

func TestPricingSyncUnwrittenModelReasonExplainsStageAndCause(t *testing.T) {
	run := &PricingSyncRun{
		Current: "获取模型：Account A",
		Steps: []PricingSyncStep{
			{Key: "discover", Status: "success", Message: "获取模型"},
			{Key: "match", Status: "running", Message: "匹配系统参考价"},
		},
	}
	require.Equal(t,
		"任务在“匹配系统参考价”阶段失败：参考价目录读取失败。该模型价格未写入；此前已完成并保存的渠道不受影响。",
		pricingSyncUnwrittenModelReason(run, "failed", errors.New("参考价目录读取失败")),
	)
	require.Equal(t,
		"任务在“匹配系统参考价”阶段被停止或取消，该模型价格未写入；此前已完成并保存的渠道不受影响。",
		pricingSyncUnwrittenModelReason(run, "cancelled", context.Canceled),
	)
	require.Equal(t,
		"本次未记录该模型的最终保存结果（批次 #0，最后阶段：获取模型：Account A）；不能确认价格已写入。请重新预览该分组核对现价，若仍出现此提示，请提供批次编号排查。",
		pricingSyncUnwrittenModelReason(&PricingSyncRun{Current: "获取模型：Account A"}, "completed_with_warnings", nil),
	)
}

func TestPricingSyncUnchangedPricesWithSkippedAccountsAreNotWriteFailures(t *testing.T) {
	for _, preview := range []bool{false, true} {
		t.Run(map[bool]string{false: "apply", true: "preview"}[preview], func(t *testing.T) {
			s, repo, fetcher := pricingSyncTestSetup(t)
			runPricingSyncTest(s, false, DefaultPricingSyncConfig())
			accounts := s.accounts.(*pricingSyncTestAccounts)
			accounts.byGroup[1] = append(accounts.byGroup[1], Account{ID: 2, Name: "Disabled relay", Platform: PlatformOpenAI, Type: AccountTypeAPIKey, Status: StatusActive, Schedulable: false})
			repo.applies = 0
			runPricingSyncTest(s, preview, DefaultPricingSyncConfig())
			require.Zero(t, repo.applies)
			require.NotContains(t, fetcher.calls, int64(2))
			require.False(t, repo.last.Rebuilds[0].Complete)
			require.Contains(t, repo.last.Rebuilds[0].Message, "Disabled relay")
			found := false
			for _, d := range repo.last.Details {
				if d.Kind == "account" && d.AccountID == 1 {
					require.Len(t, d.Models, 1)
					require.Equal(t, "unchanged", d.Models[0].Status)
					require.Contains(t, d.Models[0].Reason, "无需重新写入")
					require.Contains(t, d.Models[0].Reason, "Disabled relay")
					require.Contains(t, d.Models[0].Reason, "账号已关闭调度")
					found = true
				}
			}
			require.True(t, found)
		})
	}
}

func TestPricingSyncChannelSaveFailureExplainsConflictsAndTimeouts(t *testing.T) {
	reason := pricingSyncChannelSaveFailure(42, "Shared channel", ErrPricingSyncConflict)
	require.Contains(t, reason, "Shared channel")
	require.Contains(t, reason, "批次 #42")
	require.Contains(t, reason, "系统拒绝覆盖")
	require.Contains(t, reason, "原配置保留")
	require.Contains(t, pricingSyncChannelSaveFailure(42, "Shared channel", context.DeadlineExceeded), "保存操作超时")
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

func TestPricingSyncRespectsPerCardOverwritePermission(t *testing.T) {
	s, repo, _ := pricingSyncTestSetup(t)
	c := DefaultPricingSyncConfig()
	runPricingSyncTest(s, false, c)
	s.pricing.pricingData["test-official"].InputCostPerToken = 3e-6
	runPricingSyncTest(s, false, c)
	require.Equal(t, 3e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice)
	require.Equal(t, 1, repo.last.Updated)
	delete(repo.managed, int64(1))
	repo.channels.channels[0].ModelPricing[0].InputPrice = pricingSyncFloat(8e-6)
	repo.channels.channels[0].ModelPricing[0].AllowAutoPricing = false
	runPricingSyncTest(s, false, c)
	require.Equal(t, 8e-6, *repo.channels.channels[0].ModelPricing[0].InputPrice)
	repo.channels.channels[0].ModelPricing[0].AllowAutoPricing = true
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
	deferred []time.Time
	deferErr error
}

func (r *pricingSyncTickRepo) GetConfig(context.Context) (PricingSyncConfig, error) {
	return r.config, nil
}
func (r *pricingSyncTickRepo) DeferNextRun(_ context.Context, _ PricingSyncConfig, next time.Time) error {
	if r.deferErr != nil {
		return r.deferErr
	}
	r.deferred = append(r.deferred, next)
	r.config.NextRunAt = &next
	return nil
}
func (r *pricingSyncTickRepo) StartRun(_ context.Context, trigger string, _, _ bool, _ ...*PricingSyncScope) (*PricingSyncRun, PricingSyncConfig, error) {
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
	// 稳定运行（已过启动宽限期）时到期即执行。
	s.startedAt = time.Now().Add(-time.Hour)
	due := time.Now().Add(-time.Minute)
	r.config.NextRunAt = &due
	s.tick()
	require.Equal(t, []string{"scheduled"}, r.triggers)
}

// 重启/部署不应触发补跑：进程启动前过期的排期只顺延一个周期。
func TestPricingSyncStartupDefersOverdueRun(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	r := &pricingSyncTickRepo{config: DefaultPricingSyncConfig()}
	r.config.Enabled = true
	r.config.AutoCreate = false
	r.config.IntervalMinutes = 30
	due := time.Now().Add(-5 * time.Minute)
	r.config.NextRunAt = &due
	s.repo = r
	s.knownGroups = map[int64]bool{}
	s.startedAt = time.Now()

	s.tick()
	require.Empty(t, r.triggers, "启动后首次 tick 不得补跑")
	require.Len(t, r.deferred, 1)
	require.WithinDuration(t, time.Now().Add(30*time.Minute), r.deferred[0], 5*time.Second)

	// 顺延后再次 tick 不会重复顺延或立即执行。
	s.tick()
	require.Empty(t, r.triggers)
	require.Len(t, r.deferred, 1)
}

// 即使停机超过一个周期也不补跑，顺延到下一个周期。
func TestPricingSyncStartupDefersEvenAfterLongDowntime(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	r := &pricingSyncTickRepo{config: DefaultPricingSyncConfig()}
	r.config.Enabled = true
	r.config.AutoCreate = false
	r.config.IntervalMinutes = 30
	due := time.Now().Add(-3 * time.Hour)
	r.config.NextRunAt = &due
	s.repo = r
	s.knownGroups = map[int64]bool{}
	s.startedAt = time.Now()

	s.tick()
	require.Empty(t, r.triggers)
	require.Len(t, r.deferred, 1)
}

func TestPricingSyncStartupDoesNotDeferFreshShortInterval(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	r := &pricingSyncTickRepo{config: DefaultPricingSyncConfig()}
	r.config.Enabled, r.config.AutoCreate, r.config.IntervalMinutes = true, false, 1
	due := time.Now().Add(-time.Second)
	r.config.NextRunAt = &due
	s.repo, s.startedAt = r, time.Now().Add(-90*time.Second)
	s.tick()
	require.Equal(t, []string{"scheduled"}, r.triggers)
	require.Empty(t, r.deferred)
}

func TestPricingSyncStartupDeferralConflictDoesNotLaunch(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	r := &pricingSyncTickRepo{config: DefaultPricingSyncConfig(), deferErr: ErrPricingSyncConflict}
	r.config.Enabled, r.config.AutoCreate = true, false
	due := time.Now().Add(-time.Hour)
	r.config.NextRunAt = &due
	s.repo, s.startedAt = r, time.Now()
	s.tick()
	require.Empty(t, r.triggers, "a racing config update must not fall through to launching")
}

type pricingSyncPauseRepo struct {
	PricingSyncRepository
	config PricingSyncConfig
	calls  int
}

func (r *pricingSyncPauseRepo) GetConfig(context.Context) (PricingSyncConfig, error) {
	return r.config, nil
}
func (r *pricingSyncPauseRepo) SaveConfig(_ context.Context, c PricingSyncConfig) (PricingSyncConfig, error) {
	r.calls++
	if r.calls == 1 {
		r.config.Revision++
		r.config.IntervalMinutes = 45
		return c, ErrPricingSyncConflict
	}
	r.config = c
	return c, nil
}
func TestPricingSyncPauseRetriesAgainstLatestSettingsWithoutAIValidation(t *testing.T) {
	r := &pricingSyncPauseRepo{config: DefaultPricingSyncConfig()}
	r.config.Enabled, r.config.AIEnabled, r.config.AIAPIKeyID = true, true, 999
	s := &PricingSyncService{repo: r}
	c, err := s.Pause(context.Background())
	require.NoError(t, err)
	require.False(t, c.Enabled)
	require.Equal(t, 45, c.IntervalMinutes)
	require.Equal(t, int64(999), c.AIAPIKeyID)
	require.Equal(t, 2, r.calls)
}

func TestPricingSyncManualStopDeferralAlsoBlocksNewGroupTriggers(t *testing.T) {
	s, _, _ := pricingSyncTestSetup(t)
	r := &pricingSyncTickRepo{config: DefaultPricingSyncConfig()}
	r.config.Enabled = true
	r.config.ScheduleNote = "manual_stop_deferred"
	next := time.Now().Add(time.Hour)
	r.config.NextRunAt = &next
	s.repo, s.knownGroups = r, map[int64]bool{}
	s.tick()
	require.Empty(t, r.triggers)
	require.True(t, s.knownGroups[1])
}

type pricingSyncControlRepo struct {
	*pricingSyncTestRepo
	requested atomic.Bool
	fail      bool
}

func (r *pricingSyncControlRepo) ShouldStop(context.Context, int64, int64, bool) (bool, error) {
	if r.requested.Load() && r.fail {
		return false, errors.New("database unavailable")
	}
	return r.requested.Load(), nil
}

type pricingSyncWaitingFetcher struct{ started chan struct{} }

func (f *pricingSyncWaitingFetcher) FetchUpstreamSupportedModels(ctx context.Context, _ *Account) ([]string, error) {
	close(f.started)
	<-ctx.Done()
	return nil, ctx.Err()
}

type pricingSyncWaitingCatalog struct{ started chan struct{} }

func (c *pricingSyncWaitingCatalog) FetchHashText(ctx context.Context, _ string) (string, error) {
	close(c.started)
	<-ctx.Done()
	return "", ctx.Err()
}
func (c *pricingSyncWaitingCatalog) FetchPricingJSON(ctx context.Context, _ string) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestPricingSyncCancellationInterruptsWaitingRequests(t *testing.T) {
	for _, catalog := range []bool{false, true} {
		for _, fail := range []bool{false, true} {
			t.Run(fmt.Sprintf("catalog_%t_control_failure_%t", catalog, fail), func(t *testing.T) {
				s, repo, _ := pricingSyncTestSetup(t)
				control := &pricingSyncControlRepo{pricingSyncTestRepo: repo, fail: fail}
				s.repo = control
				started, done := make(chan struct{}), make(chan struct{})
				if catalog {
					s.pricing.cfg.Pricing.RemoteURL = "https://prices.example.test/catalog"
					s.pricing.cfg.Pricing.HashURL = "https://prices.example.test/hash"
					s.pricing.remoteClient = &pricingSyncWaitingCatalog{started: started}
				} else {
					s.fetcher = &pricingSyncWaitingFetcher{started: started}
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				s.ctx = ctx
				go func() { defer close(done); runPricingSyncTest(s, false, DefaultPricingSyncConfig()) }()
				select {
				case <-started:
				case <-time.After(5 * time.Second):
					t.Fatal("request did not start")
				}
				control.requested.Store(true)
				select {
				case <-done:
				case <-time.After(8 * time.Second):
					t.Fatal("stop did not interrupt pending request")
				}
				require.Zero(t, repo.applies)
				if fail {
					require.Equal(t, "failed", repo.last.Status)
					require.Contains(t, fmt.Sprint(repo.last.Details), "无法确认任务控制状态")
				} else {
					require.Equal(t, "cancelled", repo.last.Status)
				}
			})
		}
	}
}
