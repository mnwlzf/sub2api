## 1. 目录解析

- [x] 1.1 新增 `OffPeakPricing` / `OffPeakWindow` / `hourWindowList`（`hours_utc` 兼容字符串与字符串数组）
- [x] 1.2 `LiteLLMRawEntry`、`LiteLLMModelPricing` 增加 `off_peak_pricing` 字段并在 `parsePricingData` 透传

## 2. 同步计算

- [x] 2.1 `calculatePricingSyncPrice` 增加目录卡参数，按 `off_peak_pricing` 生成 `TimePricing`
- [x] 2.2 `normalizePricingSyncOffPeak` 只降仍等于目录顶层价的字段，倍率取目录比值
- [x] 2.3 `pricingSyncPeakPeriods` 取低谷窗口补集，支持 `HH:MM-HH:MM`、`00:00` 表示当日末尾
- [x] 2.4 目录未声明峰谷时保留内置默认规则（DeepSeek），其它厂商不追加时段价

## 3. 调用点

- [x] 3.1 `auto_pricing_sync.go` 传 `cards[priceModel]`
- [x] 3.2 `reference()` 仅在「目录未声明峰谷且为 DeepSeek」时挂默认规则

## 4. 验证

- [x] 4.1 真实目录形状（顶层 `3e-07` + 低谷 `1.5e-07` + windows）断言峰时 = 官方峰价
- [x] 4.2 目录改比例（`1e-06 → 4e-07`）断言倍率 2.5、窗口随之变化
- [x] 4.3 无 `off_peak_pricing` 的模型断言保留默认规则且不改价
- [x] 4.4 脏数据（低谷价高于顶层价）断言不生成时段价
- [x] 4.5 `go build ./...`、`go vet -tags=unit ./internal/service`、`go test -tags=unit ./internal/service` 通过
