package handlers

import (
	"github.com/gofiber/fiber/v2"
)

func apiError(c *fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(APIResponse{Error: &ErrorInfo{Code: code, Message: message}})
}

// RequireUmkmOwner menjaga route ber-:umkm_id (= users.id): hanya UMKM pemilik atau Admin yang lewat.
// Dipasang setelah AuthMiddleware, sebelum handler menjalankan query atau memanggil LLM.
func RequireUmkmOwner(c *fiber.Ctx) error {
	claims, ok := c.Locals("user").(*JWTClaims)
	if !ok {
		return apiError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Token tidak valid")
	}
	umkmID, ok := paramID(c, "umkm_id")
	if !ok {
		return apiError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "ID tidak valid")
	}
	if !canManageProduct(claims, umkmID) {
		return apiError(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak berhak mengakses data UMKM ini")
	}
	return c.Next()
}
