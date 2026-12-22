//go:build wireinject
// +build wireinject

package main

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"sync"
	"time"

	"github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/handler"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/internal/repository"
	"github.com/Wei-Shaw/sub2api/internal/securityaudit"
	"github.com/Wei-Shaw/sub2api/internal/server"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"

	"github.com/google/wire"
	"github.com/redis/go-redis/v9"
)

type AppLifecycle struct {
	// StopBackground stops periodic schedulers and queue consumers immediately when
	// a retiring worker begins draining, while keeping request-serving dependencies
	// (DB, Redis, usage/billing worker pools, audit sinks) alive until all streams end.
	StopBackground func()
	Cleanup        func()
}

type Application struct {
	Server        *http.Server
	PromptAudit   *securityaudit.PromptService
	PluginManager *service.PluginManager
	Lifecycle     *AppLifecycle
	Cleanup       func()
}

func initializeApplication(buildInfo handler.BuildInfo) (*Application, error) {
	wire.Build(
		// Infrastructure layer ProviderSets
		config.ProviderSet,

		// Business layer ProviderSets
		repository.ProviderSet,
		service.ProviderSet,
		securityaudit.ProviderSet,
		payment.ProviderSet,
		middleware.ProviderSet,
		handler.ProviderSet,

		// Server layer ProviderSet
		server.ProviderSet,

		// Privacy client factory for OpenAI training opt-out
		providePrivacyClientFactory,

		// opencode_go 429 的 WARP 出口轮换器（未配置 service_url 时为 nil）
		provideOpenCodeWarpRotator,

		// Codex 打票服务（票据存储/收割/流水/失效），构造后注册为进程级运行时
		provideCodexTicketService,
		provideOpenAIBPSGateway,

		// BuildInfo provider
		provideServiceBuildInfo,
		providePluginHostInfo,

		// Lifecycle and cleanup function providers
		provideAppLifecycle,
		provideCleanupFromLifecycle,

		// Application struct
		wire.Struct(new(Application), "Server", "PromptAudit", "PluginManager", "Lifecycle", "Cleanup"),
	)
	return nil, nil
}

func providePrivacyClientFactory() service.PrivacyClientFactory {
	return repository.CreatePrivacyReqClient
}

// provideOpenCodeWarpRotator 构造 opencode_go 免费层 429 的 WARP 出口轮换器。
// 未配置 gateway.opencode_warp_rotate.service_url 时返回 nil，网关侧据此保持 no-op。
func provideOpenCodeWarpRotator(cfg *config.Config) service.WarpExitRotator {
	return repository.NewOpenCodeWarpRotator(cfg)
}

func provideServiceBuildInfo(buildInfo handler.BuildInfo) service.BuildInfo {
	return service.BuildInfo{
		Version:   buildInfo.Version,
		BuildType: buildInfo.BuildType,
	}
}

func providePluginHostInfo(buildInfo handler.BuildInfo) service.PluginHostInfo {
	return service.PluginHostInfo{
		Version:   buildInfo.Version,
		BuildType: buildInfo.BuildType,
	}
}

func provideCleanupFromLifecycle(lifecycle *AppLifecycle) func() {
	if lifecycle == nil || lifecycle.Cleanup == nil {
		return func() {}
	}
	return lifecycle.Cleanup
}

func provideCleanup(
	entClient *ent.Client,
	rdb *redis.Client,
	opsMetricsCollector *service.OpsMetricsCollector,
	opsAggregation *service.OpsAggregationService,
	opsAlertEvaluator *service.OpsAlertEvaluatorService,
	opsCleanup *service.OpsCleanupService,
	opsScheduledReport *service.OpsScheduledReportService,
	opsSystemLogSink *service.OpsSystemLogSink,
	opsService *service.OpsService,
	opsIngressReject *service.OpsIngressRejectAggregator,
	apiKeyService *service.APIKeyService,
	authCacheInvalidationWorker *service.AuthCacheInvalidationWorker,
	schedulerSnapshot *service.SchedulerSnapshotService,
	tokenRefresh *service.TokenRefreshService,
	accountExpiry *service.AccountExpiryService,
	cnProviderBalanceCheck *service.CNProviderBalanceCheckService,
	codexVersionSync *service.OpenAICodexVersionSyncService,
	claudeCodeVersionSync *service.ClaudeCodeVersionSyncService,
	proxyExpiry *service.ProxyExpiryService,
	subscriptionExpiry *service.SubscriptionExpiryService,
	usageCleanup *service.UsageCleanupService,
	idempotencyCleanup *service.IdempotencyCleanupService,
	geminiCachedContent *service.GeminiCachedContentService,
	batchImageCleanup *service.BatchImageCleanupService,
	batchImageWorker *service.BatchImageWorkerRuntime,
	pricing *service.PricingService,
	emailQueue *service.EmailQueueService,
	billingCache *service.BillingCacheService,
	usageRecordWorkerPool *service.UsageRecordWorkerPool,
	usageBillingLanes *service.UsageBillingLaneCombiner,
	balanceNotify *service.BalanceNotifyService,
	digestSessions *service.DigestSessionStore,
	subscriptionService *service.SubscriptionService,
	oauth *service.OAuthService,
	openaiOAuth *service.OpenAIOAuthService,
	geminiOAuth *service.GeminiOAuthService,
	antigravityOAuth *service.AntigravityOAuthService,
	grokOAuth *service.GrokOAuthService,
	openAIGateway *service.OpenAIGatewayService,
	scheduledTestRunner *service.ScheduledTestRunnerService,
	pelicanProbeRunner *service.PelicanProbeRunnerService,
	backupSvc *service.BackupService,
	paymentOrderExpiry *service.PaymentOrderExpiryService,
	channelMonitorRunner *service.ChannelMonitorRunner,
	channelMonitorV2Aggregator *service.ChannelMonitorV2Aggregator,
	quotaFlusher *service.UserPlatformQuotaUsageFlusher,
	upstreamBillingProbe *service.UpstreamBillingProbeService,
	ollamaCloudUsage *service.OllamaCloudUsageService,
	opencodeGoUsage *service.OpenCodeGoUsageService,
	auditLog *service.AuditLogService,
	openAIAutoReset *service.OpenAIQuotaAutoResetService,
	promptAudit *securityaudit.PromptService,
	pluginManager *service.PluginManager,
	pricingSync *service.PricingSyncService,
) func() {
	return provideAppLifecycle(
		entClient,
		rdb,
		opsMetricsCollector,
		opsAggregation,
		opsAlertEvaluator,
		opsCleanup,
		opsScheduledReport,
		opsSystemLogSink,
		opsService,
		opsIngressReject,
		apiKeyService,
		authCacheInvalidationWorker,
		schedulerSnapshot,
		tokenRefresh,
		accountExpiry,
		cnProviderBalanceCheck,
		codexVersionSync,
		claudeCodeVersionSync,
		proxyExpiry,
		subscriptionExpiry,
		usageCleanup,
		idempotencyCleanup,
		geminiCachedContent,
		batchImageCleanup,
		batchImageWorker,
		pricing,
		emailQueue,
		billingCache,
		usageRecordWorkerPool,
		usageBillingLanes,
		balanceNotify,
		digestSessions,
		subscriptionService,
		oauth,
		openaiOAuth,
		geminiOAuth,
		antigravityOAuth,
		grokOAuth,
		openAIGateway,
		scheduledTestRunner,
		pelicanProbeRunner,
		backupSvc,
		paymentOrderExpiry,
		channelMonitorRunner,
		channelMonitorV2Aggregator,
		quotaFlusher,
		upstreamBillingProbe,
		ollamaCloudUsage,
		opencodeGoUsage,
		auditLog,
		openAIAutoReset,
		promptAudit,
		pluginManager,
		pricingSync,
	).Cleanup
}

func provideAppLifecycle(
	entClient *ent.Client,
	rdb *redis.Client,
	opsMetricsCollector *service.OpsMetricsCollector,
	opsAggregation *service.OpsAggregationService,
	opsAlertEvaluator *service.OpsAlertEvaluatorService,
	opsCleanup *service.OpsCleanupService,
	opsScheduledReport *service.OpsScheduledReportService,
	opsSystemLogSink *service.OpsSystemLogSink,
	opsService *service.OpsService,
	opsIngressReject *service.OpsIngressRejectAggregator,
	apiKeyService *service.APIKeyService,
	authCacheInvalidationWorker *service.AuthCacheInvalidationWorker,
	schedulerSnapshot *service.SchedulerSnapshotService,
	tokenRefresh *service.TokenRefreshService,
	accountExpiry *service.AccountExpiryService,
	cnProviderBalanceCheck *service.CNProviderBalanceCheckService,
	codexVersionSync *service.OpenAICodexVersionSyncService,
	claudeCodeVersionSync *service.ClaudeCodeVersionSyncService,
	proxyExpiry *service.ProxyExpiryService,
	subscriptionExpiry *service.SubscriptionExpiryService,
	usageCleanup *service.UsageCleanupService,
	idempotencyCleanup *service.IdempotencyCleanupService,
	geminiCachedContent *service.GeminiCachedContentService,
	batchImageCleanup *service.BatchImageCleanupService,
	batchImageWorker *service.BatchImageWorkerRuntime,
	pricing *service.PricingService,
	emailQueue *service.EmailQueueService,
	billingCache *service.BillingCacheService,
	usageRecordWorkerPool *service.UsageRecordWorkerPool,
	usageBillingLanes *service.UsageBillingLaneCombiner,
	balanceNotify *service.BalanceNotifyService,
	digestSessions *service.DigestSessionStore,
	subscriptionService *service.SubscriptionService,
	oauth *service.OAuthService,
	openaiOAuth *service.OpenAIOAuthService,
	geminiOAuth *service.GeminiOAuthService,
	antigravityOAuth *service.AntigravityOAuthService,
	grokOAuth *service.GrokOAuthService,
	openAIGateway *service.OpenAIGatewayService,
	scheduledTestRunner *service.ScheduledTestRunnerService,
	pelicanProbeRunner *service.PelicanProbeRunnerService,
	backupSvc *service.BackupService,
	paymentOrderExpiry *service.PaymentOrderExpiryService,
	channelMonitorRunner *service.ChannelMonitorRunner,
	channelMonitorV2Aggregator *service.ChannelMonitorV2Aggregator,
	quotaFlusher *service.UserPlatformQuotaUsageFlusher,
	upstreamBillingProbe *service.UpstreamBillingProbeService,
	ollamaCloudUsage *service.OllamaCloudUsageService,
	opencodeGoUsage *service.OpenCodeGoUsageService,
	auditLog *service.AuditLogService,
	openAIAutoReset *service.OpenAIQuotaAutoResetService,
	promptAudit *securityaudit.PromptService,
	pluginManager *service.PluginManager,
	pricingSync *service.PricingSyncService,
) *AppLifecycle {
	type cleanupStep struct {
		name string
		fn   func() error
	}

	runParallel := func(steps []cleanupStep) {
		var wg sync.WaitGroup
		for i := range steps {
			step := steps[i]
			wg.Add(1)
			go func() {
				defer wg.Done()
				if err := step.fn(); err != nil {
					log.Printf("[Cleanup] %s failed: %v", step.name, err)
					return
				}
				log.Printf("[Cleanup] %s succeeded", step.name)
			}()
		}
		wg.Wait()
	}

	// Background schedulers & queue consumers that should stop as soon as a
	// retiring worker begins draining (guarded by bgStopOnce so they never run twice).
	backgroundSteps := []cleanupStep{
		{"PricingSyncService", func() error {
			if pricingSync != nil {
				pricingSync.Stop()
			}
			return nil
		}},
		{"OpenAIQuotaAutoResetService", func() error {
			if openAIAutoReset != nil {
				openAIAutoReset.Stop()
			}
			return nil
		}},
		{"OpsScheduledReportService", func() error {
			if opsScheduledReport != nil {
				opsScheduledReport.Stop()
			}
			return nil
		}},
		{"OpsCleanupService", func() error {
			if opsCleanup != nil {
				opsCleanup.Stop()
			}
			return nil
		}},
		{"OpsAlertEvaluatorService", func() error {
			if opsAlertEvaluator != nil {
				opsAlertEvaluator.Stop()
			}
			return nil
		}},
		{"OpsAggregationService", func() error {
			if opsAggregation != nil {
				opsAggregation.Stop()
			}
			return nil
		}},
		{"UsageCleanupService", func() error {
			if usageCleanup != nil {
				usageCleanup.Stop()
			}
			return nil
		}},
		{"IdempotencyCleanupService", func() error {
			if idempotencyCleanup != nil {
				idempotencyCleanup.Stop()
			}
			return nil
		}},
		{"BatchImageCleanupService", func() error {
			if batchImageCleanup != nil {
				batchImageCleanup.Stop()
			}
			return nil
		}},
		{"BatchImageWorkerRuntime", func() error {
			if batchImageWorker != nil {
				batchImageWorker.Stop()
			}
			return nil
		}},
		{"AccountExpiryService", func() error {
			if accountExpiry != nil {
				accountExpiry.Stop()
			}
			return nil
		}},
		{"CNProviderBalanceCheckService", func() error {
			if cnProviderBalanceCheck != nil {
				cnProviderBalanceCheck.Stop()
			}
			return nil
		}},
		{"OpenAICodexVersionSyncService", func() error {
			if codexVersionSync != nil {
				codexVersionSync.Stop()
			}
			return nil
		}},
		{"ClaudeCodeVersionSyncService", func() error {
			if claudeCodeVersionSync != nil {
				claudeCodeVersionSync.Stop()
			}
			return nil
		}},
		{"ProxyExpiryService", func() error {
			if proxyExpiry != nil {
				proxyExpiry.Stop()
			}
			return nil
		}},
		{"SubscriptionExpiryService", func() error {
			if subscriptionExpiry != nil {
				subscriptionExpiry.Stop()
			}
			return nil
		}},
		{"ScheduledTestRunnerService", func() error {
			if scheduledTestRunner != nil {
				scheduledTestRunner.Stop()
			}
			return nil
		}},
		{"PelicanProbeRunnerService", func() error {
			if pelicanProbeRunner != nil {
				pelicanProbeRunner.Stop()
			}
			return nil
		}},
		{"BackupService", func() error {
			if backupSvc != nil {
				backupSvc.Stop()
			}
			return nil
		}},
		{"PaymentOrderExpiryService", func() error {
			if paymentOrderExpiry != nil {
				paymentOrderExpiry.Stop()
			}
			return nil
		}},
		{"ChannelMonitorV2Aggregator", func() error {
			if channelMonitorV2Aggregator != nil {
				channelMonitorV2Aggregator.Stop()
			}
			return nil
		}},
		{"ChannelMonitorRunner", func() error {
			if channelMonitorRunner != nil {
				channelMonitorRunner.Stop()
			}
			return nil
		}},
		{"UpstreamBillingProbeService", func() error {
			if upstreamBillingProbe != nil {
				upstreamBillingProbe.Stop()
			}
			return nil
		}},
		{"OllamaCloudUsageService", func() error {
			if ollamaCloudUsage != nil {
				ollamaCloudUsage.Stop()
			}
			return nil
		}},
		{"OpenCodeGoUsageService", func() error {
			if opencodeGoUsage != nil {
				opencodeGoUsage.Stop()
			}
			return nil
		}},
	}

	var bgStopOnce sync.Once
	stopBackground := func() {
		bgStopOnce.Do(func() {
			runParallel(backgroundSteps)
		})
	}

	var cleanupOnce sync.Once
	cleanup := func() {
		cleanupOnce.Do(func() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()

			// Request-serving support services are kept alive during drain and stopped here
			// in parallel with stopBackground (which is idempotent via bgStopOnce and joins
			// any drain-triggered background stop), so a slow background job never delays
			// flushing billing/usage/audit buffers before closing Redis and Ent.
			requestSupportSteps := []cleanupStep{
				{"DigestSessionStore", func() error {
					if digestSessions != nil {
						digestSessions.Close()
					}
					return nil
				}},
				{"BalanceNotifyService", func() error {
					if balanceNotify != nil {
						balanceNotify.Stop()
					}
					return nil
				}},
				{"PluginManager", func() error {
					if pluginManager != nil {
						pluginManager.Stop()
					}
					return nil
				}},
				{"OpsIngressRejectAggregator", func() error {
					if opsIngressReject != nil {
						opsIngressReject.Stop()
					}
					return nil
				}},
				{"AuthCacheInvalidationWorker", func() error {
					if authCacheInvalidationWorker != nil {
						authCacheInvalidationWorker.Stop()
					}
					return nil
				}},
				{"AuthCacheInvalidationSubscriber", func() error {
					if apiKeyService != nil {
						apiKeyService.StopAuthCacheInvalidationSubscriber()
					}
					return nil
				}},
				{"OpsRuntimeSettingsRefresh", func() error {
					if opsService != nil {
						opsService.StopRuntimeSettingsRefresh()
					}
					return nil
				}},
				{"PromptAuditService", func() error {
					if promptAudit != nil {
						return promptAudit.Shutdown(ctx)
					}
					return nil
				}},
				{"OpsSystemLogSink", func() error {
					if opsSystemLogSink != nil {
						opsSystemLogSink.Stop()
					}
					return nil
				}},
				{"AuditLogService", func() error {
					if auditLog != nil {
						auditLog.Stop()
					}
					return nil
				}},
				{"OpsMetricsCollector", func() error {
					if opsMetricsCollector != nil {
						opsMetricsCollector.Stop()
					}
					return nil
				}},
				{"SchedulerSnapshotService", func() error {
					if schedulerSnapshot != nil {
						schedulerSnapshot.Stop()
					}
					return nil
				}},
				{"GeminiCachedContentService", func() error {
					if geminiCachedContent != nil {
						geminiCachedContent.Stop()
					}
					return nil
				}},
				{"TokenRefreshService", func() error {
					if tokenRefresh != nil {
						tokenRefresh.Stop()
					}
					return nil
				}},
				{"SubscriptionService", func() error {
					if subscriptionService != nil {
						subscriptionService.Stop()
					}
					return nil
				}},
				{"PricingService", func() error {
					if pricing != nil {
						pricing.Stop()
					}
					return nil
				}},
				{"EmailQueueService", func() error {
					if emailQueue != nil {
						emailQueue.Stop()
					}
					return nil
				}},
				{"BillingCacheService", func() error {
					if billingCache != nil {
						billingCache.Stop()
					}
					return nil
				}},
				{"UsageRecordWorkerPool", func() error {
					if usageRecordWorkerPool != nil {
						usageRecordWorkerPool.Stop()
					}
					return nil
				}},
				{"UsageBillingLaneCombiner", func() error {
					if usageBillingLanes != nil {
						usageBillingLanes.Stop()
					}
					return nil
				}},
				{"OAuthService", func() error {
					if oauth != nil {
						oauth.Stop()
					}
					return nil
				}},
				{"OpenAIOAuthService", func() error {
					if openaiOAuth != nil {
						openaiOAuth.Stop()
					}
					return nil
				}},
				{"GeminiOAuthService", func() error {
					if geminiOAuth != nil {
						geminiOAuth.Stop()
					}
					return nil
				}},
				{"AntigravityOAuthService", func() error {
					if antigravityOAuth != nil {
						antigravityOAuth.Stop()
					}
					return nil
				}},
				{"GrokOAuthService", func() error {
					if grokOAuth != nil {
						grokOAuth.Stop()
					}
					return nil
				}},
				{"OpenAIWSPool", func() error {
					if openAIGateway != nil {
						openAIGateway.CloseOpenAIWSPool()
					}
					return nil
				}},
				{"UserPlatformQuotaUsageFlusher", func() error {
					if quotaFlusher != nil {
						quotaFlusher.Stop()
					}
					return nil
				}},
			}

			infraSteps := []cleanupStep{
				{"Redis", func() error {
					if rdb == nil {
						return nil
					}
					return rdb.Close()
				}},
				{"Ent", func() error {
					if entClient == nil {
						return nil
					}
					return entClient.Close()
				}},
			}

			runSequential := func(steps []cleanupStep) {
				for i := range steps {
					step := steps[i]
					if err := step.fn(); err != nil {
						log.Printf("[Cleanup] %s failed: %v", step.name, err)
						continue
					}
					log.Printf("[Cleanup] %s succeeded", step.name)
				}
			}

			var appWG sync.WaitGroup
			appWG.Add(2)
			go func() {
				defer appWG.Done()
				stopBackground()
			}()
			go func() {
				defer appWG.Done()
				runParallel(requestSupportSteps)
			}()
			appWG.Wait()
			runSequential(infraSteps)

			select {
			case <-ctx.Done():
				log.Printf("[Cleanup] Warning: cleanup timed out after 10 seconds")
			default:
				log.Printf("[Cleanup] All cleanup steps completed")
			}
		})
	}

	return &AppLifecycle{
		StopBackground: stopBackground,
		Cleanup:        cleanup,
	}
}

// provideCodexTicketService 构造 Codex 打票服务并注册为进程级运行时。
//
// 依赖说明：accountRepo/settingService/proxyRepo/httpUpstream 均来自既有 wire
// provider；TokenProvider 用网关服务（其 GetAccessToken 恰好实现窄接口）；
// attempts 仓储同时实现 Attempt/Event/Recent 三个接口，lifecycle 单独构造。
// 构造后登记后台收割 worker（默认 enabled=false，循环内空转不发请求）。
func provideCodexTicketService(
	accountRepo service.AccountRepository,
	settingService *service.SettingService,
	proxyRepo service.ProxyRepository,
	cfg *config.Config,
	upstream service.HTTPUpstream,
	openAIGateway *service.OpenAIGatewayService,
	db *sql.DB,
) *service.CodexTicketService {
	attempts := repository.NewCodexTicketAttemptRepository(db)
	lifecycle := repository.NewCodexTicketInvalidationRepository(db)
	tickets := service.NewCodexTicketService(service.CodexTicketDeps{
		AccountRepo:   accountRepo,
		SettingSvc:    settingService,
		ProxyRepo:     proxyRepo,
		Cfg:           cfg,
		Upstream:      upstream,
		TokenProvider: openAIGateway,
		Attempts:      attempts,
		Events:        attempts,
		Recent:        attempts,
		Lifecycle:     lifecycle,
	})
	service.SetDefaultCodexTicketRuntime(tickets)
	service.RegisterCodexBackgroundWorker(tickets.Start)
	return tickets
}

// provideOpenAIBPSGateway 构造 OpenAI BPS 平台的 Responses 文本网关。
//
// 依赖说明：Redis 是 BPS 的强依赖（会话绑定，后续工具/压缩状态同库），未注入或
// 不可用时 handler 返回 bps_state_unavailable，不做进程内降级；平台级开关默认
// 关闭，关闭时入口返回 bps_platform_disabled(503)。上游 HTTP 客户端超时留足流式
// 响应时间；账号级代理在后续阶段接入。
func provideOpenAIBPSGateway(
	accountRepo service.AccountRepository,
	redisClient *redis.Client,
	openAIGateway *service.OpenAIGatewayService,
	billingCache *service.BillingCacheService,
	apiKeyService *service.APIKeyService,
) *service.OpenAIBPSHandler {
	selector := service.NewOpenAIBPSAccountSelector(accountRepo)
	sessions := service.NewOpenAIBPSSessionStore(redisClient)
	return service.NewOpenAIBPSHandler(service.OpenAIBPSHandlerDeps{
		Resolver:      selector,
		Sessions:      sessions,
		HTTPClient:    &http.Client{Timeout: 15 * time.Minute},
		Usage:         openAIGateway,
		AccountState:  service.OpenAIBPSAccountStateStoreFromRepository(accountRepo),
		Billing:       &service.OpenAIBPSBillingCacheGate{Billing: billingCache},
		APIKeyService: apiKeyService,
	})
}
