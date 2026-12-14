package acmfr

// Time units follow the reference: TNow and TDeadline are hours on one shared
// timeline; TNowDays and HistoryEvent.TE are days on another.

// Seller is s in the paper. LatS/LonS nil = no coordinates.
type Seller struct {
	SellerID string   `json:"seller_id"`
	CityS    string   `json:"city_s"`
	LatS     *float64 `json:"lat_s"`
	LonS     *float64 `json:"lon_s"`
	SafetyS  string   `json:"safety_s"` // AMAN | WASPADA | GAWAT
	RBarS    float64  `json:"r_bar_s"`
	VS       int      `json:"v_s"`
	OS       int      `json:"o_s"`
	OPosS    int      `json:"o_pos_s"`
}

// Product is item i in the paper.
type Product struct {
	ProductID string    `json:"product_id"`
	SellerID  string    `json:"seller_id"`
	Category  string    `json:"category"`
	IsActive  int       `json:"is_active"`
	Q         int       `json:"q"`
	Q0        int       `json:"q_0"`
	TDeadline float64   `json:"t_deadline"` // hours
	RBarI     float64   `json:"r_bar_i"`
	VI        int       `json:"v_i"`
	POrig     float64   `json:"P_orig"`
	PMin      float64   `json:"P_min"`
	FeatVec   []float64 `json:"feat_vec"` // {0,1}^D
}

// HistoryEvent is one past purchase in H_u.
type HistoryEvent struct {
	TE      float64   `json:"t_e"` // days
	FeatVec []float64 `json:"feat_vec"`
}

// QueryContext is the buyer side of one query. LatU/LonU nil = no GPS; PInitU nil = no onboarding.
type QueryContext struct {
	UserID   string         `json:"user_id"`
	CityU    string         `json:"city_u"`
	LatU     *float64       `json:"lat_u"`
	LonU     *float64       `json:"lon_u"`
	TNow     float64        `json:"t_now"`      // hours
	TNowDays float64        `json:"t_now_days"` // days
	PInitU   []float64      `json:"p_init_u"`
	History  []HistoryEvent `json:"history"`
}

// Priors holds the platform-level priors and per-category tables (keyed by Product.Category).
type Priors struct {
	MuGlobal float64            `json:"mu_global"`
	MuEPP    float64            `json:"mu_epp"`
	QBarCat  map[string]float64 `json:"q_bar_cat"`
	HCat     map[string]float64 `json:"H_cat"`
}

// RankedItem is one scored, ranked product.
type RankedItem struct {
	ProductID    string   `json:"product_id"`
	SellerID     string   `json:"seller_id"`
	SFinal       float64  `json:"S_final"`
	SBase        float64  `json:"S_base"`
	SRep         float64  `json:"S_rep"`
	SUrg         float64  `json:"S_urg"`
	SProx        float64  `json:"S_prox"`
	SPref        float64  `json:"S_pref"`
	RHatI        float64  `json:"R_hat_i"`
	EPPHatS      float64  `json:"EPP_hat_s"`
	PCurr        float64  `json:"P_curr"`
	UnitPrice    float64  `json:"unit_price"` // harga tagih Savora dari P_curr (bukan bagian rank_query)
	UrgencyLevel string   `json:"urgency_level"`
	ReviewFlag   string   `json:"review_flag"`
	DUs          float64  `json:"d_us"`
	StatusFlags  []string `json:"status_flags"`
}

// AuditCounts mirrors the audit_counts dict of rank_query.
type AuditCounts struct {
	TotalCatalog      int `json:"total_catalog"`
	BlockedL1         int `json:"blocked_l1"`
	WaspadaPassed     int `json:"waspada_passed"`
	EligibleL1        int `json:"eligible_l1"`
	LowQualityBlocked int `json:"low_quality_blocked"`
	Scored            int `json:"scored"`
}

// Options are the ablation switches of rank_query. Internal: tests and research only,
// never exposed through the API. Start from DefaultOptions().
type Options struct {
	K              int      `json:"k"` // <= 0 means cfg.K
	UseSafetyFloor bool     `json:"use_safety_floor"`
	UseWHM         bool     `json:"use_whm"`
	UseHierBayes   bool     `json:"use_hier_bayes"`
	DecayLambda    *float64 `json:"decay_lambda"` // nil = ln2 / T_half
	FixedWPref     *float64 `json:"fixed_w_pref"`
	ForceNoProx    bool     `json:"force_no_prox"`
	DiscountMode   string   `json:"discount_mode"` // "" = cfg.DiscountMode
	// OnBlock, bila diisi, dipanggil untuk tiap produk yang diveto L1 (Eq. 1) atau quality floor,
	// dengan salah satu kode Block*. Hanya untuk log audit; tidak memengaruhi skor maupun urutan.
	OnBlock func(productID, code string) `json:"-"`
}

// Kode blokir per produk (Table II: "Return empty list + block codes"). Urutan L1 = urutan cek Rank.
const (
	BlockCity       = "CITY_MISMATCH"        // city_u ≠ city_s
	BlockGawat      = "GAWAT"                // safety_s = GAWAT
	BlockInactive   = "INACTIVE"             // is_active_i = 0
	BlockNoStock    = "NO_STOCK"             // q_i ≤ 0
	BlockRadius     = "OUT_OF_RADIUS"        // d(u,s) > R_max
	BlockDeadline   = "DEADLINE_UNREACHABLE" // t_now + t_travel + t_buf > t_deadline
	BlockLowQuality = "LOW_QUALITY_BLOCKED"  // v_s ≥ θ_min ∧ R̂_i < r_floor
)

func (o Options) block(productID, code string) {
	if o.OnBlock != nil {
		o.OnBlock(productID, code)
	}
}

// DefaultOptions matches rank_query's keyword defaults (full AC-MFR).
func DefaultOptions() Options {
	return Options{UseSafetyFloor: true, UseWHM: true, UseHierBayes: true}
}
