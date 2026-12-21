package migrations

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPricingSyncRebuildMigrationResetsHistoricalProtectionOnce(t *testing.T) {
	raw, err := FS.ReadFile("261_pricing_sync_rebuild.sql")
	require.NoError(t, err)
	sql := strings.Join(strings.Fields(string(raw)), " ")
	require.Contains(t, sql, "IF NOT EXISTS (SELECT 1 FROM model_pricing_sync_upgrades WHERE key='enable_existing_auto_pricing') THEN")
	require.Contains(t, sql, "UPDATE channel_model_pricing SET allow_auto_pricing=TRUE,updated_at=NOW() WHERE allow_auto_pricing=FALSE")
	require.Contains(t, sql, "UPDATE channels SET updated_at=NOW() WHERE id IN (SELECT channel_id FROM changed)")
	require.Contains(t, sql, "'previously_protected'")
	require.NotContains(t, sql, "UPDATE model_pricing_sync_config")
	require.Contains(t, sql, "a.credentials->'model_mapping'->>m.key=m.value")
	require.Contains(t, sql, "key='recover_managed_ranges'")
}
