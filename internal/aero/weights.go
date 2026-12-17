package aero

import (
	"fmt"
	"math"
)

// RegressionAC holds Raymer Table 3.1 / Roskam Table 2.15 empty-weight fraction regression parameters in kg.
// We/W0 = A_kg * (W0_kg)^C, where A_kg = A_lb * (2.20462262185)^C.
type RegressionAC struct {
	A     float64
	C     float64
	Label string
}

// CategoryRegressions maps each aircraft category to verified SI (kg) regression constants.
var CategoryRegressions = map[AircraftCategory]RegressionAC{
	CategoryGASingle:     {A: 2.0470, C: -0.18, Label: "通用航空（单发）"},
	CategoryGATwin:       {A: 1.3952, C: -0.10, Label: "通用航空（双发）"},
	CategoryAgricultural: {A: 0.7227, C: -0.03, Label: "农用飞机"},
	CategoryTurboprop:    {A: 0.9228, C: -0.05, Label: "双发涡桨飞机"},
	CategoryBusinessJet:  {A: 0.8075, C: -0.0369, Label: "公务机（Roskam 喷气回归）"},
	CategoryJetTransport: {A: 0.9727, C: -0.06, Label: "喷气干线/支线客机"},
	CategoryUAV:          {A: 0.8747, C: -0.05, Label: "动力滑翔机 / 长航时无人机"},
	CategoryUAVSmall:     {A: 0.9251, C: -0.06, Label: "小型无人机"},
	CategoryUAVHighAlt:   {A: 2.3853, C: -0.18, Label: "高空长航时无人机"},
}

// IsPropellerEngine returns true for piston and turboprop engines.
func IsPropellerEngine(e EngineType) bool {
	return e == EnginePistonNA || e == EnginePistonTurbo || e == EngineTurboprop
}

// RaymerOswald computes Raymer Eq. 12.48 / 12.49 Oswald span efficiency for unswept or swept wings.
func RaymerOswald(ar, sweepDeg float64) float64 {
	eUnswept := 1.78*(1.0-0.045*math.Pow(ar, 0.68)) - 0.64
	var e float64
	if sweepDeg <= 0 {
		e = eUnswept
	} else {
		clampSweep := sweepDeg
		if clampSweep > 60 {
			clampSweep = 60
		}
		rad := clampSweep * math.Pi / 180.0
		eSwept := 4.61*(1.0-0.045*math.Pow(ar, 0.68))*math.Pow(math.Cos(rad), 0.15) - 3.1
		if sweepDeg >= 30.0 {
			e = eSwept
		} else {
			// Smooth linear interpolation between unswept (0 deg) and swept (30 deg)
			rad30 := 30.0 * math.Pi / 180.0
			eSwept30 := 4.61*(1.0-0.045*math.Pow(ar, 0.68))*math.Pow(math.Cos(rad30), 0.15) - 3.1
			w := sweepDeg / 30.0
			e = (1.0-w)*eUnswept + w*eSwept30
		}
	}
	if e < 0.45 {
		return 0.45
	}
	if e > 0.95 {
		return 0.95
	}
	return e
}

// RaymerOswaldUnswept computes Raymer's Oswald span efficiency estimate for unswept wings.
func RaymerOswaldUnswept(ar float64) float64 {
	return RaymerOswald(ar, 0)
}

// ComputeWeights runs the iterative conceptual takeoff gross weight (W0) sizing loop.
// If refWS > 0, cruise L/D and propeller loiter speed are evaluated at the actual design wing loading (coupled pass).
func ComputeWeights(in DesignInput, k float64, refWS float64) (WeightResult, []DiagnosticMessage) {
	var diags []DiagnosticMessage

	reg, ok := CategoryRegressions[in.Category]
	if !ok {
		reg = CategoryRegressions[CategoryGASingle]
	}
	aCoeff, cCoeff := reg.A, reg.C
	if in.UseCustomAC {
		aCoeff = in.CustomA
		cCoeff = in.CustomC
	}
	compFactor := in.CompositeFactor
	if compFactor <= 0 {
		compFactor = 1.0
	}

	w1w0 := in.W1W0
	if w1w0 <= 0 {
		w1w0 = 0.970
	}
	w2w1 := in.W2W1
	if w2w1 <= 0 {
		w2w1 = 0.985
	}
	w5w4 := in.W5W4
	if w5w4 <= 0 {
		w5w4 = 0.995
	}
	reserve := in.ReserveFactor
	if reserve <= 0 {
		reserve = 1.06
	}

	// Maximum aerodynamic lift-to-drag ratio from drag polar: (L/D)_max = 1 / (2 * sqrt(CD0 * k))
	ldMax := 1.0 / (2.0 * math.Sqrt(in.CD0*k))
	isProp := IsPropellerEngine(in.Engine)

	var ldCruise, ldLoiter float64
	if isProp {
		ldCruise = ldMax
		ldLoiter = 0.866 * ldMax
	} else {
		ldCruise = 0.866 * ldMax
		ldLoiter = ldMax
	}

	// Coupled aerodynamic L/D evaluation at actual (W/S, V_cr, H_cr) when refWS > 0
	crAtmo := ISA(in.CruiseAltM)
	betaCr := in.CruiseWeightFrac
	if betaCr <= 0 || betaCr > 1.0 {
		betaCr = w1w0 * w2w1
	}
	if refWS > 0 {
		qCr := 0.5 * crAtmo.DensityKgM3 * in.CruiseSpeedMS * in.CruiseSpeedMS
		if qCr > 1.0 {
			clCr := (betaCr * refWS) / qCr
			cdCr := in.CD0 + k*clCr*clCr
			if clCr > 0 && cdCr > 0 {
				actualLD := clCr / cdCr
				// Guard against degenerate off-design inputs while honoring true high-speed penalty
				if actualLD < 0.35*ldMax {
					actualLD = 0.35 * ldMax
				}
				if actualLD > ldMax {
					actualLD = ldMax
				}
				ldCruise = actualLD
			}
		}
	}

	rangeM := in.RangeKm * 1000.0
	loiterS := in.LoiterMin * 60.0

	var w3w2, w4w3 float64
	if isProp {
		// BSFC in kg/(kW·h) -> c_p_SI in N/(W·s) = 1/m
		cpSI := (in.SFC * G0) / 3.6e6
		w3w2 = math.Exp(-(rangeM * cpSI) / (in.PropEffCruise * ldCruise))

		// Analytical minimum-power loiter speed V_mp when refWS > 0; fallback to 0.72*Vcr otherwise
		vLoiter := math.Max(in.StallSpeedMS*1.25, in.CruiseSpeedMS*0.72)
		if refWS > 0 {
			loiterRho := crAtmo.DensityKgM3
			betaLoiter := betaCr * w3w2
			vMP := math.Sqrt((2.0 * betaLoiter * refWS / loiterRho) * math.Sqrt(k/(3.0*in.CD0)))
			vLoiter = math.Max(in.StallSpeedMS*1.25, vMP)
		}
		w4w3 = math.Exp(-(loiterS * vLoiter * cpSI) / (in.PropEffCruise * ldLoiter))
	} else {
		// TSFC in kg/(N·h) -> c_t_SI in 1/s
		ctSI := (in.SFC * G0) / 3600.0
		w3w2 = math.Exp(-(rangeM * ctSI) / (in.CruiseSpeedMS * ldCruise))
		w4w3 = math.Exp(-(loiterS * ctSI) / ldLoiter)
	}

	w5w0 := w1w0 * w2w1 * w3w2 * w4w3 * w5w4
	wfFrac := reserve * (1.0 - w5w0)

	wFixed := in.PayloadKg + in.CrewKg
	w0 := in.InitialW0Kg
	if w0 <= wFixed*1.5 {
		w0 = math.Max(wFixed*3.0, 500.0)
	}

	res := WeightResult{
		RegA:        aCoeff * compFactor,
		RegC:        cCoeff,
		W3W2Cruise:  w3w2,
		W4W3Loiter:  w4w3,
		W5W0Mission: w5w0,
		WfFrac:      wfFrac,
		LDMax:       ldMax,
		LDCruise:    ldCruise,
		LDLoiter:    ldLoiter,
	}

	const maxIter = 200
	const tol = 1e-6
	var history []WeightIterationStep

	for i := 1; i <= maxIter; i++ {
		weFrac := aCoeff * compFactor * math.Pow(w0, cCoeff)
		denom := 1.0 - wfFrac - weFrac
		if denom <= 1e-4 {
			diags = append(diags, DiagnosticMessage{
				Level:   "error",
				Code:    "WEIGHT_DIVERGE",
				Message: fmt.Sprintf("重量迭代发散：空重系数 (%.3f) + 燃油系数 (%.3f) ≥ 1.0，无法收敛。请减小航程/耗油率或检查飞机类型。", weFrac, wfFrac),
			})
			res.Converged = false
			res.Iterations = i
			res.History = history
			return res, diags
		}
		w0Next := wFixed / denom
		// Mild relaxation prevents oscillation on steep regressions
		w0Damped := 0.7*w0Next + 0.3*w0
		relErr := math.Abs(w0Next-w0) / w0Next

		if i <= 15 || relErr < tol {
			history = append(history, WeightIterationStep{
				Iteration: i,
				W0Kg:      w0Next,
				WeFrac:    weFrac,
				RelError:  relErr,
			})
		}

		w0 = w0Damped
		if relErr < tol {
			finalWeFrac := aCoeff * compFactor * math.Pow(w0Next, cCoeff)
			res.Converged = true
			res.Iterations = i
			res.W0Kg = w0Next
			res.WeFrac = finalWeFrac
			res.WeKg = w0Next * finalWeFrac
			res.WfKg = w0Next * wfFrac
			res.History = history
			if finalWeFrac > 0.80 {
				diags = append(diags, DiagnosticMessage{
					Level:   "warning",
					Code:    "HIGH_EMPTY_FRAC",
					Message: fmt.Sprintf("空重系数较高 (We/W0 = %.3f)，结构裕度偏紧。", finalWeFrac),
				})
			}
			return res, diags
		}
	}

	diags = append(diags, DiagnosticMessage{
		Level:   "error",
		Code:    "WEIGHT_MAX_ITER",
		Message: "最大起飞重量迭代超过 200 次未收敛，请检查输入参数合理性。",
	})
	res.Converged = false
	res.Iterations = maxIter
	res.History = history
	return res, diags
}
