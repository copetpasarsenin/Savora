// Package acmfr is a pure (no DB, no HTTP) Go port of the AC-MFR ranker,
// Eqs. (1)-(13) of the Savora paper. The reference implementation is
// Docs/juita_alia/experiments/src/savora_rank.py; behaviour must stay identical
// (see stress_test.go and parity_test.go).
package acmfr

// Config mirrors ACMFRConfig (Table I) in experiments/src/config.py.
// JSON tags use the Python field names so fixtures decode directly.
type Config struct {
	// Layer 1 (EPF & soft proximity)
	RMax   float64 `json:"R_max"`
	VAvg   float64 `json:"v_avg"`
	TBuf   float64 `json:"t_buf"`
	GammaD float64 `json:"gamma_d"`
	// Layer 2 (reputation, urgency, WHM)
	MS       float64 `json:"m_s"`
	MP       float64 `json:"m_p"`
	ME       float64 `json:"m_e"`
	Rho      float64 `json:"rho"`
	ThetaP   int     `json:"theta_p"`
	ThetaMin int     `json:"theta_min"`
	RFloor   float64 `json:"r_floor"`
	GammaT   float64 `json:"gamma_t"`
	Eta      float64 `json:"eta"`
	Tau1     float64 `json:"tau_1"`
	Tau2     float64 `json:"tau_2"`
	BetaRep  float64 `json:"beta_rep"`
	BetaUrg  float64 `json:"beta_urg"`
	BetaProx float64 `json:"beta_prox"`
	Eps      float64 `json:"eps"`
	// Layer 3 (personalization & tie-breaking)
	THalf        float64 `json:"T_half"`
	Kappa        float64 `json:"kappa"`
	WInit        float64 `json:"w_init"`
	WInitOnboard float64 `json:"w_init_onboard"`
	WMax         float64 `json:"w_max"`
	K            int     `json:"K"`
	TieTol       float64 `json:"tie_tol"`
	// "tiered" (D2, default) or "continuous" (sensitivity variant)
	DiscountMode string `json:"discount_mode"`
}

// DefaultConfig returns the frozen Table I hyperparameters (= DEFAULT_CONFIG in config.py).
func DefaultConfig() Config {
	return Config{
		RMax: 10.0, VAvg: 20.0, TBuf: 0.25, GammaD: 1.0,
		MS: 10.0, MP: 5.0, ME: 10.0, Rho: 0.5, ThetaP: 5, ThetaMin: 10, RFloor: 2.5,
		GammaT: 0.5, Eta: 0.6, Tau1: 0.35, Tau2: 0.70,
		BetaRep: 0.40, BetaUrg: 0.45, BetaProx: 0.15, Eps: 0.001,
		THalf: 30.0, Kappa: 5.0, WInit: 0.0, WInitOnboard: 0.15, WMax: 0.50,
		K: 10, TieTol: 1e-9,
		DiscountMode: "tiered",
	}
}
