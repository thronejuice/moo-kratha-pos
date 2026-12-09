package httpx

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"regexp"
	"strings"
	"sync"

	"github.com/go-playground/validator/v10"
	"github.com/gofiber/fiber/v3"
)

var usernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{3,50}$`)

var (
	validate     *validator.Validate
	validateOnce sync.Once
)

func validatorInstance() *validator.Validate {
	validateOnce.Do(func() {
		validate = validator.New(validator.WithRequiredStructEnabled())
		_ = validate.RegisterValidation("username", func(fl validator.FieldLevel) bool {
			return usernamePattern.MatchString(fl.Field().String())
		})
		// Report field names as they appear in JSON.
		validate.RegisterTagNameFunc(func(f reflect.StructField) string {
			name := strings.SplitN(f.Tag.Get("json"), ",", 2)[0]
			if name == "-" || name == "" {
				return f.Name
			}
			return name
		})
	})
	return validate
}

// BindJSON decodes the request body into dst (rejecting unknown fields and trailing data)
// and validates it with `validate` struct tags. On failure it returns an *AppError (HTTP 400)
// that handlers must return unchanged so ErrorHandler renders it.
func BindJSON(c fiber.Ctx, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(c.Body()))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return NewError(fiber.StatusBadRequest, "INVALID_JSON", "Request body is not valid JSON for this endpoint")
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return NewError(fiber.StatusBadRequest, "INVALID_JSON", "Request body must contain a single JSON object")
	}
	if err := validatorInstance().Struct(dst); err != nil {
		appErr := NewError(fiber.StatusBadRequest, "VALIDATION_ERROR", "Request validation failed")
		var verrs validator.ValidationErrors
		if errors.As(err, &verrs) {
			appErr.Details = make(map[string]string, len(verrs))
			for _, fe := range verrs {
				appErr.Details[fe.Field()] = fe.Tag()
			}
		}
		return appErr
	}
	return nil
}
