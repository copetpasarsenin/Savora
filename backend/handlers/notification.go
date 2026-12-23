package handlers

import (
	"errors"
	"log"
	"strconv"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"gorm.io/gorm"
)

// notifyUser mengirim notifikasi in-app. Kegagalan hanya dicatat di log, supaya tindakan yang
// memicunya (mis. moderasi Admin) tidak ikut gagal. userID = users.id, bukan id profil.
func notifyUser(userID uint, userRole, title, message string) {
	if err := services.CreateNotification(userID, userRole, title, message); err != nil {
		log.Printf("❌ Notifikasi %q untuk user %d gagal disimpan: %v", title, userID, err)
	}
}

func notificationError(c *fiber.Ctx, status int, code, message string) error {
	return c.Status(status).JSON(APIResponse{Success: false, Error: &ErrorInfo{Code: code, Message: message}})
}

func notificationClaims(c *fiber.Ctx) (*JWTClaims, bool) {
	claims, ok := c.Locals("user").(*JWTClaims)
	return claims, ok && claims != nil
}

// ownNotificationsOnly membungkus handler ber-:user_id: hanya pemilik akun yang boleh lewat (Admin pun tidak).
func ownNotificationsOnly(next func(c *fiber.Ctx, userID uint) error) fiber.Handler {
	return func(c *fiber.Ctx) error {
		claims, ok := notificationClaims(c)
		if !ok {
			return notificationError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Token tidak valid")
		}
		userID, err := strconv.ParseUint(c.Params("user_id"), 10, 32)
		if err != nil {
			return notificationError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "ID user tidak valid")
		}
		if uint(userID) != claims.UserID {
			return notificationError(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak berhak mengakses notifikasi akun lain")
		}
		return next(c, claims.UserID)
	}
}

// Notifikasi disaring berdasarkan user_id saja. user_role mencatat role saat dikirim, jadi kalau ikut
// disaring, notifikasi hilang begitu role akun berubah dari CUSTOMER ke UMKM.

// GetNotificationsByUser - GET /api/notifications/user/:user_id
var GetNotificationsByUser = ownNotificationsOnly(func(c *fiber.Ctx, userID uint) error {
	var notifications []models.Notification
	if err := services.GetDB().Where("user_id = ?", userID).
		Order("created_at desc, id desc").
		Limit(50).
		Find(&notifications).Error; err != nil {
		log.Printf("GetNotificationsByUser: %v", err)
		return notificationError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat notifikasi")
	}
	return c.JSON(notifications)
})

// GetUnreadCount - GET /api/notifications/unread/:user_id
var GetUnreadCount = ownNotificationsOnly(func(c *fiber.Ctx, userID uint) error {
	var count int64
	if err := services.GetDB().Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Count(&count).Error; err != nil {
		log.Printf("GetUnreadCount: %v", err)
		return notificationError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memuat notifikasi")
	}
	return c.JSON(fiber.Map{"count": count})
})

// MarkAsRead - PUT /api/notifications/:id/read
func MarkAsRead(c *fiber.Ctx) error {
	claims, ok := notificationClaims(c)
	if !ok {
		return notificationError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Token tidak valid")
	}
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil {
		return notificationError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", "ID notifikasi tidak valid")
	}

	var notification models.Notification
	err = services.GetDB().First(&notification, id).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return notificationError(c, fiber.StatusNotFound, "NOTIFICATION_NOT_FOUND", "Notifikasi tidak ditemukan")
	}
	if err == nil && notification.UserID != claims.UserID {
		return notificationError(c, fiber.StatusForbidden, "FORBIDDEN", "Anda tidak berhak mengubah notifikasi akun lain")
	}
	if err == nil {
		err = services.GetDB().Model(&notification).Update("is_read", true).Error
	}
	if err != nil {
		log.Printf("MarkAsRead: %v", err)
		return notificationError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memperbarui notifikasi")
	}
	return c.JSON(fiber.Map{"message": "Notification marked as read"})
}

// MarkAllAsRead - PUT /api/notifications/read-all/:user_id
var MarkAllAsRead = ownNotificationsOnly(func(c *fiber.Ctx, userID uint) error {
	if err := services.GetDB().Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Update("is_read", true).Error; err != nil {
		log.Printf("MarkAllAsRead: %v", err)
		return notificationError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Gagal memperbarui notifikasi")
	}
	return c.JSON(fiber.Map{"message": "All notifications marked as read"})
})
