## Requirements

### Requirement: 重启不补跑

调度器 MUST 在进程启动后的宽限期内，把已经到期的定时执行顺延一个周期，而不是立即执行。

#### Scenario: 部署后不自动执行
- **GIVEN** 自动同步已启用，`interval_minutes = 30`，`next_run_at` 已是 5 分钟前
- **AND** 服务刚刚启动（宽限期内）
- **WHEN** 调度器 tick
- **THEN** 不创建任何运行记录，`next_run_at` 被顺延为「当前时间 + 30 分钟」
- **AND** 后续 tick 在没有再次到期前不会重复顺延或执行

#### Scenario: 稳定运行按周期执行
- **GIVEN** 进程已运行超过宽限期
- **WHEN** `next_run_at` 到期
- **THEN** 按原逻辑执行一次定时同步

#### Scenario: 长时间停机仍补跑
- **GIVEN** `interval_minutes = 30`，`next_run_at` 已是 3 小时前（停机超过一个周期）
- **WHEN** 服务启动后首次 tick
- **THEN** 立即补跑一次，不顺延

### Requirement: 顺延不影响后台编辑中的设置

顺延下次执行时间 MUST NOT 修改配置内容或 `revision`。

#### Scenario: 顺延后保存设置仍然成功
- **GIVEN** 管理页已加载配置（`revision = N`）
- **AND** 服务重启后顺延了 `next_run_at`
- **WHEN** 运营者修改设置并保存（携带 `revision = N`）
- **THEN** 保存成功，不返回 `PRICING_SYNC_CONFLICT`

### Requirement: 关闭自动同步时不执行

顺延逻辑只在配置已启用时发生，关闭状态下调度器 MUST 直接返回，不写库。

#### Scenario: 关闭状态
- **GIVEN** `enabled = false`
- **WHEN** 调度器 tick
- **THEN** 不读取分组、不调用 `DeferNextRun`、不创建运行记录
