# Employee Leave Request Management API

A RESTful backend service for managing employee leave requests, built with **Go** and the **Gin** web framework.
Employees can submit leave requests, view all requests, look up a single request, and filter requests by status.

> Data is stored in an in-memory slice (no database), as required by the assignment. All data is lost when the server stops.

---

## Table of Contents

1. [Features](#features)
2. [Tech Stack](#tech-stack)
3. [Project Structure](#project-structure)
4. [Getting Started](#getting-started)
5. [API Reference](#api-reference)
6. [Binding and Validation](#binding-and-validation)
7. [Error Handling and Status Codes](#error-handling-and-status-codes)
8. [Design Decisions](#design-decisions)
9. [Testing](#testing)
10. [Postman Screenshots](#postman-screenshots)
11. [Limitations and Future Improvements](#limitations-and-future-improvements)

---

## Features

- Submit a leave request with employee details, leave type, start/end dates and reason
- Retrieve all requests, a single request by ID, or requests filtered by status
- Unique, auto-generated ID per request (`LR-0001`, `LR-0002`, ...)
- Every new request starts with the status `Pending`
- Layered validation: JSON binding, struct tags, custom rules and business rules
- Consistent JSON error responses with field-level details
- Thread-safe in-memory store (`sync.RWMutex`)
- Overlapping-leave detection for the same employee
- Automated tests and a Postman collection covering all scenarios

## Tech Stack

| Component | Technology |
|-----------|------------|
| Language | Go 1.21+ |
| Web framework | [Gin](https://github.com/gin-gonic/gin) |
| Validation | [go-playground/validator v10](https://github.com/go-playground/validator) (via Gin binding) |
| Storage | In-memory slice |
| API testing | Postman + Go `httptest` |

## Project Structure

```
leave-api/
├── main.go          # Entry point, router and route registration
├── models.go        # Structs, constants, status and error types
├── handlers.go      # HTTP handlers (request/response logic)
├── validation.go    # Custom validators, error translation, date rules
├── store.go         # Thread-safe in-memory storage
├── api_test.go      # Automated API tests
├── go.mod
├── postman/
│   └── Leave-Request-API.postman_collection.json
└── README.md
```

## Getting Started

**Prerequisites:** Go 1.21 or newer.

```bash
# 1. Install dependencies
go mod tidy

# 2. Run the server (default port 8080)
go run .

# Optional: use a different port
PORT=9000 go run .
```

Quick check:

```bash
curl http://localhost:8080/health
# {"status":"ok"}
```

---

## API Reference

Base URL: `http://localhost:8080`

| Method | Endpoint | Description | Success |
|--------|----------|-------------|---------|
| `POST` | `/leave-requests` | Submit a new leave request | `201 Created` |
| `GET` | `/leave-requests` | Retrieve all leave requests | `200 OK` |
| `GET` | `/leave-requests/:id` | Retrieve one request by ID | `200 OK` |
| `GET` | `/leave-requests/status/:status` | Filter by `Pending`, `Approved` or `Rejected` (case-insensitive) | `200 OK` |

### 1. Submit a leave request

`POST /leave-requests`

**Request body**

```json
{
  "employeeId": "EMP001",
  "employeeName": "Anjali Menon",
  "email": "anjali@example.com",
  "department": "Engineering",
  "leaveType": "Annual",
  "startDate": "2026-12-14",
  "endDate": "2026-12-16",
  "reason": "Family function"
}
```

| Field | Type | Required | Rules |
|-------|------|----------|-------|
| `employeeId` | string | Yes | Not blank, max 20 chars |
| `employeeName` | string | Yes | Not blank, 2-100 chars |
| `email` | string | Yes | Valid email format |
| `department` | string | No | Max 100 chars |
| `leaveType` | string | Yes | One of `Annual`, `Sick`, `Casual`, `Maternity`, `Paternity`, `Unpaid` |
| `startDate` | string | Yes | `YYYY-MM-DD`, not in the past |
| `endDate` | string | Yes | `YYYY-MM-DD`, on or after `startDate` |
| `reason` | string | Yes | Not blank, 5-500 chars |

Additional rule: a single request cannot exceed **90 days**.

**Response `201 Created`** (includes a `Location: /leave-requests/LR-0001` header)

```json
{
  "message": "leave request submitted successfully",
  "data": {
    "id": "LR-0001",
    "employeeId": "EMP001",
    "employeeName": "Anjali Menon",
    "email": "anjali@example.com",
    "department": "Engineering",
    "leaveType": "Annual",
    "startDate": "2026-12-14",
    "endDate": "2026-12-16",
    "totalDays": 3,
    "reason": "Family function",
    "status": "Pending",
    "createdAt": "2026-12-07T05:53:00.509699495Z"
  }
}
```

**Validation error `400 Bad Request`**

```json
{
  "error": "validation failed",
  "details": [
    { "field": "employeeId", "message": "is required" },
    { "field": "email", "message": "must be a valid email address" },
    { "field": "leaveType", "message": "must be one of: Annual, Sick, Casual, Maternity, Paternity, Unpaid" }
  ]
}
```

**Date-rule error `422 Unprocessable Entity`**

```json
{
  "error": "invalid date range",
  "details": [{ "field": "endDate", "message": "must be on or after startDate" }]
}
```

**Overlap error `409 Conflict`**

```json
{ "error": "leave dates overlap with an existing request (conflicts with LR-0001: 2026-12-14 to 2026-12-16)" }
```

### 2. Get all leave requests

`GET /leave-requests` returns `200 OK`:

```json
{ "count": 1, "data": [ { "id": "LR-0001", "...": "..." } ] }
```

An empty store returns `"data": []` (never `null`).

### 3. Get a leave request by ID

`GET /leave-requests/LR-0001` returns `200 OK` with `{ "data": { ... } }`.

Unknown ID returns `404 Not Found`:

```json
{ "error": "leave request 'LR-9999' not found" }
```

### 4. Filter by status

`GET /leave-requests/status/pending` returns `200 OK`:

```json
{ "status": "Pending", "count": 1, "data": [ { "id": "LR-0001", "...": "..." } ] }
```

A valid status with no matches returns `200` with an empty `data` array. An invalid status returns `400 Bad Request`:

```json
{
  "error": "invalid status 'foo'",
  "details": [{ "field": "status", "message": "must be one of: Pending, Approved, Rejected" }]
}
```

---

## Binding and Validation

### Binding: `ShouldBindJSON()`

Binding converts the raw JSON request body into a typed Go struct. The handler declares a
`CreateLeaveRequestInput` variable and calls `c.ShouldBindJSON(&in)`, which does two things in one step:

1. **Parses** the JSON body into the struct, mapping keys through the `json:"..."` tags.
2. **Validates** the struct using the `binding:"..."` tags.

`ShouldBindJSON` was chosen over `BindJSON` because it **returns the error** instead of automatically writing a
plain-text `400` response. This lets the API return its own consistent JSON error format.

A separate input struct (`CreateLeaveRequestInput`) is used instead of binding directly to the stored model. This
prevents clients from setting server-controlled fields such as `id`, `status` and `createdAt`.

### Validation: four layers

| Layer | Where | What it checks | HTTP status |
|-------|-------|----------------|-------------|
| **1. Struct tags** | `models.go` (`binding:"..."`) | Required fields, string length, email format, allowed leave types (`oneof`), date format (`datetime=2006-01-02`) | `400` |
| **2. Custom validator** | `validation.go` (`notblank`) | Rejects whitespace-only strings, which `required` alone accepts | `400` |
| **3. Business rules** | `validateDateRange()` | Start date not in the past, end date not before start date, max 90 days | `422` |
| **4. Store-level rule** | `store.Create()` | No overlap with the same employee's active (Pending/Approved) requests | `409` |

**Example struct tags**

```go
LeaveType string `json:"leaveType" binding:"required,oneof=Annual Sick Casual Maternity Paternity Unpaid"`
StartDate string `json:"startDate" binding:"required,datetime=2006-01-02"`
Reason    string `json:"reason"    binding:"required,notblank,min=5,max=500"`
```

**Why date-range rules are not struct tags:** rules that compare two fields (`endDate >= startDate`) or depend on
the current time (`startDate` not in the past) cannot be expressed cleanly in single-field tags, so they are
implemented as explicit logic after binding succeeds.

**Readable errors:** the raw validator output (for example `Key: 'CreateLeaveRequestInput.StartDate' Error:Field
validation for 'StartDate' failed on the 'datetime' tag`) is not client-friendly. `parseBindError()` converts it to
`{ "field": "startDate", "message": "must be a valid date in YYYY-MM-DD format" }`. A `RegisterTagNameFunc` hook makes
the validator report JSON field names rather than Go field names. Malformed JSON, an empty body and wrong data types
are each handled with their own clear message.

---

## Error Handling and Status Codes

| Code | Meaning | When it is returned |
|------|---------|---------------------|
| `200 OK` | Success | Successful GET requests |
| `201 Created` | Resource created | Successful POST |
| `400 Bad Request` | Invalid input | Malformed/empty JSON, failed struct-tag validation, invalid status filter |
| `404 Not Found` | Resource missing | Unknown request ID or unknown route |
| `409 Conflict` | State conflict | Overlapping leave dates for the same employee |
| `422 Unprocessable Entity` | Semantically invalid | Date logic errors (end before start, past start date, over 90 days) |
| `500 Internal Server Error` | Unexpected failure | Unhandled store error |

All errors use the same shape: `{ "error": "...", "details": [ { "field": "...", "message": "..." } ] }`
(`details` appears only when field-level information is available).

## Design Decisions

- **Separation of concerns:** routing (`main.go`), HTTP logic (`handlers.go`), validation (`validation.go`) and storage (`store.go`) live in separate files, so the in-memory slice can later be replaced by a database without touching the handlers.
- **Thread safety:** Gin handles requests concurrently, so the store uses a `sync.RWMutex`. The overlap check and the insert run under one lock, so two simultaneous requests cannot both pass the check.
- **Unique IDs:** a sequential counter (`LR-0001`) guaranteed unique under the lock, and easy to read and test.
- **Dates as `YYYY-MM-DD` strings:** avoids time-zone ambiguity for whole-day leave.
- **Case-insensitive status filter:** `pending` and `Pending` both work.
- **Defensive copies:** `All()` returns a copy of the slice so callers can never mutate stored data.

## Testing

### Automated tests

```bash
go test ./... -v
```

`api_test.go` covers the successful flow, every validation rule, overlap handling, 404s and the status filter, using
`net/http/httptest` against a fresh router and store per test.

### Postman

Import `postman/Leave-Request-API.postman_collection.json` into Postman.

- 19 requests grouped by endpoint, covering success and every error scenario
- Each request has test assertions (status code, response body, saved variables)
- Dates are generated automatically, so the collection never goes stale
- Restart the server before each full run, because data is held in memory
- Run all requests with the **Collection Runner**; they are ordered and later requests reuse the ID saved by the first

| # | Scenario | Expected |
|---|----------|----------|
| 1 | Submit valid request | 201, status `Pending`, ID generated |
| 2 | Second valid request (different employee) | 201 |
| 3 | Missing required fields | 400 |
| 4 | Invalid leave type | 400 |
| 5 | Invalid email | 400 |
| 6 | Invalid date format | 400 |
| 7 | Blank reason | 400 |
| 8 | Malformed JSON | 400 |
| 9 | Empty body | 400 |
| 10 | End date before start date | 422 |
| 11 | Start date in the past | 422 |
| 12 | Leave over 90 days | 422 |
| 13 | Overlapping leave, same employee | 409 |
| 14 | Get all requests | 200 |
| 15 | Get by ID | 200 |
| 16 | Get by unknown ID | 404 |
| 17 | Filter by `Pending` | 200 |
| 18 | Filter by `approved` (case-insensitive, empty) | 200 |
| 19 | Filter by invalid status | 400 |

## Postman Screenshots

Screenshots are stored in `docs/screenshots/`. Each shows the request and the response status code.

### Successful requests

| Scenario | Screenshot |
|----------|------------|
| Submit valid leave request (201) | ![Create valid](docs/screenshots/01-create-valid.png) |
| Get all leave requests (200) | ![Get all](docs/screenshots/02-get-all.png) |
| Get leave request by ID (200) | ![Get by ID](docs/screenshots/03-get-by-id.png) |
| Filter by status Pending (200) | ![Status filter](docs/screenshots/04-status-pending.png) |

### Failed requests

| Scenario | Screenshot |
|----------|------------|
| Missing required fields (400) | ![Missing fields](docs/screenshots/05-missing-fields.png) |
| Invalid leave type (400) | ![Invalid leave type](docs/screenshots/06-invalid-leave-type.png) |
| End date before start date (422) | ![Date range](docs/screenshots/07-end-before-start.png) |
| Overlapping leave (409) | ![Overlap](docs/screenshots/08-overlap.png) |
| Leave request not found (404) | ![Not found](docs/screenshots/09-not-found.png) |
| Invalid status filter (400) | ![Invalid status](docs/screenshots/10-invalid-status.png) |

### Collection run

![Collection runner](docs/screenshots/11-collection-runner.png)

## Limitations and Future Improvements

- **No persistence:** data is lost on restart. A database (PostgreSQL with GORM or `database/sql`) is the natural next step.
- **No approval workflow:** the status is always `Pending`. A `PATCH /leave-requests/:id/status` endpoint with role-based access would let managers approve or reject.
- **No authentication:** employee identity is taken from the request body. JWT authentication would derive it from the token.
- **No pagination:** list endpoints return everything. `limit`/`offset` parameters would help at scale.
- **Public holidays and weekends:** `totalDays` counts calendar days; a working-day calculation would be more realistic.
- **Leave balances:** no per-employee quota tracking yet.
