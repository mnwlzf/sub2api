package service

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
)

var ErrPricingSyncBusy = infraerrors.Conflict("PRICING_SYNC_BUSY", "已有同步任务正在执行，请稍后重试")
var ErrPricingSyncDisabled = infraerrors.BadRequest("PRICING_SYNC_DISABLED", "请先手动开启自动同步任务")
var ErrPricingSyncConflict = infraerrors.Conflict("PRICING_SYNC_CONFLICT", "配置已发生变化，本次跳过，请重新执行")

type PricingSyncConfig struct {
	Enabled                bool       `json:"enabled"`
	IntervalMinutes        int        `json:"interval_minutes"`
	GroupIDs               []int64    `json:"group_ids"`
	Platforms              []string   `json:"platforms"`
	AutoCreate             bool       `json:"auto_create"`
	UpdateExisting         bool       `json:"update_existing"`
	AdoptExisting          bool       `json:"adopt_existing"` // Legacy field; per-card AllowAutoPricing now controls overwrites.
	LockedModels           []string   `json:"locked_models"`
	Revision               int64      `json:"revision"`
	NextRunAt              *time.Time `json:"next_run_at"`
	ScheduleNote           string     `json:"schedule_note,omitempty"`
	ScheduleDeferredAt     *time.Time `json:"schedule_deferred_at,omitempty"`
	ProbeEnabled           bool       `json:"probe_enabled"`
	AIEnabled              bool       `json:"ai_enabled"`
	AIAPIKeyID             int64      `json:"ai_api_key_id"`
	AIModel                string     `json:"ai_model"`
	AIOwnerID              int64      `json:"ai_owner_id"`
	AIRetryCount           int        `json:"ai_retry_count"`
	AIRetryIntervalSeconds int        `json:"ai_retry_interval_seconds"`
}

func DefaultPricingSyncConfig() PricingSyncConfig {
	return PricingSyncConfig{AIRetryCount: 3, AIRetryIntervalSeconds: 10, IntervalMinutes: 360, AutoCreate: true, UpdateExisting: true, GroupIDs: []int64{}, Platforms: []string{}, LockedModels: []string{}}
}

type PricingSyncStep struct {
	Key     string `json:"key"`
	Status  string `json:"status"`
	Message string `json:"message"`
}

// Details contain only safe display data, never upstream responses or credentials.
type PricingSyncDetail struct {
	Kind           string                       `json:"kind"`
	Status         string                       `json:"status"`
	GroupID        int64                        `json:"group_id,omitempty"`
	GroupName      string                       `json:"group_name,omitempty"`
	ChannelID      int64                        `json:"channel_id,omitempty"`
	AccountID      int64                        `json:"account_id,omitempty"`
	Name           string                       `json:"name"`
	Platform       string                       `json:"platform,omitempty"`
	AccountType    string                       `json:"account_type,omitempty"`
	ConnectionType string                       `json:"connection_type,omitempty"`
	Source         string                       `json:"source,omitempty"`
	Model          string                       `json:"model,omitempty"`
	PriceModel     string                       `json:"price_model,omitempty"`
	Message        string                       `json:"message"`
	Models         []PricingSyncModelDiagnostic `json:"models,omitempty"`
	Before         *ChannelModelPricing         `json:"before,omitempty"`
	After          *ChannelModelPricing         `json:"after,omitempty"`
	Match          *PricingSyncMatchAudit       `json:"match,omitempty"`
}

type PricingSyncModelDiagnostic struct {
	Model       string                 `json:"model"`
	PriceModel  string                 `json:"price_model,omitempty"`
	Origin      string                 `json:"origin"`
	Status      string                 `json:"status"`
	Reason      string                 `json:"reason"`
	RangeAction string                 `json:"range_action,omitempty"`
	ProbeStatus string                 `json:"probe_status,omitempty"`
	ProbeReason string                 `json:"probe_reason,omitempty"`
	Match       *PricingSyncMatchAudit `json:"match,omitempty"`
}

type PricingSyncRun struct {
	Scope           *PricingSyncScope          `json:"scope,omitempty"`
	ScopeOverridden bool                       `json:"scope_overridden,omitempty"`
	ID              int64                      `json:"id"`
	Trigger         string                     `json:"trigger"`
	Preview         bool                       `json:"preview"`
	Status          string                     `json:"status"`
	StartedAt       time.Time                  `json:"started_at"`
	FinishedAt      *time.Time                 `json:"finished_at,omitempty"`
	HeartbeatAt     time.Time                  `json:"heartbeat_at"`
	StopRequestedAt *time.Time                 `json:"stop_requested_at,omitempty"`
	StopReason      string                     `json:"stop_reason,omitempty"`
	Current         string                     `json:"current"`
	GroupsTotal     int                        `json:"groups_total"`
	GroupsDone      int                        `json:"groups_done"`
	AccountsTotal   int                        `json:"accounts_total"`
	AccountsDone    int                        `json:"accounts_done"`
	Created         int                        `json:"created"`
	Added           int                        `json:"added"`
	Updated         int                        `json:"updated"`
	Removed         int                        `json:"removed"`
	Skipped         int                        `json:"skipped"`
	Warnings        int                        `json:"warnings"`
	Steps           []PricingSyncStep          `json:"steps"`
	Details         []PricingSyncDetail        `json:"details"`
	Catalog         map[string]any             `json:"catalog"`
	ExchangeRate    *PricingSyncFXRate         `json:"exchange_rate,omitempty"`
	RangeUpdates    []PricingSyncRangeUpdate   `json:"range_updates,omitempty"`
	Rebuilds        []PricingSyncRebuild       `json:"rebuilds,omitempty"`
	ChannelCommits  []PricingSyncChannelCommit `json:"channel_commits,omitempty"`
}

type PricingSyncAccountSnapshot struct {
	AccountID int64
	Identity  string
	Models    []string
	SyncedAt  time.Time
}

type PricingSyncManagedModel struct {
	Platform    string
	Model       string
	PriceModel  string
	Source      string
	Fingerprint string
}

type PricingSyncApply struct {
	RunID             int64
	Revision          int64
	ChannelID         int64
	ExpectedUpdatedAt time.Time
	Name              string
	GroupIDs          []int64
	Pricing           []ChannelModelPricing
	ManagedModels     []PricingSyncManagedModel
	RemovedModels     []PricingSyncDetail
	Before            []ChannelModelPricing
	AccountStates     map[int64]map[int64]string
	GroupStates       map[int64]time.Time
	Rebuild           *PricingSyncRebuild
	RebuildIndex      int
}

type PricingSyncRepository interface {
	GetConfig(context.Context) (PricingSyncConfig, error)
	SaveConfig(context.Context, PricingSyncConfig) (PricingSyncConfig, error)
	// DeferNextRun 只推进 next_run_at，不动 revision：重启后顺延周期不能影响后台管理页正在编辑的设置。
	DeferNextRun(context.Context, PricingSyncConfig, time.Time) error
	StartRun(context.Context, string, bool, bool, ...*PricingSyncScope) (*PricingSyncRun, PricingSyncConfig, error)
	SaveRun(context.Context, *PricingSyncRun) error
	Heartbeat(context.Context, int64) error
	ListRuns(context.Context) ([]PricingSyncRun, error)
	GetRun(context.Context, int64) (*PricingSyncRun, error)
	RequestStop(context.Context, int64) error
	ShouldStop(context.Context, int64, int64, bool) (bool, error)
	Apply(context.Context, PricingSyncApply) (int64, error)
	GetAccountSnapshot(context.Context, int64, string) (*PricingSyncAccountSnapshot, error)
	SaveAccountSnapshot(context.Context, PricingSyncAccountSnapshot) error
	ManagedModels(context.Context, int64) (map[string]PricingSyncManagedModel, error)
	GetFXRate(context.Context) (*PricingSyncFXRate, error)
	SaveFXRate(context.Context, PricingSyncFXRate) error
}

type PricingSyncModelFetcher interface {
	FetchUpstreamSupportedModels(context.Context, *Account) ([]string, error)
}

type pricingSyncCompleteModelFetcher interface {
	FetchPricingSyncSupportedModels(context.Context, *Account) ([]string, error)
}

type PricingSyncService struct {
	repo           PricingSyncRepository
	groups         GroupRepository
	accounts       AccountRepository
	channels       ChannelRepository
	fetcher        PricingSyncModelFetcher
	pricing        *PricingService
	billing        *BillingService
	channelService *ChannelService
	ctx            context.Context
	cancel         context.CancelFunc
	wg             sync.WaitGroup
	mu             sync.Mutex
	closed         bool
	knownGroups    map[int64]bool
	ai             *PricingSyncAI
	fetchFX        func(context.Context) (*PricingSyncFXRate, error)
	// startedAt 是进程内调度器的启动时刻，用于抑制「部署/重启即补跑」。
	startedAt time.Time
}

func NewPricingSyncService(repo PricingSyncRepository, groups GroupRepository, accounts AccountRepository, channels ChannelRepository, fetcher *AccountTestService, pricing *PricingService, billing *BillingService, channelService *ChannelService) *PricingSyncService {
	ctx, cancel := context.WithCancel(context.Background())
	return &PricingSyncService{repo: repo, groups: groups, accounts: accounts, channels: channels, fetcher: fetcher, pricing: pricing, billing: billing, channelService: channelService, ctx: ctx, cancel: cancel, fetchFX: fetchPricingSyncFXRate, startedAt: time.Now()}
}

func (s *PricingSyncService) Start() {
	s.mu.Lock()
	if s.startedAt.IsZero() {
		s.startedAt = time.Now()
	}
	s.mu.Unlock()
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		if groups, err := s.groups.ListActive(s.ctx); err == nil {
			known := map[int64]bool{}
			for i := range groups {
				known[groups[i].ID] = true
			}
			s.knownGroups = known
		}
		// Reconcile the persisted schedule as soon as service initialization is
		// complete; waiting for the first ticker made the UI appear idle at boot.
		s.tick()
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-s.ctx.Done():
				return
			case <-ticker.C:
				s.tick()
			}
		}
	}()
}

func (s *PricingSyncService) Stop() {
	s.mu.Lock()
	s.closed = true
	s.cancel()
	s.mu.Unlock()
	s.wg.Wait()
}

func (s *PricingSyncService) tick() {
	ctx, cancel := context.WithTimeout(s.ctx, 10*time.Second)
	defer cancel()
	c, err := s.repo.GetConfig(ctx)
	if err != nil || !c.Enabled {
		return
	}
	var known map[int64]bool
	newGroup := false
	if c.AutoCreate {
		groups, groupErr := s.groups.ListActive(ctx)
		if groupErr != nil {
			return
		}
		known = map[int64]bool{}
		for i := range groups {
			g := &groups[i]
			known[g.ID] = true
			if s.knownGroups != nil && !s.knownGroups[g.ID] && (len(c.GroupIDs) == 0 || containsInt64(c.GroupIDs, g.ID)) && pricingSyncPlatformInScope(c.Platforms, g.Platform) {
				newGroup = true
			}
		}
	}
	if c.NextRunAt == nil || !time.Now().Before(*c.NextRunAt) {
		if s.deferStartupCatchUp(ctx, c) {
			return
		}
		if _, err := s.Launch(ctx, "scheduled", false, true); err == nil && known != nil {
			s.knownGroups = known
		}
		return
	}
	if newGroup && c.ScheduleNote != "manual_stop_deferred" {
		if _, err := s.Launch(ctx, "new_group", false, false); err != nil {
			return
		}
	}
	if known != nil {
		s.knownGroups = known
	}

}

func (s *PricingSyncService) Config(ctx context.Context) (PricingSyncConfig, error) {
	return s.repo.GetConfig(ctx)
}

// Only schedules already overdue at process startup are deferred. A short interval
// that becomes due after startup must run normally, regardless of uptime.
func (s *PricingSyncService) deferStartupCatchUp(ctx context.Context, c PricingSyncConfig) bool {
	s.mu.Lock()
	startedAt := s.startedAt
	s.mu.Unlock()
	if startedAt.IsZero() || (c.NextRunAt != nil && c.NextRunAt.After(startedAt)) {
		return false
	}
	if c.IntervalMinutes <= 0 {
		return false
	}
	interval := time.Duration(c.IntervalMinutes) * time.Minute
	next := time.Now().Add(interval)
	if err := s.repo.DeferNextRun(ctx, c, next); err != nil {
		logger.LegacyPrintf("service.pricing_sync", "[PricingSync] Startup defer skipped: %v", err)
		// A failed or raced deferral must never fall through to a write task.
		return true
	}
	logger.LegacyPrintf("service.pricing_sync", "[PricingSync] Startup deferred an overdue run to %s (interval %dm)", next.Format(time.RFC3339), c.IntervalMinutes)
	return true
}

func (s *PricingSyncService) History(ctx context.Context) ([]PricingSyncRun, error) {
	return s.repo.ListRuns(ctx)
}
func (s *PricingSyncService) GetRun(ctx context.Context, id int64) (*PricingSyncRun, error) {
	return s.repo.GetRun(ctx, id)
}
func (s *PricingSyncService) Cancel(ctx context.Context, id int64) error {
	return s.repo.RequestStop(ctx, id)
}

// Pause only changes the persisted enable switch, never a browser draft. It must
// work even if an AI key has since expired or the rest of a draft is invalid.
func (s *PricingSyncService) Pause(ctx context.Context) (PricingSyncConfig, error) {
	for attempt := 0; attempt < 3; attempt++ {
		c, err := s.repo.GetConfig(ctx)
		if err != nil {
			return c, err
		}
		c.Enabled = false
		saved, err := s.repo.SaveConfig(ctx, c)
		if !errors.Is(err, ErrPricingSyncConflict) {
			return saved, err
		}
	}
	return PricingSyncConfig{}, ErrPricingSyncConflict
}

func (s *PricingSyncService) SaveConfig(ctx context.Context, c PricingSyncConfig) (PricingSyncConfig, error) {
	if c.AIRetryIntervalSeconds == 0 {
		c.AIRetryIntervalSeconds = 10
	}
	if c.AIRetryCount < 0 || c.AIRetryCount > 10 || c.AIRetryIntervalSeconds < 1 || c.AIRetryIntervalSeconds > 300 {
		return c, infraerrors.BadRequest("INVALID_AI_RETRY", "AI 重试次数应为 0–10 次，间隔应为 1–300 秒")
	}
	if c.IntervalMinutes < 1 || c.IntervalMinutes > 525600 {
		return c, infraerrors.BadRequest("INVALID_INTERVAL", "执行间隔应为 1 分钟至 365 天")
	}
	if len(c.GroupIDs) > 200 || len(c.Platforms) > 50 || len(c.LockedModels) > 2000 {
		return c, infraerrors.BadRequest("INVALID_SYNC_SCOPE", "分组最多 200 个，平台最多 50 个，锁定模型最多 2000 个")
	}
	c.GroupIDs = normalizeGroupIDList(c.GroupIDs)
	for i := range c.Platforms {
		c.Platforms[i] = strings.ToLower(strings.TrimSpace(c.Platforms[i]))
	}
	c.Platforms = dedupeAndSortModelIDs(c.Platforms)
	c.LockedModels = dedupeAndSortModelIDs(c.LockedModels)
	for _, id := range c.GroupIDs {
		if _, err := s.groups.GetByIDLite(ctx, id); err != nil {
			return c, err
		}
	}
	for _, platform := range c.Platforms {
		if strings.TrimSpace(platform) == "" {
			return c, infraerrors.BadRequest("INVALID_SYNC_SCOPE", "平台筛选不能为空")
		}
	}
	return s.repo.SaveConfig(ctx, c)
}

func (s *PricingSyncService) Launch(ctx context.Context, trigger string, preview, scheduled bool, scopes ...*PricingSyncScope) (*PricingSyncRun, error) {
	var scope *PricingSyncScope
	if len(scopes) > 0 && scopes[0] != nil {
		value, err := s.validateRunScope(ctx, *scopes[0])
		if err != nil {
			return nil, err
		}
		scope = &value
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil, infraerrors.Conflict("PRICING_SYNC_STOPPED", "服务正在关闭")
	}
	run, c, err := s.repo.StartRun(ctx, trigger, preview, scheduled, scope)
	if err != nil {
		return nil, err
	}
	response := *run
	s.wg.Add(1)
	go func() { defer s.wg.Done(); s.execute(run, c) }()
	return &response, nil
}

func pricingSyncSteps() []PricingSyncStep {
	keys := []string{"catalog", "scan", "discover", "match", "apply", "refresh"}
	steps := make([]PricingSyncStep, len(keys))
	for i, k := range keys {
		steps[i] = PricingSyncStep{Key: k, Status: "pending"}
	}
	return steps
}

func (s *PricingSyncService) execute(run *PricingSyncRun, c PricingSyncConfig) {
	if run.Scope == nil {
		scope := PricingSyncScopeFromConfig(c)
		run.Scope = &scope
	}
	c.GroupIDs, c.Platforms = run.Scope.GroupIDs, run.Scope.Platforms
	ctx, cancel := context.WithTimeout(s.ctx, 2*time.Hour)
	defer cancel()
	done := make(chan struct{})
	var controlErr error
	var leaseMu sync.Mutex
	go func() {
		tick := time.NewTicker(10 * time.Second)
		defer tick.Stop()
		control := time.NewTicker(2 * time.Second)
		defer control.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				return
			case <-control.C:
				controlCtx, stop := context.WithTimeout(ctx, 5*time.Second)
				requested, err := s.repo.ShouldStop(controlCtx, run.ID, c.Revision, run.Preview)
				stop()
				if err != nil || requested {
					if err != nil && ctx.Err() == nil {
						leaseMu.Lock()
						controlErr = errors.New("无法确认任务控制状态，为避免继续写入已终止任务，本轮已停止；请检查数据库连接后重试")
						leaseMu.Unlock()
						logger.LegacyPrintf("service.pricing_sync", "[PricingSync] Run %d control check failed: %v", run.ID, err)
					}
					cancel()
					return
				}
			case <-tick.C:
				if err := s.repo.Heartbeat(ctx, run.ID); err != nil {
					leaseMu.Lock()
					controlErr = errors.New("任务心跳更新失败，为避免失去执行权后继续处理，本轮已停止；请检查数据库连接后重试")
					leaseMu.Unlock()
					cancel()
					return
				}
			}
		}
	}()
	defer close(done)
	run.Steps = pricingSyncSteps()
	run.Details = []PricingSyncDetail{}
	add := func(d PricingSyncDetail) {
		run.Details = append(run.Details, d)
		if d.Status == "warning" || d.Status == "failed" {
			run.Warnings++
		}
		if d.Status == "skipped" || d.Status == "warning" {
			run.Skipped++
		}
	}
	persist := func() error {
		writeCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
		defer stop()
		return s.repo.SaveRun(writeCtx, run)
	}
	stage := func(i int, message string) error {
		for j := range run.Steps {
			if j < i && run.Steps[j].Status == "running" {
				run.Steps[j].Status = "success"
			}
		}
		run.Steps[i].Status = "running"
		run.Steps[i].Message = message
		run.Current = message
		return persist()
	}
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		stop, err := s.repo.ShouldStop(ctx, run.ID, c.Revision, run.Preview)
		if err != nil {
			return err
		}
		if stop {
			return context.Canceled
		}
		return nil
	}
	finish := func(status string, err error) {
		leaseMu.Lock()
		monitorErr := controlErr
		leaseMu.Unlock()
		if monitorErr != nil {
			status, err = "failed", monitorErr
		} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			status, err = "failed", errors.New("本轮执行超过两小时上限，已停止后续处理；已提交结果保留，请缩小执行范围后重试")
		} else if errors.Is(ctx.Err(), context.Canceled) {
			status, err = "cancelled", context.Canceled
		} else if status == "cancelled" && !errors.Is(err, context.Canceled) {
			// A failed safety check is an execution failure, not a user stop.
			status = "failed"
		}
		unwrittenReason := pricingSyncUnwrittenModelReason(run, status, err)
		for i := range run.Rebuilds {
			if run.Rebuilds[i].Status == "planned" || run.Rebuilds[i].Status == "checking" {
				run.Rebuilds[i].Status = "not_written"
			}
		}
		for i := range run.Details {
			for j := range run.Details[i].Models {
				d := &run.Details[i].Models[j]
				if d.Match != nil && d.Match.Status == "running" {
					d.Match.Status = "failed"
					d.Match.Reason = "任务已结束，未取得完整 AI 判断结果；未采用价格"
				}
				if d.Status == "checking" || d.Status == "matched" {
					d.Status, d.Reason = "not_written", unwrittenReason
				}
			}
		}
		if err != nil && !errors.Is(err, context.Canceled) {
			add(PricingSyncDetail{Kind: "task", Status: "failed", Message: err.Error()})
		}
		if !run.Preview {
			for i := range run.Details {
				d := &run.Details[i]
				if d.Status == "planned_add" || d.Status == "planned_update" || d.Status == "planned_remove" {
					d.Status = "skipped"
					d.Message = "未写入此项变更，请查看对应渠道结果或重新执行"
				}
			}
		}
		run.Status = status
		run.Current = status
		now := time.Now()
		run.FinishedAt = &now
		for i := range run.Steps {
			if run.Steps[i].Status == "running" {
				if status == "completed" || status == "completed_with_warnings" {
					run.Steps[i].Status = "success"
				} else {
					run.Steps[i].Status = status
				}
			}
		}
		if err := persist(); err != nil {
			logger.LegacyPrintf("service.pricing_sync", "[PricingSync] Run %d final state could not be saved: %v", run.ID, err)
		}
	}
	defer func() {
		if r := recover(); r != nil {
			logger.LegacyPrintf("service.pricing_sync", "[PricingSync] Run %d panicked: %v", run.ID, r)
			finish("failed", errors.New("同步任务异常中断，请查看服务日志并重试"))
		}
	}()
	if err := stage(0, "读取系统现有定价目录（含已配置的本地覆盖）"); err != nil {
		finish("failed", err)
		return
	}
	if err := check(); err != nil {
		finish("cancelled", err)
		return
	}
	// Refresh only through the existing catalog policy (remote hash/update interval).
	// Local-only setups remain local; this task never substitutes a new source.
	if s.pricing.cfg != nil && strings.TrimSpace(s.pricing.cfg.Pricing.RemoteURL) != "" {
		if err := s.pricing.syncWithRemoteContext(ctx); err != nil {
			add(PricingSyncDetail{Kind: "catalog", Status: "warning", Source: "catalog", Message: "价格源刷新失败，使用系统上次成功加载的价格目录；目录时间见本次任务信息"})
		}
	}
	if err := check(); err != nil {
		finish("cancelled", err)
		return
	}
	s.pricing.reloadIfCustomFilesChanged()
	aliases, aliasErr := s.pricingSyncAliases(ctx)
	if aliasErr != nil {
		finish("failed", fmt.Errorf("加载模型别名库失败：%w", aliasErr))
		return
	}
	run.Catalog = s.pricing.GetStatus()
	run.Steps[0].Status = "success"
	if err := stage(1, "扫描启用的分组与账号"); err != nil {
		finish("failed", err)
		return
	}
	groups, err := s.groups.ListActive(ctx)
	if err != nil {
		finish("failed", errors.New("读取分组失败"))
		return
	}
	channels, err := s.channels.ListAll(ctx)
	if err != nil {
		finish("failed", errors.New("读取渠道失败"))
		return
	}
	selected := map[int64]bool{}
	for _, id := range c.GroupIDs {
		selected[id] = true
	}
	groupMap := map[int64]*Group{}
	for i := range groups {
		groupMap[groups[i].ID] = &groups[i]
	}
	type unit struct {
		channel *Channel
		groups  []*Group
	}
	units := []unit{}
	bound := map[int64]bool{}
	for i := range channels {
		ch := &channels[i]
		u := unit{channel: ch}
		inScope, outScope := false, false
		for _, id := range ch.GroupIDs {
			bound[id] = true
			if g := groupMap[id]; g != nil {
				u.groups = append(u.groups, g)
				platformSelected := pricingSyncPlatformInScope(c.Platforms, g.Platform)
				if (len(selected) == 0 || selected[id]) && platformSelected {
					inScope = true
				} else {
					outScope = true
				}
			} else {
				outScope = true // A disabled group still shares this channel's prices.
			}
		}
		if !inScope {
			continue
		}
		if outScope {
			add(PricingSyncDetail{Kind: "channel", ChannelID: ch.ID, Name: ch.Name, Status: "warning", Message: "该渠道关联了范围外分组，请将关联分组全部纳入后同步"})
			continue
		}
		if len(ch.ModelMapping) > 0 || (ch.BillingModelSource != "" && ch.BillingModelSource != BillingModelSourceChannelMapped && ch.BillingModelSource != BillingModelSourceRequested) {
			add(PricingSyncDetail{Kind: "channel", ChannelID: ch.ID, Name: ch.Name, Status: "warning", Message: "该渠道配置了额外模型映射或上游/响应计费来源，请先核对计费模型后手动管理；本轮保留原配置"})
			continue
		}
		if ch.Status != StatusActive {
			add(PricingSyncDetail{Kind: "channel", ChannelID: ch.ID, Name: ch.Name, Status: "skipped", Message: "渠道已停用"})
			continue
		}
		units = append(units, u)
	}
	for i := range groups {
		g := &groups[i]
		if bound[g.ID] || (len(selected) > 0 && !selected[g.ID]) || !pricingSyncPlatformInScope(c.Platforms, g.Platform) {
			continue
		}
		if !c.AutoCreate {
			add(PricingSyncDetail{Kind: "group", GroupID: g.ID, Name: g.Name, Status: "skipped", Message: "未关联渠道，自动创建渠道已关闭"})
			continue
		}
		units = append(units, unit{groups: []*Group{g}})
	}
	accountsByGroup := map[int64][]Account{}
	allAccountsByGroup := map[int64][]Account{}
	blockedByGroup := map[int64][]PricingSyncCoverageAccount{}
	uniqueAccounts := map[int64]bool{}
	for _, u := range units {
		for _, g := range u.groups {
			run.GroupsTotal++
			var accounts []Account
			var e error
			if reader, ok := s.accounts.(PricingSyncAccountReader); ok {
				accounts, e = reader.ListPricingSyncGroupAccounts(ctx, g.ID)
			} else {
				accounts, e = s.accounts.ListByGroup(ctx, g.ID)
			}
			if e != nil {
				finish("failed", errors.New("读取分组账号失败，未写入渠道"))
				return
			}
			allAccountsByGroup[g.ID] = accounts
			for i := range accounts {
				a := accounts[i]
				skipReason := pricingSyncAccountScopeReason(&a, *run.Scope)
				if skipReason == "" {
					skipReason = pricingSyncAccountSkipReason(&a)
				}
				if skipReason == "" && !accountMatchesAvailableModelPlatform(&a, g.Platform) {
					skipReason = "账号平台与分组不匹配，本次未请求上游模型列表"
				}
				if skipReason != "" {
					blockedByGroup[g.ID] = append(blockedByGroup[g.ID], PricingSyncCoverageAccount{GroupID: g.ID, AccountID: a.ID, Name: a.Name, Reason: skipReason})
					add(PricingSyncDetail{Kind: "account", GroupID: g.ID, GroupName: g.Name, AccountID: a.ID, Name: a.Name, Platform: a.Platform, AccountType: a.Type, ConnectionType: pricingSyncConnection(&a), Status: "skipped", Message: skipReason})
					continue
				}
				accountsByGroup[g.ID] = append(accountsByGroup[g.ID], a)
				uniqueAccounts[a.ID] = true
			}
		}
	}
	run.AccountsTotal = len(uniqueAccounts)
	run.Steps[1].Status = "success"
	if err := stage(2, "按账号类型获取模型；OAuth 与 API Key 使用各自接口"); err != nil {
		finish("failed", err)
		return
	}
	type discovered struct {
		models  map[string]string
		present map[string]bool
		source  string
		message string
		checks  []PricingSyncModelDiagnostic
	}
	catalogs := map[int64]discovered{}
	observedAccounts := map[int64]*Account{}
	accountDetailIndex := map[string]int{}
	for _, u := range units {
		for _, g := range u.groups {
			for i := range accountsByGroup[g.ID] {
				if err := check(); err != nil {
					finish("cancelled", err)
					return
				}
				a := &accountsByGroup[g.ID][i]
				data, found := catalogs[a.ID]
				if !found {
					run.Current = "获取模型：" + a.Name
					_ = persist()
					models, source, message, checks := s.discover(ctx, a, run.Preview)
					presentModels := map[string]bool{}
					for model := range models {
						presentModels[model] = true
					}
					for _, d := range checks {
						if strings.Contains(d.Origin, "upstream") {
							presentModels[d.Model] = true
						}
					}
					if rangeMessage := s.syncDiscoveredRange(ctx, a, models, checks, c, run, source == "upstream"); rangeMessage != "" {
						message += rangeMessage
					}
					data = discovered{models: models, present: presentModels, source: source, message: message, checks: checks}
					catalogs[a.ID] = data
					observedAccounts[a.ID] = a
					run.AccountsDone++
				}
				key := fmt.Sprintf("%d:%d", g.ID, a.ID)
				if _, exists := accountDetailIndex[key]; !exists {
					detail := PricingSyncDetail{Kind: "account", GroupID: g.ID, GroupName: g.Name, AccountID: a.ID, Name: a.Name, Platform: a.Platform, AccountType: a.Type, ConnectionType: pricingSyncConnection(a), Source: data.source, Status: "success", Message: fmt.Sprintf("已检查 %d 个账号模型；展开查看每个模型的处理结论。", len(data.checks)), Models: append([]PricingSyncModelDiagnostic(nil), data.checks...)}
					if data.message != "" {
						if data.source != "upstream" || strings.Contains(data.message, "未保存") {
							detail.Status = "warning"
						}
						detail.Message = data.message
					}
					for _, diagnostic := range data.checks {
						if diagnostic.ProbeStatus == "failed" {
							detail.Status = "warning"
							detail.Message += " 部分模型探活未通过，请查看逐模型结果。"
							break
						}
					}
					add(detail)
					accountDetailIndex[key] = len(run.Details) - 1
				}
				if err := persist(); err != nil {
					finish("failed", err)
					return
				}
			}
		}
	}
	run.Steps[2].Status = "success"
	if err := stage(3, "将模型匹配到系统参考价，未知价格不自动放行"); err != nil {
		finish("failed", err)
		return
	}
	cards := s.pricing.exactPricingSnapshot()
	catalogHash := pricingSyncCatalogHash(cards)
	aiCache := map[string]*PricingSyncMatchAudit{}
	plans := []PricingSyncApply{}
	for _, u := range units {
		if err := check(); err != nil {
			finish("cancelled", err)
			return
		}
		ch := u.channel
		name := ""
		channelID := int64(0)
		var existing []ChannelModelPricing
		if ch != nil {
			name = ch.Name
			channelID = ch.ID
			existing = ch.ModelPricing
		} else {
			name = pricingSyncChannelName(u.groups[0])
		}
		// A wildcard would make "only priced models" admit unknown model names.
		wildcard := false
		for _, p := range existing {
			for _, m := range p.Models {
				if strings.ContainsAny(m, "*?") {
					wildcard = true
				}
			}
		}
		if wildcard {
			add(PricingSyncDetail{Kind: "channel", Name: name, ChannelID: channelID, Status: "warning", Message: "渠道存在通配符定价，请改为具体模型后再纳入自动同步"})
			for _, g := range u.groups {
				for _, a := range accountsByGroup[g.ID] {
					for model := range catalogs[a.ID].models {
						setPricingSyncModelDiagnostic(run, accountDetailIndex, g.ID, a.ID, model, "skipped", "渠道存在通配符定价，本次跳过整个渠道")
					}
				}
			}
			run.GroupsDone += len(u.groups)
			continue
		}
		candidates := map[string]map[string]bool{}
		platforms := map[string]string{}
		publicNames := map[string]string{}
		type accountRef struct{ groupID, accountID int64 }
		candidateAccounts := map[string]map[accountRef]bool{}
		for _, g := range u.groups {
			if len(g.ModelPricing) > 0 {
				add(PricingSyncDetail{Kind: "group", GroupID: g.ID, Name: g.Name, Status: "warning", Message: "分组存在模型级固定价，将继续优先于渠道价格计费"})
			}
			for _, a := range accountsByGroup[g.ID] {
				for public, target := range catalogs[a.ID].models {
					if g.ModelAllowlistEnabled() && !g.ModelAllowlist.Allows(public) {
						setPricingSyncModelDiagnostic(run, accountDetailIndex, g.ID, a.ID, public, "skipped", "该模型未通过分组模型白名单")
						continue
					}
					key := a.Platform + "\x00" + normalizeChannelPricingModelName(public)
					if candidates[key] == nil {
						candidates[key] = map[string]bool{}
					}
					candidates[key][target] = true
					platforms[key] = a.Platform
					publicNames[key] = public
					if candidateAccounts[key] == nil {
						candidateAccounts[key] = map[accountRef]bool{}
					}
					candidateAccounts[key][accountRef{groupID: g.ID, accountID: a.ID}] = true
					setPricingSyncModelDiagnostic(run, accountDetailIndex, g.ID, a.ID, public, "checking", "通过账号映射和分组范围，正在匹配系统参考价")
				}
			}
		}
		rebuild := PricingSyncRebuild{ChannelID: channelID, Name: name, Complete: true, Status: "checking", Message: "已完整获取所有关联账号的非空实时列表"}
		present := map[string]bool{}
		accountStates := map[int64]map[int64]string{}
		groupStates := map[int64]time.Time{}
		for _, g := range u.groups {
			groupStates[g.ID] = g.UpdatedAt
			accountStates[g.ID] = map[int64]string{}
			rebuild.Blocked = append(rebuild.Blocked, blockedByGroup[g.ID]...)
			if len(allAccountsByGroup[g.ID]) == 0 {
				rebuild.Blocked = append(rebuild.Blocked, PricingSyncCoverageAccount{GroupID: g.ID, Reason: "分组无账号，无法判断模型已下架"})
			}
			for _, original := range allAccountsByGroup[g.ID] {
				a := observedAccounts[original.ID]
				if a == nil {
					a = &original
				}
				accountStates[g.ID][a.ID] = PricingSyncAccountState(a)
				data, found := catalogs[a.ID]
				if !found {
					continue
				}
				if data.source != "upstream" || strings.Contains(data.message, "未保存") {
					rebuild.Blocked = append(rebuild.Blocked, PricingSyncCoverageAccount{GroupID: g.ID, AccountID: a.ID, Name: a.Name, Reason: "未取得非空实时列表或账号范围同步失败；历史与配置不能作为下架依据"})
					continue
				}
				rebuild.Checked++
				// Probe failures and group filters are not evidence of delisting.
				for model := range data.present {
					present[a.Platform+"\x00"+normalizeChannelPricingModelName(model)] = true
				}
			}
		}
		if len(rebuild.Blocked) > 0 {
			rebuild.Complete = false
			rebuild.Message = "检查不完整：保留无法确认已下架的旧价格；正常账号仍可新增或重算价格"
		}
		detailStart := len(run.Details)
		prices := make([]ChannelModelPricing, 0, len(existing)+len(candidates))
		for _, p := range existing {
			for _, m := range p.Models {
				cp := p.Clone()
				cp.Models = []string{m}
				prices = append(prices, cp)
			}
		}
		indices := map[string]int{}
		for i, p := range prices {
			indices[p.Platform+"\x00"+normalizeChannelPricingModelName(p.Models[0])] = i
		}
		keys := make([]string, 0, len(candidates))
		for k := range candidates {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, key := range keys {
			model := publicNames[key]
			platform := platforms[key]
			detail := PricingSyncDetail{Kind: "model", ChannelID: channelID, Name: name, Platform: platform, Model: model}
			// 只差大小写的上游目标属于同一个模型；真正的多目标（内容不同）仍然拒绝匹配。
			targets := pricingSyncDistinctTargets(candidates[key])
			if len(targets) > 1 {
				detail.Status = "warning"
				detail.Message = "该公开模型映射到多个上游目标，无法唯一匹配官方参考价"
				add(detail)
				for ref := range candidateAccounts[key] {
					setPricingSyncModelDiagnostic(run, accountDetailIndex, ref.groupID, ref.accountID, model, "skipped", detail.Message)
				}
				continue
			}
			index, exists := indices[key]
			if exists && !prices[index].AllowAutoPricing {
				rebuild.Protected++
				detail.Status = "skipped"
				detail.Message = "该条定价未开启“允许自动任务覆盖”，保留现有价格；可在渠道价格设置中单独开启"
				old := prices[index].Clone()
				detail.Before = &old
				add(detail)
				for ref := range candidateAccounts[key] {
					setPricingSyncModelDiagnostic(run, accountDetailIndex, ref.groupID, ref.accountID, model, "protected", detail.Message)
				}
				continue
			}
			if pricingSyncLocked(c.LockedModels, model) {
				rebuild.Protected++
				detail.Status = "skipped"
				detail.Message = "模型已手动锁定"
				add(detail)
				for ref := range candidateAccounts[key] {
					setPricingSyncModelDiagnostic(run, accountDetailIndex, ref.groupID, ref.accountID, model, "locked", detail.Message)
				}
				continue
			}
			if exists && !c.UpdateExisting {
				rebuild.Protected++
				detail.Status = "skipped"
				detail.Message = "保留已有模型定价"
				add(detail)
				for ref := range candidateAccounts[key] {
					setPricingSyncModelDiagnostic(run, accountDetailIndex, ref.groupID, ref.accountID, model, "protected", detail.Message)
				}
				continue
			}
			// targets 至多一个元素（多目标已在上方拒绝），取值因此是确定的。
			priceModel := model
			for _, target := range targets {
				priceModel = target
			}
			run.Current = "匹配价格：" + model
			if err := check(); err != nil {
				finish("cancelled", err)
				return
			}
			_ = persist()
			candidate, source, audit, e := s.matchReference(ctx, c, platform, model, priceModel, cards, catalogHash, aiCache, aliases, pricingSyncMatchObserver{check: check, save: func(audit *PricingSyncMatchAudit) error {
				run.Current = audit.Reason + "：" + model
				for ref := range candidateAccounts[key] {
					if idx, ok := accountDetailIndex[fmt.Sprintf("%d:%d", ref.groupID, ref.accountID)]; ok {
						for j := range run.Details[idx].Models {
							if run.Details[idx].Models[j].Model == model {
								run.Details[idx].Models[j].Match = audit
							}
						}
					}
				}
				return persist()
			}})
			detail.Match = audit
			for ref := range candidateAccounts[key] {
				if idx, ok := accountDetailIndex[fmt.Sprintf("%d:%d", ref.groupID, ref.accountID)]; ok {
					for j := range run.Details[idx].Models {
						if run.Details[idx].Models[j].Model == model {
							run.Details[idx].Models[j].Match = audit
						}
					}
				}
			}
			if audit.ReferenceModel != "" {
				priceModel = audit.ReferenceModel
			}
			if e != nil {
				detail.Status = "warning"
				if exists {
					old := prices[index].Clone()
					detail.Before = &old
				}
				detail.PriceModel = priceModel
				detail.Message = e.Error()
				if exists {
					detail.Message += "；上游仍提供该模型，保留现有定价"
				}
				add(detail)
				for ref := range candidateAccounts[key] {
					state := "no_price"
					if audit.Status == "pending_review" {
						state = "pending_review"
					}
					setPricingSyncModelDiagnostic(run, accountDetailIndex, ref.groupID, ref.accountID, model, state, detail.Message)
				}
				continue
			}
			detail.PriceModel = priceModel
			detail.Source = source
			manufacturer := pricingSyncChineseManufacturer(platform, model, priceModel, cards[priceModel])
			if manufacturer != "" && run.ExchangeRate == nil {
				run.Current = "获取美元兑人民币汇率"
				_ = persist()
				rate, rateErr := s.resolveFXRate(ctx, run.Preview)
				if err := check(); err != nil {
					finish("cancelled", err)
					return
				}
				run.ExchangeRate = &rate
				if rateErr != nil {
					add(PricingSyncDetail{Kind: "exchange_rate", Status: "warning", Message: rate.Message})
				}
			}
			candidate = calculatePricingSyncPrice(candidate, manufacturer, run.ExchangeRate, audit, cards[priceModel])
			if exists {
				old := prices[index].Clone()
				detail.Before = &old
				if candidate.TimePricing == nil {
					candidate.TimePricing = old.TimePricing
				}
				candidate.FastMultiplier = old.FastMultiplier
				candidate.FlexMultiplier = old.FlexMultiplier
				candidate.UltrafastMultiplier = old.UltrafastMultiplier
				candidate.ID = old.ID
				candidate.ChannelID = old.ChannelID
				candidate.CreatedAt = old.CreatedAt
				candidate.UpdatedAt = old.UpdatedAt
				final := candidate.Clone()
				audit.Price = &final
				if pricingSyncSame(old, candidate) {
					detail.Status = "unchanged"
					detail.Message = "参考价未变化"
					detail.After = &candidate
					add(detail)
					for ref := range candidateAccounts[key] {
						setPricingSyncModelDiagnostic(run, accountDetailIndex, ref.groupID, ref.accountID, model, "matched", "参考价已存在且未变化，等待渠道保存")
					}
					continue
				}
				prices[index] = candidate
				detail.Status = "planned_update"
				detail.Message = "已允许自动覆盖，按原始参考价重新计算（含适用汇率与 DeepSeek 默认峰谷规则）"
			} else {
				prices = append(prices, candidate)
				detail.Status = "planned_add"
				detail.Message = "新增模型参考定价"
			}
			detail.After = &candidate
			add(detail)
			for ref := range candidateAccounts[key] {
				setPricingSyncModelDiagnostic(run, accountDetailIndex, ref.groupID, ref.accountID, model, "matched", "已匹配系统参考价，等待渠道保存")
			}
		}
		for key := range candidates {
			present[key] = true
		}
		prices, removalDetails := pricingSyncPrunePrices(prices, present, c, &rebuild)
		for _, d := range removalDetails {
			add(d)
		}
		rebuild.Status = "planned"
		if !rebuild.Complete {
			add(PricingSyncDetail{Kind: "channel", Name: name, ChannelID: channelID, Status: "warning", Message: rebuild.Message})
		}
		run.Rebuilds = append(run.Rebuilds, rebuild)
		rebuildIndex := len(run.Rebuilds) - 1
		if len(candidates) == 0 && rebuild.Removed == 0 {
			run.Rebuilds[rebuildIndex].Status = "not_written"
			add(PricingSyncDetail{Kind: "channel", Name: name, ChannelID: channelID, Status: "skipped", Message: "本次没有可参与定价的模型或可信删除项，未修改渠道价格或限制模型开关"})
			run.GroupsDone += len(u.groups)
			continue
		}
		if !rebuild.Complete && len(prices) == len(indices) {
			hasChange := false
			for _, d := range run.Details[detailStart:] {
				if d.Status == "planned_add" || d.Status == "planned_update" {
					hasChange = true
				}
			}
			if !hasChange {
				run.Rebuilds[rebuildIndex].Status = "not_written"
				message := "本次没有新增或改价项，无需重复写入；下架模型清理暂缓：" + pricingSyncCoverageReason(rebuild) + "。现有价格及限制模型设置保持不变。"
				run.Rebuilds[rebuildIndex].Message = message
				add(PricingSyncDetail{Kind: "channel", Name: name, ChannelID: channelID, Status: "skipped", Message: message})
				finalizePricingSyncDiagnostics(run, pricingSyncGroupIDs(u.groups), "unchanged", "已匹配参考价，且与现有渠道价一致，无需重新写入；价格匹配已完成。该渠道仅暂缓下架模型清理："+pricingSyncCoverageReason(rebuild)+"。无需为本次价格匹配启用已停用的账号。")
				run.GroupsDone += len(u.groups)
				continue
			}
		}
		if len(prices) == 0 {
			run.Rebuilds[rebuildIndex].Status = "not_written"
			add(PricingSyncDetail{Kind: "channel", Name: name, ChannelID: channelID, Status: "warning", Message: "等待账号、可用模型或明确参考价，未创建空渠道或开启空限制"})
			run.GroupsDone += len(u.groups)
			continue
		}
		if err := validateChannelConfig(prices, nil); err != nil {
			run.Rebuilds[rebuildIndex].Status = "not_written"
			message := "渠道“" + name + "”价格校验未通过：" + pricingSyncDisplayError(err) + "；本次价格未写入，原配置保留。请修正提示中的价格或时段配置后重新预览。"
			run.Rebuilds[rebuildIndex].Message = message
			add(PricingSyncDetail{Kind: "channel", Name: name, ChannelID: channelID, Status: "warning", Message: message})
			for _, g := range u.groups {
				finalizePricingSyncDiagnostics(run, []int64{g.ID}, "not_written", message)
			}
			run.GroupsDone += len(u.groups)
			continue
		}
		plan := PricingSyncApply{RunID: run.ID, Revision: c.Revision, ChannelID: channelID, Name: name, Pricing: prices}
		plan.Before, plan.AccountStates, plan.GroupStates = existing, accountStates, groupStates
		plan.Rebuild = &run.Rebuilds[rebuildIndex]
		plan.RebuildIndex = rebuildIndex
		for _, d := range removalDetails {
			if d.Status == "planned_remove" {
				plan.RemovedModels = append(plan.RemovedModels, d)
			}
		}
		for _, d := range run.Details[detailStart:] {
			if d.Kind == "model" && d.Name == name && (d.Status == "planned_add" || d.Status == "planned_update" || d.Status == "unchanged") {
				if d.After != nil {
					plan.ManagedModels = append(plan.ManagedModels, PricingSyncManagedModel{Platform: d.Platform, Model: normalizeChannelPricingModelName(d.Model), PriceModel: d.PriceModel, Source: d.Source, Fingerprint: pricingSyncFingerprint(*d.After)})
				}
			}
		}
		for _, g := range u.groups {
			plan.GroupIDs = append(plan.GroupIDs, g.ID)
		}
		if ch != nil {
			plan.ExpectedUpdatedAt = ch.UpdatedAt
		}
		plans = append(plans, plan)
	}
	run.Steps[3].Status = "success"
	if err := stage(4, "保存渠道定价并同时开启限制模型"); err != nil {
		finish("failed", err)
		return
	}
	for _, plan := range plans {
		plan.Rebuild = &run.Rebuilds[plan.RebuildIndex]
		if err := check(); err != nil {
			finish("cancelled", err)
			return
		}
		run.Current = "处理渠道：" + plan.Name
		_ = persist()
		id := plan.ChannelID
		status := "success"
		message := "定价与限制模型已一起保存"
		if run.Preview {
			status = "preview"
			message = "预览：将保存定价并开启限制模型"
		} else {
			id, err = s.repo.Apply(ctx, plan)
			if err != nil {
				plan.Rebuild.Status = "not_written"
				message := pricingSyncChannelSaveFailure(run.ID, plan.Name, err)
				plan.Rebuild.Message = message
				logger.LegacyPrintf("service.pricing_sync", "[PricingSync] Run %d channel %d save failed: %v", run.ID, plan.ChannelID, err)
				add(PricingSyncDetail{Kind: "channel", Name: plan.Name, ChannelID: plan.ChannelID, Status: "failed", Message: message})
				finalizePricingSyncDiagnostics(run, plan.GroupIDs, "not_written", message)
				run.GroupsDone += len(plan.GroupIDs)
				continue
			}
			if s.channelService != nil {
				s.channelService.InvalidateCache()
				s.channelService.invalidateAuthCacheForGroups(ctx, plan.GroupIDs)
			}
		}
		if run.Preview {
			plan.Rebuild.Status = "preview"
			finalizePricingSyncDiagnostics(run, plan.GroupIDs, "preview", "预览通过：将采用该模型的系统参考价；尚未写入，未验证实际调用")
		} else {
			plan.Rebuild.Status = "saved"
			finalizePricingSyncDiagnostics(run, plan.GroupIDs, "ready", "已采用：定价已保存且渠道已开启限制模型；未验证实际调用")
		}
		if plan.ChannelID == 0 {
			run.Created++
		}
		for i := range run.Details {
			d := &run.Details[i]
			if d.ChannelID == plan.ChannelID && d.Name == plan.Name && d.Kind == "model" {
				if d.Status == "planned_remove" {
					run.Removed++
					if !run.Preview {
						d.Status = "removed"
					}
				}
				if d.Status == "planned_add" {
					run.Added++
					if !run.Preview {
						d.Status = "added"
					}
				}
				if d.Status == "planned_update" {
					run.Updated++
					if !run.Preview {
						d.Status = "updated"
					}
				}
			}
		}
		run.GroupsDone += len(plan.GroupIDs)
		add(PricingSyncDetail{Kind: "channel", Name: plan.Name, ChannelID: id, Status: status, Message: message})
		if err := persist(); err != nil {
			finish("failed", err)
			return
		}
	}
	run.Steps[4].Status = "success"
	if err := check(); err != nil {
		finish("cancelled", err)
		return
	}
	if err := stage(5, "渠道缓存和鉴权缓存已刷新，模型广场按现有可见性规则读取结果"); err != nil {
		finish("failed", err)
		return
	}
	if run.Preview {
		run.Steps[5].Message = "预览完成，未修改渠道、限制模型或模型广场"
	}
	run.Steps[5].Status = "success"
	status := "completed"
	if run.Warnings > 0 {
		status = "completed_with_warnings"
	}
	finish(status, nil)
}

func pricingSyncUnwrittenModelReason(run *PricingSyncRun, status string, err error) string {
	phase := strings.TrimSpace(run.Current)
	for _, step := range run.Steps {
		if step.Status == "running" && strings.TrimSpace(step.Message) != "" {
			phase = strings.TrimSpace(step.Message)
			break
		}
	}
	if phase == "" {
		phase = "本轮任务"
	}
	if errors.Is(err, context.Canceled) || status == "cancelled" {
		return fmt.Sprintf("任务在“%s”阶段被停止或取消，该模型价格未写入；此前已完成并保存的渠道不受影响。", phase)
	}
	if err != nil {
		return fmt.Sprintf("任务在“%s”阶段失败：%s。该模型价格未写入；此前已完成并保存的渠道不受影响。", phase, err.Error())
	}
	return fmt.Sprintf("本次未记录该模型的最终保存结果（批次 #%d，最后阶段：%s）；不能确认价格已写入。请重新预览该分组核对现价，若仍出现此提示，请提供批次编号排查。", run.ID, phase)
}

func pricingSyncGroupIDs(groups []*Group) []int64 {
	ids := make([]int64, 0, len(groups))
	for _, group := range groups {
		ids = append(ids, group.ID)
	}
	return ids
}

func pricingSyncCoverageReason(rebuild PricingSyncRebuild) string {
	if len(rebuild.Blocked) == 0 {
		return "尚未取得全部关联账号的完整实时模型列表"
	}
	items := make([]string, 0, len(rebuild.Blocked))
	seen := map[string]bool{}
	for _, blocked := range rebuild.Blocked {
		item := fmt.Sprintf("账号“%s”(#%d)：%s", blocked.Name, blocked.AccountID, blocked.Reason)
		if !seen[item] {
			seen[item] = true
			items = append(items, item)
		}
	}
	if len(items) > 3 {
		return strings.Join(items[:3], "；") + fmt.Sprintf("；另有 %d 项，详见本次渠道重建检查", len(items)-3)
	}
	return strings.Join(items, "；")
}

func pricingSyncDisplayError(err error) string {
	var applicationError *infraerrors.ApplicationError
	if errors.As(err, &applicationError) {
		return applicationError.Message
	}
	return err.Error()
}

func pricingSyncChannelSaveFailure(runID int64, name string, err error) string {
	reason := "存储服务写入失败，请重试；若持续失败，请提供批次编号查看服务日志"
	switch {
	case errors.Is(err, ErrPricingSyncConflict):
		reason = "任务设置、账号状态或渠道配置已变化，或任务已停止，系统拒绝覆盖；请刷新设置后重新预览并执行"
	case errors.Is(err, context.DeadlineExceeded):
		reason = "保存操作超时，请检查数据库连接后重试"
	case errors.Is(err, context.Canceled):
		reason = "保存操作已取消，请重新预览后执行"
	default:
		var applicationError *infraerrors.ApplicationError
		if errors.As(err, &applicationError) {
			reason = applicationError.Message
		}
	}
	return fmt.Sprintf("渠道“%s”保存失败（批次 #%d）：%s。本次渠道变更未提交，原配置保留。", name, runID, reason)
}

func pricingSyncLocked(locked []string, model string) bool {
	for _, m := range locked {
		if normalizeChannelPricingModelName(m) == normalizeChannelPricingModelName(model) {
			return true
		}
	}
	return false
}

func pricingSyncPlatformInScope(platforms []string, platform string) bool {
	if len(platforms) == 0 {
		return true
	}
	for _, selected := range platforms {
		if strings.EqualFold(strings.TrimSpace(selected), NormalizeGroupPlatform(platform)) {
			return true
		}
	}
	return false
}

func pricingSyncAccountSkipReason(a *Account) string {
	now := time.Now()
	switch {
	case !a.IsActive():
		return "账号非正常启用状态，跳过模型获取与定价"
	case !a.Schedulable:
		return "账号已关闭调度，跳过模型获取与定价"
	case a.ExpiresAt != nil && !now.Before(*a.ExpiresAt):
		return "账号已到期，跳过模型获取与定价"
	case a.IsRateLimited():
		return "账号处于限流等待期，跳过模型获取与定价"
	case a.IsOverloaded():
		return "账号处于过载保护期，跳过模型获取与定价"
	case a.TempUnschedulableUntil != nil && now.Before(*a.TempUnschedulableUntil):
		return "账号处于临时不可调度 / 冷却期，跳过模型获取与定价"
	case !a.IsSchedulable():
		return "账号配额已耗尽或暂不可调度，跳过模型获取与定价"
	default:
		return ""
	}
}

func pricingSyncSame(a, b ChannelModelPricing) bool {
	return pricingSyncFingerprint(a) == pricingSyncFingerprint(b)
}

func pricingSyncCanonical(pricing ChannelModelPricing) []byte {
	pricing = pricing.Clone()
	// Match the scales of the legacy channel price columns before comparing
	// a generated card with one read back from PostgreSQL.
	if pricing.ImageOutputPrice != nil {
		pricing.ImageOutputPrice = pricingSyncFloat(math.Round(*pricing.ImageOutputPrice*1e8) / 1e8)
	}
	if pricing.PerRequestPrice != nil {
		pricing.PerRequestPrice = pricingSyncFloat(math.Round(*pricing.PerRequestPrice*1e10) / 1e10)
	}
	pricing.ID = 0
	pricing.ChannelID = 0
	pricing.CreatedAt = time.Time{}
	pricing.UpdatedAt = time.Time{}
	if len(pricing.Intervals) == 0 {
		pricing.Intervals = nil
	}
	if len(pricing.ReasoningEffortMultipliers) == 0 {
		pricing.ReasoningEffortMultipliers = nil
	}
	if pricing.BillingMode == "" {
		pricing.BillingMode = BillingModeToken
	}
	for i := range pricing.Intervals {
		pricing.Intervals[i].ID = 0
		pricing.Intervals[i].PricingID = 0
		pricing.Intervals[i].CreatedAt = time.Time{}
		pricing.Intervals[i].UpdatedAt = time.Time{}
	}
	raw, _ := json.Marshal(pricing)
	var value any
	_ = json.Unmarshal(raw, &value)
	var normalize func(any) any
	normalize = func(v any) any {
		switch typed := v.(type) {
		case float64:
			return math.Round(typed*1e12) / 1e12
		case map[string]any:
			for k, item := range typed {
				typed[k] = normalize(item)
			}
		case []any:
			for i, item := range typed {
				typed[i] = normalize(item)
			}
		}
		return v
	}
	raw, _ = json.Marshal(normalize(value))
	return raw
}

func pricingSyncFingerprint(pricing ChannelModelPricing) string {
	body := pricingSyncCanonical(pricing)
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func pricingSyncIdentity(a *Account) string {
	identity := map[string]any{"platform": a.Platform, "type": a.Type, "proxy_id": a.ProxyID, "model_mapping": a.GetModelMapping()}
	for _, key := range []string{"base_url", "api_base_url", "provider", "account_id", "api_key"} {
		if value, ok := a.Credentials[key]; ok {
			identity[key] = value
		}
	}
	body, _ := json.Marshal(identity)
	sum := sha256.Sum256(body)
	return hex.EncodeToString(sum[:])
}

func setPricingSyncModelDiagnostic(run *PricingSyncRun, indices map[string]int, groupID, accountID int64, model, status, reason string) {
	index, ok := indices[fmt.Sprintf("%d:%d", groupID, accountID)]
	if !ok {
		return
	}
	for i := range run.Details[index].Models {
		d := &run.Details[index].Models[i]
		if normalizeChannelPricingModelName(d.Model) == normalizeChannelPricingModelName(model) {
			d.Status, d.Reason = status, reason
		}
	}
}

// Finalize only matching outcomes; rejected models retain their original reason.
func finalizePricingSyncDiagnostics(run *PricingSyncRun, groupIDs []int64, status, reason string) {
	for i := range run.Details {
		d := &run.Details[i]
		for _, groupID := range groupIDs {
			if d.Kind != "account" || d.GroupID != groupID {
				continue
			}
			for j := range d.Models {
				if d.Models[j].Status == "matched" {
					d.Models[j].Status, d.Models[j].Reason = status, reason
					if d.Models[j].ProbeStatus == "passed" {
						d.Models[j].Reason = strings.ReplaceAll(reason, "未验证实际调用", "实际调用探活已通过")
					}
				}
			}
		}
	}
}

func (s *PricingSyncService) discover(ctx context.Context, a *Account, preview bool) (map[string]string, string, string, []PricingSyncModelDiagnostic) {
	identity := pricingSyncIdentity(a)
	fetchCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	var ids []string
	var err error
	if fetcher, ok := s.fetcher.(pricingSyncCompleteModelFetcher); ok {
		ids, err = fetcher.FetchPricingSyncSupportedModels(fetchCtx, a)
	} else {
		ids, err = s.fetcher.FetchUpstreamSupportedModels(fetchCtx, a)
	}
	ids = dedupeAndSortModelIDs(ids)
	source := "upstream"
	message := ""
	if err != nil || len(ids) == 0 {
		message = "未取得完整非空的实时模型列表（请求失败、分页未取全或返回空列表），本轮不清理旧价，尝试已配置模型或历史记录。"
		source = "configured"
		if snapshot, e := s.repo.GetAccountSnapshot(ctx, a.ID, identity); e == nil && snapshot != nil {
			ids = snapshot.Models
			source = "history"
			message += fmt.Sprintf("历史记录时间：%s。", snapshot.SyncedAt.Format(time.RFC3339))
		}
	} else if !preview {
		_ = s.repo.SaveAccountSnapshot(ctx, PricingSyncAccountSnapshot{AccountID: a.ID, Identity: identity, Models: ids, SyncedAt: time.Now()})
	}
	models := map[string]string{}
	live := map[string]bool{}
	if source == "upstream" {
		for _, id := range ids {
			live[strings.TrimSpace(id)] = true
		}
	}
	checks := map[string]PricingSyncModelDiagnostic{}
	inspect := func(id, target, origin string, enumerable bool) {
		id = strings.TrimSpace(id)
		if id == "" {
			return
		}
		if target == "" {
			target = id
		}
		d := PricingSyncModelDiagnostic{Model: id, PriceModel: target, Origin: origin, Status: "checking", Reason: "通过账号规则，等待分组与价格匹配；未验证实际调用"}
		switch {
		case strings.ContainsAny(id, "*?") || strings.ContainsAny(target, "*?"):
			d.Status, d.Reason = "account_filtered", "通配符规则无法枚举为具体模型，不自动生成定价"
		case source == "upstream" && !live[target]:
			d.Status, d.Reason = "upstream_missing", "本轮实时上游列表未提供该映射目标；配置保留供排查，不再作为模型存在或新增定价的依据"
			delete(models, id)
		case !enumerable:
			d.Status, d.Reason = "account_filtered", "当前账号使用透传模式，此映射配置不参与模型枚举"
		case a.IsOpenAIOAuthLike() && !isOpenAIOAuthServableModel(id):
			d.Status, d.Reason = "account_filtered", "官方 OAuth 平台不能提供该厂商模型"
		case !a.IsModelSupported(id) && origin != "upstream":
			d.Status, d.Reason = "account_filtered", "未通过账号模型映射白名单或平台能力规则"
		default:
			models[id] = target
		}
		if previous, ok := checks[id]; ok && previous.Origin != origin {
			d.Origin = previous.Origin + "+" + origin
		}
		checks[id] = d
	}
	for _, id := range ids {
		inspect(id, a.GetMappedModel(strings.TrimSpace(id)), source, true)
	}
	// Only mapping source names are public names. Targets supply reference-price
	// identity and must never be published as extra public models.
	for public, target := range a.GetModelMapping() {
		// An ignored mapping must not replace a live discovery of the same name.
		if _, live := checks[public]; live && !accountEnumeratesModels(a) {
			continue
		}
		inspect(public, target, "configured", accountEnumeratesModels(a))
	}
	diagnostics := make([]PricingSyncModelDiagnostic, 0, len(checks))
	for _, d := range checks {
		diagnostics = append(diagnostics, d)
	}
	sort.Slice(diagnostics, func(i, j int) bool { return diagnostics[i].Model < diagnostics[j].Model })
	return models, source, message, diagnostics
}

func (s *PricingSyncService) reference(ctx context.Context, platform, public, model string) (ChannelModelPricing, string, error) {
	result := ChannelModelPricing{Platform: platform, Models: []string{public}, BillingMode: BillingModeToken, AllowAutoPricing: true}
	if price, ok := getDefaultGrokImagineImagePrice(model, ImageBillingSize2K); ok {
		result.BillingMode = BillingModeImage
		result.PerRequestPrice = pricingSyncFloat(price)
		for index, label := range []string{ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K} {
			value, _ := getDefaultGrokImagineImagePrice(model, label)
			result.Intervals = append(result.Intervals, PricingInterval{TierLabel: label, PerRequestPrice: pricingSyncFloat(value), SortOrder: index})
		}
		return result, "builtin", nil
	}
	if price, ok := pricingSyncExactVideoPrice(model, VideoBillingResolution480P); ok {
		result.BillingMode = BillingModeVideo
		result.PerRequestPrice = pricingSyncFloat(price)
		for index, label := range []string{VideoBillingResolution480P, VideoBillingResolution720P, VideoBillingResolution1080P} {
			value, _ := pricingSyncExactVideoPrice(model, label)
			result.Intervals = append(result.Intervals, PricingInterval{TierLabel: label, PerRequestPrice: pricingSyncFloat(value), SortOrder: index})
		}
		return result, "builtin", nil
	}
	snapshot := s.pricing.exactPricingSnapshot()
	card := snapshot[model]
	if card == nil {
		// 与匹配阶段同一规则：字面名未命中时接受"仅大小写不同"的同一名字。
		if key, ok := pricingSyncFoldCatalogKey(snapshot, model); ok {
			card = snapshot[key]
		}
	}
	source := "catalog"
	if card == nil {
		if _, ok := pricingSyncFoldFallbackKey(s.billing.fallbackPrices, model); !ok {
			return result, "", errors.New("未匹配到明确参考价，未新增或覆盖定价")
		}
		source = "builtin"
	}
	if card != nil && card.TokenPricingAbsent {
		if card.OutputCostPerImage > 0 {
			result.BillingMode = BillingModeImage
			result.PerRequestPrice = pricingSyncFloat(s.billing.getDefaultImagePrice(model, ImageBillingSize1K))
			for index, label := range []string{ImageBillingSize1K, ImageBillingSize2K, ImageBillingSize4K} {
				value := s.billing.getDefaultImagePrice(model, label)
				result.Intervals = append(result.Intervals, PricingInterval{TierLabel: label, PerRequestPrice: pricingSyncFloat(value), SortOrder: index})
			}
			return result, source, nil
		}
		return result, source, errors.New("该计费类型缺少可用参考价，等待手动配置")
	}
	if card != nil && (card.Mode == "video_generation" || card.Mode == "audio_transcription" || card.Mode == "audio_speech") {
		return result, source, errors.New("该模型需要专用计费价格，现有目录无法完整生成，等待手动配置")
	}
	mp, err := s.billing.GetModelPricing(model)
	if err != nil {
		return result, source, errors.New("参考价解析失败，保留原配置")
	}
	result.InputPrice = pricingSyncFloat(mp.InputPricePerToken)
	result.OutputPrice = pricingSyncFloat(mp.OutputPricePerToken)
	result.CacheWritePrice = pricingSyncFloat(mp.CacheCreationPricePerToken)
	result.CacheReadPrice = pricingSyncFloat(mp.CacheReadPricePerToken)
	result.CacheWrite12hPrice = mp.CacheCreation12hPricePerToken
	if mp.SupportsCacheBreakdown {
		result.CacheWrite1hPrice = pricingSyncFloat(mp.CacheCreation1hPrice)
	}
	result.ImageInputPrice = pricingSyncFloat(mp.ImageInputPricePerToken)
	result.ImageOutputPrice = pricingSyncFloat(mp.ImageOutputPricePerToken)
	result.ReasoningEffortMultipliers = mp.ReasoningEffortMultipliers
	resolver := NewModelPricingResolver(nil, s.billing)
	sched, err := s.billing.ResolveContextPricingSchedule(ctx, resolver, ContextPricingScheduleInput{Model: model, Platform: platform})
	if err != nil {
		return result, source, errors.New("参考价阶梯解析失败，保留原配置")
	}
	if sched != nil && len(sched.Tiers) > 1 {
		result.Intervals = plazaIntervalsFromTiers(sched.Tiers)
	}
	// 峰谷规则优先由目录条目的 off_peak_pricing 驱动（见 calculatePricingSyncPrice）。
	// 目录没有声明峰谷、但模型归属 DeepSeek 时，基准价已被计费层强制归一为官方低谷价
	// （GetModelPricing → applyModelSpecificPricingPolicyEx），因此仍按官方时段 ×2 还原峰价，
	// 否则高峰会少收一半；其它厂商不做此推断。
	if card == nil || card.OffPeakPricing == nil {
		if isDeepSeekModel(model) || isDeepSeekModel(public) || platform == PlatformDeepseek {
			result.TimePricing = defaultDeepseekTimePricing()
		}
	}
	return result, source, nil
}

func pricingSyncFloat(v float64) *float64 { return &v }

func pricingSyncConnection(a *Account) string {
	if a.IsOAuth() {
		return "official_oauth"
	}
	base := strings.ToLower(strings.TrimSpace(a.GetCredential("base_url")))
	if base == "" {
		return "official_api"
	}
	for _, host := range []string{"https://api.openai.com", "https://api.anthropic.com", "https://generativelanguage.googleapis.com", "https://api.x.ai", "https://api.deepseek.com"} {
		if base == host || strings.HasPrefix(base, host+"/") {
			return "official_api"
		}
	}
	return "relay_api"
}

func pricingSyncChannelName(group *Group) string {
	suffix := fmt.Sprintf(" [%d]", group.ID)
	prefix := []rune("自动定价 · " + group.Name)
	if limit := 100 - len([]rune(suffix)); len(prefix) > limit {
		prefix = prefix[:limit]
	}
	return string(prefix) + suffix
}
