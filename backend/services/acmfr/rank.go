package acmfr

import (
	"fmt"
	"math"
)

const earthRadiusKm = 6371.0

// pi64/180 is evaluated in float64 at run time, like CPython's math.radians;
// a Go constant expression would round differently in the last bit.
var (
	pi64     = math.Pi
	degToRad = pi64 / 180.0
)

func haversineKm(lat1, lon1, lat2, lon2 float64) float64 {
	p1, p2 := lat1*degToRad, lat2*degToRad
	sp := math.Sin((lat2 - lat1) * degToRad / 2.0)
	sl := math.Sin((lon2 - lon1) * degToRad / 2.0)
	a := float64(sp*sp) + float64(float64(math.Cos(p1)*math.Cos(p2))*float64(sl*sl))
	return 2.0 * earthRadiusKm * math.Asin(math.Min(1.0, math.Sqrt(a)))
}

func clip01(x float64) float64 { return math.Min(1.0, math.Max(0.0, x)) }

func discountSchedule(sUrg float64, mode string, cfg Config) float64 {
	if mode == "continuous" {
		return clip01(sUrg)
	}
	switch {
	case sUrg < cfg.Tau1:
		return 0.0
	case sUrg < cfg.Tau2:
		return 0.50
	}
	return 1.00
}

func classifyUrgency(sUrg float64, cfg Config) string {
	switch {
	case sUrg < cfg.Tau1:
		return "Normal"
	case sUrg < cfg.Tau2:
		return "Moderate"
	}
	return "High Urgency"
}

func reviewFlag(vI, vS, thetaP int) string {
	switch {
	case vI >= thetaP:
		return "SUFFICIENT"
	case vS > 0:
		return "SELLER_FALLBACK"
	}
	return "INSUFFICIENT_REVIEW_DATA"
}

// l1Block = kondisi veto non-spasial Eq. (1); "" = lolos. Sama dengan OR lama, hanya memberi nama kondisi pertama yang gagal.
func l1Block(ctx QueryContext, s Seller, p *Product) string {
	switch {
	case ctx.CityU != s.CityS:
		return BlockCity
	case s.SafetyS == "GAWAT":
		return BlockGawat
	case p.IsActive != 1:
		return BlockInactive
	case p.Q <= 0:
		return BlockNoStock
	}
	return ""
}

type candidate struct {
	p     *Product
	s     Seller
	dUs   float64
	sProx float64
	flags []string
}

// Rank = rank_query (Algorithm 1). Returns the top-K items, audit counts and the user
// status (or EMPTY_ELIGIBLE_SET / EMPTY_AFTER_QUALITY_GATE). Errors replace the
// KeyError/shape errors the Python reference would raise on malformed input.
func Rank(ctx QueryContext, products []Product, sellers map[string]Seller, priors Priors, cfg Config, opts Options) ([]RankedItem, AuditCounts, string, error) {
	topK := cfg.K
	if opts.K > 0 {
		topK = opts.K
	}
	hasGPS := ctx.LatU != nil && ctx.LonU != nil
	audit := AuditCounts{TotalCatalog: len(products)}

	// Layer 1: hard eligibility (city, GAWAT veto, active, stock, radius, pickup feasibility)
	var elig []candidate
	for i := range products {
		p := &products[i]
		s, ok := sellers[p.SellerID]
		if !ok {
			return nil, audit, "", fmt.Errorf("acmfr: product %q has unknown seller %q", p.ProductID, p.SellerID)
		}
		if code := l1Block(ctx, s, p); code != "" {
			audit.BlockedL1++
			opts.block(p.ProductID, code)
			continue
		}
		var flags []string
		if s.SafetyS == "WASPADA" {
			flags = append(flags, "WASPADA")
		}
		dUs, tTravel, sProx := 0.0, 0.0, 1.0
		if hasGPS && s.LatS != nil && s.LonS != nil {
			dUs = haversineKm(*ctx.LatU, *ctx.LonU, *s.LatS, *s.LonS)
			if dUs > cfg.RMax {
				audit.BlockedL1++
				opts.block(p.ProductID, BlockRadius)
				continue
			}
			tTravel = dUs / cfg.VAvg
			sProx = math.Exp(-cfg.GammaD * (dUs / cfg.RMax))
		} else {
			// Kept for parity: a GPS buyer + seller without coordinates also lands here
			// (d=0, S_prox=1) while beta_prox stays on. The app must require seller coordinates.
			flags = append(flags, "COARSE_LOCATION")
		}
		if ctx.TNow+tTravel+cfg.TBuf > p.TDeadline {
			audit.BlockedL1++
			opts.block(p.ProductID, BlockDeadline)
			continue
		}
		if s.SafetyS == "WASPADA" {
			audit.WaspadaPassed++
		}
		elig = append(elig, candidate{p, s, dUs, sProx, flags})
	}
	audit.EligibleL1 = len(elig)
	if len(elig) == 0 {
		return nil, audit, "EMPTY_ELIGIBLE_SET", nil
	}

	d := len(products[0].FeatVec)
	prof, err := BuildUserProfile(ctx, d, cfg, opts.DecayLambda)
	if err != nil {
		return nil, audit, "", err
	}
	wPref := prof.WPref
	if opts.FixedWPref != nil {
		wPref = 0.0
		if prof.HasProfile {
			wPref = *opts.FixedWPref
		}
	}

	// Layer 2 fusion weights, renormalized without proximity (COARSE / ABL-NoProx)
	bRep, bUrg, bProx := cfg.BetaRep, cfg.BetaUrg, cfg.BetaProx
	if !(hasGPS && !opts.ForceNoProx && cfg.BetaProx > 0.0) {
		denom := cfg.BetaRep + cfg.BetaUrg
		bRep, bUrg, bProx = cfg.BetaRep/denom, cfg.BetaUrg/denom, 0.0
	}
	mode := cfg.DiscountMode
	if opts.DiscountMode != "" {
		mode = opts.DiscountMode
	}

	pUNorm := norm(prof.PU)
	scored := make([]RankedItem, 0, len(elig))
	for _, c := range elig {
		p, s, flags := c.p, c.s, c.flags

		// Module 1: dual-signal reputation (Eqs. 3-6)
		var rHatI float64
		var floorVolOK bool
		if opts.UseHierBayes {
			rHatS := (float64(float64(s.VS)*s.RBarS) + float64(cfg.MS*priors.MuGlobal)) / (float64(s.VS) + cfg.MS)
			rHatI = (float64(float64(p.VI)*p.RBarI) + float64(cfg.MP*rHatS)) / (float64(p.VI) + cfg.MP)
			floorVolOK = s.VS >= cfg.ThetaMin
		} else {
			rHatI = 1.0
			if p.VI > 0 {
				rHatI = p.RBarI
			}
			floorVolOK = p.VI >= cfg.ThetaMin
		}
		if opts.UseSafetyFloor && floorVolOK && rHatI < cfg.RFloor {
			audit.LowQualityBlocked++
			opts.block(p.ProductID, BlockLowQuality)
			continue
		}
		sRat := clip01((rHatI - 1.0) / 4.0)
		if s.OS == 0 {
			flags = append(flags, "NEW_SELLER_NEUTRAL_EPP")
		}
		eppHat := (float64(s.OPosS) + float64(cfg.ME*priors.MuEPP)) / (float64(s.OS) + cfg.ME)
		sRep := float64(cfg.Rho*sRat) + float64((1.0-cfg.Rho)*eppHat)

		// Module 3: stock-and-time-aware urgency & discount (Eqs. 7-8), satu sumber dengan harga checkout
		price, err := PriceFor(*p, ctx.TNow, priors, cfg, mode, "")
		if err != nil {
			return nil, audit, "", err
		}
		if p.Q0 <= 0 {
			flags = append(flags, "ESTIMATED_STOCK_RATIO")
		}
		sUrg := price.SUrg

		// Layer 2 fusion: weighted harmonic mean (Eq. 9) or linear (B-WSUM ablation)
		var sBase float64
		if opts.UseWHM {
			den := bRep/(sRep+cfg.Eps) + bUrg/(sUrg+cfg.Eps)
			if bProx > 0.0 {
				den += bProx / (c.sProx + cfg.Eps)
			}
			sBase = clip01((bRep+bUrg+bProx)/den - cfg.Eps)
		} else {
			sBase = clip01(float64(bRep*sRep) + float64(bUrg*sUrg) + float64(bProx*c.sProx))
		}

		// Module 2 matching + Layer 3 fusion (Eqs. 11-12)
		sPref := 0.0
		if vNorm := norm(p.FeatVec); prof.HasProfile && vNorm > 0.0 {
			if len(p.FeatVec) != len(prof.PU) {
				return nil, audit, "", fmt.Errorf("acmfr: product %q feat_vec has dim %d, want %d", p.ProductID, len(p.FeatVec), len(prof.PU))
			}
			sPref = dot(prof.PU, p.FeatVec) / (pUNorm * vNorm)
		}
		sFinal := float64((1.0-wPref)*sBase) + float64(wPref*sPref)

		scored = append(scored, RankedItem{
			ProductID: p.ProductID, SellerID: p.SellerID,
			SFinal: sFinal, SBase: sBase, SRep: sRep, SUrg: sUrg, SProx: c.sProx, SPref: sPref,
			RHatI: rHatI, EPPHatS: eppHat, PCurr: price.PCurrRaw, UnitPrice: price.UnitPrice,
			UrgencyLevel: price.Tier,
			ReviewFlag:   reviewFlag(p.VI, s.VS, cfg.ThetaP),
			DUs:          c.dUs,
			StatusFlags:  flags,
		})
	}
	audit.Scored = len(scored)
	if len(scored) == 0 {
		return nil, audit, "EMPTY_AFTER_QUALITY_GATE", nil
	}

	ranked := SortWithTieTolerance(scored, cfg.TieTol)
	if len(ranked) > topK {
		ranked = ranked[:topK]
	}
	return ranked, audit, prof.Status, nil
}
