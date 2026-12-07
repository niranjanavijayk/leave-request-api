package main

import "time"

// Status represents the lifecycle state of a leave request.
type Status string

const (
	StatusPending  Status = "Pending"
	StatusApproved Status = "Approved"
	StatusRejected Status = "Rejected"
)

// allStatuses lists every status accepted by the status filter endpoint.
var allStatuses = []Status{StatusPending, StatusApproved, StatusRejected}

const (
	// dateLayout is the only date format accepted by the API (YYYY-MM-DD).
	dateLayout = "2006-01-02"
	// maxLeaveDays caps the length of a single leave request.
	maxLeaveDays = 90
)

// CreateLeaveRequestInput is the JSON payload accepted by POST /leave-requests.
// Struct tags drive the first layer of validation (via ShouldBindJSON).
type CreateLeaveRequestInput struct {
	EmployeeID   string `json:"employeeId"   binding:"required,notblank,max=20"`
	EmployeeName string `json:"employeeName" binding:"required,notblank,min=2,max=100"`
	Email        string `json:"email"        binding:"required,email"`
	Department   string `json:"department"   binding:"omitempty,max=100"`
	LeaveType    string `json:"leaveType"    binding:"required,oneof=Annual Sick Casual Maternity Paternity Unpaid"`
	StartDate    string `json:"startDate"    binding:"required,datetime=2006-01-02"`
	EndDate      string `json:"endDate"      binding:"required,datetime=2006-01-02"`
	Reason       string `json:"reason"       binding:"required,notblank,min=5,max=500"`
}

// LeaveRequest is the stored (and returned) representation of a leave request.
type LeaveRequest struct {
	ID           string    `json:"id"`
	EmployeeID   string    `json:"employeeId"`
	EmployeeName string    `json:"employeeName"`
	Email        string    `json:"email"`
	Department   string    `json:"department,omitempty"`
	LeaveType    string    `json:"leaveType"`
	StartDate    string    `json:"startDate"`
	EndDate      string    `json:"endDate"`
	TotalDays    int       `json:"totalDays"`
	Reason       string    `json:"reason"`
	Status       Status    `json:"status"`
	CreatedAt    time.Time `json:"createdAt"`

	// Parsed dates are kept internally for overlap checks; not serialised.
	start time.Time
	end   time.Time
}

// FieldError describes a single validation problem.
type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

// ErrorResponse is the uniform error body returned by every failing endpoint.
type ErrorResponse struct {
	Error   string       `json:"error"`
	Details []FieldError `json:"details,omitempty"`
}
