package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
)

func newTestRouter() *gin.Engine {
	gin.SetMode(gin.TestMode)
	return setupRouter(NewLeaveStore())
}

func day(offset int) string {
	return time.Now().AddDate(0, 0, offset).Format(dateLayout)
}

func do(r *gin.Engine, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	return w
}

func payload(id, leaveType, start, end string) string {
	b, _ := json.Marshal(map[string]string{
		"employeeId":   id,
		"employeeName": "Test User",
		"email":        "test@example.com",
		"leaveType":    leaveType,
		"startDate":    start,
		"endDate":      end,
		"reason":       "Family function",
	})
	return string(b)
}

func TestCreateLeaveRequest(t *testing.T) {
	r := newTestRouter()

	w := do(r, http.MethodPost, "/leave-requests", payload("EMP001", "Annual", day(5), day(7)))
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}

	var resp struct {
		Data LeaveRequest `json:"data"`
	}
	_ = json.Unmarshal(w.Body.Bytes(), &resp)
	if resp.Data.ID != "LR-0001" {
		t.Errorf("expected ID LR-0001, got %q", resp.Data.ID)
	}
	if resp.Data.Status != StatusPending {
		t.Errorf("expected Pending status, got %q", resp.Data.Status)
	}
	if resp.Data.TotalDays != 3 {
		t.Errorf("expected 3 days, got %d", resp.Data.TotalDays)
	}
	if w.Header().Get("Location") != "/leave-requests/LR-0001" {
		t.Errorf("unexpected Location header %q", w.Header().Get("Location"))
	}
}

func TestCreateLeaveRequestValidation(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantStatus int
		wantField  string
	}{
		{"empty body", "", http.StatusBadRequest, ""},
		{"malformed json", `{"employeeId": `, http.StatusBadRequest, ""},
		{"missing fields", `{}`, http.StatusBadRequest, "employeeId"},
		{"invalid leave type", payload("E1", "Holiday", day(5), day(6)), http.StatusBadRequest, "leaveType"},
		{"invalid date format", payload("E1", "Sick", "05-12-2030", day(6)), http.StatusBadRequest, "startDate"},
		{"blank reason", strings.Replace(payload("E1", "Sick", day(5), day(6)), "Family function", "      ", 1), http.StatusBadRequest, "reason"},
		{"invalid email", strings.Replace(payload("E1", "Sick", day(5), day(6)), "test@example.com", "not-an-email", 1), http.StatusBadRequest, "email"},
		{"end before start", payload("E1", "Sick", day(10), day(5)), http.StatusUnprocessableEntity, "endDate"},
		{"start in past", payload("E1", "Sick", day(-3), day(2)), http.StatusUnprocessableEntity, "startDate"},
		{"exceeds max days", payload("E1", "Annual", day(5), day(200)), http.StatusUnprocessableEntity, "endDate"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			r := newTestRouter()
			w := do(r, http.MethodPost, "/leave-requests", tc.body)
			if w.Code != tc.wantStatus {
				t.Fatalf("expected %d, got %d: %s", tc.wantStatus, w.Code, w.Body.String())
			}
			if tc.wantField != "" && !strings.Contains(w.Body.String(), `"field":"`+tc.wantField+`"`) {
				t.Errorf("expected error on field %q, body: %s", tc.wantField, w.Body.String())
			}
		})
	}
}

func TestOverlappingLeaveIsRejected(t *testing.T) {
	r := newTestRouter()
	do(r, http.MethodPost, "/leave-requests", payload("EMP001", "Annual", day(5), day(10)))

	w := do(r, http.MethodPost, "/leave-requests", payload("EMP001", "Sick", day(8), day(12)))
	if w.Code != http.StatusConflict {
		t.Fatalf("expected 409, got %d: %s", w.Code, w.Body.String())
	}

	// A different employee may take the same dates.
	w = do(r, http.MethodPost, "/leave-requests", payload("EMP002", "Sick", day(8), day(12)))
	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201 for different employee, got %d", w.Code)
	}
}

func TestGetEndpoints(t *testing.T) {
	r := newTestRouter()

	// Empty store returns an empty array, not null.
	w := do(r, http.MethodGet, "/leave-requests", "")
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"data":[]`) {
		t.Fatalf("expected 200 with empty array, got %d: %s", w.Code, w.Body.String())
	}

	do(r, http.MethodPost, "/leave-requests", payload("EMP001", "Annual", day(5), day(7)))
	do(r, http.MethodPost, "/leave-requests", payload("EMP002", "Sick", day(5), day(6)))

	w = do(r, http.MethodGet, "/leave-requests", "")
	if !strings.Contains(w.Body.String(), `"count":2`) {
		t.Errorf("expected count 2, got %s", w.Body.String())
	}

	if w = do(r, http.MethodGet, "/leave-requests/LR-0002", ""); w.Code != http.StatusOK {
		t.Errorf("expected 200 for existing ID, got %d", w.Code)
	}
	if w = do(r, http.MethodGet, "/leave-requests/LR-9999", ""); w.Code != http.StatusNotFound {
		t.Errorf("expected 404 for unknown ID, got %d", w.Code)
	}

	// Status filter: case-insensitive, validated.
	if w = do(r, http.MethodGet, "/leave-requests/status/pending", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"count":2`) {
		t.Errorf("expected 2 pending, got %d: %s", w.Code, w.Body.String())
	}
	if w = do(r, http.MethodGet, "/leave-requests/status/Approved", ""); w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"count":0`) {
		t.Errorf("expected 0 approved, got %d: %s", w.Code, w.Body.String())
	}
	if w = do(r, http.MethodGet, "/leave-requests/status/unknown", ""); w.Code != http.StatusBadRequest {
		t.Errorf("expected 400 for invalid status, got %d", w.Code)
	}
}
