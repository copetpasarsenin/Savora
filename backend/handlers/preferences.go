package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"gorm.io/gorm"
)

// Onboarding minat pembeli = p_u^init AC-MFR (Pers. 11; Table II USER_COLD_START_ONBOARDING).
// GET/PUT /api/me/preferences, AuthMiddleware + RequireRole(CUSTOMER).
// food_interests: null = belum menjawab, [] = dilewati, selain itu nama atribut x_i (klaster + tag).

type foodPreferencesRequest struct {
	FoodInterests *[]string `json:"food_interests"`
}

func foodPreferencesResponse(c *fiber.Ctx, interests []string) error {
	return c.JSON(APIResponse{Success: true, Data: fiber.Map{
		"food_interests": interests,
		"answered":       interests != nil,
	}})
}

func preferencesError(c *fiber.Ctx, status int, code, msg string) error {
	return c.Status(status).JSON(APIResponse{Success: false, Error: &ErrorInfo{Code: code, Message: msg}})
}

func GetFoodPreferencesHandler(c *fiber.Ctx) error {
	claims, ok := c.Locals("user").(*JWTClaims)
	if !ok {
		return preferencesError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Token tidak valid")
	}
	var cp models.CustomerProfile
	if err := database.DB.Select("food_interests").Where("user_id = ?", claims.UserID).Limit(1).Find(&cp).Error; err != nil {
		return preferencesError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Gagal membaca preferensi")
	}
	return foodPreferencesResponse(c, cp.FoodInterests)
}

func UpdateFoodPreferencesHandler(c *fiber.Ctx) error {
	claims, ok := c.Locals("user").(*JWTClaims)
	if !ok {
		return preferencesError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Token tidak valid")
	}
	var req foodPreferencesRequest
	if err := c.BodyParser(&req); err != nil || req.FoodInterests == nil {
		return preferencesError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "food_interests wajib berupa array (kosong = lewati)")
	}
	interests, err := services.NormalizeFoodInterests(*req.FoodInterests)
	if err != nil {
		return preferencesError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", err.Error())
	}

	var cp models.CustomerProfile
	err = database.DB.Where("user_id = ?", claims.UserID).First(&cp).Error
	switch {
	case errors.Is(err, gorm.ErrRecordNotFound): // akun lama tanpa baris customer_profiles
		err = database.DB.Create(&models.CustomerProfile{UserID: claims.UserID, FoodInterests: interests}).Error
	case err == nil:
		err = database.DB.Model(&cp).Select("food_interests").Updates(models.CustomerProfile{FoodInterests: interests}).Error
	}
	if err != nil {
		return preferencesError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Gagal menyimpan preferensi")
	}
	return foodPreferencesResponse(c, interests)
}
