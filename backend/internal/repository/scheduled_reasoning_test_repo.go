package repository

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/lib/pq"
)

type scheduledReasoningTestRepository struct {
	db       *sql.DB
	accounts service.AccountRepository
	cache    service.SchedulerCache
}

func NewScheduledReasoningTestRepository(db *sql.DB, accounts service.AccountRepository, cache service.SchedulerCache) service.ScheduledReasoningTestRepository {
	return &scheduledReasoningTestRepository{db: db, accounts: accounts, cache: cache}
}

const scheduledReasoningConfigQuery = `
	SELECT a.id, COALESCE(c.enabled, false), COALESCE(c.manage_scheduling, false), COALESCE(c.model_id, ''),
	       COALESCE(c.reasoning_effort, 'default'), COALESCE(c.locale, ''),
	       COALESCE(c.interval_minutes, 0), c.next_run_at, a.reasoning_test_paused
	FROM accounts a LEFT JOIN account_reasoning_test_configs c ON c.account_id = a.id
	WHERE a.id = $1 AND a.deleted_at IS NULL`

func readScheduledReasoningConfig(row *sql.Row) (*service.ScheduledReasoningTestConfig, error) {
	out := &service.ScheduledReasoningTestConfig{}
	err := row.Scan(&out.AccountID, &out.Enabled, &out.ManageScheduling, &out.ModelID, &out.ReasoningEffort, &out.Locale, &out.IntervalMinutes, &out.NextRunAt, &out.Paused)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, service.ErrAccountNotFound
	}
	return out, err
}

func (r *scheduledReasoningTestRepository) Get(ctx context.Context, id int64) (*service.ScheduledReasoningTestConfig, error) {
	return readScheduledReasoningConfig(r.db.QueryRowContext(ctx, scheduledReasoningConfigQuery, id))
}

func (r *scheduledReasoningTestRepository) EnabledAccounts(ctx context.Context, accountIDs []int64) (map[int64]bool, error) {
	if len(accountIDs) == 0 {
		return nil, nil
	}
	rows, err := r.db.QueryContext(ctx, `
		SELECT account_id FROM account_reasoning_test_configs
		WHERE enabled AND account_id = ANY($1)`, pq.Array(accountIDs))
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	enabled := make(map[int64]bool)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		enabled[id] = true
	}
	return enabled, rows.Err()
}

func (r *scheduledReasoningTestRepository) Save(ctx context.Context, config *service.ScheduledReasoningTestConfig, manageScheduling *bool) (*service.ScheduledReasoningTestConfig, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()
	id := config.AccountID
	var changed bool
	if config.Enabled {
		_, err = tx.ExecContext(ctx, `
			INSERT INTO account_reasoning_test_configs AS c
				(account_id, enabled, model_id, reasoning_effort, locale, interval_minutes, next_run_at, manage_scheduling)
			SELECT id, true, $2, $3, $4, $5, clock_timestamp() + make_interval(mins => $5), COALESCE($6, false)
			FROM accounts WHERE id = $1 AND deleted_at IS NULL
			ON CONFLICT (account_id) DO UPDATE SET
				enabled = true, model_id = EXCLUDED.model_id, reasoning_effort = EXCLUDED.reasoning_effort,
				locale = EXCLUDED.locale, interval_minutes = EXCLUDED.interval_minutes,
				manage_scheduling = COALESCE($6, c.manage_scheduling),
				next_run_at = CASE
					WHEN NOT c.enabled OR (c.model_id, c.reasoning_effort, c.locale, c.interval_minutes)
						IS DISTINCT FROM (EXCLUDED.model_id, EXCLUDED.reasoning_effort, EXCLUDED.locale, EXCLUDED.interval_minutes)
					THEN EXCLUDED.next_run_at ELSE c.next_run_at END,
				revision = c.revision + 1
			WHERE NOT c.enabled OR (c.model_id, c.reasoning_effort, c.locale, c.interval_minutes)
				IS DISTINCT FROM (EXCLUDED.model_id, EXCLUDED.reasoning_effort, EXCLUDED.locale, EXCLUDED.interval_minutes)
				OR c.manage_scheduling IS DISTINCT FROM COALESCE($6, c.manage_scheduling)`,
			id, config.ModelID, config.ReasoningEffort, config.Locale, config.IntervalMinutes, manageScheduling)
	} else {
		_, err = tx.ExecContext(ctx, `UPDATE account_reasoning_test_configs
			SET enabled = false, next_run_at = NULL, manage_scheduling = COALESCE($2, manage_scheduling), revision = revision + 1
			WHERE account_id = $1 AND (enabled OR manage_scheduling IS DISTINCT FROM COALESCE($2, manage_scheduling))`, id, manageScheduling)
		if err == nil {
			changed, err = setReasoningTestPaused(ctx, tx, id, false)
		}
	}
	if err != nil {
		return nil, err
	}
	out, err := readScheduledReasoningConfig(tx.QueryRowContext(ctx, scheduledReasoningConfigQuery, id))
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	if changed {
		r.syncAccount(ctx, id)
	}
	return out, nil
}

func (r *scheduledReasoningTestRepository) History(ctx context.Context, id int64, params pagination.PaginationParams) (service.ScheduledReasoningTestHistory, error) {
	var history service.ScheduledReasoningTestHistory
	// A worker can finish a run between the count and page queries.
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelRepeatableRead, ReadOnly: true})
	if err != nil {
		return history, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := readScheduledReasoningConfig(tx.QueryRowContext(ctx, scheduledReasoningConfigQuery, id)); err != nil {
		return history, err
	}
	err = tx.QueryRowContext(ctx, `
		SELECT (SELECT count(*) FROM account_reasoning_test_runs WHERE account_id = $1),
		       count(*), count(*) FILTER (WHERE status = 'passed'),
		       count(*) FILTER (WHERE status = 'failed'), count(*) FILTER (WHERE status = 'inconclusive')
		FROM (
			SELECT status FROM account_reasoning_test_runs
			WHERE account_id = $1 AND status IN ('passed', 'failed', 'inconclusive')
			ORDER BY started_at DESC, id DESC LIMIT 100
		) recent`, id).Scan(&history.Total, &history.Recent.Total, &history.Recent.Passed, &history.Recent.Failed, &history.Recent.Inconclusive)
	if err != nil {
		return history, err
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT id, scheduled_at, started_at, finished_at, model_id, upstream_model, reasoning_effort,
		       status, reason, email_status, email_sent, email_failed
		FROM account_reasoning_test_runs WHERE account_id = $1
		ORDER BY started_at DESC, id DESC LIMIT $2 OFFSET $3`, id, params.Limit(), params.Offset())
	if err != nil {
		return history, err
	}
	defer func() { _ = rows.Close() }()
	history.Items = make([]service.ScheduledReasoningTestRun, 0)
	for rows.Next() {
		var run service.ScheduledReasoningTestRun
		if err := rows.Scan(&run.ID, &run.ScheduledAt, &run.StartedAt, &run.FinishedAt, &run.ModelID, &run.UpstreamModel,
			&run.ReasoningEffort, &run.Status, &run.Reason, &run.EmailStatus, &run.EmailSent, &run.EmailFailed); err != nil {
			return history, err
		}
		history.Items = append(history.Items, run)
	}
	if err := rows.Err(); err != nil {
		return history, err
	}
	return history, tx.Commit()
}

func (r *scheduledReasoningTestRepository) ExpireRuns(ctx context.Context) error {
	_, err := r.db.ExecContext(ctx, `
		UPDATE account_reasoning_test_runs SET status = 'inconclusive', reason = 'interrupted', finished_at = now()
		WHERE status = 'running' AND deadline_at <= now()`)
	if err != nil {
		return err
	}
	_, err = r.db.ExecContext(ctx, `UPDATE account_reasoning_test_runs SET email_status = 'unknown'
		WHERE email_status = 'pending' AND finished_at < now() - interval '10 minutes'`)
	return err
}

func (r *scheduledReasoningTestRepository) Claim(ctx context.Context, lease time.Duration) (*service.ScheduledReasoningTestRun, error) {
	// Advance to the first future slot in the same statement that records the claim.
	// A worker that exits before completing this run cannot replay the slot.
	var run service.ScheduledReasoningTestRun
	err := r.db.QueryRowContext(ctx, `
		WITH due AS (
			SELECT c.* FROM account_reasoning_test_configs c JOIN accounts a ON a.id = c.account_id
			WHERE c.enabled AND c.next_run_at <= now() AND a.deleted_at IS NULL
			  AND NOT EXISTS (SELECT 1 FROM account_reasoning_test_runs r WHERE r.account_id = c.account_id AND r.status = 'running')
			ORDER BY c.next_run_at, c.account_id LIMIT 1 FOR UPDATE OF c SKIP LOCKED
		), advance AS (
			UPDATE account_reasoning_test_configs c SET next_run_at = due.next_run_at +
				make_interval(mins => due.interval_minutes) *
				(floor(extract(epoch FROM (now() - due.next_run_at)) / (due.interval_minutes * 60::numeric)) + 1)::double precision
			FROM due WHERE c.account_id = due.account_id
			RETURNING due.*
		), started AS (
			INSERT INTO account_reasoning_test_runs
				(account_id, revision, scheduled_at, started_at, deadline_at, model_id, reasoning_effort)
			SELECT account_id, revision, next_run_at, now(), now() + make_interval(secs => $1), model_id, reasoning_effort
			FROM advance RETURNING id, account_id, revision, scheduled_at, started_at, model_id, reasoning_effort
		)
		SELECT s.id, s.account_id, s.revision, s.scheduled_at, s.started_at, s.model_id, s.reasoning_effort, a.locale
		FROM started s JOIN advance a USING (account_id)`, lease.Seconds()).
		Scan(&run.ID, &run.AccountID, &run.Revision, &run.ScheduledAt, &run.StartedAt, &run.ModelID, &run.ReasoningEffort, &run.Locale)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return &run, err
}

func (r *scheduledReasoningTestRepository) Finish(ctx context.Context, run *service.ScheduledReasoningTestRun) (bool, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	var revision int64
	var enabled, manageScheduling bool
	err = tx.QueryRowContext(ctx, `
		SELECT c.revision, c.enabled, c.manage_scheduling FROM account_reasoning_test_configs c JOIN accounts a ON a.id = c.account_id
		WHERE c.account_id = $1 AND a.deleted_at IS NULL FOR UPDATE OF c`, run.AccountID).Scan(&revision, &enabled, &manageScheduling)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	status, reason := run.Status, run.Reason
	if !enabled || revision != run.Revision {
		status, reason = service.ReasoningTestInconclusive, "config_changed"
	}
	mailStatus := ""
	if manageScheduling && status == service.ReasoningTestFailed {
		mailStatus = "pending"
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE account_reasoning_test_runs SET status = $2, reason = $3, upstream_model = $4, finished_at = now(), email_status = $5
		WHERE id = $1 AND status = 'running' AND deadline_at > now()`, run.ID, status, reason, run.UpstreamModel, mailStatus)
	updated, err := changedReasoningTestRows(result, err)
	if err != nil || !updated {
		return false, err
	}
	var changed bool
	if manageScheduling && (status == service.ReasoningTestPassed || status == service.ReasoningTestFailed) {
		changed, err = setReasoningTestPaused(ctx, tx, run.AccountID, status == service.ReasoningTestFailed)
		if err != nil {
			return false, err
		}
	}
	if err := tx.Commit(); err != nil {
		return false, err
	}
	if changed {
		r.syncAccount(ctx, run.AccountID)
	}
	return mailStatus == "pending", nil
}

func setReasoningTestPaused(ctx context.Context, tx *sql.Tx, id int64, paused bool) (bool, error) {
	result, err := tx.ExecContext(ctx, `
		UPDATE accounts SET reasoning_test_paused = $2, updated_at = now()
		WHERE id = $1 AND deleted_at IS NULL AND reasoning_test_paused IS DISTINCT FROM $2`, id, paused)
	changed, err := changedReasoningTestRows(result, err)
	if err != nil || !changed {
		return changed, err
	}
	return true, enqueueSchedulerOutbox(ctx, tx, service.SchedulerOutboxEventAccountChanged, &id, nil, nil)
}

func changedReasoningTestRows(result sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	count, err := result.RowsAffected()
	return count > 0, err
}

func (r *scheduledReasoningTestRepository) syncAccount(ctx context.Context, id int64) {
	if r.cache == nil {
		return
	}
	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Second)
	defer cancel()
	account, err := r.accounts.GetByID(cacheCtx, id)
	if err == nil {
		err = r.cache.SetAccount(cacheCtx, account)
	}
	if err != nil {
		logger.LegacyPrintf("repository.scheduled_reasoning_test", "sync account=%d: %v", id, err)
	}
}

func (r *scheduledReasoningTestRepository) IsCurrent(ctx context.Context, run *service.ScheduledReasoningTestRun) (bool, error) {
	var allowed bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS (
		SELECT 1 FROM account_reasoning_test_configs c JOIN accounts a ON a.id = c.account_id
		JOIN account_reasoning_test_runs r ON r.account_id = c.account_id
		WHERE c.account_id = $1 AND c.enabled AND c.revision = $2 AND a.deleted_at IS NULL
		  AND r.id = $3 AND ((r.status = 'running' AND r.deadline_at > now())
		    OR (c.manage_scheduling AND r.email_status = 'pending'))
	)`, run.AccountID, run.Revision, run.ID).Scan(&allowed)
	return allowed, err
}

func (r *scheduledReasoningTestRepository) RecordEmail(ctx context.Context, id int64, status string, sent, failed int) error {
	_, err := r.db.ExecContext(ctx, `UPDATE account_reasoning_test_runs SET email_status = $2, email_sent = $3, email_failed = $4
		WHERE id = $1 AND email_status IN ('pending', 'unknown')`, id, status, sent, failed)
	return err
}
