# Implementation Explanation

**Project:** Employee Leave Request Management API (Go + Gin)

## Overview

The API lets employees submit leave requests, view all requests, fetch one by ID and filter by status. Requests are stored in an in-memory slice, so data lasts only while the server is running.

The code is split by responsibility:

| File | Responsibility |
|------|----------------|
| `main.go` | Router setup and the four routes |
| `models.go` | Structs, constants and validation tags |
| `handlers.go` | HTTP handlers: binding, responses, status codes |
| `validation.go` | Custom validator, date rules, error translation |
| `store.go` | Thread-safe in-memory storage, ID generation, overlap check |

## Binding

Binding turns the JSON request body into a Go struct. In the POST handler, `c.ShouldBindJSON(&in)` does two things in one call:

1. **Parses** the JSON into `CreateLeaveRequestInput`, mapping keys through the `json` tags.
2. **Validates** the struct using its `binding` tags.

Two design choices:

- **`ShouldBindJSON` instead of `BindJSON`.** `ShouldBindJSON` returns the error to the handler, so the API can send its own consistent JSON error. `BindJSON` would automatically write a plain-text 400.
- **A separate input struct.** The request is bound to `CreateLeaveRequestInput`, not the stored `LeaveRequest`. Clients therefore cannot set server-controlled fields such as `id`, `status` or `createdAt`.

## Validation

Validation runs in four layers. Each layer stops the request and returns an error if it fails.

| Layer | Where | Checks | Status |
|-------|-------|--------|--------|
| 1. Struct tags | `models.go` | `required`, `email`, `min`/`max`, `oneof` (leave type), `datetime=2006-01-02` (date format) | 400 |
| 2. Custom validator | `validation.go` | `notblank` rejects whitespace-only strings, which `required` alone accepts | 400 |
| 3. Business rules | `validateDateRange()` | Start date not in the past, end date not before start date, maximum 90 days | 422 |
| 4. Store rule | `store.Create()` | No overlap with the same employee's Pending or Approved leave | 409 |

Example tags:

```go
LeaveType string `json:"leaveType" binding:"required,oneof=Annual Sick Casual Maternity Paternity Unpaid"`
StartDate string `json:"startDate" binding:"required,datetime=2006-01-02"`
Reason    string `json:"reason"    binding:"required,notblank,min=5,max=500"`
```

**Why the date rules are not struct tags:** comparing two fields (`endDate >= startDate`) or checking against today's date cannot be expressed cleanly in single-field tags, so these are written as explicit logic after binding succeeds.

**Readable errors:** the raw validator output is not client-friendly, so `parseBindError()` converts it to messages like:

```json
{ "field": "startDate", "message": "must be a valid date in YYYY-MM-DD format" }
```

Malformed JSON, an empty body and wrong data types each get their own clear message.

## Other Implementation Details

- **Unique ID:** a counter incremented under a mutex generates `LR-0001`, `LR-0002`, and so on. IDs stay unique even with concurrent requests.
- **Initial status:** the store sets `Pending` when a request is created. The client cannot choose it.
- **Thread safety:** Gin serves requests concurrently, so the slice is guarded by a `sync.RWMutex`. The overlap check and the insert happen under one lock.
- **Status filter:** case-insensitive (`pending` and `Pending` both work). An invalid status returns 400, and a valid status with no matches returns 200 with an empty array.
- **HTTP status codes:** 201 on create, 200 on reads, 400 for invalid input, 404 for an unknown ID, 409 for overlapping leave, 422 for invalid date logic.
