package admin

import (
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

type PricingSyncHandler struct{ service *service.PricingSyncService }

func NewPricingSyncHandler(service *service.PricingSyncService) *PricingSyncHandler {
	return &PricingSyncHandler{service: service}
}
func (h *PricingSyncHandler) GetConfig(c *gin.Context) {
	value, err := h.service.Config(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, value)
}
func (h *PricingSyncHandler) SaveConfig(c *gin.Context) {
	var input service.PricingSyncConfig
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "同步任务配置格式无效")
		return
	}
	value, err := h.service.SaveConfig(c.Request.Context(), input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, value)
}
func (h *PricingSyncHandler) ListRuns(c *gin.Context) {
	runs, err := h.service.History(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, runs)
}
func (h *PricingSyncHandler) GetRun(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	run, err := h.service.GetRun(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, run)
}
func (h *PricingSyncHandler) Run(c *gin.Context) {
	run, err := h.service.Launch(c.Request.Context(), "manual", false, false)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, run)
}
func (h *PricingSyncHandler) Preview(c *gin.Context) {
	run, err := h.service.Launch(c.Request.Context(), "preview", true, false)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, run)
}
func (h *PricingSyncHandler) Cancel(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.service.Cancel(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"cancel_requested": true})
}
