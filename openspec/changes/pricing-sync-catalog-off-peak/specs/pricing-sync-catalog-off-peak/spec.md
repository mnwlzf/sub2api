## Purpose

规定价格同步如何消费价格目录里的 `off_peak_pricing`：峰谷倍率与峰时窗口都取自目录声明，而不是硬编码的厂商规则。

## ADDED Requirements

### Requirement: 峰谷规则以目录声明为准

目录条目声明了 `off_peak_pricing` 时，同步生成的渠道价卡 MUST 使用该声明：

- 峰时窗口 MUST 取 `windows` 在工作日口径下的补集，时区为 `UTC`（目录时段即 UTC）；
- 峰时倍率 MUST 取目录「顶层价 ÷ 低谷价」的比值，MUST NOT 使用固定值 2；
- 价卡基础价 MUST 为低谷价口径。

#### Scenario: DeepSeek 常规路径
- **WHEN** 目录 `input_cost_per_token = 3e-07`、`off_peak_pricing.input_cost_per_token = 1.5e-07`，`windows` 为工作日 `00:00-01:00`、`04:00-06:00`、`10:00-00:00` UTC 加周末全天
- **THEN** 价卡峰时窗口 MUST 为 `01:00-04:00` 与 `06:00-10:00` UTC，倍率 MUST 为 2

#### Scenario: 目录改用其它比例
- **WHEN** 顶层价 `1e-06`、低谷价 `4e-07`
- **THEN** 峰时倍率 MUST 为 2.5

### Requirement: 已归一的字段不得二次降价

计费层已把 DeepSeek 目录峰价强制归一为官方低谷价（`applyModelSpecificPricingPolicyEx`）。同步 MUST 只对仍等于目录顶层价的字段应用低谷价，其余字段保持原值。

#### Scenario: 计费层已归一
- **WHEN** 候选中 `input_price = 1.5e-07`，而目录顶层价为 `3e-07`
- **THEN** 写入的 `input_price` MUST 仍为 `1.5e-07`（乘汇率前的原值），MUST NOT 被再除以 2

#### Scenario: override_file 钉住峰价
- **WHEN** 候选中 `input_price = 3e-07`，与目录顶层价一致
- **THEN** 写入的 `input_price` MUST 被归一为 `1.5e-07`，峰时按 2 倍还原

### Requirement: 缺少声明时保留既有默认

目录条目没有 `off_peak_pricing` 时，DeepSeek 模型 MUST 保留内置默认峰时规则（`Asia/Shanghai` 工作日 09:00–12:00、14:00–18:00，2 倍），其它厂商 MUST NOT 追加任何时段价。

### Requirement: 脏数据不得生成时段价

`off_peak_pricing` 的低谷价不低于顶层价、或 `windows` 无法解析时，系统 MUST NOT 生成时段价，价格按目录原值写入。

#### Scenario: 低谷价高于顶层价
- **WHEN** 顶层价 `1e-07`、`off_peak_pricing.input_cost_per_token = 2e-07`
- **THEN** 价卡 MUST 不包含 `time_pricing`
