package service

import (
	"context"
	"fmt"
	"html"
	"net/mail"
	"slices"
	"strings"
	"sync"
	"time"

	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
	"github.com/Wei-Shaw/sub2api/internal/pkg/logger"
	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
)

const (
	ReasoningTestRunning             = "running"
	ReasoningTestPassed              = "passed"
	ReasoningTestFailed              = "failed"
	ReasoningTestInconclusive        = "inconclusive"
	scheduledReasoningRequestTimeout = 3 * time.Minute
)

type ScheduledReasoningTestConfig struct {
	AccountID        int64      `json:"account_id"`
	Enabled          bool       `json:"enabled"`
	ManageScheduling bool       `json:"manage_scheduling"`
	ModelID          string     `json:"model_id"`
	ReasoningEffort  string     `json:"reasoning_effort"`
	Locale           string     `json:"locale"`
	IntervalMinutes  int        `json:"interval_minutes"`
	NextRunAt        *time.Time `json:"next_run_at"`
	Paused           bool       `json:"paused"`
}

type ScheduledReasoningTestRun struct {
	ID              int64      `json:"id"`
	AccountID       int64      `json:"-"`
	Revision        int64      `json:"-"`
	Locale          string     `json:"-"`
	ScheduledAt     time.Time  `json:"scheduled_at"`
	StartedAt       time.Time  `json:"started_at"`
	FinishedAt      *time.Time `json:"finished_at"`
	ModelID         string     `json:"model_id"`
	UpstreamModel   string     `json:"upstream_model"`
	ReasoningEffort string     `json:"reasoning_effort"`
	Status          string     `json:"status"`
	Reason          string     `json:"reason"`
	EmailStatus     string     `json:"email_status"`
	EmailSent       int        `json:"email_sent"`
	EmailFailed     int        `json:"email_failed"`
}

type ScheduledReasoningTestStats struct {
	Total        int `json:"total"`
	Passed       int `json:"passed"`
	Failed       int `json:"failed"`
	Inconclusive int `json:"inconclusive"`
}

type ScheduledReasoningTestHistory struct {
	Items  []ScheduledReasoningTestRun
	Total  int64
	Recent ScheduledReasoningTestStats
}

type ScheduledReasoningTestRepository interface {
	Get(context.Context, int64) (*ScheduledReasoningTestConfig, error)
	EnabledAccounts(context.Context, []int64) (map[int64]bool, error)
	Save(context.Context, *ScheduledReasoningTestConfig, *bool) (*ScheduledReasoningTestConfig, error)
	History(context.Context, int64, pagination.PaginationParams) (ScheduledReasoningTestHistory, error)
	ExpireRuns(context.Context) error
	Claim(context.Context, time.Duration) (*ScheduledReasoningTestRun, error)
	Finish(context.Context, *ScheduledReasoningTestRun) (bool, error)
	IsCurrent(context.Context, *ScheduledReasoningTestRun) (bool, error)
	RecordEmail(context.Context, int64, string, int, int) error
}

type ScheduledReasoningTestService struct {
	repo     ScheduledReasoningTestRepository
	accounts AccountRepository
	users    UserRepository
	tester   *AccountTestService
	email    *EmailService
}

func NewScheduledReasoningTestService(repo ScheduledReasoningTestRepository, accounts AccountRepository, users UserRepository, tester *AccountTestService, email *EmailService) *ScheduledReasoningTestService {
	return &ScheduledReasoningTestService{repo: repo, accounts: accounts, users: users, tester: tester, email: email}
}

func (s *ScheduledReasoningTestService) Get(ctx context.Context, id int64) (*ScheduledReasoningTestConfig, error) {
	return s.repo.Get(ctx, id)
}

func (s *ScheduledReasoningTestService) EnabledAccounts(ctx context.Context, accountIDs []int64) (map[int64]bool, error) {
	return s.repo.EnabledAccounts(ctx, accountIDs)
}

func (s *ScheduledReasoningTestService) Save(ctx context.Context, id int64, input ScheduledReasoningTestConfig, manageScheduling *bool) (*ScheduledReasoningTestConfig, error) {
	input.AccountID = id
	if input.Enabled {
		account, err := s.accounts.GetByID(ctx, id)
		if err != nil {
			return nil, err
		}
		input.ModelID = strings.TrimSpace(input.ModelID)
		input.ReasoningEffort = strings.TrimSpace(input.ReasoningEffort)
		if input.IntervalMinutes < 1 || int64(input.IntervalMinutes) > 1<<31-1 {
			return nil, infraerrors.BadRequest("INVALID_REASONING_TEST_INTERVAL", "Set a positive interval in minutes")
		}
		if _, ok := scheduledCandyPrompts[input.Locale]; !ok {
			return nil, infraerrors.BadRequest("INVALID_REASONING_TEST_LOCALE", "Select an existing preset language")
		}
		if input.ReasoningEffort == "" {
			return nil, infraerrors.BadRequest("INVALID_REASONING_TEST_EFFORT", "Select a reasoning effort")
		}
		effort, err := validateAccountReasoningSettings(account, input.ModelID, reasoningTestEffortOverride(input.ReasoningEffort))
		if err != nil {
			return nil, infraerrors.BadRequest("INVALID_REASONING_TEST_MODEL_OR_EFFORT", err.Error())
		}
		if input.ReasoningEffort != "default" {
			input.ReasoningEffort = effort
		}
	}
	return s.repo.Save(ctx, &input, manageScheduling)
}

func (s *ScheduledReasoningTestService) History(ctx context.Context, id int64, params pagination.PaginationParams) (ScheduledReasoningTestHistory, error) {
	return s.repo.History(ctx, id, params)
}

func reasoningTestEffortOverride(effort string) string {
	if effort == "default" {
		return ""
	}
	return effort
}

func validateAccountReasoningSettings(account *Account, modelID, effort string) (string, error) {
	if err := AccountReasoningModelError(account, modelID); err != nil {
		return "", err
	}
	normalized := normalizeEffortToken(effort)
	if effort != "" && !slices.Contains(AccountReasoningEfforts(account, modelID, account.GetUpstreamModelMetadataSnapshot()), normalized) {
		return "", fmt.Errorf("reasoning effort %q is unavailable for model %q", effort, modelID)
	}
	return normalized, nil
}

func (s *ScheduledReasoningTestService) runDue(ctx context.Context) {
	if err := s.repo.ExpireRuns(ctx); err != nil {
		logger.LegacyPrintf("service.scheduled_reasoning_test", "expire unfinished runs: %v", err)
		return
	}
	var workers sync.WaitGroup
	for range scheduledTestDefaultMaxWorkers {
		workers.Go(func() {
			for ctx.Err() == nil {
				if deadline, ok := ctx.Deadline(); ok && time.Until(deadline) < scheduledReasoningRequestTimeout {
					return
				}
				run, err := s.repo.Claim(ctx, scheduledReasoningRequestTimeout+30*time.Second)
				if err != nil {
					logger.LegacyPrintf("service.scheduled_reasoning_test", "claim: %v", err)
					return
				}
				if run == nil {
					return
				}
				s.run(ctx, run)
			}
		})
	}
	workers.Wait()
}

func (s *ScheduledReasoningTestService) run(ctx context.Context, run *ScheduledReasoningTestRun) {
	requestCtx, cancel := context.WithTimeout(ctx, scheduledReasoningRequestTimeout)
	current, err := s.repo.IsCurrent(requestCtx, run)
	switch {
	case err != nil:
		run.Status, run.Reason = ReasoningTestInconclusive, "interrupted"
	case !current:
		run.Status, run.Reason = ReasoningTestInconclusive, "config_changed"
	default:
		s.tester.runScheduledCandyTest(requestCtx, run)
	}
	cancel()
	saveCtx, stop := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	notify, err := s.repo.Finish(saveCtx, run)
	stop()
	if err != nil {
		logger.LegacyPrintf("service.scheduled_reasoning_test", "finish run=%d: %v", run.ID, err)
		return
	}
	if notify {
		s.notifyAdmins(ctx, run)
	}
}

func (s *ScheduledReasoningTestService) notifyAdmins(ctx context.Context, run *ScheduledReasoningTestRun) {
	account, err := s.accounts.GetByID(ctx, run.AccountID)
	status, sent, failed := "failed", 0, 0
	if err == nil {
		status, sent, failed = s.sendFailureEmails(ctx, account, run)
	}
	saveCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
	defer cancel()
	if err := s.repo.RecordEmail(saveCtx, run.ID, status, sent, failed); err != nil {
		logger.LegacyPrintf("service.scheduled_reasoning_test", "record mail outcome run=%d: %v", run.ID, err)
	}
}

func (s *ScheduledReasoningTestService) sendFailureEmails(ctx context.Context, account *Account, run *ScheduledReasoningTestRun) (string, int, int) {
	sent, failed, filtered := 0, 0, 0
	recipients := make(map[string]bool)
	const pageSize = 100
	includeSubscriptions := false
	for page := 1; ; page++ {
		users, result, err := s.users.ListWithFilters(ctx,
			pagination.PaginationParams{Page: page, PageSize: pageSize, SortOrder: pagination.SortOrderAsc},
			UserListFilters{Role: RoleAdmin, Status: StatusActive, IncludeSubscriptions: &includeSubscriptions})
		if err != nil {
			failed++
			break
		}
		for _, user := range users {
			address, err := mail.ParseAddress(user.Email)
			if err != nil {
				failed++
				continue
			}
			key := strings.ToLower(address.Address)
			if recipients[key] {
				continue
			}
			recipients[key] = true
			allowed, err := s.repo.IsCurrent(ctx, run)
			if err != nil {
				if sent > 0 {
					return "partial", sent, failed + 1
				}
				return "failed", sent, failed + 1
			}
			if !allowed {
				return "cancelled", sent, failed
			}
			suppressed, err := s.email.IsEmailFiltered(ctx, address.Address)
			if err != nil {
				failed++
				continue
			}
			if suppressed {
				filtered++
				continue
			}
			subject := "账号定时测智商未通过"
			body := fmt.Sprintf("<p>账号 %s（ID %d）的定时糖果测试未通过，已暂停该账号的调度。</p><p>模型 %s，思考等级 %s，检测时间 %s。</p>",
				html.EscapeString(account.Name), account.ID, html.EscapeString(run.ModelID), html.EscapeString(run.ReasoningEffort), run.StartedAt.UTC().Format(time.RFC3339))
			if ctx.Err() != nil || s.email.SendEmail(ctx, address.Address, subject, body) != nil {
				failed++
			} else {
				sent++
			}
		}
		if len(users) == 0 || int64(page*pageSize) >= result.Total {
			break
		}
	}
	switch {
	case sent > 0 && (failed > 0 || filtered > 0):
		return "partial", sent, failed
	case failed > 0:
		return "failed", sent, failed
	case filtered > 0:
		return "suppressed", sent, failed
	case sent == 0:
		return "no_recipients", sent, failed
	default:
		return "sent", sent, failed
	}
}
