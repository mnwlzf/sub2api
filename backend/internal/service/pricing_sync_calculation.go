package service

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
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
	defer resp.Body.Close()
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
			if name != family && !strings.HasPrefix(name, family+"-") && !(strings.HasPrefix(name, family) && len(name) > len(family) && name[len(family)] >= '0' && name[len(family)] <= '9') {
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

func calculatePricingSyncPrice(price ChannelModelPricing, manufacturer string, rate *PricingSyncFXRate, audit *PricingSyncMatchAudit) ChannelModelPricing {
	original := price.Clone()
	price = price.Clone()
	if manufacturer == "" {
		if audit != nil {
			final := price.Clone()
			audit.Price = &final
		}
		return price
	}
	factor := 1.0
	calc := &PricingSyncCalculation{Manufacturer: manufacturer, AppliedFX: factor, OriginalPrice: &original}
	if manufacturer != "" && rate != nil && rate.Rate > 0 {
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
	if manufacturer == "deepseek" {
		calc.PeakRule = "Asia/Shanghai 工作日 09:00–12:00、14:00–18:00 按 2 倍；周末低谷，沿用系统默认规则"
		calc.OffPeak = map[string]float64{"input": valuePerMillion(price.InputPrice), "output": valuePerMillion(price.OutputPrice), "cache_write": valuePerMillion(price.CacheWritePrice), "cache_read": valuePerMillion(price.CacheReadPrice)}
		calc.Peak = map[string]float64{"input": calc.OffPeak["input"] * 2, "output": calc.OffPeak["output"] * 2, "cache_write": calc.OffPeak["cache_write"] * 2, "cache_read": calc.OffPeak["cache_read"] * 2}
		price.TimePricing = defaultDeepseekTimePricing()
	}
	if audit != nil {
		audit.Calculation = calc
		final := price.Clone()
		audit.Price = &final
	}
	return price
}

func valuePerMillion(v *float64) float64 {
	if v == nil {
		return 0
	}
	return *v * 1_000_000
}
