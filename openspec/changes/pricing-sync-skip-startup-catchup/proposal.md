## Why

调度器每 15 秒读一次库，`next_run_at` 到期就 `Launch("scheduled")`：

```go
c, err := s.repo.GetConfig(ctx)
if err != nil || !c.Enabled { return }
...
if c.NextRunAt == nil || !time.Now().Before(*c.NextRunAt) { s.Launch(ctx, "scheduled", false, true) }
```

`next_run_at` 存在数据库里，进程停机期间不会推进。于是**每次部署/重启，只要停机期间跨过了到期时间，服务起来后 15 秒内就会自动补跑一轮**，把运营者正在手工调整的渠道价格或任务设置冲掉，表现为「一部署它自己就跑，我改的东西白改了」。

## What Changes

- 调度器记录进程启动时刻 `startedAt`，并引入启动宽限期 `pricingSyncStartupGrace = 2min`。
- 到期判定前先调用 `deferStartupCatchUp`：宽限期内发现任务已到期，只把 `next_run_at` 顺延一个 `interval_minutes`，**不执行**，并写一条 `[PricingSync] Startup deferred ...` 日志。
- 例外：到期时间已经超过「一个完整周期」说明停机很久、数据确实陈旧，仍按原逻辑补跑一次，避免长期停摆后再也不执行。
- 新增 `PricingSyncRepository.DeferNextRun(ctx, time.Time)`：只 `UPDATE next_run_at`，**不动 `config` 与 `revision`**。这一点很关键：如果顺延也 `revision++`，后台管理页手里那份配置立刻过期，运营者点保存就会拿到 `PRICING_SYNC_CONFLICT`。
- 管理界面「更新频率与范围」的说明补上重启语义（中英文）。

## Capabilities

### New Capabilities

- `pricing-sync-skip-startup-catchup`：自动同步的定时执行不因部署/重启而补跑，错过的周期从启动时刻重新计时；仅当停机超过一个周期时补跑一次。

## Non-goals

- 不改手动「立即执行 / 预览」的行为。
- 不改 `StartRun` 的并发锁、`revision` 校验与 `next_run_at` 的自调度逻辑（`UPDATE ... next_run_at=NOW()+interval`）。
- 不把调度改成日历表达式（cron）；现有「固定间隔 + 补跑」语义只在启动时被抑制。
