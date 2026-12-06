// Package httpx implements the API response convention from PLAN.md section 10.4.
package httpx

import (
	"errors"
	"log/slog"

	"github.com/gofiber/fiber/v3"
)

// Envelope is the JSON shape of every API response.
type Envelope struct {
	Success bool   `json:"success"`
	Data    any    `json:"data,omitempty"`
	Meta    any    `json:"meta,omitempty"`
	Error   *Error `json:"error,omitempty"`
}

// Error is a machine-readable error code with a human-readable message.
// Details maps field names to the failed validation rule for VALIDATION_ERROR responses.
type Error struct {
	Code    string            `json:"code"`
	Message string            `json:"message"`
	Details map[string]string `json:"details,omitempty"`
}

// FailWithDetails writes an error envelope that includes per-field details.
func FailWithDetails(c fiber.Ctx, status int, code, message string, details map[string]string) error {
	return c.Status(status).JSON(Envelope{Success: false, Error: &Error{Code: code, Message: message, Details: details}})
}

// Page describes a slice of a larger result set.
type Page struct {
	Total  int64 `json:"total"`
	Limit  int   `json:"limit"`
	Offset int   `json:"offset"`
}

// OKPage writes a success envelope with pagination metadata.
func OKPage(c fiber.Ctx, data any, page Page) error {
	return c.Status(fiber.StatusOK).JSON(Envelope{Success: true, Data: data, Meta: page})
}

// ParsePage reads limit/offset query parameters, clamping them to sane bounds.
func ParsePage(c fiber.Ctx) (limit, offset int) {
	limit = fiber.Query(c, "limit", 50)
	offset = fiber.Query(c, "offset", 0)
	if limit < 1 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	if offset < 0 {
		offset = 0
	}
	return limit, offset
}

// OK writes a success envelope with the given status code.
func OK(c fiber.Ctx, status int, data any) error {
	return c.Status(status).JSON(Envelope{Success: true, Data: data})
}

// Fail writes an error envelope. Never pass internal details in message.
func Fail(c fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(Envelope{Success: false, Error: &Error{Code: code, Message: message}})
}

// AppError is a business-rule failure that maps directly to an HTTP error response.
// Services return it; handlers pass it up and ErrorHandler renders it.
type AppError struct {
	Status  int
	Code    string
	Message string
	Details map[string]string
}

// Error implements the error interface.
func (e *AppError) Error() string { return e.Code + ": " + e.Message }

// NewError creates an AppError.
func NewError(status int, code, message string) *AppError {
	return &AppError{Status: status, Code: code, Message: message}
}

// ErrorHandler converts unhandled errors into the error envelope without leaking internals.
func ErrorHandler(c fiber.Ctx, err error) error {
	var app *AppError
	if errors.As(err, &app) {
		return FailWithDetails(c, app.Status, app.Code, app.Message, app.Details)
	}
	var e *fiber.Error
	if errors.As(err, &e) {
		return Fail(c, e.Code, codeFor(e.Code), e.Message)
	}
	// Unexpected error: log details server-side only, never send them to the client.
	slog.Error("unhandled error", "error", err, "method", c.Method(), "path", c.Path())
	return Fail(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Internal server error")
}

func codeFor(status int) string {
	switch status {
	case fiber.StatusNotFound:
		return "NOT_FOUND"
	case fiber.StatusMethodNotAllowed:
		return "METHOD_NOT_ALLOWED"
	case fiber.StatusBadRequest:
		return "BAD_REQUEST"
	default:
		if status >= 500 {
			return "INTERNAL_ERROR"
		}
		return "REQUEST_ERROR"
	}
}
