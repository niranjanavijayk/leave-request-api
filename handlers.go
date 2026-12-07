package main

import (
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

// LeaveHandler groups the HTTP handlers and their shared store.
type LeaveHandler struct {
	store *LeaveStore
}

// NewLeaveHandler wires a handler to a store.
func NewLeaveHandler(store *LeaveStore) *LeaveHandler {
	return &LeaveHandler{store: store}
}

// CreateLeaveRequest handles POST /leave-requests.
//
// Validation happens in layers:
//  1. ShouldBindJSON  -> JSON parsing + struct-tag rules      (400)
//  2. validateDateRange -> business rules on dates             (422)
//  3. store.Create     -> overlap with existing leave          (409)
func (h *LeaveHandler) CreateLeaveRequest(c *gin.Context) {
	var in CreateLeaveRequestInput
	if err := c.ShouldBindJSON(&in); err != nil {
		msg, details := parseBindError(err)
		c.JSON(http.StatusBadRequest, ErrorResponse{Error: msg, Details: details})
		return
	}

	start, end, days, dateErrs := validateDateRange(in.StartDate, in.EndDate, time.Now())
	if len(dateErrs) > 0 {
		c.JSON(http.StatusUnprocessableEntity, ErrorResponse{Error: "invalid date range", Details: dateErrs})
		return
	}

	created, err := h.store.Create(LeaveRequest{
		EmployeeID:   strings.TrimSpace(in.EmployeeID),
		EmployeeName: strings.TrimSpace(in.EmployeeName),
		Email:        strings.ToLower(strings.TrimSpace(in.Email)),
		Department:   strings.TrimSpace(in.Department),
		LeaveType:    in.LeaveType,
		StartDate:    in.StartDate,
		EndDate:      in.EndDate,
		TotalDays:    days,
		Reason:       strings.TrimSpace(in.Reason),
		start:        start,
		end:          end,
	})
	if err != nil {
		if errors.Is(err, ErrOverlap) {
			c.JSON(http.StatusConflict, ErrorResponse{Error: err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, ErrorResponse{Error: "could not save leave request"})
		return
	}

	c.Header("Location", "/leave-requests/"+created.ID)
	c.JSON(http.StatusCreated, gin.H{
		"message": "leave request submitted successfully",
		"data":    created,
	})
}

// GetAllLeaveRequests handles GET /leave-requests.
func (h *LeaveHandler) GetAllLeaveRequests(c *gin.Context) {
	all := h.store.All()
	c.JSON(http.StatusOK, gin.H{"count": len(all), "data": all})
}

// GetLeaveRequestByID handles GET /leave-requests/:id.
func (h *LeaveHandler) GetLeaveRequestByID(c *gin.Context) {
	id := c.Param("id")

	lr, found := h.store.GetByID(id)
	if !found {
		c.JSON(http.StatusNotFound, ErrorResponse{Error: "leave request '" + id + "' not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"data": lr})
}

// GetLeaveRequestsByStatus handles GET /leave-requests/status/:status.
// The status match is case-insensitive ("pending" == "Pending").
func (h *LeaveHandler) GetLeaveRequestsByStatus(c *gin.Context) {
	raw := c.Param("status")

	status, ok := parseStatus(raw)
	if !ok {
		c.JSON(http.StatusBadRequest, ErrorResponse{
			Error: "invalid status '" + raw + "'",
			Details: []FieldError{{
				Field:   "status",
				Message: "must be one of: Pending, Approved, Rejected",
			}},
		})
		return
	}

	results := h.store.FilterByStatus(status)
	c.JSON(http.StatusOK, gin.H{"status": status, "count": len(results), "data": results})
}

// parseStatus normalises user input to a known Status.
func parseStatus(raw string) (Status, bool) {
	for _, s := range allStatuses {
		if strings.EqualFold(raw, string(s)) {
			return s, true
		}
	}
	return "", false
}
