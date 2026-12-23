package repository

import (
	"context"
	"database/sql"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/service"
)

// The retention job persists its cutoff before deleting the old logs. Reading it
// in the same statement keeps coverage and totals on the same database snapshot.
const apiKeyAnalyticsQuery = `
WITH coverage AS (
    SELECT NULLIF(MAX(expired_before), TIMESTAMPTZ '1970-01-01 00:00:00+00') AS retained_from
    FROM usage_group_rollup_state
    WHERE id = 1
), eligible_keys AS (
    SELECT id, user_id, name, group_id
    FROM api_keys
    WHERE user_id = $1 AND deleted_at IS NULL
      AND ($2::bigint IS NULL OR ($2 = 0 AND group_id IS NULL) OR group_id = $2)
      AND ($3::text = '' OR status = $3)
      AND ($4::text = '' OR name ILIKE $4 ESCAPE '!')
), totals AS (
    SELECT k.id, k.name, k.group_id, COALESCE(g.name, '') AS group_name,
           COALESCE(SUM(l.actual_cost), 0) AS actual_cost,
           COALESCE(SUM(l.input_tokens::bigint + l.output_tokens + l.cache_creation_tokens + l.cache_read_tokens), 0) AS total_tokens,
           COUNT(l.api_key_id) AS request_count
    FROM eligible_keys k
    CROSS JOIN coverage c
    LEFT JOIN usage_logs l ON l.api_key_id = k.id AND l.user_id = k.user_id
      AND l.created_at >= GREATEST($5::timestamptz, c.retained_from) AND l.created_at < $6
    LEFT JOIN groups g ON g.id = k.group_id AND g.deleted_at IS NULL
    WHERE c.retained_from IS NULL OR c.retained_from < $6
    GROUP BY k.id, k.name, k.group_id, g.name
)
SELECT t.id, t.name, t.group_id, t.group_name, t.actual_cost, t.total_tokens, t.request_count, c.retained_from
FROM coverage c
LEFT JOIN totals t ON TRUE
ORDER BY t.total_tokens DESC, t.name ASC, t.id ASC`

var apiKeyAnalyticsLikeEscaper = strings.NewReplacer("!", "!!", "%", "!%", "_", "!_")

func (r *usageLogRepository) GetAPIKeyAnalytics(ctx context.Context, userID int64, filters service.APIKeyAnalyticsFilters) (*service.APIKeyAnalytics, error) {
	search := filters.Search
	if search != "" {
		search = "%" + apiKeyAnalyticsLikeEscaper.Replace(search) + "%"
	}
	rows, err := r.sql.QueryContext(ctx, apiKeyAnalyticsQuery, userID, filters.GroupID, filters.Status, search, filters.StartTime, filters.EndTime)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	result := &service.APIKeyAnalytics{Items: []service.APIKeyAnalyticsRow{}, Coverage: "available"}
	for rows.Next() {
		var id, groupID sql.NullInt64
		var name, groupName sql.NullString
		var cost sql.NullFloat64
		var tokens, requests sql.NullInt64
		var retainedFrom sql.NullTime
		if err := rows.Scan(&id, &name, &groupID, &groupName, &cost, &tokens, &requests, &retainedFrom); err != nil {
			return nil, err
		}
		if retainedFrom.Valid && result.RetainedFrom == nil {
			result.RetainedFrom = &retainedFrom.Time
			if !filters.EndTime.After(retainedFrom.Time) {
				result.Coverage = "unavailable"
			} else if filters.StartTime.Before(retainedFrom.Time) {
				result.Coverage = "partial"
			}
		}
		if id.Valid {
			item := service.APIKeyAnalyticsRow{
				APIKeyID: id.Int64, Name: name.String, GroupName: groupName.String,
				ActualCost: cost.Float64, TotalTokens: tokens.Int64, RequestCount: requests.Int64,
			}
			if groupID.Valid {
				item.GroupID = &groupID.Int64
			}
			result.Items = append(result.Items, item)
		}
	}
	return result, rows.Err()
}
