## 1. 调度器

- [x] 1.1 `PricingSyncService` 记录 `startedAt`（构造与 `Start()` 兜底）
- [x] 1.2 新增 `pricingSyncStartupGrace = 2min`
- [x] 1.3 `tick()` 在到期分支前调用 `deferStartupCatchUp`
- [x] 1.4 顺延条件：宽限期内、`interval_minutes > 0`、到期未超过一个完整周期
- [x] 1.5 顺延成功时写日志，失败时降级为原补跑行为

## 2. 存储层

- [x] 2.1 接口新增 `DeferNextRun(context.Context, time.Time) error`
- [x] 2.2 实现 `UPDATE model_pricing_sync_config SET next_run_at=$1,updated_at=NOW() WHERE id=1`，不改 `config` 与 `revision`

## 3. 测试

- [x] 3.1 `TestPricingSyncSchedulerIsOffByDefaultAndDetectsNewGroups` 显式把 `startedAt` 置为宽限期外，保留原有到期执行断言
- [x] 3.2 新增 `TestPricingSyncStartupDefersOverdueRun`：首 tick 不顺延执行、不产生运行记录、`next_run_at ≈ now + interval`，二次 tick 不重复顺延
- [x] 3.3 新增 `TestPricingSyncStartupRunsWhenDowntimeExceedsInterval`：停机超过一个周期仍补跑
- [x] 3.4 `go build ./...`、`go vet -tags=unit ./...`、`go test -tags=unit ./internal/service ./internal/repository` 通过

## 4. 界面文案

- [x] 4.1 zh/en `policy.frequencyHint` 补充重启语义
- [x] 4.2 `vitest run src/i18n` 通过
