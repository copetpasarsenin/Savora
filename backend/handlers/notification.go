package handlers

import (
	"errors"
	"log"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"gorm.io/gorm"
)

// ownNotificationsOnly membungkus handler ber-:user_id: hanya pemilik akun yang lewat, Admin pun tidak.
// Notifikasi disaring dengan user_id saja karena penulisan user_role di database tidak seragam.
func ownNotificationsOnly(next func(c *fiber.Ctx, userID uint) error) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := c.Locals("user").(*JWTClaims)
		if !ok {
			return apiError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Token tidak valid")
		}
		userID, ok := paramID(c, "user_id")
		if !ok {
			return apiError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "ID tidak valid")
		}
		if userID != claims.UserID {
			return apiError(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak berhak mengakses notifikasi akun lain")
		}
		return next(c, claims.UserID)
	}
}

// GetNotificationsByUser - GET /api/notifications/user/:user_id
var GetNotificationsByUser = ownNotificationsOnly(func(c *fiber.Ctx, userID uint) error {
	var notifications []models.Notification
	if err := services.GetDB().Where("user_id = ?", userID).
		Order("created_at desc").
		Limit(50).
		Find(&notifications).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(notifications)
})

// GetUnreadCount - GET /api/notifications/unread/:user_id
var GetUnreadCount = ownNotificationsOnly(func(c *fiber.Ctx, userID uint) error {
	var count int64
	if err := services.GetDB().Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Count(&count).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"count": count})
})

// MarkAsRead - PUT /api/notifications/:id/read
func MarkAsRead(c *fiber.Ctx) error {
	claims, ok := c.Locals("user").(*JWTClaims)
	if !ok {
		return apiError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Token tidak valid")
	}
	id, ok := paramID(c, "id")
	if !ok {
		return apiError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "ID tidak valid")
	}

	var notification models.Notification
	err := services.GetDB().Select("user_id").First(&notification, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return apiError(c, fiber.StatusNotFound, "NOTIFICATION_NOT_FOUND", "Notifikasi tidak ditemukan")
	}
	if err != nil {
		log.Printf("MarkAsRead: %v", err)
		return apiError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat notifikasi")
	}
	if notification.UserID != claims.UserID {
		return apiError(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak berhak mengubah notifikasi akun lain")
	}

	if err := services.GetDB().Model(&models.Notification{}).
		Where("id = ? AND user_id = ?", id, claims.UserID).
		Update("is_read", true).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"message": "Notification marked as read"})
}

// MarkAllAsRead - PUT /api/notifications/read-all/:user_id
var MarkAllAsRead = ownNotificationsOnly(func(c *fiber.Ctx, userID uint) error {
	if err := services.GetDB().Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Update("is_read", true).Error; err != nil {
		return c.Status(500).JSON(fiber.Map{"error": err.Error()})
	}

	return c.JSON(fiber.Map{"message": "All notifications marked as read"})
})
