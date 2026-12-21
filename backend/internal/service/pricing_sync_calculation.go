package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/domain"
)

const pricingSyncFXFloor = 6.6667

type PricingSyncFXRate struct {
	Rate      float64   `json:"rate"`
	Source    string    `json:"source"`
	RateDate  string    `json:"rate_date"`
	FetchedAt time.Time `json:"fetched_at"`
	Message   string    `json:"message,omitempty"`
}

type PricingSyncCalculation struct {
	Manufacturer  string               `json:"manufacturer"`
	OriginalFX    float64              `json:"original_fx"`
	AppliedFX     float64              `json:"applied_fx"`
	FXSource      string               `json:"fx_source"`
	PeakRule      string               `json:"peak_rule,omitempty"`
	OffPeak       map[string]float64   `json:"off_peak,omitempty"`
	Peak          map[string]float64   `json:"peak,omitempty"`
	OriginalPrice *ChannelModelPricing `json:"original_price"`
}

func fetchPricingSyncFXRate(ctx context.Context) (*PricingSyncFXRate, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://api.frankfurter.dev/v1/latest?from=USD&to=CNY", nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("汇率服务返回 HTTP %d", resp.StatusCode)
	}
	var body struct {
		Date  string             `json:"date"`
		Rates map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 64<<10)).Decode(&body); err != nil {
		return nil, err
	}
	rate := body.Rates["CNY"]
	rateDate, dateErr := time.Parse("2006-01-02", body.Date)
	if rate <= 0 || math.IsNaN(rate) || math.IsInf(rate, 0) || dateErr != nil || rateDate.After(time.Now().Add(24*time.Hour)) || time.Since(rateDate) > 10*24*time.Hour {
		return nil, fmt.Errorf("汇率服务未返回有效且近期的 USD/CNY 汇率")
	}
	return &PricingSyncFXRate{Rate: rate, Source: "Frankfurter (ECB)", RateDate: body.Date, FetchedAt: time.Now()}, nil
}

func pricingSyncChineseManufacturer(platform, model, ref string, card *LiteLLMModelPricing) string {
	if platform == PlatformDeepseek || pricingSyncFamily(model) == "deepseek" || pricingSyncFamily(ref) == "deepseek" {
		return "deepseek"
	}
	// This classifies the vendor only; it never creates a price alias.
	for _, name := range []string{model, ref} {
		name = strings.ToLower(strings.TrimSpace(name))
		if i := strings.LastIndex(name, "/"); i >= 0 {
			name = name[i+1:]
		}
		for _, family := range []string{"deepseek", "kimi", "glm", "chatglm", "qwen", "qwq", "qvq", "minimax", "doubao", "ernie", "hunyuan", "step", "baichuan", "mimo", "longcat", "internlm", "yi"} {
			matchesFamily := name == family ||
				strings.HasPrefix(name, family+"-") ||
				(strings.HasPrefix(name, family) && len(name) > len(family) && name[len(family)] >= '0' && name[len(family)] <= '9')
			if !matchesFamily {
				continue
			}
			switch family {
			case "kimi":
				return "moonshot"
			case "glm", "chatglm":
				return "zhipu"
			case "qwq", "qvq":
				return "qwen"
			default:
				return family
			}
		}
	}
	spec, ok := domain.LookupPlatform(platform)
	if ok && spec.CNProvider {
		return spec.ID
	}
	if card != nil {
		switch strings.ToLower(card.LiteLLMProvider) {
		case "deepseek", "moonshot", "zhipu", "minimax", "qwen", "dashscope", "volcengine", "hunyuan", "baidu", "stepfun":
			return strings.ToLower(card.LiteLLMProvider)
		}
	}
	return ""
}

func (s *PricingSyncService) resolveFXRate(ctx context.Context, preview bool) (PricingSyncFXRate, error) {
	if s.fetchFX != nil {
		fresh, err := s.fetchFX(ctx)
		if err == nil && (fresh == nil || fresh.Rate <= 0 || math.IsNaN(fresh.Rate) || math.IsInf(fresh.Rate, 0)) {
			err = fmt.Errorf("汇率服务返回无效汇率")
		}
		if err == nil {
			if fresh.Rate > pricingSyncFXFloor {
				fresh.Message = "采用最新 USD/CNY 汇率"
			} else {
				fresh.Message = "最新汇率不高于保护下限，计算采用 6.6667"
			}
			if !preview {
				if err := s.repo.SaveFXRate(ctx, *fresh); err != nil {
					fresh.Message = "已获取有效汇率，但保存历史汇率失败；本次仍采用该汇率"
					return *fresh, fmt.Errorf("保存汇率失败：%w", err)
				}
			}
			return *fresh, nil
		} else {
			if last, readErr := s.repo.GetFXRate(ctx); readErr == nil && last != nil && last.Rate > 0 && !math.IsNaN(last.Rate) && !math.IsInf(last.Rate, 0) {
				last.Message = "最新汇率获取失败，沿用上次有效汇率：" + err.Error()
				return *last, err
			}
			return PricingSyncFXRate{Rate: pricingSyncFXFloor, Source: "保护下限", FetchedAt: time.Now(), Message: "汇率获取失败且没有历史汇率，采用保护下限 6.6667：" + err.Error()}, err
		}
	}
	return PricingSyncFXRate{Rate: pricingSyncFXFloor, Source: "保护下限", FetchedAt: time.Now(), Message: "未配置汇率服务，采用保护下限 6.6667"}, nil
}

// 目录声明的时钟是 UTC，生成的价卡统一转换为北京时间，并按北京时间判断工作日。
const pricingSyncPeakTimezone = "Asia/Shanghai"

func calculatePricingSyncPrice(price ChannelModelPricing, manufacturer string, rate *PricingSyncFXRate, audit *PricingSyncMatchAudit, card *LiteLLMModelPricing) ChannelModelPricing {
	original := price.Clone()
	price = price.Clone()

	// 目录声明了峰谷价时，低谷价才是基础价：先把基准归一到低谷，峰时再由倍率还原。
	// 倍率与时段都取自目录，不再假设固定的 2 倍或固定时段。
	peakRatio := 0.0
	var peakPeriods []ChannelTimePricingPeriod
	if card != nil && card.OffPeakPricing != nil {
		price, peakRatio = normalizePricingSyncOffPeak(price, card)
		peakPeriods = pricingSyncPeakPeriods(card.OffPeakPricing.Windows, peakRatio)
	}

	if manufacturer == "" {
		if len(peakPeriods) > 0 {
			price.TimePricing = &ChannelTimePricing{Timezone: pricingSyncPeakTimezone, WeekdaysOnly: true, Periods: peakPeriods}
		}
		if audit != nil {
			final := price.Clone()
			audit.Price = &final
		}
		return price
	}
	factor := 1.0
	calc := &PricingSyncCalculation{Manufacturer: manufacturer, AppliedFX: factor, OriginalPrice: &original}
	if rate != nil && rate.Rate > 0 {
		factor = math.Max(rate.Rate, pricingSyncFXFloor)
		calc.OriginalFX, calc.AppliedFX, calc.FXSource = rate.Rate, factor, rate.Source
	}
	apply := func(v **float64) {
		if *v != nil {
			value := **v * factor
			*v = &value
		}
	}
	apply(&price.InputPrice)
	apply(&price.OutputPrice)
	apply(&price.CacheWritePrice)
	apply(&price.CacheWrite1hPrice)
	apply(&price.CacheWrite12hPrice)
	apply(&price.CacheReadPrice)
	apply(&price.ImageInputPrice)
	apply(&price.ImageOutputPrice)
	apply(&price.PerRequestPrice)
	for i := range price.Intervals {
		apply(&price.Intervals[i].InputPrice)
		apply(&price.Intervals[i].OutputPrice)
		apply(&price.Intervals[i].CacheWritePrice)
		apply(&price.Intervals[i].CacheWrite1hPrice)
		apply(&price.Intervals[i].CacheWrite12hPrice)
		apply(&price.Intervals[i].CacheReadPrice)
		apply(&price.Intervals[i].PerRequestPrice)
	}
	if len(peakPeriods) > 0 {
		price.TimePricing = &ChannelTimePricing{Timezone: pricingSyncPeakTimezone, WeekdaysOnly: true, Periods: peakPeriods}
		calc.PeakRule = fmt.Sprintf("%s（北京时间 UTC+8）工作日 %s 按 %s 倍；倍率与时段取自价格目录 off_peak_pricing，已由 UTC 换算为北京时间",
			pricingSyncPeakTimezone, pricingSyncPeakWindowText(peakPeriods), strconv.FormatFloat(peakRatio, 'f', -1, 64))
		calc.OffPeak = map[string]float64{"input": valuePerMillion(price.InputPrice), "output": valuePerMillion(price.OutputPrice), "cache_write": valuePerMillion(price.CacheWritePrice), "cache_read": valuePerMillion(price.CacheReadPrice)}
		calc.Peak = map[string]float64{"input": calc.OffPeak["input"] * peakRatio, "output": calc.OffPeak["output"] * peakRatio, "cache_write": calc.OffPeak["cache_write"] * peakRatio, "cache_read": calc.OffPeak["cache_read"] * peakRatio}
	}
	if audit != nil {
		audit.Calculation = calc
		final := price.Clone()
		audit.Price = &final
	}
	return price
}

// normalizePricingSyncOffPeak 把候选价卡里仍按目录顶层价（峰价）取的字段归一到低谷价，
// 并返回目录声明的峰谷倍率。
//
// 判断依据是「候选值是否仍等于目录顶层价」，而不是无条件换算：计费层对 DeepSeek
// 已把目录峰价强制归一为官方低谷价（billing.applyModelSpecificPricingPolicyEx），
// 这类字段必须原样保留；只有 override_file 等显式钉住峰价、或非 DeepSeek 厂商
// 从目录直取价格时，才需要在此降一档。目录未声明低谷价的字段（缓存写入、图片、
// 按次）若仍是峰价口径，按同一倍率折算。
func normalizePricingSyncOffPeak(price ChannelModelPricing, card *LiteLLMModelPricing) (ChannelModelPricing, float64) {
	if card == nil || card.OffPeakPricing == nil {
		return price, 0
	}
	offPeak := card.OffPeakPricing
	ratio := 0.0
	for _, pair := range [][2]float64{
		{card.InputCostPerToken, float64OrZero(offPeak.InputCostPerToken)},
		{card.OutputCostPerToken, float64OrZero(offPeak.OutputCostPerToken)},
		{card.CacheReadInputTokenCost, float64OrZero(offPeak.CacheReadInputTokenCost)},
	} {
		peak, off := pair[0], pair[1]
		if peak <= 0 || off <= 0 || off >= peak {
			continue
		}
		ratio = peak / off
		break
	}
	if ratio <= 1 {
		return price, 0
	}
	assign := func(target **float64, declared *float64, catalogPeak float64) {
		if *target == nil || declared == nil || *declared <= 0 || catalogPeak <= 0 {
			return
		}
		if !pricingSyncPriceMatches(**target, catalogPeak) {
			return
		}
		value := *declared
		*target = &value
	}
	assign(&price.InputPrice, offPeak.InputCostPerToken, card.InputCostPerToken)
	assign(&price.OutputPrice, offPeak.OutputCostPerToken, card.OutputCostPerToken)
	assign(&price.CacheReadPrice, offPeak.CacheReadInputTokenCost, card.CacheReadInputTokenCost)

	scale := func(target **float64, catalogPeak float64) {
		if *target == nil || catalogPeak <= 0 || !pricingSyncPriceMatches(**target, catalogPeak) {
			return
		}
		value := **target / ratio
		*target = &value
	}
	scale(&price.CacheWritePrice, card.CacheCreationInputTokenCost)
	scale(&price.CacheWrite1hPrice, card.CacheCreationInputTokenCostAbove1hr)
	scale(&price.ImageInputPrice, card.InputCostPerImageToken)
	scale(&price.ImageOutputPrice, card.OutputCostPerImageToken)
	return price, ratio
}

// pricingSyncPriceMatches 判断两个单价是否来自同一个口径（相对误差 1e-6），
// 用于识别「候选值仍等于目录顶层价」。
func pricingSyncPriceMatches(candidate, catalog float64) bool {
	if candidate <= 0 || catalog <= 0 {
		return false
	}
	diff := candidate - catalog
	if diff < 0 {
		diff = -diff
	}
	scale := candidate
	if catalog > scale {
		scale = catalog
	}
	return diff/scale <= 1e-6
}

func float64OrZero(value *float64) float64 {
	if value == nil {
		return 0
	}
	return *value
}

// pricingSyncPeakPeriods 由目录声明的低谷时段取补集得到峰时窗口。
// 只覆盖部分工作日的窗口无法用现有 ChannelTimePricing 表达，按「未覆盖」处理，
// 即该时段仍按峰价计费（宁可不少收，也不静默降价）。
func pricingSyncPeakPeriods(windows []OffPeakWindow, ratio float64) []ChannelTimePricingPeriod {
	if ratio <= 1 || len(windows) == 0 {
		return nil
	}
	const dayMinutes = 24 * 60
	offPeak := make([]bool, dayMinutes)
	for _, window := range windows {
		if !pricingSyncWeekdaysCoverAll(window.Weekdays) {
			continue
		}
		for _, hours := range window.HoursUTC {
			start, end, ok := parsePricingSyncUTCRange(hours)
			if !ok {
				continue
			}
			for minute := start; minute < end && minute < dayMinutes; minute++ {
				// Rotate the full-day mask before extracting periods. This also
				// splits windows crossing local midnight into valid day segments.
				offPeak[(minute+8*60)%dayMinutes] = true
			}
		}
	}
	periods := make([]ChannelTimePricingPeriod, 0, 4)
	for minute := 0; minute < dayMinutes; {
		if offPeak[minute] {
			minute++
			continue
		}
		start := minute
		for minute < dayMinutes && !offPeak[minute] {
			minute++
		}
		periods = append(periods, ChannelTimePricingPeriod{
			StartTime:  pricingSyncClock(start),
			EndTime:    pricingSyncClock(minute),
			Multiplier: ratio,
		})
	}
	return periods
}

func pricingSyncWeekdaysCoverAll(days []int) bool {
	if len(days) == 0 {
		return false
	}
	seen := make(map[int]bool, len(days))
	for _, day := range days {
		seen[day] = true
	}
	for day := 1; day <= 5; day++ {
		if !seen[day] {
			return false
		}
	}
	return true
}

// parsePricingSyncUTCRange 解析 "HH:MM-HH:MM"；结束时间 00:00 表示当日末尾，
// "00:00-00:00" 表示整日（与目录里 10:00-00:00 这类写法一致）。
func parsePricingSyncUTCRange(value string) (int, int, bool) {
	const dayMinutes = 24 * 60
	parts := strings.Split(strings.TrimSpace(value), "-")
	if len(parts) != 2 {
		return 0, 0, false
	}
	start, startOK := pricingSyncClockMinutes(parts[0])
	end, endOK := pricingSyncClockMinutes(parts[1])
	if !startOK || !endOK {
		return 0, 0, false
	}
	if start == end {
		return 0, dayMinutes, true
	}
	if end == 0 {
		end = dayMinutes
	}
	if end < start {
		return 0, 0, false
	}
	return start, end, true
}

func pricingSyncClockMinutes(value string) (int, bool) {
	parts := strings.Split(strings.TrimSpace(value), ":")
	if len(parts) != 2 {
		return 0, false
	}
	hour, err := strconv.Atoi(parts[0])
	if err != nil || hour < 0 || hour > 23 {
		return 0, false
	}
	minute, err := strconv.Atoi(parts[1])
	if err != nil || minute < 0 || minute > 59 {
		return 0, false
	}
	return hour*60 + minute, true
}

// pricingSyncClock 输出 HH:mm:ss；当日末尾（24:00）归一为 00:00:00，
// 与 parseChannelTime 把结束时间 00:00 当作当日末尾的约定一致。
func pricingSyncClock(minute int) string {
	return fmt.Sprintf("%02d:%02d:00", (minute/60)%24, minute%60)
}

func pricingSyncPeakWindowText(periods []ChannelTimePricingPeriod) string {
	parts := make([]string, 0, len(periods))
	for _, period := range periods {
		parts = append(parts, period.StartTime[:5]+"–"+period.EndTime[:5])
	}
	return strings.Join(parts, "、")
}

func valuePerMillion(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v * 1_000_000
}
