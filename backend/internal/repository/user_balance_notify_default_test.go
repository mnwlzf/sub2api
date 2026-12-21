package repository

import (
	"testing"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestApplyUserEntityToServiceCarriesDefaultBalanceNotifyPreference(t *testing.T) {
	dst := &service.User{}
	applyUserEntityToService(dst, &dbent.User{
		BalanceNotifyEnabled:       true,
		BalanceNotifyThresholdType: "fixed",
		TotalRecharged:             12,
	})

	require.True(t, dst.BalanceNotifyEnabled)
	require.Equal(t, "fixed", dst.BalanceNotifyThresholdType)
	require.Equal(t, 12.0, dst.TotalRecharged)
}
