package admin

import (
	"errors"
	"io"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	middleware "github.com/Wei-Shaw/sub2api/internal/server/middleware"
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
	input := service.DefaultPricingSyncConfig()
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "同步任务配置格式无效")
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "请使用管理员账号登录后保存设置")
		return
	}
	value, err := h.service.SaveConfigForAdmin(c.Request.Context(), input, subject.UserID)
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
	h.launch(c, false)
}
func (h *PricingSyncHandler) Preview(c *gin.Context) {
	h.launch(c, true)
}
func (h *PricingSyncHandler) launch(c *gin.Context, preview bool) {
	var input struct {
		Scope *service.PricingSyncScope `json:"scope"`
	}
	if err := c.ShouldBindJSON(&input); err != nil && !errors.Is(err, io.EOF) {
		response.BadRequest(c, "本次执行范围格式无效")
		return
	}
	trigger := "manual"
	if preview {
		trigger = "preview"
	}
	run, err := h.service.Launch(c.Request.Context(), trigger, preview, false, input.Scope)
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

func (h *PricingSyncHandler) AIKeys(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	if page < 1 {
		page = 1
	}
	items, p, err := h.service.AIKeys(c.Request.Context(), subject.UserID, page, c.Query("search"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"items": items, "page": p.Page, "total": p.Total, "pages": p.Pages})
}
func (h *PricingSyncHandler) AIModels(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	id, _ := strconv.ParseInt(c.Query("key_id"), 10, 64)
	models, err := h.service.AIModels(c.Request.Context(), subject.UserID, id)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, models)
}
func (h *PricingSyncHandler) AITest(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	var in struct {
		KeyID int64  `json:"key_id"`
		Model string `json:"model"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		response.BadRequest(c, "测试参数无效")
		return
	}
	if err := h.service.AITest(c.Request.Context(), subject.UserID, in.KeyID, in.Model); err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	response.Success(c, gin.H{"success": true})
}
