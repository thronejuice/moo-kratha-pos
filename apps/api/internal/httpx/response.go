// Package httpx implements the API response convention from PLAN.md section 10.4.
package httpx

import (
	"errors"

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
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// OK writes a success envelope with the given status code.
func OK(c fiber.Ctx, status int, data any) error {
	return c.Status(status).JSON(Envelope{Success: true, Data: data})
}

// Fail writes an error envelope. Never pass internal details in message.
func Fail(c fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(Envelope{Success: false, Error: &Error{Code: code, Message: message}})
}

// ErrorHandler converts unhandled errors into the error envelope without leaking internals.
func ErrorHandler(c fiber.Ctx, err error) error {
	var e *fiber.Error
	if errors.As(err, &e) {
		return Fail(c, e.Code, codeFor(e.Code), e.Message)
	}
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
