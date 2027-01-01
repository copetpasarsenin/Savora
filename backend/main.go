package main

import (
	"log"
	"os"

	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/fiber/v2/middleware/cors"
	"github.com/joho/godotenv"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/middleware"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/routes"
	"github.com/saveplate/backend/services"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		log.Println("⚠️ .env file not found, using environment variables")
	}

	// Sebelum apa pun menyentuh DB/scheduler: DB non-lokal hanya dengan APP_ENV=production dari proses.
	if err := services.GuardDBFromEnv(); err != nil {
		log.Fatalf("❌ %v", err)
	}

	// Pilih payment service sebelum konek DB: PAYMENT_MODE=dev dengan DB non-lokal harus mati di sini.
	paymentService, err := services.NewPaymentServiceFromEnv()
	if err != nil {
		log.Fatalf("❌ %v", err)
	}

	// Init database
	if err := services.InitDB(); err != nil {
		log.Fatalf("❌ Failed to initialize database: %v", err)
	}

	// Share connection: auth/admin handlers use database.DB, avoid duplicate connection
	// AutoMigrate dikelola terpusat di services.InitDB() (hanya jalan jika AUTO_MIGRATE=true)
	database.DB = services.GetDB()
	handlers.InitRanker()

	// Start cron jobs (auto-expire products)
	services.StartCronJobs()
	log.Println("✅ Cron jobs started")

	// Start scheduler (fallback payment expiry + no-show)
	go func() {
		scheduler := services.NewSchedulerService(services.GetDB())
		scheduler.RunScheduler()
	}()
	log.Println("✅ Scheduler started")

	// Setup Fiber app
	app := fiber.New()

	app.Use(cors.New(cors.Config{
		AllowOrigins: "*",
		AllowHeaders: "Origin, Content-Type, Accept, Authorization",
		AllowMethods: "GET, POST, PUT, PATCH, DELETE",
	}))

	// Setup routes (inline routes for order/payment/review/help-ticket - milik anggota lain)
	setupRoutes(app, paymentService)

	// Setup centralized routes (auth/admin - dari routes/routes.go)
	routes.SetupRoutes(app)

	port := os.Getenv("PORT")
	if port == "" {
		port = "8000"
	}

	log.Printf("🚀 Server running on port %s", port)
	log.Fatal(app.Listen(":" + port))
}

func setupRoutes(app *fiber.App, paymentService services.PaymentService) {
	// Paling awal, supaya berlaku untuk semua route di sini dan di routes/routes.go
	app.Use(middleware.AuditDenied)

	// Grup /api untuk semua route backend (konvensi final tim)
	api := app.Group("/api")

	// Product routes (read publik; mutasi wajib JWT + cek kepemilikan di handler)
	api.Get("/products/umkm/:umkm_id", middleware.OptionalAuthMiddleware, handlers.GetProductsByUMKM)
	api.Get("/products/marketplace", handlers.GetActiveMarketplaceProducts)
	api.Get("/products/marketplace/:id", handlers.GetMarketplaceProduct)
	api.Get("/products/recommended", middleware.OptionalAuthMiddleware, handlers.GetRecommendedProducts)
	api.Post("/products", middleware.AuthMiddleware, handlers.CreateProduct)
	api.Put("/products/:id", middleware.AuthMiddleware, handlers.UpdateProduct)
	api.Delete("/products/:id", middleware.AuthMiddleware, handlers.DeleteProduct)

	// Order routes (seluruh operasi order wajib JWT + cek kepemilikan di handler)
	orderHandler := handlers.NewOrderHandler(paymentService)
	api.Post("/orders", middleware.AuthMiddleware, middleware.RequireRole(models.RoleCustomer), orderHandler.CreateOrder)
	api.Get("/orders", middleware.AuthMiddleware, orderHandler.GetOrders)
	api.Get("/orders/:id", middleware.AuthMiddleware, orderHandler.GetOrderDetail)
	api.Patch("/orders/:id/status", middleware.AuthMiddleware, orderHandler.UpdateOrderStatus)
	api.Post("/orders/:id/validate-pickup", middleware.AuthMiddleware, orderHandler.ValidatePickupCode)

	// Verified-gram redistribution report (Algoritma 1: Wd, Wc, OBR, EC, audit per order)
	api.Get("/redistribution/report", middleware.AuthMiddleware, handlers.GetRedistributionReport)

	// Payment routes (webhook Xendit sekarang di /api/payments/xendit-webhook)
	paymentHandler := handlers.NewPaymentHandler(paymentService)
	api.Post("/payments/xendit-webhook", paymentHandler.XenditWebhook)

	// Review routes (CreateReview wajib JWT; baca publik)
	reviewHandler := handlers.NewReviewHandler()
	api.Post("/reviews", middleware.AuthMiddleware, reviewHandler.CreateReview)
	api.Get("/reviews/keywords/:umkm_id", reviewHandler.GetKeywordSafety)
	api.Get("/reviews/umkm/:umkm_id", reviewHandler.GetReviewsByUmkm)
	api.Get("/reviews/product/:product_id", reviewHandler.GetReviewsByProduct)

	// Help Ticket & Payment Log routes
	helpHandler := handlers.NewHelpTicketHandler()
	api.Post("/help-tickets", middleware.AuthMiddleware, helpHandler.CreateHelpTicket)
	api.Get("/help-tickets", middleware.AuthMiddleware, middleware.RequireRole(models.RoleAdmin), helpHandler.GetHelpTickets)
	api.Get("/payments/:payment_id/logs", middleware.AuthMiddleware, middleware.RequireRole(models.RoleAdmin), helpHandler.GetPaymentLogs)
	api.Patch("/help-tickets/:id/status", middleware.AuthMiddleware, middleware.RequireRole(models.RoleAdmin), helpHandler.UpdateTicketStatus)

	// Waste Log routes (Tugas 2)
	api.Get("/waste-logs/umkm/:umkm_id", middleware.AuthMiddleware, handlers.RequireUmkmOwner, handlers.GetWasteLogsByUMKM)
	api.Post("/waste-logs", middleware.AuthMiddleware, middleware.RequireRole(models.RoleUmkm), handlers.CreateWasteLog)

	// Analytics routes (Tugas 4)
	api.Get("/analytics/insight/:umkm_id", middleware.AuthMiddleware, handlers.RequireUmkmOwner, handlers.GetUmkmInsight)
	api.Get("/analytics/listing-metrics/:umkm_id", middleware.AuthMiddleware, handlers.RequireUmkmOwner, handlers.GetListingMetrics)
}
