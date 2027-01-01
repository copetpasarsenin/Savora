package middleware

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
)

// deniedUserID: kunci c.Locals untuk pemilik token sah yang ditolak AuthMiddleware.
const deniedUserID = "denied_user_id"

const maxAuditPath = 200 // byte

// AuditDenied mencatat setiap respons 401 dan 403 sebagai ACCESS_DENIED. Dipasang sebelum semua route.
func AuditDenied(c *fiber.Ctx) error {
	err := c.Next()
	status := c.Response().StatusCode()
	var fe *fiber.Error
	if errors.As(err, &fe) {
		status = fe.Code // respons baru ditulis ErrorHandler setelah middleware ini selesai
	}
	if status != fiber.StatusUnauthorized && status != fiber.StatusForbidden {
		return err
	}
	// LoginHandler mencatat sendiri penolakannya. Path route dipakai karena URL bisa ditulis dengan huruf lain.
	if c.Route().Path == "/api/auth/login" || !services.AllowDeniedAudit(database.DB, c.IP()) {
		return err
	}

	entry := models.AuditLog{Action: "ACCESS_DENIED", TargetType: "ROUTE", Result: services.AuditDenied, IP: c.IP()}
	if claims, ok := c.Locals("user").(*handlers.JWTClaims); ok {
		entry.ActorID = claims.UserID
	} else if id, ok := c.Locals(deniedUserID).(uint); ok {
		entry.ActorID = id
	}
	entry.Note = fmt.Sprintf("status %d", status)
	if code := errorCode(c.Response().Body()); code != "" {
		entry.Note += ", kode " + code
	}
	path := c.Path() // tanpa query string
	entry.Note += fmt.Sprintf(", %s %s", c.Method(), path[:min(len(path), maxAuditPath)])
	services.WriteAuditLog(database.DB, entry)
	return err
}

// errorCode membaca kode dari kedua bentuk respons error: {"error":{"code":...}} dan {"error":"...","code":...}.
func errorCode(body []byte) string {
	var flat struct {
		Code  string          `json:"code"`
		Error json.RawMessage `json:"error"`
	}
	_ = json.Unmarshal(body, &flat)
	if flat.Code == "" {
		_ = json.Unmarshal(flat.Error, &flat)
	}
	return flat.Code
}
