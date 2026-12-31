ALTER TABLE account_reasoning_test_configs
    ADD COLUMN manage_scheduling BOOLEAN NOT NULL DEFAULT FALSE;

-- Enabled plans previously applied scheduling and email actions on every verdict.
UPDATE account_reasoning_test_configs SET manage_scheduling = TRUE WHERE enabled;
