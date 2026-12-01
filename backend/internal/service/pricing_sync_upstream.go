package service

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
)

// The legacy discovery endpoint may return one page. A partial list can never
// be used as proof that a model was delisted. Keep this rule specific to sync.
func (s *AccountTestService) FetchPricingSyncSupportedModels(ctx context.Context, a *Account) ([]string, error) {
	result, err := s.fetchUpstreamModelListWithObservation(ctx, a)
	if err != nil {
		return nil, err
	}
	if !pricingSyncModelListComplete(result.Body, len(result.Models)) {
		return nil, errors.New("上游模型列表仍有未获取的分页，不能用于重建定价")
	}
	return result.Models, nil
}

func pricingSyncModelListComplete(body []byte, count int) bool {
	var envelope map[string]json.RawMessage
	if json.Unmarshal(body, &envelope) != nil {
		return true
	} // Native providers may already aggregate all pages.
	var hasMore bool
	_ = json.Unmarshal(envelope["has_more"], &hasMore)
	if hasMore {
		return false
	}
	for _, key := range []string{"next_page_token", "nextPageToken", "next_cursor", "nextCursor", "next_page", "next"} {
		value := strings.TrimSpace(string(envelope[key]))
		if value != "" && value != "null" && value != "false" && value != "0" && value != `""` {
			return false
		}
	}
	var total int
	if json.Unmarshal(envelope["total"], &total) == nil && total > count {
		return false
	}
	return true
}
