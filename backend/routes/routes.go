package routes

import (
	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/middleware"
	"github.com/saveplate/backend/models"
)

func SetupRoutes(app *fiber.App) {
	api := app.Group("/api")

	// Auth Routes (public) - Added by Alia (auth module)
	api.Post("/auth/register", handlers.RegisterHandler)
	api.Post("/auth/login", handlers.LoginHandler)
	api.Post("/auth/logout", middleware.AuthMiddleware, handlers.LogoutHandler)

	// Profile Routes (protected) - Added by Alia (admin module, BUG 2 fix)
	api.Get("/me", middleware.AuthMiddleware, handlers.GetProfileHandler)
	api.Patch("/me", middleware.AuthMiddleware, handlers.UpdateProfileHandler)
	// Onboarding minat pembeli (p_u^init AC-MFR)
	api.Get("/me/preferences", middleware.AuthMiddleware, middleware.RequireRole(models.RoleCustomer), handlers.GetFoodPreferencesHandler)
	api.Put("/me/preferences", middleware.AuthMiddleware, middleware.RequireRole(models.RoleCustomer), handlers.UpdateFoodPreferencesHandler)

	// Product, Order, Review, Redistribution, Waste Log & Analytics Insight routes live in main.go

	// Notifications (protected)
	notifications := api.Group("/notifications", middleware.AuthMiddleware)
	notifications.Get("/user/:user_id", handlers.GetNotificationsByUser)
	notifications.Get("/unread/:user_id", handlers.GetUnreadCount)
	notifications.Put("/:id/read", handlers.MarkAsRead)
	notifications.Put("/read-all/:user_id", handlers.MarkAllAsRead)

	// Analytics (protected - UMKM pemilik atau Admin)
	api.Get("/analytics/trend/:umkm_id", middleware.AuthMiddleware, handlers.RequireUmkmOwner, handlers.GetSalesTrend)

	// Dynamic Discount
	api.Post("/discount/calculate", handlers.CalculateDynamicDiscount)

	// Upload Image (protected)
	api.Post("/upload/image", middleware.AuthMiddleware, handlers.UploadImage)

	// UMKM Registration Routes (protected - wajib login)
	api.Post("/umkm/register", middleware.AuthMiddleware, handlers.ApplyUMKMHandler)

	// Admin Routes (protected with JWT + RBAC) - Added by Alia (admin module)
	admin := api.Group("/admin", middleware.AuthMiddleware, middleware.RequireRole(models.RoleAdmin))
	admin.Get("/reports/summary", handlers.GetAdminSummaryHandler)
	admin.Get("/umkm", handlers.GetUMKMListHandler)
	admin.Patch("/umkm/:id/verification", handlers.VerifyUMKMHandler)
	admin.Get("/users", handlers.GetUsersHandler)
	admin.Patch("/users/:id/warning", handlers.ModerateUserHandler)
	admin.Patch("/users/:id/suspend", handlers.ModerateUserHandler)
	admin.Get("/revenue", handlers.GetRevenueHandler)
	admin.Get("/revenue/export", handlers.ExportRevenueHandler)
	admin.Get("/products", handlers.GetProductsHandler)
	admin.Patch("/products/:id/status", handlers.ModerateProductHandler)
	admin.Get("/help-tickets", handlers.GetTicketsHandler)
	admin.Patch("/help-tickets/:id/status", handlers.UpdateTicketStatusHandler)
}
