package routes

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/models"
)

// /api/me/preferences wajib JWT dan role CUSTOMER (ditolak sebelum handler menyentuh DB).
func TestFoodPreferencesRouteAuth(t *testing.T) {
	t.Setenv("JWT_SECRET", "test-secret")
	app := fiber.New()
	SetupRoutes(app)

	token := func(role string) string {
		s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, handlers.JWTClaims{
			UserID: 1, Role: role,
			RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Hour))},
		}).SignedString([]byte("test-secret"))
		if err != nil {
			t.Fatal(err)
		}
		return "Bearer " + s
	}
	cases := []struct {
		method, auth string
		want         int
	}{
		{http.MethodGet, "", 401},
		{http.MethodPut, "", 401},
		{http.MethodGet, "Bearer bukan-token", 401},
		{http.MethodGet, token(models.RoleUmkm), 403},
		{http.MethodPut, token(models.RoleAdmin), 403},
	}
	for _, c := range cases {
		req := httptest.NewRequest(c.method, "/api/me/preferences", nil)
		if c.auth != "" {
			req.Header.Set("Authorization", c.auth)
		}
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatal(err)
		}
		if resp.StatusCode != c.want {
			t.Errorf("%s auth=%.20q: %d, want %d", c.method, c.auth, resp.StatusCode, c.want)
		}
	}
}
