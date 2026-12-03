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
	c.Header("Cache-Control", "no-store")
	value, err := h.service.Config(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, value)
}
func (h *PricingSyncHandler) Pause(c *gin.Context) {
	value, err := h.service.Pause(c.Request.Context())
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
	c.Header("Cache-Control", "no-store")
	runs, err := h.service.History(c.Request.Context())
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, runs)
}
func (h *PricingSyncHandler) GetRun(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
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

func (h *PricingSyncHandler) ReferenceModels(c *gin.Context) {
	response.Success(c, h.service.ReferenceModels())
}
func (h *PricingSyncHandler) ListAliases(c *gin.Context) {
	items, err := h.service.ListAliases(c.Request.Context(), c.Query("search"), c.Query("platform"))
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}
func (h *PricingSyncHandler) CreateAlias(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	input := service.PricingSyncAlias{Enabled: true}
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "模型别名格式无效")
		return
	}
	item, err := h.service.CreateAlias(c.Request.Context(), subject.UserID, input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}
func (h *PricingSyncHandler) UpdateAlias(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	var input service.PricingSyncAlias
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "模型别名格式无效")
		return
	}
	input.ID = id
	item, err := h.service.UpdateAlias(c.Request.Context(), input)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, item)
}
func (h *PricingSyncHandler) DeleteAlias(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	if err := h.service.DeleteAlias(c.Request.Context(), id); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"deleted": true})
}
func (h *PricingSyncHandler) ListReviews(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	items, err := h.service.ListReviews(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, items)
}
func (h *PricingSyncHandler) ReviewSuggestion(c *gin.Context) {
	id, ok := parsePositiveIDParam(c, "id")
	if !ok {
		return
	}
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok {
		response.Unauthorized(c, "请先登录")
		return
	}
	var input service.PricingSyncReview
	if err := c.ShouldBindJSON(&input); err != nil {
		response.BadRequest(c, "审核格式无效")
		return
	}
	input.RunID = id
	if err := h.service.ReviewSuggestion(c.Request.Context(), subject.UserID, input); err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, gin.H{"reviewed": true})
}
