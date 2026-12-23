//go:build integration

package repository

import (
	"context"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/stretchr/testify/require"
)

func TestAPIKeyAnalyticsCurrentGroupsAndCoverage(t *testing.T) {
	ctx := context.Background()
	tx := testTx(t)
	_, err := tx.ExecContext(ctx, `
		CREATE TEMP TABLE api_keys (id bigint, user_id bigint, name text, group_id bigint, status text, deleted_at timestamptz);
		CREATE TEMP TABLE groups (id bigint, name text, deleted_at timestamptz);
		CREATE TEMP TABLE usage_group_rollup_state (id bigint, expired_before timestamptz);
		CREATE TEMP TABLE usage_logs (api_key_id bigint, user_id bigint, group_id bigint, created_at timestamptz,
		    input_tokens int, output_tokens int, cache_creation_tokens int, cache_read_tokens int, actual_cost numeric);
		INSERT INTO groups VALUES (3, 'Old', NULL), (5, 'Current', NULL);
		INSERT INTO usage_group_rollup_state VALUES (1, '2026-10-01T00:00:00Z');
		INSERT INTO api_keys VALUES
		    (1, 2, 'Tea%_', 5, 'active', NULL), (2, 2, 'Tea%_', 3, 'inactive', NULL),
		    (3, 2, 'TeaX3', NULL, 'expired', NULL), (4, 9, 'Tea%_', 5, 'active', NULL),
		    (5, 2, 'Tea%_', 5, 'active', '2026-10-05T00:00:00Z');
		INSERT INTO usage_logs VALUES
		    (1, 2, 3, '2026-10-01T00:00:00Z', 2000000000, 2000000000, 2, 3, 3.50),
		    (1, 2, 3, '2026-10-05T00:00:00Z', 0, 0, 0, 0, 0.00),
		    (2, 2, 3, '2026-10-10T03:00:00Z', 1, 2, 3, 4, 0.01),
		    (1, 2, 3, '2026-09-22T00:00:00Z', 100, 100, 100, 100, 90),
		    (1, 2, 3, '2026-10-11T00:00:00Z', 100, 100, 100, 100, 90),
		    (1, 9, 3, '2026-10-10T00:00:00Z', 100, 100, 100, 100, 90),
		    (4, 9, 5, '2026-10-10T00:00:00Z', 100, 100, 100, 100, 90),
		    (5, 2, 5, '2026-10-10T00:00:00Z', 100, 100, 100, 100, 90);
	`)
	require.NoError(t, err)
	repo := newUsageLogRepositoryWithSQL(nil, tx)
	filters := service.APIKeyAnalyticsFilters{
		StartTime: time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC),
		EndTime:   time.Date(2026, 10, 11, 0, 0, 0, 0, time.UTC),
	}
	all, err := repo.GetAPIKeyAnalytics(ctx, 2, filters)
	require.NoError(t, err)
	require.Equal(t, "partial", all.Coverage)
	require.Len(t, all.Items, 3)
	require.Equal(t, "Current", all.Items[0].GroupName)
	require.Equal(t, int64(4000000005), all.Items[0].TotalTokens)
	require.Equal(t, 3.5, all.Items[0].ActualCost)
	require.Equal(t, int64(2), all.Items[0].RequestCount)
	require.Equal(t, int64(10), all.Items[1].TotalTokens)
	require.Equal(t, int64(1), all.Items[1].RequestCount)
	require.Zero(t, all.Items[2].TotalTokens)
	require.Zero(t, all.Items[2].RequestCount)

	filters.Search = "tea%_"
	filtered, err := repo.GetAPIKeyAnalytics(ctx, 2, filters)
	require.NoError(t, err)
	require.Len(t, filtered.Items, 2)

	group := int64(5)
	filters.GroupID, filters.Status = &group, "active"
	filtered, err = repo.GetAPIKeyAnalytics(ctx, 2, filters)
	require.NoError(t, err)
	require.Len(t, filtered.Items, 1)
	require.Equal(t, int64(1), filtered.Items[0].APIKeyID)

	group = 0
	filters.Search, filters.Status = "", "expired"
	filtered, err = repo.GetAPIKeyAnalytics(ctx, 2, filters)
	require.NoError(t, err)
	require.Len(t, filtered.Items, 1)
	require.Nil(t, filtered.Items[0].GroupID)

	filters.EndTime = *all.RetainedFrom
	expired, err := repo.GetAPIKeyAnalytics(ctx, 2, filters)
	require.NoError(t, err)
	require.Equal(t, "unavailable", expired.Coverage)
	require.Empty(t, expired.Items)
}
