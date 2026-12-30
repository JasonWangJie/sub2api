ALTER TABLE accounts ADD COLUMN reasoning_test_paused BOOLEAN NOT NULL DEFAULT FALSE;

CREATE TABLE account_reasoning_test_configs (
    account_id BIGINT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    enabled BOOLEAN NOT NULL,
    model_id TEXT NOT NULL,
    reasoning_effort TEXT NOT NULL,
    locale TEXT NOT NULL CHECK (locale IN ('zh', 'en')),
    interval_minutes INTEGER NOT NULL CHECK (interval_minutes > 0),
    revision BIGINT NOT NULL DEFAULT 1,
    next_run_at TIMESTAMPTZ
);

CREATE INDEX account_reasoning_test_configs_due
    ON account_reasoning_test_configs (next_run_at) WHERE enabled;

CREATE TABLE account_reasoning_test_runs (
    id BIGSERIAL PRIMARY KEY,
    account_id BIGINT NOT NULL REFERENCES account_reasoning_test_configs(account_id) ON DELETE CASCADE,
    revision BIGINT NOT NULL,
    scheduled_at TIMESTAMPTZ NOT NULL,
    started_at TIMESTAMPTZ NOT NULL,
    deadline_at TIMESTAMPTZ NOT NULL,
    finished_at TIMESTAMPTZ,
    model_id TEXT NOT NULL,
    upstream_model TEXT NOT NULL DEFAULT '',
    reasoning_effort TEXT NOT NULL,
    status TEXT NOT NULL DEFAULT 'running',
    reason TEXT NOT NULL DEFAULT '',
    email_status TEXT NOT NULL DEFAULT '',
    email_sent INTEGER NOT NULL DEFAULT 0,
    email_failed INTEGER NOT NULL DEFAULT 0
);

CREATE UNIQUE INDEX account_reasoning_test_one_running
    ON account_reasoning_test_runs (account_id) WHERE status = 'running';

CREATE INDEX account_reasoning_test_run_deadline
    ON account_reasoning_test_runs (deadline_at) WHERE status = 'running';

CREATE INDEX account_reasoning_test_pending_mail
    ON account_reasoning_test_runs (finished_at) WHERE email_status = 'pending';

CREATE INDEX account_reasoning_test_runs_history
    ON account_reasoning_test_runs (account_id, started_at DESC, id DESC);
