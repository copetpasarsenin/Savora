package handlers

import (
	"encoding/json"
	"errors"
	"log"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"github.com/saveplate/backend/services/acmfr"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var (
	errProductNameRequired  = errors.New("Nama produk wajib diisi")
	errProductStockNegative = errors.New("Stok produk tidak boleh negatif")
	errProductWeightInvalid = errors.New("Berat per porsi wajib diisi dan harus lebih dari 0 gram")
	errMinPriceInvalid      = errors.New("Harga dinamis aktif: harga minimum wajib lebih dari 0 dan tidak melebihi harga rescue")
	errMinPriceOutOfRange   = errors.New("Harga minimum tidak boleh negatif atau melebihi harga rescue")

	errPickupNeedsExpiry = errors.New("Tenggat ambil butuh waktu kedaluwarsa (expires_at)")
	errPickupInPast      = errors.New("Tenggat ambil harus setelah waktu sekarang")
	errPickupAfterExpiry = errors.New("Tenggat ambil tidak boleh melewati waktu kedaluwarsa")
	errUmkmIDRequired    = errors.New("Admin wajib mengirim umkm_id pemilik produk")
	errUmkmIDNotFound    = errors.New("umkm_id tidak ditemukan")
	errUmkmIDNotUmkm     = errors.New("umkm_id harus milik user ber-role UMKM")
	errUmkmIDNotApproved = errors.New("umkm_id harus milik UMKM dengan profil APPROVED")

	errProductTimeRequired  = errors.New("Waktu produksi dan waktu kedaluwarsa wajib diisi")
	errExpiryNotAfterProd   = errors.New("Waktu kedaluwarsa harus setelah waktu produksi")
	errProductionTimeFuture = errors.New("Waktu produksi tidak boleh di masa depan")
	errProductSuspended     = errors.New("Produk sedang disuspend Admin, jadi tidak bisa diubah atau dihapus")
)

// maxProductionTimeAhead: toleransi selisih jam perangkat UMKM dengan server.
const maxProductionTimeAhead = 5 * time.Minute

// productInputErrors: error validasi create/update produk -> code stabil di respons 422, 400, dan 403 (Suspended).
// Code lain di respons 400 (tanpa sentinel): PRODUCT_BODY_INVALID, PRODUCT_CATEGORY_INVALID, PRODUCT_TAG_INVALID.
var productInputErrors = []struct {
	err  error
	code string
}{
	{errProductNameRequired, "PRODUCT_NAME_REQUIRED"},
	{errProductStockNegative, "PRODUCT_STOCK_NEGATIVE"},
	{errProductWeightInvalid, "PRODUCT_WEIGHT_INVALID"},
	{errMinPriceInvalid, "PRODUCT_MIN_PRICE_INVALID"},
	{errMinPriceOutOfRange, "PRODUCT_MIN_PRICE_INVALID"},
	{models.ErrAllergenInvalid, "PRODUCT_ALLERGEN_INVALID"},
	{errPickupNeedsExpiry, "PICKUP_NEEDS_EXPIRES_AT"},
	{errPickupInPast, "PICKUP_IN_PAST"},
	{errPickupAfterExpiry, "PICKUP_AFTER_EXPIRY"},
	{errUmkmIDRequired, "UMKM_ID_REQUIRED"},
	{errUmkmIDNotFound, "UMKM_ID_NOT_FOUND"},
	{errUmkmIDNotUmkm, "UMKM_ID_NOT_UMKM"},
	{errUmkmIDNotApproved, "UMKM_ID_NOT_APPROVED"},
	{errProductTimeRequired, "PRODUCT_TIME_REQUIRED"},
	{errExpiryNotAfterProd, "PRODUCT_TIME_INVALID"},
	{errProductionTimeFuture, "PRODUCT_TIME_INVALID"},
	{errProductSuspended, "PRODUCT_SUSPENDED"},
}

// productInput: kolom produk yang boleh dikirim klien. id, food_score, food_trust_status, initial_stock,
// created_at, dan updated_at ditentukan server, jadi sengaja tidak ada di sini.
type productInput struct {
	UmkmID                uint       `json:"umkm_id"`
	Name                  string     `json:"name"`
	Category              string     `json:"category"`
	Description           string     `json:"description"`
	PhotoURL              string     `json:"photo_url"`
	OriginalPrice         float64    `json:"original_price"`
	RescuePrice           float64    `json:"rescue_price"`
	MinPrice              float64    `json:"min_price"`
	DynamicPricingEnabled *bool      `json:"dynamic_pricing_enabled"`
	Stock                 int        `json:"stock"`
	WeightPerPortion      float64    `json:"weight_per_portion"`
	PickupAddress         string     `json:"pickup_address"`
	ProductionTime        *time.Time `json:"production_time"`
	ExpiresAt             *time.Time `json:"expires_at"`
	PickupDeadline        *time.Time `json:"pickup_deadline"`
	PackagingCondition    string     `json:"packaging_condition"`
	StorageMethod         string     `json:"storage_method"`
	Status                string     `json:"status"` // hanya dibaca UpdateProduct, lihat statusForUpdate
	Tags                  []string   `json:"tags"`
	Allergens             []string   `json:"allergens"`
}

// model menyalin input ke models.Product, kecuali status.
func (in productInput) model() models.Product {
	return models.Product{
		UmkmID: in.UmkmID, Name: in.Name, Category: in.Category, Description: in.Description, PhotoURL: in.PhotoURL,
		OriginalPrice: in.OriginalPrice, RescuePrice: in.RescuePrice, MinPrice: in.MinPrice,
		DynamicPricingEnabled: in.DynamicPricingEnabled, Stock: in.Stock, WeightPerPortion: in.WeightPerPortion,
		PickupAddress: in.PickupAddress, ProductionTime: in.ProductionTime, ExpiresAt: in.ExpiresAt,
		PickupDeadline: in.PickupDeadline, PackagingCondition: in.PackagingCondition, StorageMethod: in.StorageMethod,
		Tags: in.Tags, Allergens: in.Allergens,
	}
}

// sentProductColumns: nama kolom produk di body, urut abjad. Key lain dibuang supaya isinya tidak masuk audit log.
// Huruf besar disamakan karena encoding/json juga tidak membedakannya.
func sentProductColumns(body map[string]json.RawMessage) []string {
	var known map[string]json.RawMessage
	raw, _ := json.Marshal(productInput{})
	_ = json.Unmarshal(raw, &known)
	columns := []string{}
	for key := range body {
		if key = strings.ToLower(key); known[key] != nil {
			columns = append(columns, key)
		}
	}
	slices.Sort(columns)
	return slices.Compact(columns)
}

func productErrorBody(err error) fiber.Map {
	body := fiber.Map{"error": err.Error()}
	for _, e := range productInputErrors {
		if errors.Is(err, e.err) {
			body["code"] = e.code
		}
	}
	return body
}

func productInputError(c *fiber.Ctx, err error) error {
	return c.Status(fiber.StatusUnprocessableEntity).JSON(productErrorBody(err))
}

// badRequest: 400 dengan "error" (pesan) + "code" dari productInputErrors.
func badRequest(c *fiber.Ctx, err error) error {
	return c.Status(fiber.StatusBadRequest).JSON(productErrorBody(err))
}

// badRequestCode: 400 untuk error tanpa sentinel (pesan dinamis / parse body).
func badRequestCode(c *fiber.Ctx, code, msg string) error {
	return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": msg, "code": code})
}

func validateProductInput(name string, stock int, weightPerPortion float64) error {
	if strings.TrimSpace(name) == "" {
		return errProductNameRequired
	}
	if stock < 0 {
		return errProductStockNegative
	}
	if weightPerPortion <= 0 {
		return errProductWeightInvalid
	}
	return nil
}

// validateMinPrice: aturan harga F7 atas nilai efektif (create, atau tersimpan ⊕ yang ditulis update).
// Selalu: min_price 0 (belum diisi) atau 0 < min_price <= rescue_price. requireMin (harga dinamis on):
// min_price wajib diisi. Satu-satunya validasi harga; dipakai CreateProduct dan UpdateProduct.
func validateMinPrice(requireMin bool, rescuePrice, minPrice float64) error {
	if services.ValidMinPrice(minPrice, rescuePrice) {
		return nil
	}
	if requireMin {
		return errMinPriceInvalid
	}
	if minPrice != 0 {
		return errMinPriceOutOfRange
	}
	return nil
}

func invalidCategoryMessage() string {
	return "Kategori tidak valid. Pilih salah satu: " + strings.Join(models.CanonicalCategories, ", ")
}

// categoryForUpdate: kosong = tidak diubah; alias/kanonik -> kanonik; kategori lama yang
// tak dikenal tetap diterima bila dikirim ulang apa adanya (produk lama tetap bisa diedit).
func categoryForUpdate(sent, stored string) (string, bool) {
	raw := strings.TrimSpace(sent)
	if raw == "" {
		return "", true
	}
	if canon, ok := models.NormalizeCategory(raw); ok {
		return canon, true
	}
	if strings.EqualFold(raw, strings.TrimSpace(stored)) {
		return stored, true
	}
	return "", false
}

// resolveCreatePickupDeadline: kosong -> = expiresAt; diisi -> wajib > now dan <= expiresAt.
func resolveCreatePickupDeadline(pickup, expires *time.Time, now time.Time) (*time.Time, error) {
	if pickup == nil {
		return expires, nil
	}
	return pickup, checkPickupDeadline(*pickup, expires, now)
}

// pickupDeadlineForUpdate mengembalikan nilai baru pickup_deadline, atau nil = kolom tidak diubah.
// Tidak dikirim tapi expires_at berubah: ikut expires_at baru bila sebelumnya default
// (kosong / sama dengan expires_at lama) atau kini melewati expires_at baru.
func pickupDeadlineForUpdate(sentPickup, sentExpires, storedPickup, storedExpires *time.Time, now time.Time) (*time.Time, error) {
	expires := storedExpires
	if sentExpires != nil {
		expires = sentExpires
	}
	if sentPickup != nil {
		return sentPickup, checkPickupDeadline(*sentPickup, expires, now)
	}
	if sentExpires == nil {
		return nil, nil
	}
	if storedPickup == nil || storedPickup.After(*sentExpires) || (storedExpires != nil && storedPickup.Equal(*storedExpires)) {
		return sentExpires, nil
	}
	return nil, nil
}

func checkPickupDeadline(pickup time.Time, expires *time.Time, now time.Time) error {
	if expires == nil {
		return errPickupNeedsExpiry
	}
	if !pickup.After(now) {
		return errPickupInPast
	}
	if pickup.After(*expires) {
		return errPickupAfterExpiry
	}
	return nil
}

// validateProductTimes: aturan waktu atas nilai efektif. checkOrder false (update yang tidak mengirim waktu)
// hanya mewajibkan keduanya terisi.
func validateProductTimes(produced, expires *time.Time, checkOrder bool, now time.Time) error {
	switch {
	case produced == nil || expires == nil:
		return errProductTimeRequired
	case !checkOrder:
		return nil
	case !expires.After(*produced):
		return errExpiryNotAfterProd
	case produced.After(now.Add(maxProductionTimeAhead)):
		return errProductionTimeFuture
	}
	return nil
}

// mergeTrustInputs: data tersimpan ditimpa kolom penentu Food Trust Index yang dikirim.
// touched false = tidak ada yang dikirim, jadi food_trust_status tersimpan tidak dihitung ulang.
func mergeTrustInputs(stored, sent models.Product) (merged models.Product, touched bool) {
	merged = stored
	if sent.ProductionTime != nil {
		merged.ProductionTime, touched = sent.ProductionTime, true
	}
	if sent.ExpiresAt != nil {
		merged.ExpiresAt, touched = sent.ExpiresAt, true
	}
	if sent.PackagingCondition != "" {
		merged.PackagingCondition, touched = sent.PackagingCondition, true
	}
	if sent.StorageMethod != "" {
		merged.StorageMethod, touched = sent.StorageMethod, true
	}
	return merged, touched
}

// statusForUpdate: status baru dari body, atau "" = tidak diubah. Yang diterima hanya Habis, dan Aktif bila
// produk belum kedaluwarsa dan masih layak. Suspended hanya dilepas lewat ModerateProductHandler (ada audit log).
func statusForUpdate(sent string, merged models.Product, now time.Time) string {
	switch {
	case merged.Status == models.ProductStatusSuspended:
		return ""
	case sent == models.ProductStatusHabis:
		return sent
	case sent == models.ProductStatusAktif && merged.ExpiresAt != nil && merged.ExpiresAt.After(now) &&
		merged.FoodTrustStatus != "Tidak Layak Konsumsi":
		return sent
	}
	return ""
}

// initialStockAfterUpdate: InitialStock tidak bisa di-set dari payload; naik hanya saat restock
// (stok naik dan melebihi InitialStock). Edit lain tidak menyentuh q_0, jadi produk lama
// (InitialStock 0) tetap memakai fallback ESTIMATED_STOCK_RATIO sampai benar-benar di-restock.
func initialStockAfterUpdate(storedInitial, storedStock, newStock int) int {
	if newStock > storedStock && newStock > storedInitial {
		return newStock
	}
	return storedInitial
}

// adminTargetUMKMError: admin wajib menunjuk user ber-role UMKM dengan profil APPROVED.
func adminTargetUMKMError(umkmID uint, user *models.User, profile *models.UMKMProfile) error {
	switch {
	case umkmID == 0:
		return errUmkmIDRequired
	case user == nil || user.ID != umkmID:
		return errUmkmIDNotFound
	case strings.ToUpper(user.Role) != models.RoleUmkm:
		return errUmkmIDNotUmkm
	case profile == nil || profile.UserID != umkmID || profile.VerificationStatus != models.VerificationApproved:
		return errUmkmIDNotApproved
	}
	return nil
}

func canManageProduct(claims *JWTClaims, productUmkmID uint) bool {
	if claims == nil {
		return false
	}
	roleUpper := strings.ToUpper(claims.Role)
	if roleUpper == models.RoleAdmin {
		return true
	}
	return roleUpper == models.RoleUmkm && productUmkmID == claims.UserID
}

// lockedForOwner: produk Suspended hanya bisa diubah atau dihapus Admin.
func lockedForOwner(claims *JWTClaims, p models.Product) bool {
	return p.Status == models.ProductStatusSuspended && strings.ToUpper(claims.Role) != models.RoleAdmin
}

// GetProductsByUMKM returns all products for a UMKM excluding Limbah status
// (Kedaluwarsa products are returned so the UMKM Kedaluwarsa tab can display them)
func GetProductsByUMKM(c *fiber.Ctx) error {
	umkmID, err := strconv.ParseUint(c.Params("umkm_id"), 10, 64)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "umkm_id tidak valid"})
	}
	var products []models.Product
	db, now := services.GetDB(), time.Now()

	if err := db.
		Where("umkm_id = ? AND status != ?", umkmID, models.ProductStatusLimbah).
		Order("created_at desc").
		Find(&products).Error; err != nil {
		// Detail error DB hanya ke log server, jangan ke klien (CWE-209)
		log.Printf("GetProductsByUMKM: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal mengambil data produk"})
	}
	// Pemilik tetap melihat semua produknya, termasuk yang sedang diveto GAWAT, beserta statusnya.
	levels, err := services.SellerSafetyLevels(db, now)
	if err != nil {
		log.Printf("GetProductsByUMKM safety levels: %v", err)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal mengambil data produk"})
	}
	out := withSafetyStatus(products, levels, now)
	// Endpoint ini publik; min_price hanya untuk pemilik atau Admin (form edit di /produk).
	if claims, _ := c.Locals("user").(*JWTClaims); canManageProduct(claims, uint(umkmID)) {
		for i := range out {
			out[i].MinPrice = &products[i].MinPrice
		}
	}
	return c.JSON(out)
}

// productView = produk di dalam respons lain. MinPrice menutupi min_price milik Product;
// nil = key tidak dikirim, pointer ke 0 tetap dikirim sebagai 0.
type productView struct {
	models.Product
	MinPrice *float64 `json:"min_price,omitempty"`
}

// ProductSafetyStatus = produk + safety_s segar penjualnya (aturan & jendela sama dengan AC-MFR).
// SafetyBlocked = true: tidak tampil ke pembeli dan tidak bisa dipesan (veto GAWAT, Pers. (1)).
// DeadlineUnreachable = true: sama, karena sisa waktu ambil < t_buf (veto deadline Pers. (1), t_travel = 0).
type ProductSafetyStatus struct {
	productView
	SafetyLevel         string `json:"safety_level"`
	SafetyBlocked       bool   `json:"safety_blocked"`
	DeadlineUnreachable bool   `json:"deadline_unreachable"`
}

func safetyStatusOf(umkmID uint, levels map[uint]string) (string, bool) {
	lvl := levels[umkmID]
	if lvl == "" {
		lvl = models.KeywordAman
	}
	return lvl, lvl == models.KeywordGawat
}

func withSafetyStatus(products []models.Product, levels map[uint]string, now time.Time) []ProductSafetyStatus {
	out := make([]ProductSafetyStatus, 0, len(products))
	for _, p := range products {
		lvl, blocked := safetyStatusOf(p.UmkmID, levels)
		out = append(out, ProductSafetyStatus{productView: productView{Product: p}, SafetyLevel: lvl, SafetyBlocked: blocked,
			DeadlineUnreachable: services.DeadlineUnreachable(p, now)})
	}
	return out
}

// MarketplaceProductResponse memperkaya produk aktif dengan nama bisnis, status keamanan UMKM, dan harga dinamis F7.
type MarketplaceProductResponse struct {
	productView             // tanpa min_price
	UmkmName    string      `json:"umkm_name,omitempty"`
	SafetyLevel string      `json:"safety_level,omitempty"`
	Pricing     acmfr.Price `json:"pricing"`
	// ClosingSoonAt = batas ambil − t_buf AC-MFR; frontend memberi label "Segera berakhir" bila now > nilai ini.
	ClosingSoonAt *time.Time `json:"closing_soon_at"`
}

// Map nama & safety di-key HANYA dengan users.id (= Product.UmkmID). umkm_profiles.id
// tidak boleh ikut jadi key: bisa bertabrakan dengan users.id penjual lain.

func loadUMKMNameMap() map[uint]string {
	var profiles []models.UMKMProfile
	if err := services.GetDB().Find(&profiles).Error; err != nil {
		return map[uint]string{}
	}
	return buildUMKMNameMap(profiles)
}

func buildUMKMNameMap(profiles []models.UMKMProfile) map[uint]string {
	result := make(map[uint]string, len(profiles))
	for _, p := range profiles {
		if p.UserID == 0 || strings.TrimSpace(p.NamaBisnis) == "" {
			continue
		}
		result[p.UserID] = p.NamaBisnis
	}
	return result
}

func loadUMKMSafetyMap() map[uint]string {
	var scores []models.KeywordScore
	if err := services.GetDB().Preload("Umkm").Find(&scores).Error; err != nil {
		return map[uint]string{}
	}
	result, orphans := buildUMKMSafetyMap(scores)
	if orphans > 0 {
		log.Printf("[safety] %d baris keyword_scores tanpa umkm_profiles dilewati (umkm_id tidak bisa dipetakan ke users.id)", orphans)
	}
	return result
}

// buildUMKMSafetyMap: users.id -> safety level, via KeywordScore.Umkm (preload umkm_profiles).
// Baris tanpa profil tidak dimasukkan dan dikembalikan sebagai jumlah orphan.
func buildUMKMSafetyMap(scores []models.KeywordScore) (map[uint]string, int) {
	result := make(map[uint]string, len(scores))
	orphans := 0
	for _, s := range scores {
		if s.Umkm.UserID == 0 {
			orphans++
			continue
		}
		if strings.TrimSpace(s.SafetyLevel) == "" {
			continue
		}
		result[s.Umkm.UserID] = s.SafetyLevel
	}
	return result, orphans
}

// GetActiveMarketplaceProducts
func GetActiveMarketplaceProducts(c *fiber.Ctx) error {
	var products []models.Product
	db, now := services.GetDB(), time.Now()

	// pickup_deadline lewat = tidak bisa diambil; tanpa pickup_deadline tetap ikut aturan status/expires_at.
	if err := db.Where("status = ? AND (pickup_deadline IS NULL OR pickup_deadline > ?)", models.ProductStatusAktif, now).Order("created_at desc").Find(&products).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	priors, err := services.LoadPricingPriors(db)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}

	// Veto GAWAT (Pers. (1)) juga untuk grid/pencarian pembeli; pencarian & filter dilakukan klien atas daftar ini.
	gawat, err := services.GawatSellerIDs(db, now)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	products = services.ExcludeGawatProducts(products, gawat, 0)
	products = services.ExcludeDeadlineUnreachable(products, now, 0) // veto deadline Pers. (1), t_travel = 0

	umkmNameByID := loadUMKMNameMap()
	safetyByUMKM := loadUMKMSafetyMap()

	enriched := make([]MarketplaceProductResponse, 0, len(products))
	for _, p := range products {
		enriched = append(enriched, marketplaceItem(p, umkmNameByID, safetyByUMKM, priors, now))
	}

	return c.JSON(enriched)
}

func marketplaceItem(p models.Product, names, safety map[uint]string, priors acmfr.Priors, now time.Time) MarketplaceProductResponse {
	return MarketplaceProductResponse{
		productView:   productView{Product: p},
		UmkmName:      names[p.UmkmID],
		SafetyLevel:   safety[p.UmkmID],
		Pricing:       services.PriceProduct(p, priors, now),
		ClosingSoonAt: services.ClosingSoonAt(p),
	}
}

// GetMarketplaceProduct - GET /api/products/marketplace/:id (detail untuk pembeli).
// Aturan tayang sama dengan list: Aktif + batas ambil belum lewat -> selain itu 404 PRODUCT_NOT_FOUND;
// label FTI terblokir (IsFTIBlocked, sama dengan checkout) -> 409 PRODUCT_UNSAFE;
// penjual GAWAT -> 409 PRODUCT_SAFETY_BLOCKED; sisa waktu < t_buf -> 409 DEADLINE_UNREACHABLE
// (halaman detail menampilkan "tidak tersedia", bukan 500). Grid (GetActiveMarketplaceProducts) tidak menyaring FTI.
func GetMarketplaceProduct(c *fiber.Ctx) error {
	id, err := strconv.ParseUint(c.Params("id"), 10, 32)
	if err != nil || id == 0 {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": services.ErrProductNotFound.Error(), "code": "PRODUCT_NOT_FOUND"})
	}
	db, now := services.GetDB(), time.Now()
	var p models.Product
	err = db.Where("id = ? AND status = ? AND (pickup_deadline IS NULL OR pickup_deadline > ?)", id, models.ProductStatusAktif, now).
		First(&p).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": services.ErrProductNotFound.Error(), "code": "PRODUCT_NOT_FOUND"})
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if services.IsFTIBlocked(p.FoodTrustStatus) {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": services.ErrProductUnsafe.Error(), "code": "PRODUCT_UNSAFE"})
	}
	gawat, err := services.SellerIsGawat(db, p.UmkmID, now)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	if gawat {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": services.ErrProductSafetyBlocked.Error(), "code": "PRODUCT_SAFETY_BLOCKED"})
	}
	if services.DeadlineUnreachable(p, now) {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{"error": services.ErrDeadlineUnreachable.Error(), "code": "DEADLINE_UNREACHABLE"})
	}
	priors, err := services.LoadPricingPriors(db)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	return c.JSON(marketplaceItem(p, loadUMKMNameMap(), loadUMKMSafetyMap(), priors, now))
}

// CreateProduct
func CreateProduct(c *fiber.Ctx) error {
	userLocal := c.Locals("user")
	if userLocal == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized: token tidak valid"})
	}
	claims := userLocal.(*JWTClaims)
	roleUpper := strings.ToUpper(claims.Role)
	if roleUpper != models.RoleUmkm && roleUpper != models.RoleAdmin {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Forbidden: hanya UMKM atau Admin yang dapat membuat produk"})
	}

	var input productInput
	if err := c.BodyParser(&input); err != nil {
		return badRequestCode(c, "PRODUCT_BODY_INVALID", "Cannot parse JSON")
	}
	product := input.model()

	if err := validateProductInput(product.Name, product.Stock, product.WeightPerPortion); err != nil {
		return productInputError(c, err)
	}
	// Flag nil (tidak dikirim) = default DB true, jadi min_price wajib sah.
	if err := validateMinPrice(product.DynamicPricingOn(), product.RescuePrice, product.MinPrice); err != nil {
		return productInputError(c, err)
	}
	allergens, err := models.ValidateAllergens(product.Allergens)
	if err != nil {
		return productInputError(c, err)
	}
	product.Allergens = allergens

	category, ok := models.NormalizeCategory(product.Category)
	if !ok {
		return badRequestCode(c, "PRODUCT_CATEGORY_INVALID", invalidCategoryMessage())
	}
	product.Category = category

	// Paksa umkm_id dari JWT untuk role UMKM agar tidak bisa spoof milik UMKM lain
	if roleUpper == models.RoleUmkm {
		product.UmkmID = claims.UserID
	} else {
		var owner *models.User
		var profile *models.UMKMProfile
		if product.UmkmID != 0 {
			var u models.User
			if services.GetDB().First(&u, product.UmkmID).Error == nil {
				owner = &u
			}
			var p models.UMKMProfile
			if services.GetDB().Where("user_id = ?", product.UmkmID).First(&p).Error == nil {
				profile = &p
			}
		}
		if err := adminTargetUMKMError(product.UmkmID, owner, profile); err != nil {
			return badRequest(c, err)
		}
	}

	now := time.Now()
	product.InitialStock = product.Stock
	pickup, err := resolveCreatePickupDeadline(product.PickupDeadline, product.ExpiresAt, now)
	if err != nil {
		return badRequest(c, err)
	}
	product.PickupDeadline = pickup
	tags, err := models.NormalizeTags(product.Tags)
	if err != nil {
		return badRequestCode(c, "PRODUCT_TAG_INVALID", err.Error())
	}
	product.Tags = tags
	if err := validateProductTimes(product.ProductionTime, product.ExpiresAt, true, now); err != nil {
		return productInputError(c, err)
	}

	product.FoodTrustStatus = CalculateFoodTrustStatus(&product)

	// Set status: "Limbah" jika tidak layak, "Aktif" untuk normal products
	product.Status = models.ProductStatusAktif
	if product.FoodTrustStatus == "Tidak Layak Konsumsi" {
		product.Status = models.ProductStatusLimbah
	}

	if err := services.GetDB().Create(&product).Error; err != nil {
		createAuditLog(c, claims.UserID, "CREATE_PRODUCT", "PRODUCT", 0, "", services.AuditFailed)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	createAuditLog(c, claims.UserID, "CREATE_PRODUCT", "PRODUCT", product.ID, "", services.AuditSuccess)

	if product.Status == models.ProductStatusLimbah {
		estimatedWeight := float64(product.Stock) * product.WeightPerPortion / 1000.0
		wasteLog := models.WasteLog{
			UmkmID:          product.UmkmID,
			FoodName:        product.Name,
			Category:        product.Category,
			EstimatedWeight: estimatedWeight,
			Reason:          "Otomatis oleh sistem: Tidak Layak Konsumsi (Berdasarkan Food Trust Index)",
			PhotoURL:        product.PhotoURL,
		}
		services.GetDB().Create(&wasteLog)

		notification := models.Notification{
			UserID:   product.UmkmID,
			UserRole: "umkm",
			Title:    "Produk Ditolak Sistem",
			Message:  "Produk " + product.Name + " terdeteksi Tidak Layak Konsumsi dan otomatis dialihkan ke Waste Log.",
		}
		services.GetDB().Create(&notification)
	}

	return c.Status(fiber.StatusCreated).JSON(product)
}

// UpdateProduct
func UpdateProduct(c *fiber.Ctx) error {
	userLocal := c.Locals("user")
	if userLocal == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized: token tidak valid"})
	}
	claims := userLocal.(*JWTClaims)

	id, ok := paramID(c, "id")
	if !ok {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID tidak valid"})
	}
	var product models.Product

	// Baris dikunci sampai selesai, supaya suspend yang terjadi bersamaan tidak tertimpa.
	tx := services.GetDB().Begin()
	defer tx.Rollback() // tidak berpengaruh setelah Commit
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Product not found"})
	}

	if !canManageProduct(claims, product.UmkmID) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Forbidden: Anda tidak berhak mengubah produk ini"})
	}
	if lockedForOwner(claims, product) {
		return c.Status(fiber.StatusForbidden).JSON(productErrorBody(errProductSuspended))
	}

	var input productInput
	if err := c.BodyParser(&input); err != nil {
		return badRequestCode(c, "PRODUCT_BODY_INVALID", "Cannot parse JSON")
	}
	updateData := input.model()

	// Validasi berat: wajib > 0 bila dikirim, atau produk lama belum punya berat valid
	var rawBody map[string]json.RawMessage
	_ = json.Unmarshal(c.Body(), &rawBody)
	if _, sent := rawBody["weight_per_portion"]; sent {
		if updateData.WeightPerPortion <= 0 {
			return productInputError(c, errProductWeightInvalid)
		}
	} else if product.WeightPerPortion <= 0 {
		return productInputError(c, errProductWeightInvalid)
	}
	if updateData.Stock < 0 {
		return productInputError(c, errProductStockNegative)
	}
	// Nilai harga efektif sesudah update = yang benar-benar ditulis, atau yang tersimpan.
	// rescue_price 0 tidak ditulis (Updates melewati nol), jadi juga tidak dihitung.
	rescue, minPrice, enabled := product.RescuePrice, product.MinPrice, product.DynamicPricingOn()
	_, minSent := rawBody["min_price"]
	rescueSent := updateData.RescuePrice != 0
	if rescueSent {
		rescue = updateData.RescuePrice
	}
	if minSent {
		minPrice = updateData.MinPrice
	}
	if updateData.DynamicPricingEnabled != nil {
		enabled = *updateData.DynamicPricingEnabled
	}
	// Produk lama (min 0, flag on) tetap bisa diedit tanpa menyentuh harga; runtime sudah off (INVALID_MIN_PRICE).
	pricingTouched := minSent || rescueSent || updateData.DynamicPricingEnabled != nil
	if err := validateMinPrice(enabled && pricingTouched, rescue, minPrice); err != nil {
		return productInputError(c, err)
	}
	if _, sent := rawBody["allergens"]; sent {
		allergens, err := models.ValidateAllergens(updateData.Allergens)
		if err != nil {
			return productInputError(c, err)
		}
		updateData.Allergens = allergens // non-nil: [] tetap ditulis (hapus semua alergen)
	} else {
		updateData.Allergens = nil
	}
	category, ok := categoryForUpdate(updateData.Category, product.Category)
	if !ok {
		return badRequestCode(c, "PRODUCT_CATEGORY_INVALID", invalidCategoryMessage())
	}
	updateData.Category = category

	// Updates(struct) melewati zero value: nil/0/"" di bawah = kolom tidak diubah.
	now := time.Now()
	if newInitial := initialStockAfterUpdate(product.InitialStock, product.Stock, updateData.Stock); newInitial != product.InitialStock {
		updateData.InitialStock = newInitial
	}
	pickup, err := pickupDeadlineForUpdate(updateData.PickupDeadline, updateData.ExpiresAt, product.PickupDeadline, product.ExpiresAt, now)
	if err != nil {
		return badRequest(c, err)
	}
	updateData.PickupDeadline = pickup
	if _, sent := rawBody["tags"]; sent {
		tags, err := models.NormalizeTags(updateData.Tags)
		if err != nil {
			return badRequestCode(c, "PRODUCT_TAG_INVALID", err.Error())
		}
		updateData.Tags = tags // non-nil: [] tetap ditulis (hapus semua tag)
	} else {
		updateData.Tags = nil
	}

	// Jaga kepemilikan UMKM tidak bisa diubah lewat payload
	updateData.UmkmID = product.UmkmID

	merged, trustTouched := mergeTrustInputs(product, updateData)
	timeSent := updateData.ProductionTime != nil || updateData.ExpiresAt != nil
	if err := validateProductTimes(merged.ProductionTime, merged.ExpiresAt, timeSent, now); err != nil {
		return productInputError(c, err)
	}
	if trustTouched {
		merged.FoodTrustStatus = CalculateFoodTrustStatus(&merged)
		updateData.FoodTrustStatus = merged.FoodTrustStatus
	}
	updateData.Status = statusForUpdate(input.Status, merged, now)
	if updateData.FoodTrustStatus == "Tidak Layak Konsumsi" &&
		product.Status != models.ProductStatusLimbah && product.Status != models.ProductStatusSuspended {
		updateData.Status = models.ProductStatusLimbah
	}

	// Updates(struct) melewati nol, jadi min_price/stock yang DIKIRIM (termasuk 0) ditulis lagi lewat map.
	// Disengaja: rescue_price/original_price 0 tetap diabaikan (rescue 0 = gratis -> invoice Rp0 gagal di checkout).
	sentCols := map[string]interface{}{}
	if _, sent := rawBody["min_price"]; sent {
		sentCols["min_price"] = updateData.MinPrice
	}
	if _, sent := rawBody["stock"]; sent {
		sentCols["stock"] = updateData.Stock
	}

	prevStatus := product.Status
	// *bool non-nil (termasuk false) ikut ditulis; nil = tetap
	err = tx.Model(&product).Updates(updateData).Error
	if err == nil && len(sentCols) > 0 {
		err = tx.Model(&product).Updates(sentCols).Error
	}
	if err == nil {
		err = tx.Commit().Error
	}
	auditNote := "kolom: " + strings.Join(sentProductColumns(rawBody), ", ")
	if err != nil {
		tx.Rollback() // audit log ditulis di luar transaksi
		createAuditLog(c, claims.UserID, "UPDATE_PRODUCT", "PRODUCT", product.ID, auditNote, services.AuditFailed)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	createAuditLog(c, claims.UserID, "UPDATE_PRODUCT", "PRODUCT", product.ID, auditNote, services.AuditSuccess)
	if updateData.DynamicPricingEnabled != nil {
		product.DynamicPricingEnabled = updateData.DynamicPricingEnabled
	}

	if updateData.Status == models.ProductStatusLimbah && prevStatus != models.ProductStatusLimbah {
		estimatedWeight := float64(product.Stock) * product.WeightPerPortion / 1000.0
		wasteLog := models.WasteLog{
			UmkmID:          product.UmkmID,
			FoodName:        product.Name,
			Category:        product.Category,
			EstimatedWeight: estimatedWeight,
			Reason:          "Otomatis oleh sistem: Update produk menjadi Tidak Layak Konsumsi",
			PhotoURL:        product.PhotoURL,
		}
		services.GetDB().Create(&wasteLog)

		notification := models.Notification{
			UserID:   product.UmkmID,
			UserRole: "umkm",
			Title:    "Produk Menjadi Limbah",
			Message:  "Produk " + product.Name + " telah diubah menjadi Tidak Layak Konsumsi dan masuk ke Waste Log.",
		}
		services.GetDB().Create(&notification)
	}

	return c.JSON(product)
}

// DeleteProduct
func DeleteProduct(c *fiber.Ctx) error {
	userLocal := c.Locals("user")
	if userLocal == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{"error": "Unauthorized: token tidak valid"})
	}
	claims := userLocal.(*JWTClaims)

	id, ok := paramID(c, "id")
	if !ok {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": "ID tidak valid"})
	}
	var product models.Product

	// Baris dikunci sampai selesai, supaya suspend yang terjadi bersamaan tidak tertimpa.
	tx := services.GetDB().Begin()
	defer tx.Rollback() // tidak berpengaruh setelah Commit
	if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&product, id).Error; err != nil {
		return c.Status(fiber.StatusNotFound).JSON(fiber.Map{"error": "Product not found"})
	}

	if !canManageProduct(claims, product.UmkmID) {
		return c.Status(fiber.StatusForbidden).JSON(fiber.Map{"error": "Forbidden: Anda tidak berhak menghapus produk ini"})
	}
	if lockedForOwner(claims, product) {
		return c.Status(fiber.StatusForbidden).JSON(productErrorBody(errProductSuspended))
	}

	// Delete product - may fail if referenced by orders (foreign key constraint)
	err := tx.Delete(&product).Error
	if err == nil {
		err = tx.Commit().Error
	}
	if err != nil {
		// Check if it's a foreign key constraint violation
		if strings.Contains(err.Error(), "foreign key constraint") || strings.Contains(err.Error(), "violates foreign key") {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"error": "Produk tidak dapat dihapus karena sudah memiliki order. Silakan ubah status menjadi 'Habis' atau 'Draft' sebagai gantinya.",
			})
		}
		tx.Rollback() // audit log ditulis di luar transaksi
		createAuditLog(c, claims.UserID, "DELETE_PRODUCT", "PRODUCT", product.ID, "", services.AuditFailed)
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": err.Error()})
	}
	createAuditLog(c, claims.UserID, "DELETE_PRODUCT", "PRODUCT", product.ID, "", services.AuditSuccess)

	return c.JSON(fiber.Map{"message": "Product successfully deleted"})
}

// CalculateFoodTrustStatus menghitung FTI berdasarkan PRD 12.4
func CalculateFoodTrustStatus(p *models.Product) string {
	if p.ProductionTime == nil || p.ExpiresAt == nil {
		// Fallback jika tidak ada data waktu
		return p.FoodTrustStatus
	}

	now := time.Now()
	totalLifespan := p.ExpiresAt.Sub(*p.ProductionTime)
	remainingTime := p.ExpiresAt.Sub(now)

	var f float64 = 0
	if totalLifespan > 0 {
		f = float64(remainingTime) / float64(totalLifespan)
	}

	if f <= 0 || p.PackagingCondition == "Rusak" {
		return "Tidak Layak Konsumsi"
	}
	if f < 0.15 || p.StorageMethod == "Tidak Sesuai" {
		return "Tidak Disarankan Dijual"
	}
	if f < 0.40 {
		return "Segera Dijual"
	}
	if f < 0.75 || p.PackagingCondition == "Standar" {
		return "Layak Dijual"
	}
	if f >= 0.75 && p.PackagingCondition == "Baik" && p.StorageMethod == "Sesuai" {
		return "Fresh"
	}

	return "Layak Dijual" // Fallback
}
