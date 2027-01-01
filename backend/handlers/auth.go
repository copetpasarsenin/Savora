package handlers

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"github.com/golang-jwt/jwt/v5"
	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"gorm.io/gorm"
)

const (
	minPasswordChars = 8
	maxPasswordBytes = 72 // batas bcrypt

	tokenLifetime = 8 * time.Hour

	// AccountSuspendedMessage dipakai login dan AuthMiddleware.
	AccountSuspendedMessage = "Akun Anda telah disuspend. Hubungi admin untuk informasi lebih lanjut"
)

// Response format seragam (CLAUDE.md, bagian Backend)
type APIResponse struct {
	Success bool        `json:"success"`
	Data    interface{} `json:"data"`
	Error   *ErrorInfo  `json:"error"`
}

type ErrorInfo struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// JWT Claims
type JWTClaims struct {
	UserID uint   `json:"user_id"`
	Email  string `json:"email"`
	Role   string `json:"role"`
	// TokenVersion harus sama dengan users.token_version. Token lama tanpa versi terbaca 0, jadi ditolak.
	TokenVersion int `json:"token_version"`
	jwt.RegisteredClaims
}

// RegisterRequest body
type RegisterRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
	Role     string `json:"role"` // CUSTOMER, UMKM, MITRA_DONASI (bukan ADMIN)
	Phone    string `json:"phone,omitempty"`
	Address  string `json:"address,omitempty"`
	City     string `json:"city,omitempty"` // opsional, SupportedCities
}

// LoginRequest body
type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// UpdateProfileRequest body
type UpdateProfileRequest struct {
	Name    string `json:"name,omitempty"`
	Phone   string `json:"phone,omitempty"`
	Address string `json:"address,omitempty"`
	Avatar  string `json:"avatar,omitempty"`
	// City: CUSTOMER opsional; UMKM wajib lengkap bersama latitude & longitude bila salah satunya dikirim.
	City      string   `json:"city,omitempty"`
	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`
}

var emailShape = regexp.MustCompile(`^[^@\s]+@(?:[A-Za-z0-9-]+\.)+[A-Za-z]{2,}$`)

// maskEmail menyamarkan email untuk audit log: r***@domain.com. Isian yang bukan email tidak ditampilkan sama
// sekali, karena orang kadang mengetik password di kolom email.
func maskEmail(email string) string {
	email = strings.TrimSpace(email)
	first, size := utf8.DecodeRuneInString(email)
	if (first == utf8.RuneError && size <= 1) || len(email) > 254 || !emailShape.MatchString(email) {
		return "format email tidak valid"
	}
	return fmt.Sprintf("email %c***%s", first, email[strings.Index(email, "@"):])
}

// auditDeniedLogin mencatat login gagal (FAILED) atau ditolak (DENIED). Actor dan target diisi bila emailnya terdaftar.
func auditDeniedLogin(c *fiber.Ctx, email, reason, result string) {
	if !services.AllowDeniedAudit(database.DB, c.IP()) {
		return
	}
	var user models.User
	database.DB.Select("id").Where("email = ?", email).Limit(1).Find(&user)
	createAuditLog(c, user.ID, "LOGIN", "USER", user.ID, reason+", "+maskEmail(email), result)
}

// RegisterHandler - POST /api/auth/register
func RegisterHandler(c *fiber.Ctx) error {
	req := new(RegisterRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "VALIDATION_ERROR", Message: "Data tidak valid"},
		})
	}

	// Validasi input
	if req.Name == "" || req.Email == "" || req.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "VALIDATION_ERROR", Message: "Nama, email, dan password wajib diisi"},
		})
	}

	if utf8.RuneCountInString(req.Password) < minPasswordChars {
		return apiError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("Password minimal %d karakter", minPasswordChars))
	}
	if len(req.Password) > maxPasswordBytes {
		return apiError(c, fiber.StatusBadRequest, "VALIDATION_ERROR", fmt.Sprintf("Password terlalu panjang, maksimal %d byte", maxPasswordBytes))
	}

	city, err := normalizeOptionalCity(req.City)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "VALIDATION_ERROR", Message: err.Error()},
		})
	}

	// Hard-code role sebagai CUSTOMER untuk endpoint register publik (REVISI #33 PRD)
	// Field role dari client diabaikan - upgrade ke UMKM dilakukan melalui endpoint terpisah
	req.Role = models.RoleCustomer

	// Cek email sudah terdaftar
	var existingUser models.User
	if err := database.DB.Where("email = ?", req.Email).First(&existingUser).Error; err == nil {
		return c.Status(fiber.StatusConflict).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "EMAIL_EXISTS", Message: "Email sudah terdaftar"},
		})
	}

	// Buat user baru
	user := models.User{
		Name:  req.Name,
		Email: req.Email,
		Role:  req.Role,
	}

	if err := user.SetPassword(req.Password); err != nil {
		createAuditLog(c, 0, "REGISTER", "USER", 0, "password gagal dienkripsi, "+maskEmail(req.Email), services.AuditFailed)
		return c.Status(fiber.StatusInternalServerError).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "INTERNAL_ERROR", Message: "Gagal mengenkripsi password"},
		})
	}

	// Set status ACTIVE untuk semua user baru (register publik = CUSTOMER saja)
	user.Status = models.StatusActive

	// Simpan user
	if err := database.DB.Create(&user).Error; err != nil {
		createAuditLog(c, 0, "REGISTER", "USER", 0, "akun gagal disimpan, "+maskEmail(req.Email), services.AuditFailed)
		return c.Status(fiber.StatusInternalServerError).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "INTERNAL_ERROR", Message: "Gagal membuat akun"},
		})
	}

	// Buat profile untuk CUSTOMER (opsional untuk role lain)
	if req.Role == models.RoleCustomer {
		profile := models.CustomerProfile{
			UserID:  user.ID,
			Phone:   req.Phone,
			Address: req.Address,
			City:    city,
		}
		database.DB.Create(&profile)
	}

	// Generate JWT token
	token, err := generateJWT(user)
	if err != nil {
		createAuditLog(c, user.ID, "REGISTER", "USER", user.ID, "akun tersimpan, token gagal dibuat", services.AuditFailed)
		return c.Status(fiber.StatusInternalServerError).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "INTERNAL_ERROR", Message: "Gagal membuat token"},
		})
	}
	createAuditLog(c, user.ID, "REGISTER", "USER", user.ID, "", services.AuditSuccess)

	return c.Status(fiber.StatusCreated).JSON(APIResponse{
		Success: true,
		Data: fiber.Map{
			"user":  sanitizeUser(user),
			"token": token,
		},
		Error: nil,
	})
}

// LoginHandler - POST /api/auth/login
func LoginHandler(c *fiber.Ctx) error {
	req := new(LoginRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "VALIDATION_ERROR", Message: "Data tidak valid"},
		})
	}

	if req.Email == "" || req.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "VALIDATION_ERROR", Message: "Email dan password wajib diisi"},
		})
	}

	attempt, wait := loginLimit.begin(req.Email, c.IP())
	if wait > 0 {
		auditDeniedLogin(c, req.Email, "batas percobaan tercapai", services.AuditDenied)
		seconds := int((wait + time.Second - 1) / time.Second) // dibulatkan ke atas
		c.Set(fiber.HeaderRetryAfter, strconv.Itoa(seconds))
		return apiError(c, fiber.StatusTooManyRequests, "TOO_MANY_ATTEMPTS",
			fmt.Sprintf("Terlalu banyak percobaan login. Coba lagi dalam %d menit", (seconds+59)/60))
	}

	// Cari user berdasarkan email
	var user models.User
	if err := database.DB.Where("email = ?", req.Email).First(&user).Error; err != nil {
		reason := "email tidak terdaftar"
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			reason = "akun gagal diperiksa"
		}
		auditDeniedLogin(c, req.Email, reason, services.AuditFailed)
		return c.Status(fiber.StatusUnauthorized).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "UNAUTHORIZED", Message: "Kata sandi/email salah"},
		})
	}

	// Cek password
	if !user.CheckPassword(req.Password) {
		auditDeniedLogin(c, req.Email, "password salah", services.AuditFailed)
		return c.Status(fiber.StatusUnauthorized).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "UNAUTHORIZED", Message: "Kata sandi/email salah"},
		})
	}

	// Cek status user
	if user.Status == models.StatusSuspended {
		attempt.cancel()
		auditDeniedLogin(c, req.Email, "akun disuspend", services.AuditDenied)
		return c.Status(fiber.StatusForbidden).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "ACCOUNT_SUSPENDED", Message: AccountSuspendedMessage},
		})
	}

	attempt.succeed()

	// Generate JWT token
	token, err := generateJWT(user)
	if err != nil {
		createAuditLog(c, user.ID, "LOGIN", "USER", user.ID, "token gagal dibuat", services.AuditFailed)
		return c.Status(fiber.StatusInternalServerError).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "INTERNAL_ERROR", Message: "Gagal membuat token"},
		})
	}

	createAuditLog(c, user.ID, "LOGIN", "USER", user.ID, "", services.AuditSuccess)

	// Tambahkan verification_status untuk UMKM (K4: solusi ADITIF untuk redirect logic)
	responseData := fiber.Map{
		"user":  sanitizeUser(user),
		"token": token,
	}

	// Jika role UMKM, sertakan verification_status dari UMKMProfile untuk redirect logic
	if user.Role == models.RoleUmkm {
		var umkmProfile models.UMKMProfile
		if err := database.DB.Where("user_id = ?", user.ID).First(&umkmProfile).Error; err == nil {
			responseData["verification_status"] = umkmProfile.VerificationStatus
		}
	}

	// Jika role MITRA_DONASI, sertakan verification_status dari MitraDonasiProfile
	if user.Role == models.RoleMitraDonasi {
		var mitraProfile models.MitraDonasiProfile
		if err := database.DB.Where("user_id = ?", user.ID).First(&mitraProfile).Error; err == nil {
			responseData["verification_status"] = mitraProfile.VerificationStatus
		}
	}

	return c.JSON(APIResponse{
		Success: true,
		Data:    responseData,
		Error:   nil,
	})
}

// LogoutHandler - POST /api/auth/logout (protected)
// Menaikkan token_version, sehingga semua token lama akun ini ditolak AuthMiddleware.
func LogoutHandler(c *fiber.Ctx) error {
	claims, ok := c.Locals("user").(*JWTClaims)
	if !ok {
		return apiError(c, fiber.StatusUnauthorized, "UNAUTHORIZED", "Token tidak valid")
	}
	// Syarat versi: dua logout bersamaan tidak ikut mencabut token dari login baru di antaranya.
	if err := database.DB.Model(&models.User{}).
		Where("id = ? AND token_version = ?", claims.UserID, claims.TokenVersion).
		Update("token_version", gorm.Expr("token_version + 1")).Error; err != nil {
		createAuditLog(c, claims.UserID, "LOGOUT", "USER", claims.UserID, "", services.AuditFailed)
		return apiError(c, fiber.StatusInternalServerError, "INTERNAL_ERROR", "Gagal logout")
	}
	createAuditLog(c, claims.UserID, "LOGOUT", "USER", claims.UserID, "", services.AuditSuccess)
	return c.JSON(APIResponse{Success: true, Data: fiber.Map{"message": "Logout berhasil"}})
}

// GetProfileHandler - GET /api/me (protected)
func GetProfileHandler(c *fiber.Ctx) error {
	// User didapat dari middleware auth (c.Locals("user"))
	userLocal := c.Locals("user")
	if userLocal == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "UNAUTHORIZED", Message: "Token tidak valid"},
		})
	}

	claims := userLocal.(*JWTClaims)

	// Ambil user dari database dengan data terbaru
	var user models.User
	if err := database.DB.First(&user, claims.UserID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "USER_NOT_FOUND", Message: "User tidak ditemukan"},
		})
	}

	// Ambil profile berdasarkan role
	var customerProfile *models.CustomerProfile
	var umkmProfile *models.UMKMProfile
	var mitraProfileResponse interface{}

	switch user.Role {
	case models.RoleCustomer:
		var cp models.CustomerProfile
		if err := database.DB.Where("user_id = ?", user.ID).First(&cp).Error; err == nil {
			customerProfile = &cp
		}
	case models.RoleUmkm:
		var up models.UMKMProfile
		if err := database.DB.Where("user_id = ?", user.ID).First(&up).Error; err == nil {
			umkmProfile = &up
		}
	case models.RoleMitraDonasi:
		var mp models.MitraDonasiProfile
		if err := database.DB.Where("user_id = ?", user.ID).First(&mp).Error; err == nil {
			// Query audit_logs untuk mendapatkan catatan admin terbaru (dari audit_logs, bukan kolom tabel).
			// Hanya verifikasi yang tersimpan; baris lama belum punya hasil.
			var auditLog struct {
				Note string
			}
			database.DB.Table("audit_logs").
				Select("note").
				Where("target_type = ? AND target_id = ?", "MITRA_DONASI", mp.ID).
				Where("result IS NULL OR result = ?", services.AuditSuccess).
				Order("created_at DESC").
				Limit(1).
				Scan(&auditLog)

			// Buat response map dengan semua field profil + admin_note dari audit_logs
			mitraProfileResponse = fiber.Map{
				"id":                  mp.ID,
				"user_id":             mp.UserID,
				"org_name":            mp.OrgName,
				"phone":               mp.Phone,
				"address":             mp.Address,
				"description":         mp.Description,
				"document_url":        mp.DocumentURL,
				"verification_status": mp.VerificationStatus,
				"verified_at":         mp.VerifiedAt,
				"created_at":          mp.CreatedAt,
				"updated_at":          mp.UpdatedAt,
				"admin_note":          auditLog.Note, // Dari audit_logs, bukan kolom tabel
			}
		}
	}

	return c.JSON(APIResponse{
		Success: true,
		Data: fiber.Map{
			"user":             sanitizeUser(user),
			"customer_profile": customerProfile,
			"umkm_profile":     umkmProfile,
			"mitra_profile":    mitraProfileResponse,
		},
		Error: nil,
	})
}

// UpdateProfileHandler - PATCH /api/me (protected)
func UpdateProfileHandler(c *fiber.Ctx) error {
	userLocal := c.Locals("user")
	if userLocal == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "UNAUTHORIZED", Message: "Token tidak valid"},
		})
	}

	claims := userLocal.(*JWTClaims)
	req := new(UpdateProfileRequest)
	if err := c.BodyParser(req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "VALIDATION_ERROR", Message: "Data tidak valid"},
		})
	}

	// Update user name jika ada
	var user models.User
	if err := database.DB.First(&user, claims.UserID).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "USER_NOT_FOUND", Message: "User tidak ditemukan"},
		})
	}

	// Validasi lokasi sebelum menulis apa pun.
	var customerCity, umkmCity string
	var err error
	umkmLocationSent := false
	switch user.Role {
	case models.RoleCustomer:
		customerCity, err = normalizeOptionalCity(req.City)
	case models.RoleUmkm:
		if umkmLocationSent = sellerLocationSent(req.City, req.Latitude, req.Longitude); umkmLocationSent {
			umkmCity, err = normalizeSellerLocation(req.City, req.Latitude, req.Longitude)
		}
	}
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(APIResponse{
			Success: false,
			Data:    nil,
			Error:   &ErrorInfo{Code: "VALIDATION_ERROR", Message: err.Error()},
		})
	}
	var umkmProfile models.UMKMProfile
	if umkmLocationSent {
		if err := database.DB.Where("user_id = ?", user.ID).First(&umkmProfile).Error; err != nil {
			return c.Status(fiber.StatusNotFound).JSON(APIResponse{
				Success: false,
				Data:    nil,
				Error:   &ErrorInfo{Code: "UMKM_PROFILE_NOT_FOUND", Message: "Profil UMKM belum ada. Daftar lewat /api/umkm/register"},
			})
		}
	}

	if req.Name != "" {
		database.DB.Model(&user).Update("name", req.Name)
	}

	if umkmLocationSent {
		if err := database.DB.Model(&umkmProfile).Updates(map[string]interface{}{
			"city": umkmCity, "latitude": *req.Latitude, "longitude": *req.Longitude,
		}).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(APIResponse{
				Success: false,
				Data:    nil,
				Error:   &ErrorInfo{Code: "INTERNAL_ERROR", Message: "Gagal menyimpan lokasi UMKM"},
			})
		}
	}

	// Update customer profile jika role CUSTOMER
	if user.Role == models.RoleCustomer {
		var profile models.CustomerProfile
		err := database.DB.Where("user_id = ?", user.ID).First(&profile).Error

		if err != nil {
			// Buat profile baru jika belum ada
			profile = models.CustomerProfile{UserID: user.ID}
		}

		if req.Phone != "" {
			profile.Phone = req.Phone
		}
		if req.Address != "" {
			profile.Address = req.Address
		}
		if req.Avatar != "" {
			profile.Avatar = req.Avatar
		}
		if customerCity != "" {
			profile.City = customerCity
		}

		database.DB.Save(&profile)
	}

	return c.JSON(APIResponse{
		Success: true,
		Data: fiber.Map{
			"message": "Profil berhasil diperbarui",
			"user":    sanitizeUser(user),
		},
		Error: nil,
	})
}

// Helper: Generate JWT token
func generateJWT(user models.User) (string, error) {
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		secret = "saveplate-secret-key-change-in-production" // Default untuk development
	}

	now := time.Now()
	claims := JWTClaims{
		UserID:       user.ID,
		Email:        user.Email,
		Role:         user.Role,
		TokenVersion: user.TokenVersion,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenLifetime)),
			IssuedAt:  jwt.NewNumericDate(now),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(secret))
}

// Helper: Sanitize user untuk response (hapus password_hash)
func sanitizeUser(user models.User) fiber.Map {
	return fiber.Map{
		"id":         user.ID,
		"name":       user.Name,
		"email":      user.Email,
		"role":       user.Role,
		"status":     user.Status,
		"created_at": user.CreatedAt,
	}
}
