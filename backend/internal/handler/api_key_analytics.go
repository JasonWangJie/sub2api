package handler

import (
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Wei-Shaw/sub2api/internal/pkg/response"
	"github.com/Wei-Shaw/sub2api/internal/pkg/timezone"
	"github.com/Wei-Shaw/sub2api/internal/server/middleware"
	"github.com/Wei-Shaw/sub2api/internal/service"
	"github.com/gin-gonic/gin"
)

// APIKeyAnalytics aggregates usage for the API keys owned by the current panel user.
func (h *UsageHandler) APIKeyAnalytics(c *gin.Context) {
	subject, ok := middleware.GetAuthSubjectFromContext(c)
	if !ok || subject.UserID <= 0 {
		response.Unauthorized(c, "User not authenticated")
		return
	}
	filters, err := parseAPIKeyAnalyticsFilters(c)
	if err != nil {
		response.BadRequest(c, err.Error())
		return
	}
	result, err := h.usageService.GetAPIKeyAnalytics(c.Request.Context(), subject.UserID, filters)
	if err != nil {
		response.Error(c, http.StatusInternalServerError, "Failed to get API key analytics")
		return
	}
	response.Success(c, result)
}

func parseAPIKeyAnalyticsFilters(c *gin.Context) (service.APIKeyAnalyticsFilters, error) {
	filters := service.APIKeyAnalyticsFilters{
		Search: strings.TrimSpace(c.Query("search")),
		Status: c.Query("status"),
	}
	if !utf8.ValidString(filters.Search) || utf8.RuneCountInString(filters.Search) > 100 {
		return filters, errors.New("search must contain at most 100 characters")
	}
	switch filters.Status {
	case "", service.StatusActive, "inactive", service.StatusAPIKeyQuotaExhausted, service.StatusAPIKeyExpired:
	default:
		return filters, errors.New("invalid API key status")
	}
	if value := c.Query("group_id"); value != "" {
		groupID, err := strconv.ParseInt(value, 10, 64)
		if err != nil || groupID < 0 {
			return filters, errors.New("invalid group_id")
		}
		filters.GroupID = &groupID
	}
	const dateFormat = "2006-01-02"
	start, err := time.Parse(dateFormat, c.Query("start_date"))
	if err != nil || start.Year() < 1 {
		return filters, errors.New("start_date must be a valid YYYY-MM-DD date")
	}
	end, err := time.Parse(dateFormat, c.Query("end_date"))
	if err != nil || end.Year() < 1 {
		return filters, errors.New("end_date must be a valid YYYY-MM-DD date")
	}
	if end.Before(start) {
		return filters, errors.New("end_date must be on or after start_date")
	}
	location := timezone.Location()
	if userTZ := c.Query("timezone"); userTZ != "" {
		if requested, err := time.LoadLocation(userTZ); err == nil {
			location = requested
		}
	}
	filters.StartTime = analyticsDayStart(start, location)
	filters.EndTime = analyticsDayStart(end.AddDate(0, 0, 1), location)
	return filters, nil
}

func analyticsDayStart(date time.Time, location *time.Location) time.Time {
	y, m, d := date.Date()
	midnight := time.Date(y, m, d, 0, 0, 0, 0, location)
	_, previousOffset := midnight.Add(-24 * time.Hour).Zone()
	firstMidnight := date.Add(-time.Duration(previousOffset) * time.Second).In(location)
	if firstMidnight.Before(midnight) && firstMidnight.Format("2006-01-02 15:04:05") == date.Format("2006-01-02 15:04:05") {
		return firstMidnight
	}
	localCalendarDay := time.Date(midnight.Year(), midnight.Month(), midnight.Day(), 0, 0, 0, 0, time.UTC)
	if localCalendarDay.Before(date) {
		// A zone can jump forward at midnight and leave the civil day starting later.
		_, transition := midnight.ZoneBounds()
		if !transition.IsZero() {
			return transition
		}
	}
	return midnight
}
