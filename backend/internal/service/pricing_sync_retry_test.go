//go:build unit

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestPricingSyncRetryDefaults(t *testing.T) {
	c := DefaultPricingSyncConfig()
	require.Equal(t, 3, c.AIRetryCount)
	require.Equal(t, 10, c.AIRetryIntervalSeconds)
	// Stored configs from older versions inherit the new defaults.
	require.NoError(t, json.Unmarshal([]byte(`{"enabled":false}`), &c))
	require.Equal(t, 3, c.AIRetryCount)
}

func TestPricingSyncRetryRejectsInvalidConfiguration(t *testing.T) {
	for _, pair := range [][2]int{{-1, 10}, {11, 10}, {3, -1}, {3, 301}} {
		s, c, _, _ := pricingSyncAITestSetup(t, `{}`)
		c.AIRetryCount, c.AIRetryIntervalSeconds = pair[0], pair[1]
		_, err := s.SaveConfig(context.Background(), c)
		require.Error(t, err)
	}
}

func TestPricingSyncRetryDistinguishesInvalidJSONFromExplicitAbstention(t *testing.T) {
	for _, content := range []string{`null`, `{}`, `{"reason":"missing selection"}`, `{"reference_model":"deepseek-flash"}`} {
		_, _, checks, retryable, err := pricingSyncAIAnswer(content, "deepseek-v4.1-flash", []string{"deepseek-flash"})
		require.Error(t, err)
		require.True(t, retryable)
		require.False(t, checks[0].Passed)
	}
	_, _, _, retryable, err := pricingSyncAIAnswer(`{"reference_model":"","reason":"uncertain"}`, "deepseek-v4.1-flash", []string{"deepseek-flash"})
	require.Error(t, err)
	require.False(t, retryable)
}

func TestPricingSyncRetryKeepsDecisionSummaryAndRedactsAllAttemptText(t *testing.T) {
	s, c, _, _ := pricingSyncAITestSetup(t, `{"reference_model":"deepseek-flash","reason":"secret-do-not-record","relationship":"Flash alias","evidence":["secret-do-not-record"],"uncertainties":["unverified"]}`)
	_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
	require.ErrorContains(t, err, "待人工审核")
	require.NotNil(t, a.Decision)
	require.Equal(t, "Flash alias", a.Decision.Relationship)
	require.Equal(t, []string{"unverified"}, a.Attempts[0].Decision.Uncertainties)
	raw, err := json.Marshal(a)
	require.NoError(t, err)
	require.NotContains(t, string(raw), "secret-do-not-record")
	require.Contains(t, string(raw), "[REDACTED]")
}

func TestPricingSyncRetryRechecksRevokedKeyBeforeNextAttempt(t *testing.T) {
	s, c, calls, keys := pricingSyncAITestSetup(t, `not-json`)
	c.AIRetryCount, c.AIRetryIntervalSeconds = 3, 1
	_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil, pricingSyncMatchObserver{save: func(a *PricingSyncMatchAudit) error {
		if a.Phase == "retry_wait" {
			keys.key.Status = "disabled"
		}
		return nil
	}})
	require.Error(t, err)
	require.Equal(t, 1, *calls)
	require.Len(t, a.Attempts, 1)
	require.Nil(t, a.Price)
}

func TestPricingSyncRetryRecoversWithCompleteAttemptHistory(t *testing.T) {
	s, c, _, _ := pricingSyncAITestSetup(t, `{}`)
	c.AIRetryCount, c.AIRetryIntervalSeconds = 3, 1
	calls := 0
	times := []time.Time{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		times = append(times, time.Now())
		w.Header().Set("x-request-id", fmt.Sprintf("attempt-%d", calls))
		if calls == 1 {
			w.WriteHeader(503)
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"reference_model\":\"deepseek-flash\",\"reason\":\"Flash alias\"}"}}],"usage":{"total_tokens":17}}`))
	}))
	defer server.Close()
	s.ai.endpoint = server.URL
	states := []string{}
	_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil, pricingSyncMatchObserver{save: func(a *PricingSyncMatchAudit) error { states = append(states, a.Phase); return nil }})
	require.ErrorContains(t, err, "待人工审核")
	require.Equal(t, 2, calls)
	require.GreaterOrEqual(t, times[1].Sub(times[0]), time.Second)
	require.Equal(t, "pending_review", a.Phase)
	require.Contains(t, states, "retry_wait")
	require.Len(t, a.Attempts, 2)
	require.Equal(t, 503, a.Attempts[0].HTTPStatus)
	require.True(t, a.Attempts[0].Retryable)
	require.Equal(t, "attempt-1", a.Attempts[0].RequestID)
	require.Equal(t, "suggested", a.Attempts[1].Status)
	require.Equal(t, "attempt-2", a.Attempts[1].RequestID)
	require.Len(t, a.Attempts[1].Validation, 3)
	require.JSONEq(t, `{"total_tokens":17}`, string(a.Attempts[1].Usage))
	require.Nil(t, a.NextRetryAt)
	require.Nil(t, a.Price)
}

func TestPricingSyncRetryStopsAtConfiguredLimit(t *testing.T) {
	s, c, _, _ := pricingSyncAITestSetup(t, `{}`)
	c.AIRetryCount, c.AIRetryIntervalSeconds = 1, 1
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(429) }))
	defer server.Close()
	s.ai.endpoint = server.URL
	_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
	require.Error(t, err)
	require.Equal(t, 2, calls)
	require.Len(t, a.Attempts, 2)
	require.Equal(t, "failed", a.Status)
	require.Nil(t, a.Price)
	require.Nil(t, a.NextRetryAt)
}

func TestPricingSyncRetryAbstentionAndInvalidTierNeverRepeat(t *testing.T) {
	for _, answer := range []string{`{"reference_model":"","reason":"uncertain"}`, `{"reference_model":"deepseek-v4-pro","reason":"guess"}`} {
		s, c, calls, _ := pricingSyncAITestSetup(t, answer)
		c.AIRetryCount = 3
		_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
		require.Error(t, err)
		require.Equal(t, 1, *calls)
		require.Len(t, a.Attempts, 1)
		require.False(t, a.Attempts[0].Retryable)
	}
}

func TestPricingSyncRetryCancellationStopsWaiting(t *testing.T) {
	s, c, _, _ := pricingSyncAITestSetup(t, `not-json`)
	c.AIRetryCount, c.AIRetryIntervalSeconds = 3, 10
	stopped := false
	start := time.Now()
	_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil, pricingSyncMatchObserver{save: func(a *PricingSyncMatchAudit) error {
		if a.Phase == "retry_wait" {
			stopped = true
		}
		return nil
	}, check: func() error {
		if stopped {
			return context.Canceled
		}
		return nil
	}})
	require.ErrorIs(t, err, context.Canceled)
	require.Less(t, time.Since(start), 2*time.Second)
	require.Len(t, a.Attempts, 1)
	require.Nil(t, a.NextRetryAt)
}

func TestPricingSyncRetryPersistenceFailurePreventsPaidCall(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{}`)
	_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil, pricingSyncMatchObserver{save: func(*PricingSyncMatchAudit) error { return errors.New("write failure") }})
	require.Error(t, err)
	require.Zero(t, *calls)
	require.Nil(t, a.Price)
}

func TestPricingSyncRetryRejectsPermanentHTTPFailures(t *testing.T) {
	for _, code := range []int{400, 401, 403, 404} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			s, c, _, _ := pricingSyncAITestSetup(t, `{}`)
			c.AIRetryCount = 3
			calls := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { calls++; w.WriteHeader(code) }))
			defer server.Close()
			s.ai.endpoint = server.URL
			_, _, a, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4.1-flash", "deepseek-v4.1-flash", s.pricing.exactPricingSnapshot(), "hash", map[string]*PricingSyncMatchAudit{}, nil)
			require.Error(t, err)
			require.Equal(t, 1, calls)
			require.Equal(t, code, a.Attempts[0].HTTPStatus)
		})
	}
}
