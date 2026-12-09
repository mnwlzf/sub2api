package service

import (
	"context"
	"errors"
	"sort"
	"strings"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

type PricingSyncAlias struct {
	ID             int64     `json:"id"`
	Platform       string    `json:"platform"`
	SourceModel    string    `json:"source_model"`
	ReferenceModel string    `json:"reference_model"`
	Note           string    `json:"note"`
	Enabled        bool      `json:"enabled"`
	CreatedBy      int64     `json:"created_by,omitempty"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	OriginRunID    int64     `json:"origin_run_id,omitempty"`
}

type PricingSyncAliasRepository interface {
	ListPricingSyncAliases(context.Context, string, string) ([]PricingSyncAlias, error)
	GetPricingSyncAlias(context.Context, string, string) (*PricingSyncAlias, error)
	CreatePricingSyncAlias(context.Context, PricingSyncAlias) (*PricingSyncAlias, error)
	UpdatePricingSyncAlias(context.Context, PricingSyncAlias) (*PricingSyncAlias, error)
	DeletePricingSyncAlias(context.Context, int64) error
	ListPricingSyncReviews(context.Context, int64) ([]PricingSyncReview, error)
	ReviewPricingSyncSuggestion(context.Context, PricingSyncReview, *PricingSyncAlias) error
}

type PricingSyncReview struct {
	RunID          int64     `json:"run_id"`
	Platform       string    `json:"platform"`
	SourceModel    string    `json:"source_model"`
	ReferenceModel string    `json:"reference_model"`
	Decision       string    `json:"decision"`
	Note           string    `json:"note"`
	ReviewedBy     int64     `json:"reviewed_by"`
	ReviewedAt     time.Time `json:"reviewed_at"`
}

func (s *PricingSyncService) ReferenceModels() []string {
	names := map[string]bool{}
	for name := range s.pricing.exactPricingSnapshot() {
		names[name] = true
	}
	if s.billing != nil {
		for name := range s.billing.fallbackPrices {
			names[name] = true
		}
	}
	for _, name := range []string{"grok-imagine", "grok-imagine-edit", "grok-imagine-image", "grok-imagine-image-2.0", "grok-imagine-image-quality", "grok-imagine-video", "grok-imagine-video-1.5", "grok-imagine-video-1.5-preview"} {
		names[name] = true
	}
	result := make([]string, 0, len(names))
	for name := range names {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}

func (s *PricingSyncService) validateAlias(alias PricingSyncAlias) (PricingSyncAlias, error) {
	alias, err := validatePricingSyncAlias(alias)
	if err != nil {
		return alias, err
	}
	if len(alias.Platform) > 50 || strings.ContainsAny(alias.Platform, " *?\n\r\t") {
		return alias, infraerrors.BadRequest("INVALID_PRICING_ALIAS", "平台标识无效")
	}
	// Disabled records may retain a removed card so administrators can stop them.
	if !alias.Enabled {
		return alias, nil
	}
	for _, name := range s.ReferenceModels() {
		if name == alias.ReferenceModel {
			return alias, nil
		}
	}
	return alias, infraerrors.BadRequest("INVALID_PRICING_ALIAS", "参考模型已不在系统价格目录中，请重新选择")
}

func (s *PricingSyncService) aliasRepo() (PricingSyncAliasRepository, error) {
	r, ok := s.repo.(PricingSyncAliasRepository)
	if !ok {
		return nil, errors.New("模型别名存储未就绪")
	}
	return r, nil
}

func validatePricingSyncAlias(alias PricingSyncAlias) (PricingSyncAlias, error) {
	alias.Platform = strings.ToLower(strings.TrimSpace(alias.Platform))
	alias.SourceModel = strings.TrimSpace(alias.SourceModel)
	alias.ReferenceModel = strings.TrimSpace(alias.ReferenceModel)
	alias.Note = strings.TrimSpace(alias.Note)
	if alias.SourceModel == "" || alias.ReferenceModel == "" {
		return alias, infraerrors.BadRequest("INVALID_PRICING_ALIAS", "来源模型和参考价格模型不能为空")
	}
	if strings.ContainsAny(alias.SourceModel, "*?\x00\n\r\t") {
		return alias, infraerrors.BadRequest("INVALID_PRICING_ALIAS", "来源模型须为完整名称，不支持通配符或控制字符")
	}
	if len(alias.SourceModel) > 200 || len(alias.ReferenceModel) > 200 || len(alias.Note) > 2000 {
		return alias, infraerrors.BadRequest("INVALID_PRICING_ALIAS", "模型名称最多 200 个字符，备注最多 2000 个字符")
	}
	// 仅大小写不同的两个名字已被参考价匹配视为同一个模型（见 pricingSyncFoldCatalogKey），
	// 这样的别名不会改变任何取价结果。拒绝时说明原因，避免被误读成功能缺失。
	if strings.EqualFold(alias.SourceModel, alias.ReferenceModel) {
		if alias.SourceModel == alias.ReferenceModel {
			return alias, infraerrors.BadRequest("INVALID_PRICING_ALIAS", "来源模型和参考模型不能相同")
		}
		return alias, infraerrors.BadRequest("INVALID_PRICING_ALIAS", "两者仅大小写不同，已按同一个模型计费，无需别名")
	}
	return alias, nil
}

func (s *PricingSyncService) ListAliases(ctx context.Context, search, platform string) ([]PricingSyncAlias, error) {
	r, err := s.aliasRepo()
	if err != nil {
		return nil, err
	}
	return r.ListPricingSyncAliases(ctx, strings.TrimSpace(search), strings.ToLower(strings.TrimSpace(platform)))
}

func (s *PricingSyncService) CreateAlias(ctx context.Context, userID int64, alias PricingSyncAlias) (*PricingSyncAlias, error) {
	r, err := s.aliasRepo()
	if err != nil {
		return nil, err
	}
	alias, err = s.validateAlias(alias)
	if err != nil {
		return nil, err
	}
	alias.CreatedBy = userID
	alias.OriginRunID = 0 // Provenance is only set by the review endpoint.
	return r.CreatePricingSyncAlias(ctx, alias)
}

func (s *PricingSyncService) UpdateAlias(ctx context.Context, alias PricingSyncAlias) (*PricingSyncAlias, error) {
	r, err := s.aliasRepo()
	if err != nil {
		return nil, err
	}
	if alias.ID <= 0 {
		return nil, infraerrors.BadRequest("INVALID_PRICING_ALIAS", "别名编号无效")
	}
	alias, err = s.validateAlias(alias)
	if err != nil {
		return nil, err
	}
	return r.UpdatePricingSyncAlias(ctx, alias)
}

func (s *PricingSyncService) DeleteAlias(ctx context.Context, id int64) error {
	r, err := s.aliasRepo()
	if err != nil {
		return err
	}
	if id <= 0 {
		return infraerrors.BadRequest("INVALID_PRICING_ALIAS", "别名编号无效")
	}
	return r.DeletePricingSyncAlias(ctx, id)
}

func (s *PricingSyncService) pricingSyncAliases(ctx context.Context) (map[string]PricingSyncAlias, error) {
	r, ok := s.repo.(PricingSyncAliasRepository)
	if !ok {
		return map[string]PricingSyncAlias{}, nil
	}
	items, err := r.ListPricingSyncAliases(ctx, "", "")
	if err != nil {
		return nil, err
	}
	result := make(map[string]PricingSyncAlias, len(items))
	for _, item := range items {
		if !item.Enabled {
			continue
		}
		result[strings.ToLower(item.Platform)+"\x00"+strings.ToLower(item.SourceModel)] = item
	}
	return result, nil
}

func (s *PricingSyncService) ListReviews(ctx context.Context, runID int64) ([]PricingSyncReview, error) {
	r, err := s.aliasRepo()
	if err != nil {
		return nil, err
	}
	return r.ListPricingSyncReviews(ctx, runID)
}

func (s *PricingSyncService) ReviewSuggestion(ctx context.Context, userID int64, input PricingSyncReview) error {
	r, err := s.aliasRepo()
	if err != nil {
		return err
	}
	input.Platform = strings.ToLower(strings.TrimSpace(input.Platform))
	input.SourceModel = strings.TrimSpace(input.SourceModel)
	if input.Decision != "approved" && input.Decision != "rejected" {
		return infraerrors.BadRequest("INVALID_PRICING_REVIEW", "请选择同意或不采用")
	}
	run, err := s.repo.GetRun(ctx, input.RunID)
	if err != nil {
		return err
	}
	if run == nil {
		return infraerrors.NotFound("PRICING_SYNC_RUN_NOT_FOUND", "执行记录不存在")
	}
	if run.Status == "running" {
		return infraerrors.BadRequest("RUN_STILL_RUNNING", "请等待本轮执行结束后审核")
	}
	var found bool
	for _, detail := range run.Details {
		matches := func(audit *PricingSyncMatchAudit) bool {
			if audit == nil || audit.Method != "ai" || audit.Status == "running" || audit.RequestedModel != input.SourceModel {
				return false
			}
			platform := audit.Platform
			if platform == "" {
				platform = detail.Platform
			}
			return platform == input.Platform
		}
		if matches(detail.Match) {
			found = true
		}
		for _, model := range detail.Models {
			if matches(model.Match) {
				found = true
			}
		}
	}
	if !found {
		return infraerrors.BadRequest("INVALID_PRICING_REVIEW", "未找到对应的 AI 判断记录，请刷新后重试")
	}
	input.Note = strings.TrimSpace(input.Note)
	if len(input.Note) > 2000 {
		return infraerrors.BadRequest("INVALID_PRICING_REVIEW", "备注最多 2000 个字符")
	}
	input.ReviewedBy = userID
	var alias *PricingSyncAlias
	if input.Decision == "approved" {
		value, err := s.validateAlias(PricingSyncAlias{Platform: input.Platform, SourceModel: input.SourceModel, ReferenceModel: input.ReferenceModel, Note: input.Note, Enabled: true, CreatedBy: userID, OriginRunID: input.RunID})
		if err != nil {
			return err
		}
		alias = &value
	} else {
		input.ReferenceModel = ""
	}
	return r.ReviewPricingSyncSuggestion(ctx, input, alias)
}
