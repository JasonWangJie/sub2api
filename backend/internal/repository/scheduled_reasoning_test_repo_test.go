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

	const migration = "255_account_scheduled_reasoning_test.sql"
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
	var id int64
	require.NoError(t, db.QueryRowContext(ctx, `INSERT INTO accounts (name, platform, type, status, schedulable, created_at, updated_at)
		VALUES ('reasoning test fixture', 'openai', 'apikey', 'active', true, now(), now()) RETURNING id`).Scan(&id))
	require.NoError(t, ApplyMigrations(ctx, db))

	accounts := NewAccountRepository(dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db))), db, nil)
	cache := &reasoningPauseTestCache{}
	repo := NewScheduledReasoningTestRepository(db, accounts, cache)
	peer := NewScheduledReasoningTestRepository(peerDB, accounts, nil)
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
	require.True(t, getAccount().IsSchedulable())
	config := &service.ScheduledReasoningTestConfig{AccountID: id, Enabled: true, ModelID: "alias", ReasoningEffort: "high", Locale: "zh", IntervalMinutes: 2}
	saved, err := repo.Save(ctx, config)
	require.NoError(t, err)
	require.WithinDuration(t, time.Now().Add(2*time.Minute), *saved.NextRunAt, 5*time.Second)
	run, err := peer.Claim(ctx, 4*time.Minute)
	require.NoError(t, err)
	require.Nil(t, run)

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
	require.Empty(t, available)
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
	_, err = repo.Save(ctx, &service.ScheduledReasoningTestConfig{AccountID: id, Enabled: false})
	require.NoError(t, err)
	require.False(t, getConfig().Paused)
	require.False(t, getConfig().Enabled)
	require.False(t, getAccount().Schedulable)
	require.WithinDuration(t, rateLimit, *getAccount().RateLimitResetAt, time.Second)
	finish(stale, service.ReasoningTestFailed, false)
	require.False(t, getConfig().Paused)

	_, err = repo.Save(ctx, config)
	require.NoError(t, err)
	stale = claim()
	config.Locale = "en"
	_, err = repo.Save(ctx, config)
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

	latest, total, err := repo.History(ctx, id, pagination.PaginationParams{Page: 1, PageSize: 2})
	require.NoError(t, err)
	require.Equal(t, int64(8), total)
	require.Equal(t, service.ReasoningTestPassed, latest[0].Status)
	require.Equal(t, "interrupted", latest[1].Reason)
	oldest, _, err := repo.History(ctx, id, pagination.PaginationParams{Page: 4, PageSize: 2})
	require.NoError(t, err)
	require.Equal(t, first.ID, oldest[1].ID)
	require.Equal(t, "upstream-model", oldest[1].UpstreamModel)
	require.Equal(t, "failed", oldest[1].EmailStatus)
	require.Equal(t, 2, oldest[1].EmailFailed)

	stale = claim()
	require.NoError(t, accounts.Delete(ctx, id))
	finish(stale, service.ReasoningTestFailed, false)
	_, err = repo.Get(ctx, id)
	require.ErrorIs(t, err, service.ErrAccountNotFound)
}
