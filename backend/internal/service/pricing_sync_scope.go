package service

import (
	"context"
	"slices"
	"strings"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// PricingSyncScope is a durable, credential-free snapshot of one execution's
// filters. Empty dimensions mean all; different dimensions are intersected.
type PricingSyncScope struct {
	GroupIDs        []int64  `json:"group_ids"`
	Platforms       []string `json:"platforms"`
	AccountTypes    []string `json:"account_types"`
	ConnectionTypes []string `json:"connection_types"`
}

func PricingSyncScopeFromConfig(c PricingSyncConfig) PricingSyncScope {
	return PricingSyncScope{GroupIDs: append([]int64{}, c.GroupIDs...), Platforms: append([]string{}, c.Platforms...), AccountTypes: []string{}, ConnectionTypes: []string{}}
}

func (s *PricingSyncService) validateRunScope(ctx context.Context, scope PricingSyncScope) (PricingSyncScope, error) {
	invalid := func(message string) (PricingSyncScope, error) {
		return scope, infraerrors.BadRequest("INVALID_SYNC_SCOPE", message)
	}
	if len(scope.GroupIDs) > 200 || len(scope.Platforms) > 50 || len(scope.AccountTypes) > 6 || len(scope.ConnectionTypes) > 3 {
		return invalid("本次范围最多选择 200 个分组、50 个平台、6 种认证形式和 3 种连接类型")
	}
	for _, id := range scope.GroupIDs {
		if id <= 0 {
			return invalid("分组编号必须为正整数")
		}
	}
	scope.GroupIDs = normalizeGroupIDList(scope.GroupIDs)
	normalize := func(values []string) []string {
		result := make([]string, len(values))
		for i, value := range values {
			result[i] = strings.ToLower(strings.TrimSpace(value))
		}
		return dedupeAndSortModelIDs(result)
	}
	// Reject empty values before normalization; never broaden malformed filters.
	for _, values := range [][]string{scope.Platforms, scope.AccountTypes, scope.ConnectionTypes} {
		for _, value := range values {
			if strings.TrimSpace(value) == "" {
				return invalid("筛选项不能为空")
			}
		}
	}
	scope.Platforms, scope.AccountTypes, scope.ConnectionTypes = normalize(scope.Platforms), normalize(scope.AccountTypes), normalize(scope.ConnectionTypes)
	for _, kind := range scope.AccountTypes {
		if !slices.Contains([]string{AccountTypeOAuth, AccountTypeSetupToken, AccountTypeAPIKey, AccountTypeUpstream, AccountTypeBedrock, AccountTypeServiceAccount}, kind) {
			return invalid("不支持的认证形式：" + kind)
		}
	}
	for _, kind := range scope.ConnectionTypes {
		if !slices.Contains([]string{"official_oauth", "official_api", "relay_api"}, kind) {
			return invalid("不支持的连接类型：" + kind)
		}
	}
	for _, id := range scope.GroupIDs {
		group, err := s.groups.GetByIDLite(ctx, id)
		if err != nil {
			return scope, err
		}
		if group.Status != StatusActive {
			return invalid("所选分组已停用，请重新选择后执行")
		}
	}
	return scope, nil
}

func pricingSyncAccountScopeReason(account *Account, scope PricingSyncScope) string {
	if len(scope.AccountTypes) > 0 && !slices.Contains(scope.AccountTypes, account.Type) {
		return "未选中该账号的认证形式，本次未获取模型、探活或更新账号范围"
	}
	if len(scope.ConnectionTypes) > 0 && !slices.Contains(scope.ConnectionTypes, pricingSyncConnection(account)) {
		return "未选中该账号的连接类型，本次未获取模型、探活或更新账号范围"
	}
	return ""
}
