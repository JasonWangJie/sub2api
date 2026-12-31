package admin

import (
	"net/http"
	"strconv"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

func (h *AccountHandler) scheduledReasoningAccountID(c *gin.Context) (int64, bool) {
	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil || id < 1 {
		response.BadRequest(c, "Invalid account ID")
		return 0, false
	}
	if h.scheduledReasoningTests == nil {
		response.Error(c, http.StatusServiceUnavailable, "Scheduled reasoning tests are unavailable")
		return 0, false
	}
	return id, true
}

func (h *AccountHandler) GetScheduledReasoningTest(c *gin.Context) {
	id, ok := h.scheduledReasoningAccountID(c)
	if !ok {
		return
	}
	config, err := h.scheduledReasoningTests.Get(c.Request.Context(), id)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, config)
}

func (h *AccountHandler) SaveScheduledReasoningTest(c *gin.Context) {
	id, ok := h.scheduledReasoningAccountID(c)
	if !ok {
		return
	}
	var request struct {
		Enabled          *bool  `json:"enabled" binding:"required"`
		ManageScheduling *bool  `json:"manage_scheduling"`
		ModelID          string `json:"model_id"`
		ReasoningEffort  string `json:"reasoning_effort"`
		Locale           string `json:"locale"`
		IntervalMinutes  int    `json:"interval_minutes"`
	}
	if err := c.ShouldBindJSON(&request); err != nil {
		response.BadRequest(c, "Invalid scheduled reasoning test configuration")
		return
	}
	config, err := h.scheduledReasoningTests.Save(c.Request.Context(), id, service.ScheduledReasoningTestConfig{
		Enabled: *request.Enabled, ModelID: request.ModelID, ReasoningEffort: request.ReasoningEffort,
		Locale: request.Locale, IntervalMinutes: request.IntervalMinutes,
	}, request.ManageScheduling)
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, config)
}

func (h *AccountHandler) ListScheduledReasoningTestResults(c *gin.Context) {
	id, ok := h.scheduledReasoningAccountID(c)
	if !ok {
		return
	}
	page, pageSize := response.ParsePagination(c)
	history, err := h.scheduledReasoningTests.History(c.Request.Context(), id,
		pagination.PaginationParams{Page: page, PageSize: pageSize})
	if err != nil {
		response.ErrorFrom(c, err)
		return
	}
	response.Success(c, struct {
		response.PaginatedData
		Recent service.ScheduledReasoningTestStats `json:"recent"`
	}{
		PaginatedData: response.NewPaginatedData(history.Items, history.Total, page, pageSize),
		Recent:        history.Recent,
	})
}
