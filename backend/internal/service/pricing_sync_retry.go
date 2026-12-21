package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type PricingSyncValidation struct {
	Rule    string `json:"rule"`
	Passed  bool   `json:"passed"`
	Message string `json:"message"`
}

// These are the model's returned factual claims and limitations, not a
// verified official alias registry or hidden model reasoning.
type PricingSyncAIDecision struct {
	Relationship  string   `json:"relationship"`
	Evidence      []string `json:"evidence"`
	Uncertainties []string `json:"uncertainties"`
}

type PricingSyncMatchAttempt struct {
	Number         int                     `json:"number"`
	Status         string                  `json:"status"`
	StartedAt      time.Time               `json:"started_at"`
	FinishedAt     *time.Time              `json:"finished_at,omitempty"`
	DurationMS     int64                   `json:"duration_ms"`
	HTTPStatus     int                     `json:"http_status,omitempty"`
	RequestID      string                  `json:"request_id,omitempty"`
	Response       string                  `json:"response,omitempty"`
	Usage          json.RawMessage         `json:"usage,omitempty"`
	ReferenceModel string                  `json:"reference_model,omitempty"`
	Reason         string                  `json:"reason"`
	Retryable      bool                    `json:"retryable"`
	Validation     []PricingSyncValidation `json:"validation,omitempty"`
	Decision       *PricingSyncAIDecision  `json:"decision,omitempty"`
}

type pricingSyncRequestError struct {
	message   string
	retryable bool
}

func (e *pricingSyncRequestError) Error() string { return e.message }

type pricingSyncMatchObserver struct {
	save  func(*PricingSyncMatchAudit) error
	check func() error
}

func pricingSyncAIAnswer(content, model string, candidates []string) (string, string, []PricingSyncValidation, bool, error) {
	var answer struct {
		Reference *string `json:"reference_model"`
		Reason    *string `json:"reason"`
	}
	text := strings.TrimSpace(content)
	if strings.HasPrefix(text, "```json") {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "```json"), "```"))
	}
	checks := []PricingSyncValidation{}
	if err := json.Unmarshal([]byte(text), &answer); err != nil || answer.Reference == nil || answer.Reason == nil {
		checks = append(checks, PricingSyncValidation{"json", false, "AI 未返回约定的 JSON 结果"})
		return "", "", checks, true, errors.New("AI 未返回约定的 JSON 结果")
	}
	checks = append(checks, PricingSyncValidation{"json", true, "JSON 格式有效"})
	if *answer.Reference == "" {
		checks = append(checks, PricingSyncValidation{"decision", false, "AI 明确无法确定对应关系，不重试"})
		return "", *answer.Reason, checks, false, errors.New("AI 无法确定对应价格卡：" + *answer.Reason)
	}
	found := false
	for _, n := range candidates {
		if n == *answer.Reference {
			found = true
			break
		}
	}
	checks = append(checks, PricingSyncValidation{"candidate", found, "所选价格卡必须存在于本轮候选列表"})
	if !found {
		return *answer.Reference, *answer.Reason, checks, false, errors.New("AI 选择了候选列表外的价格卡")
	}
	err := pricingSyncValidateAI(model, *answer.Reference)
	message := "厂商、系列及能力档位校验通过；不代表已经人工确认别名关系"
	if err != nil {
		message = err.Error()
	}
	checks = append(checks, PricingSyncValidation{"compatibility", err == nil, message})
	return *answer.Reference, *answer.Reason, checks, false, err
}

func pricingSyncDecision(content string) *PricingSyncAIDecision {
	text := strings.TrimSpace(content)
	if strings.HasPrefix(text, "```json") {
		text = strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(text, "```json"), "```"))
	}
	var decision PricingSyncAIDecision
	if json.Unmarshal([]byte(text), &decision) != nil || (decision.Relationship == "" && len(decision.Evidence) == 0 && len(decision.Uncertainties) == 0) {
		return nil
	}
	return &decision
}

func (s *PricingSyncService) matchWithRetries(ctx context.Context, c PricingSyncConfig, a *PricingSyncMatchAudit, observers ...pricingSyncMatchObserver) error {
	observer := pricingSyncMatchObserver{}
	if len(observers) > 0 {
		observer = observers[0]
	}
	check := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		if observer.check != nil {
			return observer.check()
		}
		return nil
	}
	save := func() error {
		if observer.save != nil {
			return observer.save(a)
		}
		return nil
	}
	fail := func(err error) error {
		a.Status = "failed"
		a.Phase = "failed"
		a.NextRetryAt = nil
		a.Reason = err.Error()
		if len(a.Attempts) > 0 {
			last := &a.Attempts[len(a.Attempts)-1]
			if last.Status == "running" {
				now := time.Now()
				last.Status = "failed"
				last.Reason = err.Error()
				last.FinishedAt = &now
				last.DurationMS = now.Sub(last.StartedAt).Milliseconds()
			}
		}
		return err
	}
	count, interval := c.AIRetryCount, c.AIRetryIntervalSeconds
	if count < 0 || count > 10 {
		return fail(errors.New("AI 重试次数配置无效"))
	}
	if interval == 0 {
		interval = 10
	}
	if interval < 1 || interval > 300 {
		return fail(errors.New("AI 重试间隔配置无效"))
	}
	a.RetryCount, a.RetryIntervalSeconds = count, interval
	for n := 1; n <= count+1; n++ {
		if err := check(); err != nil {
			return fail(err)
		}
		// Revocation and expiry are rechecked before every paid attempt.
		key, err := s.ai.ownedKey(ctx, c.AIOwnerID, c.AIAPIKeyID)
		if err != nil {
			return fail(err)
		}
		a.Status, a.Phase, a.NextRetryAt = "running", "request", nil
		a.Reason = fmt.Sprintf("AI 正在判断，第 %d/%d 次尝试", n, count+1)
		a.Attempts = append(a.Attempts, PricingSyncMatchAttempt{Number: n, Status: "running", StartedAt: time.Now(), Reason: a.Reason})
		if err := save(); err != nil {
			return fail(fmt.Errorf("请求前保存追溯失败，未继续调用：%w", err))
		}
		if err := check(); err != nil {
			return fail(err)
		}
		attempt := &a.Attempts[len(a.Attempts)-1]
		raw, id, httpStatus, callErr := s.ai.requestDetailed(ctx, key, http.MethodPost, "/v1/chat/completions", map[string]any{"model": c.AIModel, "stream": false, "max_tokens": 1600, "messages": []map[string]string{{"role": "user", "content": a.Request}}})
		attempt.HTTPStatus = httpStatus
		attempt.RequestID = strings.ReplaceAll(id, key.Key, "[REDACTED]")
		if callErr == nil {
			content, usage, parseErr := pricingSyncAIText(raw)
			attempt.Usage = usage
			if parseErr != nil && content == "" {
				content = string(raw)
			}
			if len(content) > 12000 {
				content = content[:12000]
				parseErr = errors.New("AI 返回内容超出上限")
			}
			attempt.Response = strings.ReplaceAll(content, key.Key, "[REDACTED]")
			attempt.Decision = pricingSyncDecision(attempt.Response)
			if parseErr != nil {
				callErr = parseErr
				attempt.Retryable = true
			} else {
				var reason string
				attempt.ReferenceModel, reason, attempt.Validation, attempt.Retryable, callErr = pricingSyncAIAnswer(attempt.Response, a.RequestedModel, a.Candidates)
				attempt.Reason = reason
			}
		} else {
			var requestErr *pricingSyncRequestError
			if errors.As(callErr, &requestErr) {
				attempt.Retryable = requestErr.retryable
			}
		}
		now := time.Now()
		attempt.FinishedAt = &now
		attempt.DurationMS = now.Sub(attempt.StartedAt).Milliseconds()
		a.RequestID, a.Response, a.Usage, a.ReferenceModel, a.Validation = attempt.RequestID, attempt.Response, attempt.Usage, attempt.ReferenceModel, attempt.Validation
		a.Decision = attempt.Decision
		if callErr == nil {
			attempt.Status = "suggested"
			a.Reason = "AI 建议待人工审核，未新增或覆盖定价：" + a.ReferenceModel + "；" + attempt.Reason
			a.Status, a.Phase = "pending_review", "pending_review"
			if err := save(); err != nil {
				return fail(fmt.Errorf("保存判断结果失败，未采用价格：%w", err))
			}
			return nil
		}
		attempt.Status, attempt.Reason = "failed", callErr.Error()
		a.Reason = callErr.Error()
		if err := check(); err != nil {
			return fail(err)
		}
		if !attempt.Retryable || n > count {
			callErr = fail(callErr)
			if err := save(); err != nil {
				return fail(err)
			}
			return callErr
		}
		next := time.Now().Add(time.Duration(interval) * time.Second)
		a.Phase, a.NextRetryAt = "retry_wait", &next
		a.Reason = fmt.Sprintf("第 %d 次尝试失败，等待 %d 秒后重试（最多重试 %d 次）", n, interval, count)
		if err := save(); err != nil {
			return fail(err)
		}
		// Poll cancellation without rewriting the run every second.
		for time.Now().Before(next) {
			if err := check(); err != nil {
				return fail(err)
			}
			wait := time.Until(next)
			if wait > time.Second {
				wait = time.Second
			}
			timer := time.NewTimer(wait)
			select {
			case <-ctx.Done():
				timer.Stop()
				return fail(ctx.Err())
			case <-timer.C:
			}
		}
	}
	return fail(errors.New("AI 匹配未完成"))
}
