package admin

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type balanceNotifyHandlerStore struct {
	service.BalanceNotifyStore
	items  []service.BalanceNotifyEmailLog
	filter service.BalanceNotifyEmailFilter
}

func (s *balanceNotifyHandlerStore) ListBalanceNotifyEmailLogs(_ context.Context, filter service.BalanceNotifyEmailFilter) ([]service.BalanceNotifyEmailLog, int64, error) {
	s.filter = filter
	return s.items, int64(len(s.items)), nil
}

func (s *balanceNotifyHandlerStore) GetBalanceNotifyEmailLog(context.Context, int64) (*service.BalanceNotifyEmailLog, error) {
	return nil, service.ErrBalanceNotifyEmailNotFound
}

func newBalanceNotifyHandlerForTest() (*BalanceNotifyHandler, *balanceNotifyHandlerStore) {
	svc := &service.BalanceNotifyService{}
	store := &balanceNotifyHandlerStore{items: []service.BalanceNotifyEmailLog{{
		ID: 1, Username: "Alice", RecipientEmail: "alice@example.com",
		Balance: 2, Threshold: 10, Status: service.BalanceNotifyStatusSent,
		TriggerSource: service.BalanceNotifyTriggerScheduled, Subject: "Low balance",
	}}}
	svc.SetBalanceNotifyStore(store)
	return NewBalanceNotifyHandler(svc), store
}

func TestBalanceNotifyHandlerListReturnsMonitoringFields(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, store := newBalanceNotifyHandlerForTest()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet,
		"/api/v1/admin/balance-notify/logs?page=2&page_size=10&q=alice&status=sent&trigger_source=scheduled", nil)

	handler.List(c)

	require.Equal(t, http.StatusOK, recorder.Code)
	require.Equal(t, 2, store.filter.Page)
	require.Equal(t, 10, store.filter.PageSize)
	require.Equal(t, "alice", store.filter.Query)
	require.Equal(t, "sent", store.filter.Status)
	require.Equal(t, "scheduled", store.filter.TriggerSource)
	var body struct {
		Data struct {
			Items []map[string]any `json:"items"`
			Total int              `json:"total"`
		} `json:"data"`
	}
	require.NoError(t, json.Unmarshal(recorder.Body.Bytes(), &body))
	require.Equal(t, 1, body.Data.Total)
	require.Len(t, body.Data.Items, 1)
	require.Equal(t, "Alice", body.Data.Items[0]["username"])
	require.Equal(t, "alice@example.com", body.Data.Items[0]["recipient_email"])
	require.Contains(t, body.Data.Items[0], "balance")
	require.Contains(t, body.Data.Items[0], "threshold")
	require.Contains(t, body.Data.Items[0], "subject")
	require.NotContains(t, body.Data.Items[0], "body")
}

func TestBalanceNotifyHandlerRejectsInvalidFilter(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, _ := newBalanceNotifyHandlerForTest()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet,
		"/api/v1/admin/balance-notify/logs?status=unknown", nil)

	handler.List(c)

	require.Equal(t, http.StatusBadRequest, recorder.Code)
}

func TestBalanceNotifyHandlerGetNotFound(t *testing.T) {
	gin.SetMode(gin.TestMode)
	handler, _ := newBalanceNotifyHandlerForTest()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/v1/admin/balance-notify/logs/99", nil)
	c.Params = gin.Params{{Key: "id", Value: "99"}}

	handler.Get(c)

	require.Equal(t, http.StatusNotFound, recorder.Code)
}
