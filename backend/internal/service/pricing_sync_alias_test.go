//go:build unit

package service

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type pricingAliasTestRepo struct {
	*pricingSyncTestRepo
	PricingSyncAliasRepository
	aliases []PricingSyncAlias
	reviews []PricingSyncReview
	err     error
}

func (r *pricingAliasTestRepo) ListPricingSyncAliases(context.Context, string, string) ([]PricingSyncAlias, error) {
	return r.aliases, r.err
}
func (r *pricingAliasTestRepo) GetRun(context.Context, int64) (*PricingSyncRun, error) {
	return &r.last, nil
}
func (r *pricingAliasTestRepo) CreatePricingSyncAlias(_ context.Context, value PricingSyncAlias) (*PricingSyncAlias, error) {
	r.aliases = append(r.aliases, value)
	return &value, nil
}
func (r *pricingAliasTestRepo) ReviewPricingSyncSuggestion(_ context.Context, value PricingSyncReview, alias *PricingSyncAlias) error {
	r.reviews = append(r.reviews, value)
	if alias != nil {
		r.aliases = append(r.aliases, *alias)
	}
	return nil
}

func TestPricingSyncAliasPrecedenceAndSnapshots(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{}`)
	model := "deepseek-v4.1-flash-1017"
	aliases := map[string]PricingSyncAlias{
		"\x00" + model:                           {ID: 1, SourceModel: model, ReferenceModel: "deepseek-v4-pro", Enabled: true},
		PlatformDeepseek + "\x00" + model:        {ID: 2, Platform: PlatformDeepseek, SourceModel: model, ReferenceModel: "deepseek-flash", Enabled: true, Note: "manually confirmed"},
		PlatformDeepseek + "\x00deepseek-v4-pro": {ID: 3, ReferenceModel: "deepseek-flash", Enabled: true},
	}
	price, _, audit, err := s.matchReference(context.Background(), c, PlatformDeepseek, "public-flash", model, s.pricing.exactPricingSnapshot(), "snapshot", map[string]*PricingSyncMatchAudit{}, aliases)
	require.NoError(t, err)
	require.Equal(t, "alias", audit.Method)
	require.Equal(t, int64(2), audit.Alias.ID)
	require.Equal(t, []string{"public-flash"}, price.Models)
	require.Equal(t, 1.5e-7, *price.InputPrice)
	require.Zero(t, *calls)
	delete(aliases, PlatformDeepseek+"\x00"+model)
	require.Equal(t, int64(2), audit.Alias.ID)
	_, _, common, err := s.matchReference(context.Background(), c, PlatformDeepseek, model, model, s.pricing.exactPricingSnapshot(), "snapshot", map[string]*PricingSyncMatchAudit{}, aliases)
	require.NoError(t, err)
	require.Equal(t, int64(1), common.Alias.ID)
	_, _, exact, err := s.matchReference(context.Background(), c, PlatformDeepseek, "deepseek-v4-pro", "deepseek-v4-pro", s.pricing.exactPricingSnapshot(), "snapshot", map[string]*PricingSyncMatchAudit{}, aliases)
	require.NoError(t, err)
	require.Equal(t, "exact", exact.Method)
}

func TestPricingSyncAliasMissingTargetFailsClosedWithoutAI(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{}`)
	model := "deepseek-variant"
	_, _, audit, err := s.matchReference(context.Background(), c, PlatformDeepseek, model, model, s.pricing.exactPricingSnapshot(), "snapshot", map[string]*PricingSyncMatchAudit{}, map[string]PricingSyncAlias{"\x00" + model: {SourceModel: model, ReferenceModel: "removed-reference", Enabled: true}})
	require.ErrorContains(t, err, "已不在目录")
	require.Equal(t, "failed", audit.Status)
	require.Nil(t, audit.Price)
	require.Zero(t, *calls)
}

func TestPricingSyncAliasValidationAndTrustedCreator(t *testing.T) {
	s, base, _ := pricingSyncTestSetup(t)
	repo := &pricingAliasTestRepo{pricingSyncTestRepo: base}
	s.repo = repo
	for _, alias := range []PricingSyncAlias{{SourceModel: "test-official", ReferenceModel: "test-official", Enabled: true}, {SourceModel: "variant-*", ReferenceModel: "test-official", Enabled: true}, {SourceModel: "variant", ReferenceModel: "invented-price", Enabled: true}} {
		_, err := s.CreateAlias(context.Background(), 7, alias)
		require.Error(t, err)
	}
	_, err := s.CreateAlias(context.Background(), 7, PricingSyncAlias{Platform: " OPENAI ", SourceModel: "variant", ReferenceModel: "test-official", Enabled: true, CreatedBy: 99, OriginRunID: 123})
	require.NoError(t, err)
	require.Len(t, repo.aliases, 1)
	require.Equal(t, int64(7), repo.aliases[0].CreatedBy)
	require.Zero(t, repo.aliases[0].OriginRunID)
	require.Equal(t, "openai", repo.aliases[0].Platform)
}

func TestPricingSyncReviewCreatesAliasOnlyForRecordedSuggestion(t *testing.T) {
	s, base, _ := pricingSyncTestSetup(t)
	repo := &pricingAliasTestRepo{pricingSyncTestRepo: base}
	s.repo = repo
	repo.last = PricingSyncRun{ID: 5, Status: "completed_with_warnings", Details: []PricingSyncDetail{{Kind: "model", Platform: PlatformOpenAI, Match: &PricingSyncMatchAudit{Method: "ai", Status: "pending_review", RequestedModel: "variant", ReferenceModel: "test-official"}}}}
	input := PricingSyncReview{RunID: 5, Platform: PlatformOpenAI, SourceModel: "variant", ReferenceModel: "test-official", Decision: "approved", ReviewedBy: 99}
	require.NoError(t, s.ReviewSuggestion(context.Background(), 7, input))
	require.Len(t, repo.aliases, 1)
	require.Equal(t, int64(7), repo.reviews[0].ReviewedBy)
	require.Equal(t, int64(5), repo.aliases[0].OriginRunID)
	require.Zero(t, repo.applies)
	require.Equal(t, "pending_review", repo.last.Details[0].Match.Status)
	input.SourceModel = "not-recorded"
	require.Error(t, s.ReviewSuggestion(context.Background(), 7, input))
	input.SourceModel = "variant"
	input.ReferenceModel = "invented-price"
	require.Error(t, s.ReviewSuggestion(context.Background(), 7, input))
	input.Decision = "rejected"
	require.NoError(t, s.ReviewSuggestion(context.Background(), 7, input))
	require.Len(t, repo.aliases, 1)
	require.Empty(t, repo.reviews[1].ReferenceModel)
	repo.last.Status = "running"
	require.Error(t, s.ReviewSuggestion(context.Background(), 7, input))
}

func TestPricingSyncAIWorkflowNeverPublishesSuggestion(t *testing.T) {
	s, c, calls, _ := pricingSyncAITestSetup(t, `{"reference_model":"deepseek-flash","reason":"Flash variant"}`)
	base := s.repo.(*pricingSyncTestRepo)
	repo := &pricingAliasTestRepo{pricingSyncTestRepo: base}
	s.repo = repo
	s.fetcher.(*pricingSyncTestFetcher).ids[1] = []string{"deepseek-v4.1-flash-1017"}
	runPricingSyncTest(s, false, c)
	require.Equal(t, 1, *calls)
	require.Zero(t, repo.applies)
	require.Empty(t, repo.aliases)
	require.Empty(t, repo.channels.channels)
	var suggestion *PricingSyncMatchAudit
	for _, detail := range repo.last.Details {
		if detail.Match != nil && detail.Match.Method == "ai" {
			suggestion = detail.Match
		}
	}
	require.NotNil(t, suggestion)
	require.Equal(t, "pending_review", suggestion.Status)
	require.Nil(t, suggestion.Price)
	repo.err = errors.New("database unavailable")
	runPricingSyncTest(s, false, c)
	require.Equal(t, "failed", repo.last.Status)
	require.Equal(t, 1, *calls)
}
