package main

import (
	"errors"
	"log"
	"os"
	"time"

	"github.com/joho/godotenv"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/handlers"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"gorm.io/gorm"
)

// Diambil sebelum main() memuat .env: ALLOW_PROD_SEED di .env tidak berlaku.
var allowProdSeedAtStart = os.Getenv("ALLOW_PROD_SEED")

func main() {
	log.Println("🌱 Memulai presentation seed (non-destruktif & idempoten)...")

	if err := godotenv.Load(".env"); err != nil {
		log.Println("⚠️ .env tidak ditemukan, memakai environment variables")
	}

	if err := services.GuardProdSeedFromEnv(allowProdSeedAtStart); err != nil {
		log.Fatalf("❌ %v", err)
	}
	if err := services.InitDB(); err != nil {
		log.Fatalf("❌ Gagal koneksi database: %v", err)
	}
	db := services.GetDB()
	database.DB = db

	// 1. Find-or-create 6 akun inti (3 role: ADMIN, UMKM, CUSTOMER)
	ensureUser(db, "Admin SavePlate", "admin@savora.com", "admin123", models.RoleAdmin)

	umkm1 := ensureUser(db, "Bu Lestari", "umkm@savora.com", "umkm123", models.RoleUmkm)
	ensureUMKMProfile(db, umkm1.ID, models.UMKMProfile{
		UserID:               umkm1.ID,
		NamaBisnis:           "Warung Bu Lestari",
		JenisBisnis:          "restoran",
		AlamatOperasional:    "Jl. Mangga Dua No. 45, Jakarta Utara",
		KontakTelepon:        "081234567892",
		EstimasiVolumeSampah: "40 kg/hari",
		JamOperasional:       "08:00-21:00",
		VerificationStatus:   "APPROVED",
	})

	umkm2 := ensureUser(db, "Pak Hendra", "bakery@savora.com", "bakery123", models.RoleUmkm)
	ensureUMKMProfile(db, umkm2.ID, models.UMKMProfile{
		UserID:               umkm2.ID,
		NamaBisnis:           "Roti Kayu Artisan Bakery",
		JenisBisnis:          "bakery",
		AlamatOperasional:    "Jl. Pandega Marta No. 34, Sleman, Yogyakarta",
		KontakTelepon:        "081345678901",
		EstimasiVolumeSampah: "25 kg/hari",
		JamOperasional:       "06:00-20:00",
		VerificationStatus:   "APPROVED",
	})

	custBudi := ensureUser(db, "Budi Santoso", "customer@savora.com", "customer123", models.RoleCustomer)
	ensureCustomerProfile(db, custBudi.ID, "081234567890", "Jl. Sudirman No. 123, Jakarta Pusat")

	custSiti := ensureUser(db, "Siti Rahma", "siti@savora.com", "customer123", models.RoleCustomer)
	ensureCustomerProfile(db, custSiti.ID, "081298765432", "Jl. Gejayan No. 18, Yogyakarta")

	custAndi := ensureUser(db, "Andi Pratama", "andi@savora.com", "customer123", models.RoleCustomer)
	ensureCustomerProfile(db, custAndi.ID, "081377889900", "Jl. Kaliurang KM 6, Sleman")

	// 2. Upsert 8 produk surplus aktif (campuran Fresh, Layak Dijual, Segera Dijual)
	now := time.Now()
	// shortcut: window kedaluwarsa 10-30 hari untuk testing panjang, kembalikan ke skala jam sebelum demo final jika perlu
	productSpecs := []models.Product{
		{
			UmkmID:             umkm1.ID,
			Name:               "Nasi Goreng Kampung Surplus",
			Category:           "Nasi",
			Description:        "Nasi goreng kampung hangat dengan telur dan ayam suwir.",
			PhotoURL:           "https://images.unsplash.com/photo-1512058564366-18510be2db19?auto=format&fit=crop&w=1200&q=85",
			OriginalPrice:      28000,
			RescuePrice:        14000,
			MinPrice:           10000,
			Stock:              6,
			WeightPerPortion:   350,
			PickupAddress:      "Jl. Mangga Dua No. 45, Jakarta Utara",
			PackagingCondition: "Baik",
			StorageMethod:      "Sesuai",
			ProductionTime:     timePtr(now.Add(-24 * time.Hour)),
			ExpiresAt:          timePtr(now.Add(21 * 24 * time.Hour)),
			Status:             models.ProductStatusAktif,
		},
		{
			UmkmID:             umkm1.ID,
			Name:               "Ayam Bakar Madu + Nasi",
			Category:           "Nasi",
			Description:        "Paket ayam bakar madu lengkap dengan nasi hangat dan sambal.",
			PhotoURL:           "https://images.unsplash.com/photo-1603894584373-5ac82b2ae398?auto=format&fit=crop&w=1200&q=85",
			OriginalPrice:      32000,
			RescuePrice:        16000,
			MinPrice:           11000,
			Stock:              5,
			WeightPerPortion:   380,
			PickupAddress:      "Jl. Mangga Dua No. 45, Jakarta Utara",
			PackagingCondition: "Baik",
			StorageMethod:      "Sesuai",
			ProductionTime:     timePtr(now.Add(-24 * time.Hour)),
			ExpiresAt:          timePtr(now.Add(24 * 24 * time.Hour)),
			Status:             models.ProductStatusAktif,
		},
		{
			UmkmID:             umkm1.ID,
			Name:               "Soto Ayam Lamongan Hangat",
			Category:           "Nasi",
			Description:        "Soto ayam kuah bening dengan suwiran ayam, telur, dan koya gurih.",
			PhotoURL:           "https://images.unsplash.com/photo-1604908176997-125f25cc6f3d?auto=format&fit=crop&w=1200&q=85",
			OriginalPrice:      24000,
			RescuePrice:        12000,
			MinPrice:           9000,
			Stock:              7,
			WeightPerPortion:   400,
			PickupAddress:      "Jl. Mangga Dua No. 45, Jakarta Utara",
			PackagingCondition: "Baik",
			StorageMethod:      "Sesuai",
			ProductionTime:     timePtr(now.Add(-10 * 24 * time.Hour)),
			ExpiresAt:          timePtr(now.Add(14 * 24 * time.Hour)),
			Status:             models.ProductStatusAktif,
		},
		{
			UmkmID:             umkm1.ID,
			Name:               "Paket Gorengan Sore Hemat",
			Category:           "Snack",
			Description:        "Isi 10 gorengan renyah (bakwan, tahu isi, risol, tempe mendoan).",
			PhotoURL:           "https://images.unsplash.com/photo-1601050690597-df0568f70950?auto=format&fit=crop&w=1200&q=85",
			OriginalPrice:      16000,
			RescuePrice:        7000,
			MinPrice:           5000,
			Stock:              10,
			WeightPerPortion:   250,
			PickupAddress:      "Jl. Mangga Dua No. 45, Jakarta Utara",
			PackagingCondition: "Baik",
			StorageMethod:      "Sesuai",
			ProductionTime:     timePtr(now.Add(-25 * 24 * time.Hour)),
			ExpiresAt:          timePtr(now.Add(10 * 24 * time.Hour)),
			Status:             models.ProductStatusAktif,
		},
		{
			UmkmID:             umkm2.ID,
			Name:               "Roti Sourdough Coklat Surplus",
			Category:           "Bakery",
			Description:        "Roti sourdough lembut dengan isian coklat panggang.",
			PhotoURL:           "https://images.unsplash.com/photo-1509440159596-0249088772ff?auto=format&fit=crop&w=1200&q=85",
			OriginalPrice:      40000,
			RescuePrice:        18000,
			MinPrice:           12000,
			Stock:              4,
			WeightPerPortion:   250,
			PickupAddress:      "Jl. Pandega Marta No. 34, Sleman, Yogyakarta",
			PackagingCondition: "Baik",
			StorageMethod:      "Sesuai",
			ProductionTime:     timePtr(now.Add(-48 * time.Hour)),
			ExpiresAt:          timePtr(now.Add(30 * 24 * time.Hour)),
			Status:             models.ProductStatusAktif,
		},
		{
			UmkmID:             umkm2.ID,
			Name:               "Croissant Butter & Almond",
			Category:           "Bakery",
			Description:        "Croissant berlapis renyah dengan taburan almond panggang.",
			PhotoURL:           "https://images.unsplash.com/photo-1555507036-ab1f4038808a?auto=format&fit=crop&w=1200&q=85",
			OriginalPrice:      36000,
			RescuePrice:        17000,
			MinPrice:           12000,
			Stock:              5,
			WeightPerPortion:   200,
			PickupAddress:      "Jl. Pandega Marta No. 34, Sleman, Yogyakarta",
			PackagingCondition: "Baik",
			StorageMethod:      "Sesuai",
			ProductionTime:     timePtr(now.Add(-12 * 24 * time.Hour)),
			ExpiresAt:          timePtr(now.Add(16 * 24 * time.Hour)),
			Status:             models.ProductStatusAktif,
		},
		{
			UmkmID:             umkm2.ID,
			Name:               "Fresh Salad Bowl & Dressing",
			Category:           "Vegan",
			Description:        "Salad sayuran segar hidroponik dengan dressing wijen sangrai.",
			PhotoURL:           "https://images.unsplash.com/photo-1512621776951-a57141f2eefd?auto=format&fit=crop&w=1200&q=85",
			OriginalPrice:      38000,
			RescuePrice:        19000,
			MinPrice:           14000,
			Stock:              5,
			WeightPerPortion:   300,
			PickupAddress:      "Jl. Pandega Marta No. 34, Sleman, Yogyakarta",
			PackagingCondition: "Baik",
			StorageMethod:      "Sesuai",
			ProductionTime:     timePtr(now.Add(-24 * time.Hour)),
			ExpiresAt:          timePtr(now.Add(18 * 24 * time.Hour)),
			Status:             models.ProductStatusAktif,
		},
		{
			UmkmID:             umkm2.ID,
			Name:               "Es Kopi Susu & Brownies",
			Category:           "Drinks",
			Description:        "Paket kopi susu gula aren sealed dengan 2 potong brownies panggang.",
			PhotoURL:           "https://images.unsplash.com/photo-1576092768241-dec231879fc3?auto=format&fit=crop&w=1200&q=85",
			OriginalPrice:      34000,
			RescuePrice:        15000,
			MinPrice:           10000,
			Stock:              6,
			WeightPerPortion:   280,
			PickupAddress:      "Jl. Pandega Marta No. 34, Sleman, Yogyakarta",
			PackagingCondition: "Baik",
			StorageMethod:      "Sesuai",
			ProductionTime:     timePtr(now.Add(-24 * 24 * time.Hour)),
			ExpiresAt:          timePtr(now.Add(10 * 24 * time.Hour)),
			Status:             models.ProductStatusAktif,
		},
	}

	productsByName := make(map[string]models.Product, len(productSpecs))
	for _, spec := range productSpecs {
		saved := upsertProduct(db, spec)
		productsByName[saved.Name] = saved
		log.Printf("✓ Produk aktif: [%d] %s (umkm=%d, trust=%s, stok=%d)",
			saved.ID, saved.Name, saved.UmkmID, saved.FoodTrustStatus, saved.Stock)
	}

	// 3. Upsert 6 order realistis (Verified-Gram C1-C7, unreviewed COMPLETED, READY_FOR_PICKUP DEMO2026, NO_SHOW)
	nasiGoreng := productsByName["Nasi Goreng Kampung Surplus"]
	ayamBakar := productsByName["Ayam Bakar Madu + Nasi"]
	sotoAyam := productsByName["Soto Ayam Lamongan Hangat"]
	gorengan := productsByName["Paket Gorengan Sore Hemat"]

	ord1 := upsertOrderByPickupCode(db, "PRES0001", models.Order{
		ProductID:                nasiGoreng.ID,
		CustomerID:               custBudi.ID,
		Quantity:                 2,
		Subtotal:                 nasiGoreng.RescuePrice * 2,
		ServiceFee:               nasiGoreng.RescuePrice * 2 * 0.05,
		TotalPrice:               nasiGoreng.RescuePrice * 2 * 1.05,
		PaymentMethod:            "XENDIT_SANDBOX",
		PaymentStatus:            models.PaymentPaid,
		ReservedUntil:            now.Add(-4 * time.Hour),
		PickupDeadline:           timePtr(now.Add(-2 * time.Hour)),
		WeightPerPortionSnapshot: nasiGoreng.WeightPerPortion,
		Status:                   models.OrderCompleted,
		PaidAt:                   timePtr(now.Add(-3*time.Hour - 30*time.Minute)),
		CompletedAt:              timePtr(now.Add(-3 * time.Hour)),
	})
	ord2 := upsertOrderByPickupCode(db, "PRES0002", models.Order{
		ProductID:                ayamBakar.ID,
		CustomerID:               custSiti.ID,
		Quantity:                 2,
		Subtotal:                 ayamBakar.RescuePrice * 2,
		ServiceFee:               ayamBakar.RescuePrice * 2 * 0.05,
		TotalPrice:               ayamBakar.RescuePrice * 2 * 1.05,
		PaymentMethod:            "XENDIT_SANDBOX",
		PaymentStatus:            models.PaymentPaid,
		ReservedUntil:            now.Add(-3 * time.Hour),
		PickupDeadline:           timePtr(now.Add(-1 * time.Hour)),
		WeightPerPortionSnapshot: ayamBakar.WeightPerPortion,
		Status:                   models.OrderCompleted,
		PaidAt:                   timePtr(now.Add(-2*time.Hour - 30*time.Minute)),
		CompletedAt:              timePtr(now.Add(-2 * time.Hour)),
	})
	ord3 := upsertOrderByPickupCode(db, "PRES0003", models.Order{
		ProductID:                sotoAyam.ID,
		CustomerID:               custAndi.ID,
		Quantity:                 1,
		Subtotal:                 sotoAyam.RescuePrice,
		ServiceFee:               sotoAyam.RescuePrice * 0.05,
		TotalPrice:               sotoAyam.RescuePrice * 1.05,
		PaymentMethod:            "XENDIT_SANDBOX",
		PaymentStatus:            models.PaymentPaid,
		ReservedUntil:            now.Add(-2 * time.Hour),
		PickupDeadline:           timePtr(now.Add(1 * time.Hour)),
		WeightPerPortionSnapshot: sotoAyam.WeightPerPortion,
		Status:                   models.OrderCompleted,
		PaidAt:                   timePtr(now.Add(-1*time.Hour - 30*time.Minute)),
		CompletedAt:              timePtr(now.Add(-1 * time.Hour)),
	})
	ord4 := upsertOrderByPickupCode(db, "PRES0004", models.Order{
		ProductID:                gorengan.ID,
		CustomerID:               custBudi.ID,
		Quantity:                 2,
		Subtotal:                 gorengan.RescuePrice * 2,
		ServiceFee:               gorengan.RescuePrice * 2 * 0.05,
		TotalPrice:               gorengan.RescuePrice * 2 * 1.05,
		PaymentMethod:            "XENDIT_SANDBOX",
		PaymentStatus:            models.PaymentPaid,
		ReservedUntil:            now.Add(-1 * time.Hour),
		PickupDeadline:           timePtr(now.Add(2 * time.Hour)),
		WeightPerPortionSnapshot: gorengan.WeightPerPortion,
		Status:                   models.OrderCompleted,
		PaidAt:                   timePtr(now.Add(-45 * time.Minute)),
		CompletedAt:              timePtr(now.Add(-30 * time.Minute)),
	})
	ord5 := upsertOrderByPickupCode(db, "DEMO2026", models.Order{
		ProductID:                nasiGoreng.ID,
		CustomerID:               custBudi.ID,
		Quantity:                 1,
		Subtotal:                 nasiGoreng.RescuePrice,
		ServiceFee:               nasiGoreng.RescuePrice * 0.05,
		TotalPrice:               nasiGoreng.RescuePrice * 1.05,
		PaymentMethod:            "XENDIT_SANDBOX",
		PaymentStatus:            models.PaymentPaid,
		ReservedUntil:            now.Add(-20 * time.Minute),
		PickupDeadline:           timePtr(now.Add(14 * 24 * time.Hour)),
		WeightPerPortionSnapshot: nasiGoreng.WeightPerPortion,
		Status:                   models.OrderReadyForPickup,
		PaidAt:                   timePtr(now.Add(-15 * time.Minute)),
		CompletedAt:              nil,
	})
	ord6 := upsertOrderByPickupCode(db, "PRES0006", models.Order{
		ProductID:                ayamBakar.ID,
		CustomerID:               custSiti.ID,
		Quantity:                 1,
		Subtotal:                 ayamBakar.RescuePrice,
		ServiceFee:               ayamBakar.RescuePrice * 0.05,
		TotalPrice:               ayamBakar.RescuePrice * 1.05,
		PaymentMethod:            "XENDIT_SANDBOX",
		PaymentStatus:            models.PaymentPaid,
		ReservedUntil:            now.Add(-5 * time.Hour),
		PickupDeadline:           timePtr(now.Add(-2 * time.Hour)),
		WeightPerPortionSnapshot: ayamBakar.WeightPerPortion,
		Status:                   models.OrderNoShow,
		PaidAt:                   timePtr(now.Add(-4 * time.Hour)),
		CompletedAt:              nil,
	})
	log.Printf("✓ Order presentasi siap: completed=[%d,%d,%d,%d], ready_for_pickup=%d (DEMO2026), no_show=%d",
		ord1.ID, ord2.ID, ord3.ID, ord4.ID, ord5.ID, ord6.ID)

	// 4. Seed 3 ulasan via ML #1 (sisakan ord4 PRES0004 tanpa ulasan agar bisa demo langsung di /akun)
	mlClassifier, err := services.NewMLReviewClassifier()
	if err != nil {
		log.Fatalf("❌ Gagal memuat ML #1 classifier: %v", err)
	}
	ensureReview(db, custBudi.ID, services.CreateReviewRequest{
		OrderID:  ord1.ID,
		Rating:   5,
		Comment:  "Tidak basi sama sekali, nasi masih hangat dan enak banget!",
		Keywords: []string{"enak", "hangat"},
	}, mlClassifier)
	ensureReview(db, custSiti.ID, services.CreateReviewRequest{
		OrderID:  ord2.ID,
		Rating:   5,
		Comment:  "Ayam bakar segar, bersih, dan porsinya memuaskan.",
		Keywords: []string{"segar", "bersih"},
	}, mlClassifier)
	ensureReview(db, custAndi.ID, services.CreateReviewRequest{
		OrderID:  ord3.ID,
		Rating:   4,
		Comment:  "Kuah sotonya enak tapi agak dingin waktu sampai rumah.",
		Keywords: []string{"enak", "dingin"},
	}, mlClassifier)

	// 5. Seed 3 Waste Logs untuk Warung Bu Lestari (umkm1)
	ensureWasteLog(db, umkm1.ID, "Kue Basah Sisa Etalase", "Kue & Jajanan", 0.8, "Manual: Tidak habis hingga jam tutup toko")
	ensureWasteLog(db, umkm1.ID, "Sayur Lalapan Layu", "Sayur & Buah", 0.5, "Manual: Kualitas menurun saat penyimpanan sore")
	ensureWasteLog(db, umkm1.ID, "Adonan Gorengan Sisa", "Bahan Baku", 0.6, "Manual: Kelebihan takaran persiapan pagi")

	// 6. Seed 1 Help Ticket OPEN dari custBudi
	ensureHelpTicket(db, custBudi.ID, ord5.ID, models.CategoryPickupIssue, "Mohon konfirmasi jam buka counter pickup sore di Warung Bu Lestari.")

	log.Println("\n✅ Presentation seeder selesai!")
	log.Println("🔑 Akun Demo:")
	log.Println("   Admin   : admin@savora.com / admin123")
	log.Println("   UMKM #1 : umkm@savora.com / umkm123 (Warung Bu Lestari)")
	log.Println("   UMKM #2 : bakery@savora.com / bakery123 (Roti Kayu Artisan Bakery)")
	log.Println("   Customer: customer@savora.com / customer123 (Budi Santoso)")
	log.Printf("🎫 Demo Pickup Verification (/pesanan): Order #%d, kode pickup = DEMO2026", ord5.ID)
	log.Printf("⭐ Demo Submit Ulasan ML #1 (/akun): Order #%d (%s) belum diulas", ord4.ID, gorengan.Name)
}

func ensureUser(db *gorm.DB, name, email, plainPassword, role string) models.User {
	var user models.User
	err := db.Where("email = ?", email).First(&user).Error
	if err == nil {
		changed := false
		if user.Status != models.StatusActive {
			user.Status = models.StatusActive
			changed = true
		}
		if !user.CheckPassword(plainPassword) {
			if err := user.SetPassword(plainPassword); err != nil {
				log.Fatalf("❌ Gagal hash password %s: %v", email, err)
			}
			changed = true
		}
		if changed {
			if err := db.Save(&user).Error; err != nil {
				log.Fatalf("❌ Gagal update user %s: %v", email, err)
			}
		}
		return user
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		log.Fatalf("❌ Error query user %s: %v", email, err)
	}
	user = models.User{
		Name:   name,
		Email:  email,
		Role:   role,
		Status: models.StatusActive,
	}
	if err := user.SetPassword(plainPassword); err != nil {
		log.Fatalf("❌ Gagal hash password %s: %v", email, err)
	}
	if err := db.Create(&user).Error; err != nil {
		log.Fatalf("❌ Gagal buat user %s: %v", email, err)
	}
	log.Printf("✓ User baru: %s (%s, id=%d)", email, role, user.ID)
	return user
}

func ensureUMKMProfile(db *gorm.DB, userID uint, spec models.UMKMProfile) {
	var prof models.UMKMProfile
	err := db.Where("user_id = ?", userID).First(&prof).Error
	if err == nil {
		if prof.VerificationStatus != "APPROVED" {
			now := time.Now()
			prof.VerificationStatus = "APPROVED"
			prof.VerifiedAt = &now
			db.Save(&prof)
		}
		return
	}
	now := time.Now()
	spec.UserID = userID
	spec.VerificationStatus = "APPROVED"
	spec.VerifiedAt = &now
	if err := db.Create(&spec).Error; err != nil {
		log.Fatalf("❌ Gagal buat UMKMProfile user_id=%d: %v", userID, err)
	}
	log.Printf("✓ UMKMProfile baru: %s (user_id=%d)", spec.NamaBisnis, userID)
}

func ensureCustomerProfile(db *gorm.DB, userID uint, phone, address string) {
	var prof models.CustomerProfile
	if err := db.Where("user_id = ?", userID).First(&prof).Error; err == nil {
		return
	}
	prof = models.CustomerProfile{
		UserID:  userID,
		Phone:   phone,
		Address: address,
	}
	if err := db.Create(&prof).Error; err != nil {
		log.Fatalf("❌ Gagal buat CustomerProfile user_id=%d: %v", userID, err)
	}
}

func upsertProduct(db *gorm.DB, spec models.Product) models.Product {
	spec.FoodTrustStatus = handlers.CalculateFoodTrustStatus(&spec)
	var existing models.Product
	err := db.Where("umkm_id = ? AND name = ?", spec.UmkmID, spec.Name).First(&existing).Error
	if err == nil {
		existing.Category = spec.Category
		existing.Description = spec.Description
		existing.PhotoURL = spec.PhotoURL
		existing.OriginalPrice = spec.OriginalPrice
		existing.RescuePrice = spec.RescuePrice
		existing.MinPrice = spec.MinPrice
		existing.Stock = spec.Stock
		existing.WeightPerPortion = spec.WeightPerPortion
		existing.PickupAddress = spec.PickupAddress
		existing.PackagingCondition = spec.PackagingCondition
		existing.StorageMethod = spec.StorageMethod
		existing.ProductionTime = spec.ProductionTime
		existing.ExpiresAt = spec.ExpiresAt
		existing.FoodTrustStatus = spec.FoodTrustStatus
		existing.Status = models.ProductStatusAktif
		if err := db.Save(&existing).Error; err != nil {
			log.Fatalf("❌ Gagal update produk %s: %v", spec.Name, err)
		}
		return existing
	}
	if err := db.Create(&spec).Error; err != nil {
		log.Fatalf("❌ Gagal buat produk %s: %v", spec.Name, err)
	}
	return spec
}

func upsertOrderByPickupCode(db *gorm.DB, pickupCode string, spec models.Order) models.Order {
	code := pickupCode
	var existing models.Order
	err := db.Where("pickup_code = ?", code).First(&existing).Error
	if err == nil {
		existing.ProductID = spec.ProductID
		existing.CustomerID = spec.CustomerID
		existing.Quantity = spec.Quantity
		existing.Subtotal = spec.Subtotal
		existing.ServiceFee = spec.ServiceFee
		existing.TotalPrice = spec.TotalPrice
		existing.PaymentMethod = spec.PaymentMethod
		existing.PaymentStatus = spec.PaymentStatus
		existing.ReservedUntil = spec.ReservedUntil
		existing.PickupDeadline = spec.PickupDeadline
		existing.WeightPerPortionSnapshot = spec.WeightPerPortionSnapshot
		existing.Status = spec.Status
		existing.PaidAt = spec.PaidAt
		existing.CompletedAt = spec.CompletedAt
		if err := db.Save(&existing).Error; err != nil {
			log.Fatalf("❌ Gagal update order %s: %v", code, err)
		}
		return existing
	}
	spec.PickupCode = &code
	if err := db.Create(&spec).Error; err != nil {
		log.Fatalf("❌ Gagal buat order %s: %v", code, err)
	}
	return spec
}

func ensureReview(db *gorm.DB, customerID uint, req services.CreateReviewRequest, classifier services.KeywordClassifier) {
	var existing models.Review
	if err := db.Where("order_id = ?", req.OrderID).First(&existing).Error; err == nil {
		return
	}
	pred, err := services.CreateReview(db, customerID, req, classifier)
	if err != nil {
		log.Fatalf("❌ Gagal seed review order_id=%d: %v", req.OrderID, err)
	}
	if pred != nil {
		log.Printf("✓ Review ML #1 (order=%d): level=%s, conf=%.2f, top=%v", req.OrderID, pred.Level, pred.Confidence, pred.TopTerms)
	}
}

func ensureWasteLog(db *gorm.DB, umkmID uint, foodName, category string, weight float64, reason string) {
	var existing models.WasteLog
	if err := db.Where("umkm_id = ? AND food_name = ?", umkmID, foodName).First(&existing).Error; err == nil {
		return
	}
	entry := models.WasteLog{
		UmkmID:          umkmID,
		FoodName:        foodName,
		Category:        category,
		EstimatedWeight: weight,
		Reason:          reason,
	}
	if err := db.Create(&entry).Error; err != nil {
		log.Fatalf("❌ Gagal seed waste log %s: %v", foodName, err)
	}
}

func ensureHelpTicket(db *gorm.DB, reporterID, orderID uint, category, desc string) {
	var existing models.HelpTicket
	if err := db.Where("reporter_id = ? AND category = ?", reporterID, category).First(&existing).Error; err == nil {
		return
	}
	oid := orderID
	ticket := models.HelpTicket{
		OrderID:     &oid,
		ReporterID:  reporterID,
		Category:    category,
		Description: desc,
		Status:      models.TicketStatusOpen,
	}
	if err := db.Create(&ticket).Error; err != nil {
		log.Fatalf("❌ Gagal seed help ticket: %v", err)
	}
}

func timePtr(t time.Time) *time.Time {
	return &t
}
