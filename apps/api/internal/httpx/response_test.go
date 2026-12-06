package httpx

import (
	"errors"
	"net/http/httptest"
	"testing"

	"github.com/gofiber/fiber/v3"
)

func TestCodeFor(t *testing.T) {
	cases := map[int]string{404: "NOT_FOUND", 405: "METHOD_NOT_ALLOWED", 400: "BAD_REQUEST", 503: "INTERNAL_ERROR", 409: "REQUEST_ERROR"}
	for status, want := range cases {
		if got := codeFor(status); got != want {
			t.Errorf("codeFor(%d) = %s, want %s", status, got, want)
		}
	}
}

func TestErrorHandlerHidesInternalErrors(t *testing.T) {
	app := fiber.New(fiber.Config{ErrorHandler: ErrorHandler})
	app.Get("/boom", func(fiber.Ctx) error { return errors.New("secret db password leaked") })
	resp, err := app.Test(httptest.NewRequest("GET", "/boom", nil))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != 500 {
		t.Fatalf("expected 500, got %d", resp.StatusCode)
	}
	body := make([]byte, 512)
	n, _ := resp.Body.Read(body)
	if string(body[:n]) != `{"success":false,"error":{"code":"INTERNAL_ERROR","message":"Internal server error"}}` {
		t.Fatalf("unexpected body: %s", body[:n])
	}
}
