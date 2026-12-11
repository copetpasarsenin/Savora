package handlers

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"math"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/saveplate/backend/models"
	"github.com/saveplate/backend/services"
	"github.com/saveplate/backend/services/acmfr"
	"gorm.io/gorm"
)

// AC-MFR di balik feature flag (F5, USULAN_INTEGRASI_ACMFR K2, K6, K7, K8, K9).

const (
	rankerLegacy = "legacy"
	rankerACMFR  = "acmfr"
	rankerShadow = "shadow"

	acmfrDefaultK = 8 // = limit default ranker lama
	acmfrMaxK     = 30
	acmfrNearKm   = 2.0 // ambang alasan "Dekat dari lokasimu"
)

var (
	rankerMode          = rankerLegacy
	rankerAllowOverride = false

	// Seam tes: injeksi error, jam tetap, dan penangkap log.
	acmfrBuildInput = services.BuildACMFRInput
	acmfrRank       = acmfr.Rank
	acmfrNow        = time.Now
	acmfrLog        = func(line []byte) { log.Printf("%s", line) }
)

// InitRanker membaca RANKER dan RANKER_ALLOW_OVERRIDE sekali saat start.
func InitRanker() {
	rankerMode, rankerAllowOverride = parseRankerEnv(os.Getenv("RANKER"), os.Getenv("RANKER_ALLOW_OVERRIDE"))
	log.Printf("Ranker rekomendasi: %s (override per-request: %v)", rankerMode, rankerAllowOverride)
}

func parseRankerEnv(mode, override string) (string, bool) {
	m := strings.ToLower(strings.TrimSpace(mode))
	switch m {
	case rankerLegacy, rankerACMFR, rankerShadow:
	case "":
		m = rankerLegacy
	default:
		log.Printf("⚠️ RANKER=%q tidak dikenal, memakai legacy", mode)
		m = rankerLegacy
	}
	return m, strings.EqualFold(strings.TrimSpace(override), "true")
}

// selectRanker: mode produk serupa selalu legacy (K6); ?ranker= hanya dibaca bila override diizinkan.
func selectRanker(c *fiber.Ctx) string {
	if c.QueryInt("product_id", 0) > 0 {
		return rankerLegacy
	}
	if rankerAllowOverride {
		if o := c.Query("ranker"); o == rankerLegacy || o == rankerACMFR {
			return o
		}
	}
	return rankerMode
}

type acmfrParams struct {
	Query services.ACMFRQuery
	K     int
}

func optionalFloat(name, raw string) (*float64, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(raw), 64)
	if err != nil {
		return nil, fmt.Errorf("%s harus berupa angka", name)
	}
	return &v, nil
}

func parseACMFRParams(c *fiber.Ctx) (acmfrParams, error) {
	p := acmfrParams{K: acmfrDefaultK}
	if raw := strings.TrimSpace(c.Query("k")); raw != "" {
		k, err := strconv.Atoi(raw)
		if err != nil || k < 1 {
			return p, errors.New("k harus bilangan bulat >= 1")
		}
		p.K = min(k, acmfrMaxK)
	}
	q := &p.Query
	q.City = strings.TrimSpace(c.Query("city")) // tak dikenal dibiarkan -> EMPTY_ELIGIBLE_SET (K2)
	q.Category = strings.TrimSpace(c.Query("category"))
	q.Query = strings.TrimSpace(c.Query("q"))
	var err error
	if q.Lat, err = optionalFloat("lat", c.Query("lat")); err != nil {
		return p, err
	}
	if q.Lon, err = optionalFloat("lon", c.Query("lon")); err != nil {
		return p, err
	}
	if err := validateCoordinates(q.Lat, q.Lon); err != nil {
		return p, err
	}
	if claims, ok := c.Locals("user").(*JWTClaims); ok && claims != nil {
		id := claims.UserID
		q.CustomerID = &id
	}
	return p, nil
}

type acmfrResult struct {
	In         services.ACMFRInput
	Ranked     []acmfr.RankedItem
	Audit      acmfr.AuditCounts
	Status     string // status dari Rank: status user, atau reason code bila kosong
	UserStatus string
	AdapterMs  float64
	RankMs     float64
}

func msSince(t time.Time) float64 { return float64(time.Since(t).Microseconds()) / 1000 }

func runACMFR(db *gorm.DB, p acmfrParams, now time.Time) (acmfrResult, error) {
	var r acmfrResult
	q := p.Query
	if q.City == "" && q.CustomerID != nil { // K2: kota profil bila param kosong
		var cities []string
		if err := db.Model(&models.CustomerProfile{}).Where("user_id = ?", *q.CustomerID).Limit(1).Pluck("city", &cities).Error; err != nil {
			return r, fmt.Errorf("kota customer: %w", err)
		}
		if len(cities) > 0 {
			q.City = cities[0]
		}
	}
	t0 := time.Now()
	in, err := acmfrBuildInput(db, q, now)
	r.AdapterMs = msSince(t0)
	if err != nil {
		return r, err
	}
	r.In = in
	cfg, opts := acmfr.DefaultConfig(), acmfr.DefaultOptions()
	opts.K = p.K
	t1 := time.Now()
	r.Ranked, r.Audit, r.Status, err = acmfrRank(in.Ctx, in.Products, in.Sellers, in.Priors, cfg, opts)
	r.RankMs = msSince(t1)
	if err != nil {
		return r, err
	}
	r.UserStatus = r.Status
	if len(r.Ranked) == 0 { // Rank mengganti status user dengan reason code; hitung dari riwayat yang sama
		d := 0
		if len(in.Ctx.History) > 0 {
			d = len(in.Ctx.History[0].FeatVec)
		}
		prof, err := acmfr.BuildUserProfile(in.Ctx, d, cfg, nil)
		if err != nil {
			return r, err
		}
		r.UserStatus = prof.Status
	}
	return r, nil
}

func acmfrProductID(id string) uint {
	v, _ := strconv.ParseUint(id, 10, 64) // id berasal dari adapter (%010d), selalu valid
	return uint(v)
}

func acmfrTopIDs(ranked []acmfr.RankedItem) []uint {
	ids := make([]uint, len(ranked))
	for i, it := range ranked {
		ids[i] = acmfrProductID(it.ProductID)
	}
	return ids
}

// ---- kontrak respons mode acmfr ----

type acmfrSignals struct {
	SFinal       float64  `json:"s_final"`
	SBase        float64  `json:"s_base"`
	SRep         float64  `json:"s_rep"`
	SUrg         float64  `json:"s_urg"`
	SProx        float64  `json:"s_prox"`
	SPref        float64  `json:"s_pref"`
	UrgencyLevel string   `json:"urgency_level"`
	ReviewFlag   string   `json:"review_flag"`
	StatusFlags  []string `json:"status_flags"`
	DistanceKm   *float64 `json:"distance_km"` // null = tanpa GPS (COARSE_LOCATION)
	Safety       string   `json:"safety"`      // AMAN | WASPADA (GAWAT ter-veto L1)
}

// acmfrRecommendedProduct = field lama (services.RecommendedProduct, termasuk "pricing" F7) + blok "acmfr".
type acmfrRecommendedProduct struct {
	services.RecommendedProduct
	ACMFR acmfrSignals `json:"acmfr"`
}

func acmfrReason(it acmfr.RankedItem) string {
	coarse := slices.Contains(it.StatusFlags, "COARSE_LOCATION")
	switch {
	case it.UrgencyLevel == "High Urgency":
		return "Segera diselamatkan"
	case it.SPref >= 0.5:
		return "Sesuai seleramu"
	case !coarse && it.DUs <= acmfrNearKm:
		return "Dekat dari lokasimu"
	case it.UrgencyLevel == "Moderate":
		return "Perlu segera diambil"
	case slices.Contains(it.StatusFlags, "NEW_SELLER_NEUTRAL_EPP"):
		return "UMKM baru"
	}
	return "Produk surplus siap diambil"
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func acmfrResponse(r acmfrResult, prods map[uint]models.Product, names map[uint]string, query string, now time.Time) fiber.Map {
	items := make([]acmfrRecommendedProduct, 0, len(r.Ranked))
	for _, it := range r.Ranked {
		p, ok := prods[acmfrProductID(it.ProductID)]
		if !ok { // terhapus di antara dua baca
			continue
		}
		safety := r.In.Sellers[it.SellerID].SafetyS
		level, safetyScore := models.KeywordAman, 1.0
		if safety == "WASPADA" {
			level, safetyScore = models.KeywordWarning, 0.5 // bobot ranker lama
		}
		var dist *float64
		if !slices.Contains(it.StatusFlags, "COARSE_LOCATION") {
			d := it.DUs
			dist = &d
		}
		foodScore, _, _ := services.ComputeFoodScore(p, now)
		flags := it.StatusFlags
		if flags == nil {
			flags = []string{}
		}
		items = append(items, acmfrRecommendedProduct{
			RecommendedProduct: services.RecommendedProduct{
				Product:              p,
				UmkmName:             names[p.UmkmID],
				SmartScore:           round2(it.SFinal * 100),
				ComputedFoodScore:    foodScore,
				SafetyLevel:          level,
				RecommendationReason: acmfrReason(it),
				ScoreBreakdown: services.RecommendationBreakdown{
					ContentSimilarity: it.SPref, UrgencyScore: it.SUrg, SafetyScore: safetyScore,
				},
				Pricing:       services.PriceProduct(p, r.In.Priors, now), // prior & now sama dengan Rank
				ClosingSoonAt: services.ClosingSoonAt(p),
			},
			ACMFR: acmfrSignals{
				SFinal: it.SFinal, SBase: it.SBase, SRep: it.SRep, SUrg: it.SUrg, SProx: it.SProx, SPref: it.SPref,
				UrgencyLevel: it.UrgencyLevel, ReviewFlag: it.ReviewFlag, StatusFlags: flags,
				DistanceKm: dist, Safety: safety,
			},
		})
	}
	mode := "cold_start"
	switch {
	case query != "":
		mode = "query"
	case r.UserStatus == "USER_ACTIVE" || r.UserStatus == "USER_WARM_UP":
		mode = "personalized"
	}
	resp := fiber.Map{
		"mode":        mode,
		"total":       len(items),
		"products":    items,
		"ranker":      rankerACMFR,
		"user_status": r.UserStatus,
		"audit":       r.Audit,
	}
	if len(r.Ranked) == 0 {
		resp["reason_code"] = r.Status
	}
	return resp
}

func recommendACMFR(c *fiber.Ctx) error {
	p, err := parseACMFRParams(c)
	if err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"error": err.Error()})
	}
	db, now := services.GetDB(), acmfrNow()
	r, err := runACMFR(db, p, now)
	line := newACMFRLogLine("acmfr_rank", p, r, err)
	emitACMFRLog(line)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal memuat daftar produk rekomendasi"})
	}
	byID := map[uint]models.Product{}
	if len(line.ACMFRTopK) > 0 {
		var prods []models.Product
		if err := db.Where("id IN ?", line.ACMFRTopK).Find(&prods).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{"error": "Gagal memuat daftar produk rekomendasi"})
		}
		for _, x := range prods {
			byID[x.ID] = x
		}
	}
	return c.JSON(acmfrResponse(r, byID, loadUMKMNameMap(), p.Query.Query, now))
}

// ---- log (shadow & acmfr): satu baris JSON, tanpa user id / koordinat mentah ----

type acmfrLogLine struct {
	Event      string             `json:"event"` // acmfr_rank | acmfr_shadow
	QueryHash  string             `json:"query_hash"`
	Guest      bool               `json:"guest"`
	UserStatus string             `json:"user_status,omitempty"`
	ReasonCode string             `json:"reason_code,omitempty"`
	Audit      acmfr.AuditCounts  `json:"audit"`
	K          int                `json:"k"`
	ACMFRTopK  []uint             `json:"acmfr_top_k"`
	PCurr      []float64          `json:"p_curr"`     // sejajar acmfr_top_k: P_curr mentah (audit/parity)
	UnitPrice  []float64          `json:"unit_price"` // sejajar acmfr_top_k: harga tagih Rp
	LegacyTopK []uint             `json:"legacy_top_k,omitempty"`
	OverlapAtK *float64           `json:"overlap_at_k,omitempty"`
	AdapterMs  float64            `json:"adapter_ms"`
	RankMs     float64            `json:"rank_ms"`
	Meta       services.ACMFRMeta `json:"meta"`
	Error      string             `json:"error,omitempty"`
}

func acmfrQueryHash(q services.ACMFRQuery, k int) string {
	f := func(v *float64) string {
		if v == nil {
			return ""
		}
		return strconv.FormatFloat(*v, 'f', -1, 64)
	}
	h := sha256.Sum256([]byte(strings.Join([]string{q.Query, q.Category, q.City, f(q.Lat), f(q.Lon), strconv.Itoa(k)}, "\x1f")))
	return hex.EncodeToString(h[:8])
}

func newACMFRLogLine(event string, p acmfrParams, r acmfrResult, err error) acmfrLogLine {
	line := acmfrLogLine{
		Event: event, QueryHash: acmfrQueryHash(p.Query, p.K), Guest: p.Query.CustomerID == nil,
		UserStatus: r.UserStatus, Audit: r.Audit, K: p.K,
		ACMFRTopK: acmfrTopIDs(r.Ranked), PCurr: make([]float64, len(r.Ranked)), UnitPrice: make([]float64, len(r.Ranked)),
		AdapterMs: r.AdapterMs, RankMs: r.RankMs, Meta: r.In.Meta,
	}
	for i, it := range r.Ranked {
		line.PCurr[i], line.UnitPrice[i] = it.PCurr, it.UnitPrice
	}
	if len(r.Ranked) == 0 && err == nil {
		line.ReasonCode = r.Status
	}
	if err != nil {
		line.Error = err.Error()
	}
	return line
}

func emitACMFRLog(line acmfrLogLine) {
	b, err := json.Marshal(line)
	if err != nil {
		b = []byte(fmt.Sprintf(`{"event":%q,"error":"log marshal: %s"}`, line.Event, err))
	}
	acmfrLog(b)
}

// shadowACMFR menghitung AC-MFR di samping legacy dan hanya menulis log; error/panic ditelan
// supaya respons legacy tidak berubah. shortcut: sinkron (menambah latensi adapter+rank ke
// request); pindah ke goroutine dengan salinan parameter bila latensi shadow terasa.
func shadowACMFR(c *fiber.Ctx, legacy []services.RecommendedProduct) {
	var line acmfrLogLine
	defer func() {
		if rec := recover(); rec != nil {
			line.Event, line.Error = "acmfr_shadow", fmt.Sprintf("panic: %v", rec)
		}
		emitACMFRLog(line)
	}()
	p, err := parseACMFRParams(c)
	if err != nil {
		line = newACMFRLogLine("acmfr_shadow", p, acmfrResult{}, err)
		return
	}
	r, err := runACMFR(services.GetDB(), p, acmfrNow())
	line = newACMFRLogLine("acmfr_shadow", p, r, err)
	line.LegacyTopK = make([]uint, 0, p.K)
	for _, x := range legacy[:min(p.K, len(legacy))] {
		line.LegacyTopK = append(line.LegacyTopK, x.ID)
	}
	if err == nil {
		n := 0
		for _, id := range line.ACMFRTopK {
			if slices.Contains(line.LegacyTopK, id) {
				n++
			}
		}
		ov := float64(n) / float64(p.K)
		line.OverlapAtK = &ov
	}
}
