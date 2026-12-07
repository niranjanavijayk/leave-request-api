package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"
	"time"

	"github.com/gin-gonic/gin/binding"
	"github.com/go-playground/validator/v10"
)

// registerValidators customises Gin's underlying validator:
//   - reports JSON field names (e.g. "startDate") instead of Go field names
//   - adds a "notblank" rule so whitespace-only strings are rejected
func registerValidators() {
	v, ok := binding.Validator.Engine().(*validator.Validate)
	if !ok {
		return
	}

	v.RegisterTagNameFunc(func(f reflect.StructField) string {
		name := strings.SplitN(f.Tag.Get("json"), ",", 2)[0]
		if name == "" || name == "-" {
			return f.Name
		}
		return name
	})

	_ = v.RegisterValidation("notblank", func(fl validator.FieldLevel) bool {
		return strings.TrimSpace(fl.Field().String()) != ""
	})
}

// parseBindError converts an error returned by ShouldBindJSON into a
// client-friendly summary plus per-field details.
func parseBindError(err error) (string, []FieldError) {
	var verrs validator.ValidationErrors
	if errors.As(err, &verrs) {
		details := make([]FieldError, 0, len(verrs))
		for _, fe := range verrs {
			details = append(details, FieldError{Field: fe.Field(), Message: fieldMessage(fe)})
		}
		return "validation failed", details
	}

	var syntaxErr *json.SyntaxError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.Is(err, io.EOF):
		return "request body is empty", nil
	case errors.As(err, &syntaxErr), errors.Is(err, io.ErrUnexpectedEOF):
		return "malformed JSON in request body", nil
	case errors.As(err, &typeErr):
		return "validation failed", []FieldError{{
			Field:   typeErr.Field,
			Message: fmt.Sprintf("must be of type %s", typeErr.Type.String()),
		}}
	default:
		return "invalid request body", nil
	}
}

// fieldMessage maps a validator tag to a readable message.
func fieldMessage(fe validator.FieldError) string {
	switch fe.Tag() {
	case "required":
		return "is required"
	case "notblank":
		return "must not be blank"
	case "email":
		return "must be a valid email address"
	case "min":
		return fmt.Sprintf("must be at least %s characters long", fe.Param())
	case "max":
		return fmt.Sprintf("must be at most %s characters long", fe.Param())
	case "oneof":
		return fmt.Sprintf("must be one of: %s", strings.ReplaceAll(fe.Param(), " ", ", "))
	case "datetime":
		return "must be a valid date in YYYY-MM-DD format"
	default:
		return fmt.Sprintf("failed validation rule '%s'", fe.Tag())
	}
}

// validateDateRange applies the business rules that struct tags cannot express:
//   - startDate cannot be in the past
//   - endDate must be on or after startDate
//   - a single request cannot exceed maxLeaveDays
//
// It returns the parsed dates and the inclusive number of days.
func validateDateRange(startStr, endStr string, now time.Time) (start, end time.Time, days int, errs []FieldError) {
	start, errStart := time.Parse(dateLayout, startStr)
	end, errEnd := time.Parse(dateLayout, endStr)
	if errStart != nil {
		errs = append(errs, FieldError{Field: "startDate", Message: "must be a valid date in YYYY-MM-DD format"})
	}
	if errEnd != nil {
		errs = append(errs, FieldError{Field: "endDate", Message: "must be a valid date in YYYY-MM-DD format"})
	}
	if len(errs) > 0 {
		return
	}

	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)

	if start.Before(today) {
		errs = append(errs, FieldError{Field: "startDate", Message: "cannot be in the past"})
	}
	if end.Before(start) {
		errs = append(errs, FieldError{Field: "endDate", Message: "must be on or after startDate"})
		return
	}

	days = int(end.Sub(start).Hours()/24) + 1
	if days > maxLeaveDays {
		errs = append(errs, FieldError{
			Field:   "endDate",
			Message: fmt.Sprintf("leave cannot exceed %d days (requested %d)", maxLeaveDays, days),
		})
	}
	return
}
