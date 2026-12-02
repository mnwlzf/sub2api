## Why

价格同步把「国产模型换算」和「峰谷时段」都写死在代码里，而不看价格目录里已经声明的数据：

- `pricing_service.go` 的目录解析没有 `off_peak_pricing` 字段，DeepSeek 条目里的低谷价（`1.5e-7`）与 `windows`（低谷时段）被 `encoding/json` 直接丢弃；
- `pricing_sync_calculation.go` 只要厂商是 `deepseek` 就挂 `defaultDeepseekTimePricing()`（`Asia/Shanghai` 09:00–12:00、14:00–18:00，固定 2 倍），`auto_pricing_sync.go` 还有第二处按模型名无条件挂同一规则。

后果：

1. 目录一旦调整峰谷比例或时段（官方 2026-09-10 降价即改了价目表），同步生成的价卡不会跟随，只能靠改代码；
2. 任何 `deepseek-*` 名字都会被挂 2 倍峰时，包括目录里根本没有峰谷声明的 `deepseek-v3.2` / `deepseek-coder`；
3. 运营方在 `override_file` 里显式钉住目录峰价（`3e-7`）时，`billing.applyModelSpecificPricingPolicyEx` 会跳过该字段的强制归零，价卡基准就等于官方峰价，再叠加 2 倍时段 —— **这条路径才会出现「峰时 = 官方峰价 ×2」**，其余路径不会（`GetModelPricing` 已把目录峰价强制归一为官方低谷常量，见 `billing_service.go` 的 `forceDeepSeekRates`）。

## What Changes

- `LiteLLMRawEntry` / `LiteLLMModelPricing` 新增 `off_peak_pricing`：低谷价（input/output/cache read）与 `windows`（UTC 时段 + 星期）。`hours_utc` 同时兼容单段字符串与字符串数组。
- 同步计算不再硬编码倍率与时段：
  - 峰时窗口 = `windows` 的**补集**（工作日口径；周末整段低谷由 `WeekdaysOnly` 表达）；
  - 倍率 = 目录「顶层价 ÷ 低谷价」（当前数据为 2）；
  - 只把**仍等于目录顶层价**的字段降到低谷价；计费层已归一过（DeepSeek 常规路径）或运营方手工改过（`override_file`）的字段原样保留，避免二次降价。
- 目录未声明峰谷的 DeepSeek 模型保持既有行为（内置默认规则 ×2），不因这次改动少收高峰价。
- 目录声明自相矛盾（低谷价不低于顶层价）时不生成时段价，价格按目录原值。

## Capabilities

### New Capabilities

- `pricing-sync-catalog-off-peak`：同步生成的渠道价卡以价格目录声明的峰谷数据为准，倍率与时段均来自 `off_peak_pricing`，缺失时才回退系统默认规则。

## Non-goals

- 不引入中国法定节假日日历：`ChannelTimePricing` 只有 `WeekdaysOnly`，节假日仍按工作日峰时计费（已知限制，官方低谷包含法定节假日）。
- 不改 `billing_service.go` 的内置低谷常量与 `deepseekPeakMultiplierAt` 判定，默认价卡路径行为不变。
- 不改管理界面的定价字段，不新增数据库列（`time_pricing` 仍是 JSON 字段）。
