//go:build unit

package repository

import (
	"context"
	"database/sql"
	"io/fs"
	"net/url"
	"os"
	"sync"
	"testing"
	"testing/fstest"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

type reasoningPauseTestCache struct {
	service.SchedulerCache
	account *service.Account
}

func (c *reasoningPauseTestCache) SetAccount(_ context.Context, account *service.Account) error {
	c.account = account
	return nil
}

func TestScheduledReasoningPostgresUpgradeAndLifecycle(t *testing.T) {
	dsn := os.Getenv("SUB2API_REASONING_TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("set SUB2API_REASONING_TEST_POSTGRES_DSN to a local PostgreSQL instance")
	}
	urlDSN, err := url.Parse(dsn)
	require.NoError(t, err)
	require.Contains(t, []string{"localhost", "127.0.0.1", "::1"}, urlDSN.Hostname())
	root, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer func() { _ = root.Close() }()
	name := "scheduled_reasoning_" + uuid.NewString()
	_, err = root.Exec("CREATE DATABASE " + pq.QuoteIdentifier(name))
	require.NoError(t, err)
	defer func() {
		if _, err := root.Exec("DROP DATABASE " + pq.QuoteIdentifier(name)); err != nil {
			t.Errorf("drop temporary database: %v", err)
		}
	}()
	urlDSN.Path = "/" + name
	db, err := sql.Open("postgres", urlDSN.String())
	require.NoError(t, err)
	defer func() { _ = db.Close() }()
	peerDB, err := sql.Open("postgres", urlDSN.String())
	require.NoError(t, err)
	defer func() { _ = peerDB.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()

	const migration = "256_account_reasoning_test_manage_scheduling.sql"
	prior := fstest.MapFS{}
	names, err := fs.Glob(migrations.FS, "*.sql")
	require.NoError(t, err)
	for _, filename := range names {
		if filename == migration {
			continue
		}
		content, err := fs.ReadFile(migrations.FS, filename)
		require.NoError(t, err)
		prior[filename] = &fstest.MapFile{Data: content}
	}
	require.NoError(t, applyMigrationsFS(ctx, db, prior))
	createAccount := func(name string) int64 {
		t.Helper()
		var id int64
		require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO accounts (name, platform, type, status, schedulable, created_at, updated_at)
			VALUES ($1, 'openai', 'apikey', 'active', true, now(), now()) RETURNING id`, name).Scan(&id))
		return id
	}
	id := createAccount("reasoning test fixture")
	legacyEnabled := createAccount("previously enabled reasoning test")
	legacyDisabled := createAccount("previously disabled reasoning test")
	_, err = db.ExecContext(ctx, `INSERT INTO account_reasoning_test_configs
		(account_id, enabled, model_id, reasoning_effort, locale, interval_minutes, next_run_at)
		VALUES ($1, true, 'alias', 'high', 'zh', 2, now() + interval '1 day'),
		       ($2, false, 'alias', 'high', 'zh', 2, NULL)`, legacyEnabled, legacyDisabled)
	require.NoError(t, err)
	require.NoError(t, ApplyMigrations(ctx, db))

	accounts := NewAccountRepository(dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db))), db, nil)
	cache := &reasoningPauseTestCache{}
	repo := NewScheduledReasoningTestRepository(db, accounts, cache)
	peer := NewScheduledReasoningTestRepository(peerDB, accounts, nil)
	migrated, err := repo.Get(ctx, legacyEnabled)
	require.NoError(t, err)
	require.True(t, migrated.ManageScheduling)
	migrated, err = repo.Get(ctx, legacyDisabled)
	require.NoError(t, err)
	require.False(t, migrated.ManageScheduling)
	getConfig := func() *service.ScheduledReasoningTestConfig {
		t.Helper()
		config, err := repo.Get(ctx, id)
		require.NoError(t, err)
		return config
	}
	getAccount := func() *service.Account {
		t.Helper()
		account, err := accounts.GetByID(ctx, id)
		require.NoError(t, err)
		return account
	}
	makeDue := func() {
		t.Helper()
		_, err := db.ExecContext(ctx, `UPDATE account_reasoning_test_configs SET next_run_at = now() - interval '61 minutes' WHERE account_id = $1`, id)
		require.NoError(t, err)
	}
	claim := func() *service.ScheduledReasoningTestRun {
		t.Helper()
		makeDue()
		run, err := repo.Claim(ctx, 4*time.Minute)
		require.NoError(t, err)
		require.NotNil(t, run)
		return run
	}
	finish := func(run *service.ScheduledReasoningTestRun, status string, email bool) {
		t.Helper()
		run.Status = status
		run.UpstreamModel = "upstream-model"
		notify, err := repo.Finish(ctx, run)
		require.NoError(t, err)
		require.Equal(t, email, notify)
	}
	require.False(t, getConfig().Enabled)
	require.False(t, getConfig().ManageScheduling)
	require.True(t, getAccount().IsSchedulable())
	accountIDs := []int64{id, legacyEnabled, legacyDisabled}
	enabled, err := repo.EnabledAccounts(ctx, accountIDs)
	require.NoError(t, err)
	require.Equal(t, map[int64]bool{legacyEnabled: true}, enabled)
	config := &service.ScheduledReasoningTestConfig{AccountID: id, Enabled: true, ModelID: "alias", ReasoningEffort: "high", Locale: "zh", IntervalMinutes: 2}
	saved, err := repo.Save(ctx, config, nil)
	require.NoError(t, err)
	require.False(t, saved.ManageScheduling)
	require.WithinDuration(t, time.Now().Add(2*time.Minute), *saved.NextRunAt, 5*time.Second)
	enabled, err = repo.EnabledAccounts(ctx, []int64{id, legacyDisabled})
	require.NoError(t, err)
	require.Equal(t, map[int64]bool{id: true}, enabled)
	run, err := peer.Claim(ctx, 4*time.Minute)
	require.NoError(t, err)
	require.Nil(t, run)

	observeOnly := claim()
	current, err := repo.IsCurrent(ctx, observeOnly)
	require.NoError(t, err)
	require.True(t, current)
	finish(observeOnly, service.ReasoningTestFailed, false)
	require.True(t, getAccount().IsSchedulable())
	observed, err := repo.History(ctx, id, pagination.PaginationParams{Page: 1, PageSize: 1})
	require.NoError(t, err)
	require.Equal(t, service.ReasoningTestFailed, observed.Items[0].Status)
	require.Empty(t, observed.Items[0].EmailStatus)
	require.Equal(t, service.ScheduledReasoningTestStats{Total: 1, Failed: 1}, observed.Recent)

	on, off := true, false
	next := getConfig().NextRunAt
	saved, err = repo.Save(ctx, config, &on)
	require.NoError(t, err)
	require.True(t, saved.ManageScheduling)
	require.Equal(t, next, saved.NextRunAt)
	saved, err = repo.Save(ctx, config, nil)
	require.NoError(t, err)
	require.True(t, saved.ManageScheduling, "legacy clients preserve the saved switch")

	makeDue()
	var first, second *service.ScheduledReasoningTestRun
	var e1, e2 error
	var workers sync.WaitGroup
	workers.Go(func() { first, e1 = repo.Claim(ctx, 4*time.Minute) })
	workers.Go(func() { second, e2 = peer.Claim(ctx, 4*time.Minute) })
	workers.Wait()
	require.NoError(t, e1)
	require.NoError(t, e2)
	require.NotEqual(t, first == nil, second == nil)
	if first == nil {
		first = second
	}
	require.Equal(t, "alias", first.ModelID)
	require.Equal(t, "high", first.ReasoningEffort)
	require.Equal(t, "zh", first.Locale)
	require.True(t, getConfig().NextRunAt.After(time.Now()))
	makeDue()
	run, err = peer.Claim(ctx, 4*time.Minute)
	require.NoError(t, err)
	require.Nil(t, run, "a running account is excluded even when due again")
	finish(first, service.ReasoningTestFailed, true)
	require.True(t, getConfig().Paused)
	require.False(t, getAccount().IsSchedulable())
	require.True(t, getAccount().Schedulable)
	require.True(t, cache.account.ReasoningTestPaused)
	available, err := accounts.ListSchedulable(ctx)
	require.NoError(t, err)
	for _, account := range available {
		require.NotEqual(t, id, account.ID)
	}
	require.NoError(t, repo.RecordEmail(ctx, first.ID, "failed", 0, 2))

	finish(claim(), service.ReasoningTestInconclusive, false)
	require.True(t, getConfig().Paused)
	finish(claim(), service.ReasoningTestPassed, false)
	require.False(t, getConfig().Paused)
	require.True(t, getAccount().IsSchedulable())
	require.False(t, cache.account.ReasoningTestPaused)

	require.NoError(t, accounts.SetSchedulable(ctx, id, false))
	rateLimit := time.Now().Add(time.Hour)
	require.NoError(t, accounts.SetRateLimited(ctx, id, rateLimit))
	finish(claim(), service.ReasoningTestFailed, true)
	stale := claim()
	_, err = repo.Save(ctx, &service.ScheduledReasoningTestConfig{AccountID: id, Enabled: false}, nil)
	require.NoError(t, err)
	require.False(t, getConfig().Paused)
	require.False(t, getConfig().Enabled)
	enabled, err = repo.EnabledAccounts(ctx, accountIDs)
	require.NoError(t, err)
	require.Equal(t, map[int64]bool{legacyEnabled: true}, enabled)
	require.False(t, getAccount().Schedulable)
	require.WithinDuration(t, rateLimit, *getAccount().RateLimitResetAt, time.Second)
	finish(stale, service.ReasoningTestFailed, false)
	require.False(t, getConfig().Paused)

	_, err = repo.Save(ctx, config, nil)
	require.NoError(t, err)
	stale = claim()
	config.Locale = "en"
	_, err = repo.Save(ctx, config, nil)
	require.NoError(t, err)
	finish(stale, service.ReasoningTestFailed, false)
	require.False(t, getConfig().Paused)
	crashed := claim()
	_, err = db.ExecContext(ctx, `UPDATE account_reasoning_test_runs SET deadline_at = now() - interval '1 minute' WHERE id = $1`, crashed.ID)
	require.NoError(t, err)
	require.NoError(t, peer.ExpireRuns(ctx))
	finish(crashed, service.ReasoningTestFailed, false)
	finish(claim(), service.ReasoningTestPassed, false)
	require.False(t, getAccount().IsSchedulable())

	latest, err := repo.History(ctx, id, pagination.PaginationParams{Page: 1, PageSize: 2})
	require.NoError(t, err)
	require.Equal(t, int64(9), latest.Total)
	require.Equal(t, service.ReasoningTestPassed, latest.Items[0].Status)
	require.Equal(t, "interrupted", latest.Items[1].Reason)
	oldest, err := repo.History(ctx, id, pagination.PaginationParams{Page: 4, PageSize: 2})
	require.NoError(t, err)
	require.Equal(t, first.ID, oldest.Items[1].ID)
	require.Equal(t, "upstream-model", oldest.Items[1].UpstreamModel)
	require.Equal(t, "failed", oldest.Items[1].EmailStatus)
	require.Equal(t, 2, oldest.Items[1].EmailFailed)

	t.Run("recent history counts capped at 100 completed runs across pages", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `
			INSERT INTO account_reasoning_test_runs
				(account_id, revision, scheduled_at, started_at, deadline_at, finished_at, model_id, reasoning_effort, status)
			SELECT $1, 1, run_time, run_time, now() + interval '1 hour',
			       CASE WHEN n < 102 THEN now() END, 'alias', 'high',
			       CASE WHEN n = 102 THEN 'running' WHEN n = 1 THEN 'failed'
			            WHEN n <= 31 THEN 'passed' WHEN n <= 71 THEN 'failed' ELSE 'inconclusive' END
			FROM generate_series(1, 102) n
			CROSS JOIN LATERAL (SELECT now() - make_interval(secs => 102 - n) AS run_time) times`, legacyDisabled)
		require.NoError(t, err)
		want := service.ScheduledReasoningTestStats{Total: 100, Passed: 30, Failed: 40, Inconclusive: 30}
		firstPage, err := repo.History(ctx, legacyDisabled, pagination.PaginationParams{Page: 1, PageSize: 20})
		require.NoError(t, err)
		require.Equal(t, int64(102), firstPage.Total)
		require.Equal(t, "running", firstPage.Items[0].Status)
		require.Equal(t, want, firstPage.Recent)
		lastPage, err := repo.History(ctx, legacyDisabled, pagination.PaginationParams{Page: 6, PageSize: 20})
		require.NoError(t, err)
		require.Len(t, lastPage.Items, 2)
		require.Equal(t, want, lastPage.Recent)
	})

	t.Run("recent counts agree with the page during concurrent updates", func(t *testing.T) {
		accountID := createAccount("concurrent history fixture")
		_, err := repo.Save(ctx, &service.ScheduledReasoningTestConfig{
			AccountID: accountID, Enabled: true, ModelID: "alias", ReasoningEffort: "high", Locale: "zh", IntervalMinutes: 60,
		}, nil)
		require.NoError(t, err)
		var runID int64
		require.NoError(t, db.QueryRowContext(ctx, `
			INSERT INTO account_reasoning_test_runs
				(account_id, revision, scheduled_at, started_at, deadline_at, model_id, reasoning_effort)
			VALUES ($1, 1, now(), now(), now() + interval '1 hour', 'alias', 'high') RETURNING id`, accountID).Scan(&runID))

		stop := make(chan struct{})
		writerDone := make(chan error, 1)
		go func() {
			for failed := true; ; failed = !failed {
				select {
				case <-stop:
					writerDone <- nil
					return
				default:
				}
				_, err := peerDB.ExecContext(ctx, `
					UPDATE account_reasoning_test_runs
					SET status = CASE WHEN $2 THEN 'failed' ELSE 'running' END,
					    finished_at = CASE WHEN $2 THEN now() END
					WHERE id = $1`, runID, failed)
				if err != nil {
					writerDone <- err
					return
				}
			}
		}()
		defer func() {
			close(stop)
			require.NoError(t, <-writerDone)
		}()

		for range 150 {
			history, err := repo.History(ctx, accountID, pagination.PaginationParams{Page: 1, PageSize: 1})
			require.NoError(t, err)
			require.Equal(t, int64(1), history.Total)
			require.Len(t, history.Items, 1)
			want := service.ScheduledReasoningTestStats{}
			if history.Items[0].Status == service.ReasoningTestFailed {
				want.Total, want.Failed = 1, 1
			}
			require.Equal(t, want, history.Recent, "page status: %s", history.Items[0].Status)
		}
	})

	managedFailure := claim()
	finish(managedFailure, service.ReasoningTestFailed, true)
	require.True(t, getConfig().Paused)
	next = getConfig().NextRunAt
	saved, err = repo.Save(ctx, config, &off)
	require.NoError(t, err)
	require.False(t, saved.ManageScheduling)
	require.True(t, saved.Enabled)
	require.Equal(t, next, saved.NextRunAt)
	current, err = repo.IsCurrent(ctx, managedFailure)
	require.NoError(t, err)
	require.False(t, current, "turning off scheduling actions cancels pending delivery")
	finish(claim(), service.ReasoningTestPassed, false)
	require.True(t, getConfig().Paused, "a recorded pass does not release an existing pause")
	observed, err = repo.History(ctx, id, pagination.PaginationParams{Page: 1, PageSize: 1})
	require.NoError(t, err)
	require.Equal(t, service.ReasoningTestPassed, observed.Items[0].Status)
	require.Empty(t, observed.Items[0].EmailStatus)
	stale = claim()
	_, err = repo.Save(ctx, config, &on)
	require.NoError(t, err)
	finish(stale, service.ReasoningTestPassed, false)
	require.True(t, getConfig().Paused, "reenabling scheduling actions does not apply an older run")
	finish(claim(), service.ReasoningTestPassed, false)
	require.False(t, getConfig().Paused)
	require.False(t, getAccount().Schedulable)
	require.WithinDuration(t, rateLimit, *getAccount().RateLimitResetAt, time.Second)

	stale = claim()
	require.NoError(t, accounts.Delete(ctx, id))
	finish(stale, service.ReasoningTestFailed, false)
	_, err = repo.Get(ctx, id)
	require.ErrorIs(t, err, service.ErrAccountNotFound)
}
