package handlers

import (
	"errors"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/services"
)

type PaymentHandler struct {
	xenditService services.PaymentService
}

func NewPaymentHandler(xendit services.PaymentService) *PaymentHandler {
	return &PaymentHandler{
		xenditService: xendit,
	}
}

// XenditWebhook menangani callback dari Xendit
func (h *PaymentHandler) XenditWebhook(c *fiber.Ctx) error {
	db := services.GetDB()

	var payload map[string]interface{}
	if err := c.BodyParser(&payload); err != nil {
		return c.Status(400).JSON(fiber.Map{
			"error": "Invalid JSON payload",
		})
	}

	// Token kosong/salah (termasuk XENDIT_CALLBACK_TOKEN kosong di server) -> 401
	err := h.xenditService.HandleWebhook(db, payload, c.Get("x-callback-token"))
	if errors.Is(err, services.ErrInvalidCallbackToken) {
		return c.Status(401).JSON(fiber.Map{
			"error": "Invalid x-callback-token",
		})
	}
	if err != nil {
		// Internal server error - Xendit akan retry
		return c.Status(500).JSON(fiber.Map{
			"error": "Failed to process webhook",
		})
	}

	// Success - response 200 OK (Xendit tidak akan retry)
	return c.SendStatus(200)
}
