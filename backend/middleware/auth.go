package middleware

import (
	"errors"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/models"
	"gorm.io/gorm"
)

// authFailure: alasan token ditolak, siap dikirim sebagai respons.
type authFailure struct {
	status        int
	code, message string
	userID        uint // pemilik token yang sah tetapi ditolak, untuk audit log; 0 bila tidak diketahui
}

func unauthorized(message string) *authFailure {
	return &authFailure{status: fiber.StatusUnauthorized, code: "UNAUTHORIZED", message: message}
}

// authenticate memeriksa token, lalu akun pemiliknya di database. Dipakai kedua middleware di bawah.
func authenticate(c *fiber.Ctx) (*handlers.JWTClaims, *authFailure) {
	// Get Authorization header
	authHeader := c.Get("Authorization")
	if authHeader == "" {
		return nil, unauthorized("Token tidak ditemukan. Silakan login terlebih dahulu")
	}

	// Extract token from "Bearer <token>" format
	tokenParts := strings.Split(authHeader, " ")
	if len(tokenParts) != 2 || tokenParts[0] != "Bearer" {
		return nil, unauthorized("Format token tidak valid. Gunakan format: Bearer <token>")
	}

	// Parse and validate token
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "saveplate-secret-key-change-in-production" // Default untuk development
	}

	token, err := jwt.ParseWithClaims(tokenParts[1], &handlers.JWTClaims{}, func(token *jwt.Token) (interface{}, error) {
		// Validate signing method
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fiber.NewError(fiber.StatusUnauthorized, "Metode signing token tidak valid")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return nil, unauthorized("Token tidak valid atau sudah kadaluarsa")
	}

	// Extract claims
	claims, ok := token.Claims.(*handlers.JWTClaims)
	if !ok || !token.Valid {
		return nil, unauthorized("Token tidak valid")
	}

	const sessionEnded = "Sesi sudah berakhir. Silakan login kembali"
	var user models.User
	err = database.DB.Select("id", "email", "role", "status", "token_version").
		Where("id = ?", claims.UserID).Take(&user).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound):
		return nil, unauthorized(sessionEnded)
	case err != nil:
		return nil, &authFailure{status: fiber.StatusInternalServerError, code: "INTERNAL_ERROR", message: "Gagal memeriksa sesi. Coba lagi nanti"}
	case user.Status == models.StatusSuspended:
		return nil, &authFailure{fiber.StatusUnauthorized, "ACCOUNT_SUSPENDED", handlers.AccountSuspendedMessage, user.ID}
	case user.TokenVersion != claims.TokenVersion:
		return nil, &authFailure{fiber.StatusUnauthorized, "UNAUTHORIZED", sessionEnded, user.ID}
	}

	// Nilai dari database, supaya perubahan role langsung berlaku.
	claims.Email, claims.Role = user.Email, user.Role
	return claims, nil
}

// AuthMiddleware verifies JWT token and sets user claims in context
func AuthMiddleware(c *fiber.Ctx) error {
	claims, failure := authenticate(c)
	if failure != nil {
		if failure.userID != 0 {
			c.Locals(deniedUserID, failure.userID)
		}
		return c.Status(failure.status).JSON(handlers.APIResponse{
			Error: &handlers.ErrorInfo{Code: failure.code, Message: failure.message},
		})
	}

	// Store user claims in context for downstream handlers
	c.Locals("user", claims)

	return c.Next()
}

// OptionalAuthMiddleware is like AuthMiddleware but doesn't fail if no token
// Useful for endpoints that work both with and without authentication
func OptionalAuthMiddleware(c *fiber.Ctx) error {
	if claims, failure := authenticate(c); failure == nil {
		c.Locals("user", claims)
	}

	return c.Next()
}
