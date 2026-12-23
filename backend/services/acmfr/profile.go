package acmfr

import (
	"fmt"
	"math"
)

// Float note for the whole package: products are wrapped in float64(...) where they
// feed an addition, because Go may fuse x*y+z into one FMA on arm64; CPython never does.

// UserProfile is the output of build_user_profile.
type UserProfile struct {
	PU         []float64
	WPref      float64
	HasProfile bool
	NU         int
	Status     string // USER_COLD_START_BASE | USER_COLD_START_ONBOARDING | USER_WARM_UP | USER_ACTIVE
}

// BuildUserProfile = build_user_profile: time-decayed p_u (Eq. 10), adaptive w_pref, status.
// decayLambda nil means ln2 / T_half.
func BuildUserProfile(ctx QueryContext, d int, cfg Config, decayLambda *float64) (UserProfile, error) {
	lam := math.Log(2.0) / cfg.THalf
	if decayLambda != nil {
		lam = *decayLambda
	}

	wU := make([]float64, d)
	nU := 0
	for _, e := range ctx.History {
		if e.TE > ctx.TNowDays {
			continue
		}
		if len(e.FeatVec) != d {
			return UserProfile{}, fmt.Errorf("acmfr: history feat_vec has dim %d, want %d", len(e.FeatVec), d)
		}
		nU++
		w := math.Exp(-lam * math.Max(0.0, ctx.TNowDays-e.TE))
		for j, x := range e.FeatVec {
			wU[j] += float64(w * x)
		}
	}

	normW := norm(wU)
	hasOnboard := norm(ctx.PInitU) > 0.0
	if hasOnboard && len(ctx.PInitU) != d {
		return UserProfile{}, fmt.Errorf("acmfr: p_init_u has dim %d, want %d", len(ctx.PInitU), d)
	}
	alpha := float64(nU) / (float64(nU) + cfg.Kappa)

	pU := make([]float64, d)
	var status string
	switch {
	case nU == 0 && hasOnboard:
		normI := norm(ctx.PInitU)
		for j, x := range ctx.PInitU {
			pU[j] = x / normI
		}
		status = "USER_COLD_START_ONBOARDING"
	case nU == 0:
		status = "USER_COLD_START_BASE"
	default:
		if normW > 0.0 {
			normI := norm(ctx.PInitU)
			for j := range pU {
				pHist := wU[j] / normW
				if hasOnboard {
					pU[j] = float64((1.0-alpha)*(ctx.PInitU[j]/normI)) + float64(alpha*pHist)
				} else {
					pU[j] = pHist
				}
			}
		}
		status = "USER_ACTIVE"
		if float64(nU) < cfg.Kappa {
			status = "USER_WARM_UP"
		}
	}

	hasProfile := norm(pU) > 0.0
	wPref := 0.0
	if hasProfile {
		w0 := cfg.WInit
		if hasOnboard {
			w0 = cfg.WInitOnboard
		}
		wPref = w0 + float64((cfg.WMax-w0)*alpha)
	}
	return UserProfile{PU: pU, WPref: wPref, HasProfile: hasProfile, NU: nU, Status: status}, nil
}

func dot(a, b []float64) float64 {
	s := 0.0
	for i := range a {
		s += float64(a[i] * b[i])
	}
	return s
}

func norm(v []float64) float64 { return math.Sqrt(dot(v, v)) }
