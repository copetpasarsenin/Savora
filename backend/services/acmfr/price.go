package acmfr

import (
	"fmt"
	"math"
)

// Price = harga dinamis satu produk (Eqs. 5-8) plus harga tagih rupiah Savora.
// Harga tidak pernah masuk skor apa pun (one-way branch di jurnal).
type Price struct {
	UnitPrice     float64 `json:"unit_price"`
	PCurrRaw      float64 `json:"p_curr_raw"`
	POrig         float64 `json:"p_orig"`
	PMin          float64 `json:"-"`    // efektif: = P_orig bila harga dinamis tidak berlaku; rahasia UMKM, tidak dikirim ke klien
	Tier          string  `json:"tier"` // Normal | Moderate | High Urgency
	SUrg          float64 `json:"s_urg"`
	DynamicActive bool    `json:"dynamic_active"`
	Reason        string  `json:"reason,omitempty"` // alasan tidak berlaku; "" = aktif
}

// urgency = Eqs. (5)-(7). estimated = fallback q̄_c (ESTIMATED_STOCK_RATIO).
func urgency(p *Product, tNow float64, priors Priors, cfg Config) (sUrg float64, estimated bool, err error) {
	hC, ok := priors.HCat[p.Category]
	if !ok {
		return 0, false, fmt.Errorf("acmfr: no H_cat for category %q", p.Category)
	}
	// Δt < 0 hanya terjadi di luar Rank (L1 membuang Δt <= t_buf); tanpa clamp Pow(negatif, γ) = NaN.
	deltaT := math.Max(0, p.TDeadline-tNow)
	uTime := 1.0 - math.Pow(math.Min(1.0, deltaT/hC), cfg.GammaT)
	var uStock float64
	if p.Q0 > 0 {
		uStock = math.Min(1.0, float64(p.Q)/float64(p.Q0))
	} else {
		qBar, ok := priors.QBarCat[p.Category]
		if !ok {
			return 0, false, fmt.Errorf("acmfr: no q_bar_cat for category %q", p.Category)
		}
		uStock = 1.0 - math.Exp(-float64(p.Q)/qBar)
		estimated = true
	}
	return uTime * (cfg.Eta + float64((1.0-cfg.Eta)*uStock)), estimated, nil
}

// PriceFor menghitung S_urg lalu harga (Eq. 8). mode "" = cfg.DiscountMode.
// off != "" = harga dinamis tidak berlaku (P_min := P_orig, rumus tetap sama); Rank memakai off = "".
func PriceFor(p Product, tNow float64, priors Priors, cfg Config, mode, off string) (Price, error) {
	sUrg, _, err := urgency(&p, tNow, priors, cfg)
	if err != nil {
		return Price{}, err
	}
	return PriceAt(p, sUrg, cfg, mode, off), nil
}

// PriceAt = Eq. (8) pada S_urg yang sudah diketahui.
func PriceAt(p Product, sUrg float64, cfg Config, mode, off string) Price {
	if mode == "" {
		mode = cfg.DiscountMode
	}
	pMin := p.PMin
	if off != "" {
		pMin = p.POrig
	}
	disc := discountSchedule(sUrg, mode, cfg)
	pCurr := math.Max(pMin, p.POrig-float64((p.POrig-pMin)*disc))
	return Price{
		UnitPrice: chargeRupiah(pCurr, pMin, p.POrig),
		PCurrRaw:  pCurr, POrig: p.POrig, PMin: pMin,
		Tier: classifyUrgency(sUrg, cfg), SUrg: sUrg,
		DynamicActive: off == "", Reason: off,
	}
}

// chargeRupiah: bulatkan ke 2 desimal (buang noise float), ceil ke Rp1, clamp ke [ceil(P_min), P_orig].
func chargeRupiah(pCurr, pMin, pOrig float64) float64 {
	unit := math.Ceil(math.Round(pCurr*100) / 100)
	return math.Min(pOrig, math.Max(math.Ceil(pMin), unit))
}
