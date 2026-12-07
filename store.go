package main

import (
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
)

// ErrOverlap is returned when an employee already has a Pending or Approved
// leave request that overlaps the requested dates.
var ErrOverlap = errors.New("leave dates overlap with an existing request")

// LeaveStore is a thread-safe, in-memory store backed by a slice.
// Gin serves requests concurrently, so every access is guarded by a mutex.
type LeaveStore struct {
	mu       sync.RWMutex
	requests []LeaveRequest
	seq      int
}

// NewLeaveStore returns an empty store.
func NewLeaveStore() *LeaveStore {
	return &LeaveStore{requests: make([]LeaveRequest, 0)}
}

// Create assigns a unique ID, sets the initial Pending status and saves the request.
// The overlap check and the insert happen under one lock, so they are atomic.
func (s *LeaveStore) Create(lr LeaveRequest) (LeaveRequest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.requests {
		if !strings.EqualFold(existing.EmployeeID, lr.EmployeeID) || existing.Status == StatusRejected {
			continue
		}
		if !lr.start.After(existing.end) && !lr.end.Before(existing.start) {
			return LeaveRequest{}, fmt.Errorf("%w (conflicts with %s: %s to %s)",
				ErrOverlap, existing.ID, existing.StartDate, existing.EndDate)
		}
	}

	s.seq++
	lr.ID = fmt.Sprintf("LR-%04d", s.seq)
	lr.Status = StatusPending
	lr.CreatedAt = time.Now().UTC()

	s.requests = append(s.requests, lr)
	return lr, nil
}

// All returns a copy of every stored request (never nil).
func (s *LeaveStore) All() []LeaveRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]LeaveRequest, len(s.requests))
	copy(out, s.requests)
	return out
}

// GetByID finds a request by ID (case-insensitive).
func (s *LeaveStore) GetByID(id string) (LeaveRequest, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()

	for _, r := range s.requests {
		if strings.EqualFold(r.ID, id) {
			return r, true
		}
	}
	return LeaveRequest{}, false
}

// FilterByStatus returns all requests with the given status (never nil).
func (s *LeaveStore) FilterByStatus(status Status) []LeaveRequest {
	s.mu.RLock()
	defer s.mu.RUnlock()

	out := make([]LeaveRequest, 0)
	for _, r := range s.requests {
		if r.Status == status {
			out = append(out, r)
		}
	}
	return out
}
