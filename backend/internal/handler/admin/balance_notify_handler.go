package admin

import (
	"errors"
	"strconv"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// BalanceNotifyHandler exposes the administrator-visible balance-reminder
// delivery ledger. It is read-only.
type BalanceNotifyHandler struct {
	balanceNotifyService *service.BalanceNotifyService
}

func NewBalanceNotifyHandler(balanceNotifyService *service.BalanceNotifyService) *BalanceNotifyHandler {
	return &BalanceNotifyHandler{balanceNotifyService: balanceNotifyService}
}

func (h *BalanceNotifyHandler) List(c *gin.Context) {
	page, pageSize := response.ParsePagination(c)
	if pageSize > 200 {
		pageSize = 200
	}
	status := strings.TrimSpace(c.Query("status"))
	if status != "" && status != service.BalanceNotifyStatusSent && status != service.BalanceNotifyStatusFailed {
		response.BadRequest(c, "Invalid status")
		return
	}
	trigger := strings.TrimSpace(c.Query("trigger_source"))
	if trigger != "" && trigger != service.BalanceNotifyTriggerUsage && trigger != service.BalanceNotifyTriggerScheduled {
		response.BadRequest(c, "Invalid trigger_source")
		return
	}
	items, total, err := h.balanceNotifyService.ListBalanceNotifyEmails(c.Request.Context(), service.BalanceNotifyEmailFilter{
		Page:          page,
		PageSize:      pageSize,
		Query:         strings.TrimSpace(c.Query("q")),
		Status:        status,
		TriggerSource: trigger,
	})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Paginated(c, items, total, page, pageSize)
}

func (h *BalanceNotifyHandler) Get(c *gin.Context) {
	id, err := strconv.ParseInt(strings.TrimSpace(c.Param("id")), 10, 64)
	if err != nil || id <= 0 {
		response.BadRequest(c, "Invalid balance notification email id")
		return
	}
	item, err := h.balanceNotifyService.GetBalanceNotifyEmail(c.Request.Context(), id)
	if err != nil {
		if errors.Is(err, service.ErrBalanceNotifyEmailNotFound) {
			response.NotFound(c, "Balance notification email record not found")
			return
		}
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}
