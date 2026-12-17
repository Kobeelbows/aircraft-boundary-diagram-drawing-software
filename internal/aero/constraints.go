package aero

import (
	"fmt"
	"math"
)

// PowerOrThrustLapse returns the sea-level-referenced power/thrust lapse factor alpha(h, M).
// speedMS is used for turbofan Mach-dependent ram drag (Mattingly Eq. 2.54-2.55).
func PowerOrThrustLapse(engine EngineType, altM, critAltM, speedMS float64) float64 {
	atmo := ISA(altM)
	sigma := atmo.Sigma
	switch engine {
	case EnginePistonNA:
		// Gagg-Farrar naturally aspirated piston power lapse
		phi := (sigma - 0.117) / 0.883
		if phi < 0.05 {
			return 0.05
		}
		return phi

	case EnginePistonTurbo:
		if critAltM <= 0 {
			critAltM = 4500.0
		}
		if altM <= critAltM {
			return 1.0
		}
		sigmaCrit := ISA(critAltM).Sigma
		phi := (sigma/sigmaCrit - 0.117) / 0.883
		if phi < 0.05 {
			return 0.05
		}
		return phi

	case EngineTurboprop:
		// Flat-rated turboprop holds rated shaft power up to critical altitude, then lapses as (sigma/sigma_crit)^0.75
		if critAltM > 0 {
			if altM <= critAltM {
				return 1.0
			}
			sigmaCrit := ISA(critAltM).Sigma
			phi := math.Pow(sigma/sigmaCrit, 0.75)
			if phi < 0.05 {
				return 0.05
			}
			return phi
		}
		phi := math.Pow(sigma, 0.75)
		if phi < 0.05 {
			return 0.05
		}
		return phi

	case EngineTurbofan:
		// Mattingly (Aircraft Engine Design, 2nd ed., Eq. 2.54-2.55) high-bypass turbofan lapse (M < 0.9)
		mach := 0.0
		if speedMS > 0 && atmo.SpeedOfSound > 0 {
			mach = speedMS / atmo.SpeedOfSound
			if mach > 0.95 {
				mach = 0.95
			}
		}
		trFactor := 1.0 + 0.5*(GammaAir-1.0)*mach*mach
		theta0 := atmo.Theta * trFactor
		delta0 := atmo.Delta * math.Pow(trFactor, GammaAir/(GammaAir-1.0))
		const throttleRatioTR = 1.07 // Typical ISA+15C flat-rated civil turbofan
		var alpha float64
		if theta0 <= throttleRatioTR {
			alpha = delta0 * (1.0 - 0.49*math.Sqrt(mach))
		} else {
			alpha = delta0 * (1.0 - 0.49*math.Sqrt(mach) - 3.0*(theta0-throttleRatioTR)/(1.5+mach))
		}
		if alpha < 0.05 {
			return 0.05
		}
		return alpha

	default:
		phi := math.Pow(sigma, 0.75)
		if phi < 0.05 {
			return 0.05
		}
		return phi
	}
}

// ValidateInput checks hard physical bounds and produces engineering plausibility warnings.
func ValidateInput(in DesignInput) []DiagnosticMessage {
	var diags []DiagnosticMessage
	errAdd := func(code, msg string) {
		diags = append(diags, DiagnosticMessage{Level: "error", Code: code, Message: msg})
	}
	warnAdd := func(code, msg string) {
		diags = append(diags, DiagnosticMessage{Level: "warning", Code: code, Message: msg})
	}

	if in.PayloadKg+in.CrewKg <= 0 {
		errAdd("INVALID_PAYLOAD", "有效载荷与机组重量之和必须大于 0。")
	}
	if in.CruiseSpeedMS <= 5 {
		errAdd("INVALID_VCR", "巡航速度必须大于 5 m/s。")
	}
	if in.StallSpeedMS <= 3 {
		errAdd("INVALID_VS", "失速速度必须大于 3 m/s。")
	}
	if in.CruiseSpeedMS <= in.StallSpeedMS*1.15 {
		warnAdd("LOW_CRUISE_MARGIN", "巡航速度接近失速速度，请确认单位（m/s）是否正确。")
	}
	if in.TakeoffDistM <= 20 {
		errAdd("INVALID_STO", "起飞滑跑距离必须大于 20 m。")
	}
	if in.LandingDistM <= 20 {
		errAdd("INVALID_SL", "着陆距离必须大于 20 m。")
	}
	if in.AspectRatio <= 1.5 {
		errAdd("INVALID_AR", "展弦比 AR 必须大于 1.5。")
	}
	if in.CD0 <= 0.004 {
		errAdd("INVALID_CD0", "零升阻力系数 CD0 必须大于 0.004。")
	}
	if !in.AutoOswald && (in.OswaldE <= 0.3 || in.OswaldE > 1.05) {
		errAdd("INVALID_E", "奥斯瓦尔德效率因子 e 应在 (0.3, 1.05] 范围内。")
	}
	if in.CLMaxClean <= 0.4 || in.CLMaxLanding <= 0.4 || in.CLMaxTakeoff <= 0.4 {
		errAdd("INVALID_CLMAX", "最大升力系数必须大于 0.4。")
	}
	if in.SFC <= 0 {
		errAdd("INVALID_SFC", "耗油率 SFC 必须大于 0。")
	}
	if IsPropellerEngine(in.Engine) {
		if in.PropEffCruise <= 0.2 || in.PropEffCruise > 0.98 {
			errAdd("INVALID_ETAP", "巡航螺旋桨效率 ηp 应在 (0.2, 0.98] 范围内。")
		}
		if in.SFC < 0.1 || in.SFC > 1.2 {
			warnAdd("UNUSUAL_BSFC", fmt.Sprintf("当前活塞/涡桨耗油率 %.3f kg/(kW·h) 偏离常见范围 (0.20~0.45)。", in.SFC))
		}
	} else {
		if in.SFC < 0.04 || in.SFC > 0.20 {
			warnAdd("UNUSUAL_TSFC", fmt.Sprintf("当前喷气巡航耗油率 %.4f kg/(N·h) 偏离常见范围 (0.055~0.110，注意勿填海平面静态值)。", in.SFC))
		}
	}
	if in.CD0 < 0.012 && in.Category != CategoryUAV {
		warnAdd("LOW_CD0", fmt.Sprintf("CD0 = %.4f 偏低，通常仅光滑滑翔机/高亚声速层流机翼可达此值。", in.CD0))
	}
	return diags
}

// solveJetClimbOptimalTW finds the minimum sea-level T/W across climb airspeed V >= V_stall
// using 1D golden-section search, properly accounting for jet V_Y > V_md and Mattingly Mach lapse.
func solveJetClimbOptimalTW(in DesignInput, k, ws, beta, altM, roc float64) (bestTW, bestV float64) {
	atmo := ISA(altM)
	rho := atmo.DensityKgM3
	vMin := math.Sqrt(2.0 * beta * ws / (rho * in.CLMaxClean))
	vMD := math.Sqrt((2.0 * beta * ws / rho) * math.Sqrt(k/in.CD0))
	a := math.Max(vMin*1.15, vMD*0.85)
	b := math.Max(vMD*3.0, a+80.0)
	// Cap search below Mach 0.92
	vMachCap := 0.92 * atmo.SpeedOfSound
	if b > vMachCap {
		b = vMachCap
	}
	if a >= b {
		v := math.Max(vMin*1.15, 30.0)
		q := 0.5 * rho * v * v
		twLoc := beta*(roc/v) + (q*in.CD0)/ws + (k*beta*beta*ws)/q
		lapse := PowerOrThrustLapse(in.Engine, altM, in.CriticalAltM, v)
		return twLoc / lapse, v
	}

	eval := func(v float64) float64 {
		q := 0.5 * rho * v * v
		twLoc := beta*(roc/v) + (q*in.CD0)/ws + (k*beta*beta*ws)/q
		lapse := PowerOrThrustLapse(in.Engine, altM, in.CriticalAltM, v)
		return twLoc / lapse
	}

	const invPhi = 0.6180339887498949
	c := b - invPhi*(b-a)
	d := a + invPhi*(b-a)
	fc, fd := eval(c), eval(d)
	for i := 0; i < 32; i++ {
		if fc < fd {
			b, d, fd = d, c, fc
			c = b - invPhi*(b-a)
			fc = eval(c)
		} else {
			a, c, fc = c, d, fd
			d = a + invPhi*(b-a)
			fd = eval(d)
		}
	}
	vOpt := 0.5 * (a + b)
	return eval(vOpt), vOpt
}

// pointConstraints holds all active performance constraints at a single wing loading ws [N/m^2].
type pointConstraints struct {
	takeoffTW, takeoffPW float64
	cruiseTW, cruisePW   float64
	climbTW, climbPW     float64
	ceilingTW, ceilingPW float64
	turnTW, turnPW       float64
	oeiTW, oeiPW         float64
}

func evalAllAtWS(in DesignInput, effE, k, ws float64) pointConstraints {
	isProp := IsPropellerEngine(in.Engine)
	etaCr := in.PropEffCruise
	if etaCr <= 0 {
		etaCr = 0.80
	}
	etaClb := in.PropEffClimb
	if etaClb <= 0 {
		etaClb = math.Max(0.65, etaCr-0.06)
	}
	etaTO := in.PropEffTakeoff
	if etaTO <= 0 {
		etaTO = 0.60
	}
	throttle := in.CruiseThrottle
	if throttle <= 0 || throttle > 1.0 {
		throttle = 1.0
	}

	w1w0 := in.W1W0
	if w1w0 <= 0 {
		w1w0 = 0.970
	}
	w2w1 := in.W2W1
	if w2w1 <= 0 {
		w2w1 = 0.985
	}
	betaCr := in.CruiseWeightFrac
	if betaCr <= 0 || betaCr > 1.0 {
		betaCr = w1w0 * w2w1
	}
	betaCeil := in.CeilingWeightFrac
	if betaCeil <= 0 || betaCeil > 1.0 {
		betaCeil = 0.92
	}
	betaTurn := in.TurnWeightFrac
	if betaTurn <= 0 || betaTurn > 1.0 {
		betaTurn = 0.95
	}

	// 1. Takeoff Ground Roll (Gudmundsson Ch. 3 with ground effect & liftoff-speed power conversion)
	fieldAtmo := ISA(in.FieldAltM)
	rhoField := fieldAtmo.DensityKgM3
	vLofSq := 1.21 * 2.0 * ws / (rhoField * in.CLMaxTakeoff)
	vLof := math.Sqrt(vLofSq)
	vMeanTO := vLof / math.Sqrt2
	qTO := 0.5 * rhoField * vMeanTO * vMeanTO
	clTO := in.CLTakeoff
	if clTO <= 0 {
		clTO = 0.45 // Typical ground-roll attitude CL
	}
	hb := in.GroundEffectHOverB
	if hb <= 0 {
		hb = 0.15
	}
	geTerm := 16.0 * hb
	phiGE := (geTerm * geTerm) / (1.0 + geTerm*geTerm)
	cdTO := in.CD0 + in.DeltaCD0Takeoff + phiGE*k*clTO*clTO
	mu := in.RunwayMu
	if mu <= 0 {
		mu = 0.04
	}
	lapseTO := PowerOrThrustLapse(in.Engine, in.FieldAltM, in.CriticalAltM, vMeanTO)
	twTOLocal := vLofSq/(2.0*G0*in.TakeoffDistM) + (qTO*cdTO)/ws + mu*(1.0-(qTO*clTO)/ws)
	twTO := twTOLocal / lapseTO
	if twTO < 0.01 {
		twTO = 0.01
	}
	// Constant-power propeller reaches minimum thrust at liftoff speed V_LOF
	pwTO := twTO * vLof / etaTO

	// 2. Cruise Speed at H_cr (Mattingly beta/alpha formulation)
	crAtmo := ISA(in.CruiseAltM)
	qCr := 0.5 * crAtmo.DensityKgM3 * in.CruiseSpeedMS * in.CruiseSpeedMS
	lapseCr := PowerOrThrustLapse(in.Engine, in.CruiseAltM, in.CriticalAltM, in.CruiseSpeedMS)
	twCrLocal := (qCr*in.CD0)/ws + (k*betaCr*betaCr*ws)/qCr
	twCr := twCrLocal / (lapseCr * throttle)
	pwCr := twCr * in.CruiseSpeedMS / etaCr

	// 3. Rate of Climb at H_climb
	clbAtmo := ISA(in.ClimbAltM)
	var twClb, pwClb float64
	if isProp {
		lapseClb := PowerOrThrustLapse(in.Engine, in.ClimbAltM, in.CriticalAltM, 0)
		vY := math.Sqrt((2.0 * ws / clbAtmo.DensityKgM3) * math.Sqrt(k/(3.0*in.CD0)))
		qY := 0.5 * clbAtmo.DensityKgM3 * vY * vY
		twClbLocal := in.ClimbRateMS/vY + (qY*in.CD0)/ws + (k*ws)/qY
		twClb = twClbLocal / lapseClb
		pwClb = twClb * vY / etaClb
	} else {
		var vYJet float64
		twClb, vYJet = solveJetClimbOptimalTW(in, k, ws, 1.0, in.ClimbAltM, in.ClimbRateMS)
		pwClb = twClb * vYJet / etaClb
	}

	// 4. Service Ceiling at H_ceil
	ceilROC := in.CeilingROCMS
	if ceilROC <= 0 {
		if isProp {
			ceilROC = 0.508 // 100 fpm (GA piston/turboprop standard)
		} else {
			ceilROC = 1.524 // 300 fpm (business/transport jet standard)
		}
	}
	ceilAtmo := ISA(in.CeilingAltM)
	var twCeil, pwCeil float64
	if isProp {
		lapseCeil := PowerOrThrustLapse(in.Engine, in.CeilingAltM, in.CriticalAltM, 0)
		vYCeil := math.Sqrt((2.0 * betaCeil * ws / ceilAtmo.DensityKgM3) * math.Sqrt(k/(3.0*in.CD0)))
		qYCeil := 0.5 * ceilAtmo.DensityKgM3 * vYCeil * vYCeil
		twCeilLocal := betaCeil*(ceilROC/vYCeil) + (qYCeil*in.CD0)/ws + (k*betaCeil*betaCeil*ws)/qYCeil
		twCeil = twCeilLocal / lapseCeil
		pwCeil = twCeil * vYCeil / etaClb
	} else {
		var vYCeilJet float64
		twCeil, vYCeilJet = solveJetClimbOptimalTW(in, k, ws, betaCeil, in.CeilingAltM, ceilROC)
		pwCeil = twCeil * vYCeilJet / etaClb
	}

	// 5. Sustained Level Turn (load factor n at V_turn, H_turn, with weight fraction betaTurn)
	turnAtmo := ISA(in.TurnAltM)
	vTurn := in.TurnSpeedMS
	if vTurn <= 0 {
		vTurn = in.CruiseSpeedMS * 0.85
	}
	nTurn := in.TurnLoadFactor
	if nTurn < 1.0 {
		nTurn = 1.0
	}
	lapseTurn := PowerOrThrustLapse(in.Engine, in.TurnAltM, in.CriticalAltM, vTurn)
	qTurn := 0.5 * turnAtmo.DensityKgM3 * vTurn * vTurn
	twTurnLocal := (qTurn*in.CD0)/ws + (k*(nTurn*betaTurn)*(nTurn*betaTurn)*ws)/qTurn
	twTurn := twTurnLocal / lapseTurn
	pwTurn := twTurn * vTurn / etaCr

	// 6. Optional Twin/Multi-Engine OEI 2nd-Segment Climb Gradient
	var twOEI, pwOEI float64
	if in.EnableOEI && in.NumEngines >= 2 {
		engFactor := float64(in.NumEngines) / float64(in.NumEngines-1)
		v2Factor := 1.20
		if in.LandingRule == LandingFAR25 {
			v2Factor = 1.13 // Modern FAR 25.107(b) V2min >= 1.13 V_SR
		}
		v2 := v2Factor * math.Sqrt(2.0*ws/(rhoField*in.CLMaxTakeoff))
		q2 := 0.5 * rhoField * v2 * v2
		eTO := math.Max(0.45, effE-0.05) // Flaps-down Oswald efficiency reduction
		kTO := 1.0 / (math.Pi * eTO * in.AspectRatio)
		cd0OEI := in.CD0 + in.DeltaCD0Takeoff + 0.008 // Windmilling/asymmetric drag increment
		grad := in.OEIGradient
		if grad <= 0 {
			grad = 0.024
		}
		lapseOEI := PowerOrThrustLapse(in.Engine, in.FieldAltM, in.CriticalAltM, v2)
		twOEI = engFactor * (grad + (q2*cd0OEI)/ws + (kTO*ws)/q2) / lapseOEI
		// V2 climb is in free air -> use climb propeller efficiency etaClb
		pwOEI = twOEI * v2 / etaClb
	}

	return pointConstraints{
		takeoffTW: twTO, takeoffPW: pwTO,
		cruiseTW: twCr, cruisePW: pwCr,
		climbTW: twClb, climbPW: pwClb,
		ceilingTW: twCeil, ceilingPW: pwCeil,
		turnTW: twTurn, turnPW: pwTurn,
		oeiTW: twOEI, oeiPW: pwOEI,
	}
}

// VerticalLimits computes Stall, Landing, and Turn-Stall wing-loading upper bounds [N/m^2].
func VerticalLimits(in DesignInput) (wsStall, wsLand, wsTurnStall float64) {
	fieldAtmo := ISA(in.FieldAltM)
	rhoField := fieldAtmo.DensityKgM3

	wsStall = 0.5 * rhoField * in.StallSpeedMS * in.StallSpeedMS * in.CLMaxLanding
	wlRatio := in.LandingWtRatio
	if wlRatio <= 0 || wlRatio > 1.0 {
		wlRatio = 1.0
	}
	if in.LandingRule == LandingFAR25 {
		// Roskam FAR 25 factored dispatch field length correlation (S_FL = S_L / 0.6)
		wsLand = (0.5138 * rhoField * in.CLMaxLanding * in.LandingDistM) / wlRatio
	} else {
		// Roskam FAR 23 unfactored 50-ft landing distance correlation
		wsLand = (0.8453 * rhoField * in.CLMaxLanding * in.LandingDistM) / wlRatio
	}

	// Aerodynamic stall ceiling in sustained level turn
	turnAtmo := ISA(in.TurnAltM)
	vTurn := in.TurnSpeedMS
	if vTurn <= 0 {
		vTurn = in.CruiseSpeedMS * 0.85
	}
	nTurn := in.TurnLoadFactor
	if nTurn < 1.0 {
		nTurn = 1.0
	}
	betaTurn := in.TurnWeightFrac
	if betaTurn <= 0 || betaTurn > 1.0 {
		betaTurn = 0.95
	}
	qTurn := 0.5 * turnAtmo.DensityKgM3 * vTurn * vTurn
	wsTurnStall = (qTurn * in.CLMaxClean) / (nTurn * betaTurn)
	return wsStall, wsLand, wsTurnStall
}

// governingPair returns the governing (TW, PW) pair consistent with the active propulsion type
// so that envTW and envPW never mix incompatible flight regimes at the optimal point.
func governingPair(pc pointConstraints, isProp bool, enableOEI bool) (tw, pw float64) {
	type pair struct{ tw, pw float64 }
	pairs := []pair{
		{pc.takeoffTW, pc.takeoffPW},
		{pc.cruiseTW, pc.cruisePW},
		{pc.climbTW, pc.climbPW},
		{pc.ceilingTW, pc.ceilingPW},
		{pc.turnTW, pc.turnPW},
	}
	if enableOEI {
		pairs = append(pairs, pair{pc.oeiTW, pc.oeiPW})
	}
	best := pairs[0]
	for _, p := range pairs[1:] {
		if isProp {
			if p.pw > best.pw {
				best = p
			}
		} else {
			if p.tw > best.tw {
				best = p
			}
		}
	}
	return best.tw, best.pw
}

// Solve runs the full coupled weight sizing + constraint diagram analysis.
func Solve(in DesignInput) SolveResult {
	diags := ValidateInput(in)

	effE := in.OswaldE
	if in.AutoOswald || effE <= 0 {
		effE = RaymerOswald(in.AspectRatio, in.WingSweepDeg)
	}
	k := 1.0 / (math.Pi * effE * in.AspectRatio)
	isProp := IsPropellerEngine(in.Engine)

	res := SolveResult{
		OK:               true,
		IsPropeller:      isProp,
		Input:            in,
		EffectiveOswaldE: effE,
		InducedK:         k,
		CruiseAtmo:       ISA(in.CruiseAltM),
		CeilingAtmo:      ISA(in.CeilingAltM),
	}

	// Abort early on hard validation errors
	for _, d := range diags {
		if d.Level == "error" {
			res.OK = false
			res.Diagnostics = diags
			return res
		}
	}

	// Pass 1: Conceptual weight sizing using ideal best-range L/D
	weights, wDiags := ComputeWeights(in, k, 0)
	if !weights.Converged {
		diags = append(diags, wDiags...)
		res.Weights = weights
		res.OK = false
		res.Diagnostics = diags
		return res
	}

	wsStall, wsLand, wsTurnStall := VerticalLimits(in)
	maxFeasibleWS := math.Min(wsStall, wsLand)
	if wsTurnStall > 0 && wsTurnStall < maxFeasibleWS {
		maxFeasibleWS = wsTurnStall
		diags = append(diags, DiagnosticMessage{
			Level:   "warning",
			Code:    "TURN_STALL_LIMIT",
			Message: fmt.Sprintf("盘旋机动失速上限 (%.0f N/m²) 低于起降失速上限，已限制可行域右边界。", wsTurnStall),
		})
	}
	res.MaxFeasibleWS = maxFeasibleWS

	// Choose clean chart domain covering vertical limits with headroom
	wsMax := in.WSMaxOverride
	if wsMax <= 0 {
		wsMax = math.Max(wsStall, wsLand) * 1.25
		if wsMax < 800 {
			wsMax = 800
		}
		wsMax = math.Ceil(wsMax/100.0) * 100.0
	}
	wsMin := math.Max(wsMax*0.04, 80.0)
	res.WSDomainMin = wsMin
	res.WSDomainMax = wsMax

	const numSamples = 240
	step := (wsMax - wsMin) / float64(numSamples-1)
	useOEI := in.EnableOEI && in.NumEngines >= 2

	toPts := make([]CurvePoint, 0, numSamples)
	crPts := make([]CurvePoint, 0, numSamples)
	clbPts := make([]CurvePoint, 0, numSamples)
	ceilPts := make([]CurvePoint, 0, numSamples)
	turnPts := make([]CurvePoint, 0, numSamples)
	oeiPts := make([]CurvePoint, 0, numSamples)
	envPts := make([]CurvePoint, 0, numSamples)

	optPoint := DesignPoint{Label: "optimal"}
	bestMetric := math.Inf(1)

	for i := 0; i < numSamples; i++ {
		ws := wsMin + float64(i)*step
		pc := evalAllAtWS(in, effE, k, ws)

		toPts = append(toPts, CurvePoint{WS: ws, TW: pc.takeoffTW, PW: pc.takeoffPW})
		crPts = append(crPts, CurvePoint{WS: ws, TW: pc.cruiseTW, PW: pc.cruisePW})
		clbPts = append(clbPts, CurvePoint{WS: ws, TW: pc.climbTW, PW: pc.climbPW})
		ceilPts = append(ceilPts, CurvePoint{WS: ws, TW: pc.ceilingTW, PW: pc.ceilingPW})
		turnPts = append(turnPts, CurvePoint{WS: ws, TW: pc.turnTW, PW: pc.turnPW})
		if useOEI {
			oeiPts = append(oeiPts, CurvePoint{WS: ws, TW: pc.oeiTW, PW: pc.oeiPW})
		}

		// Propulsion-consistent upper envelope (never mixes incompatible TW & PW regimes)
		envTW, envPW := governingPair(pc, isProp, useOEI)

		if ws <= maxFeasibleWS {
			envPts = append(envPts, CurvePoint{WS: ws, TW: envTW, PW: envPW})
			metric := envTW
			if isProp {
				metric = envPW
			}
			if metric < bestMetric {
				bestMetric = metric
				optPoint = DesignPoint{WS: ws, TW: envTW, PW: envPW, Label: "optimal"}
			}
		}
	}

	// Evaluate exact right-hand boundary maxFeasibleWS so the polygon terminates cleanly
	if maxFeasibleWS >= wsMin && maxFeasibleWS <= wsMax {
		pc := evalAllAtWS(in, effE, k, maxFeasibleWS)
		envTW, envPW := governingPair(pc, isProp, useOEI)
		if len(envPts) == 0 || math.Abs(envPts[len(envPts)-1].WS-maxFeasibleWS) > 1e-3 {
			envPts = append(envPts, CurvePoint{WS: maxFeasibleWS, TW: envTW, PW: envPW})
		}
		metric := envTW
		if isProp {
			metric = envPW
		}
		if metric < bestMetric {
			optPoint = DesignPoint{WS: maxFeasibleWS, TW: envTW, PW: envPW, Label: "optimal"}
		}
	}

	// Pass 2: Re-converge weights using actual cruise L/D & analytical prop loiter speed at chosen W/S
	activePt := optPoint
	if in.CustomPoint != nil && in.CustomPoint.WS > 0 {
		activePt = *in.CustomPoint
		activePt.Label = "custom"
	}
	if activePt.WS > 0 {
		coupledWeights, cwDiags := ComputeWeights(in, k, activePt.WS)
		if coupledWeights.Converged {
			weights = coupledWeights
			wDiags = cwDiags
		}
	}
	diags = append(diags, wDiags...)
	res.Weights = weights

	curves := []ConstraintCurve{
		{ID: "takeoff", Name: "起飞滑跑约束", ShortLabel: "TO", Kind: "curve", Active: true, Points: toPts},
		{ID: "cruise", Name: "巡航速度约束", ShortLabel: "CR", Kind: "curve", Active: true, Points: crPts},
		{ID: "climb", Name: "爬升率约束", ShortLabel: "CLB", Kind: "curve", Active: true, Points: clbPts},
		{ID: "ceiling", Name: "实用升限约束", ShortLabel: "CEIL", Kind: "curve", Active: true, Points: ceilPts},
		{ID: "turn", Name: "盘旋机动约束", ShortLabel: "TRN", Kind: "curve", Active: true, Points: turnPts},
	}
	if useOEI {
		curves = append(curves, ConstraintCurve{ID: "oei", Name: "一发失效爬升 (OEI)", ShortLabel: "OEI", Kind: "curve", Active: true, Points: oeiPts})
	}
	curves = append(curves,
		ConstraintCurve{ID: "stall", Name: "失速翼载上限", ShortLabel: "STALL", Kind: "vertical", Active: true, LimitWS: wsStall},
		ConstraintCurve{ID: "landing", Name: "着陆场长上限", ShortLabel: "LAND", Kind: "vertical", Active: true, LimitWS: wsLand},
	)

	res.Curves = curves
	res.Envelope = envPts
	res.FeasibleExists = len(envPts) > 0 && maxFeasibleWS > wsMin
	if !res.FeasibleExists {
		diags = append(diags, DiagnosticMessage{
			Level:   "warning",
			Code:    "NO_FEASIBLE_REGION",
			Message: "当前失速/着陆翼载上限过小，未找到有效可行设计域。",
		})
	}
	res.OptimalPoint = optPoint
	res.ActiveSizing = EvaluateDesignPoint(in, effE, k, weights, activePt)
	res.Diagnostics = diags
	return res
}

// EvaluateDesignPoint computes wing geometry, propulsion sizing, and per-constraint margins at a chosen point.
func EvaluateDesignPoint(in DesignInput, effE, k float64, weights WeightResult, pt DesignPoint) SizingSummary {
	wsStall, wsLand, wsTurnStall := VerticalLimits(in)
	pc := evalAllAtWS(in, effE, k, pt.WS)
	isProp := IsPropellerEngine(in.Engine)

	// Keep TW/PW consistent for custom dragged points
	if pt.Label == "custom" {
		etaCr := in.PropEffCruise
		if etaCr <= 0 {
			etaCr = 0.80
		}
		if isProp && pt.PW > 0 && pt.TW <= 0 {
			pt.TW = pt.PW * etaCr / in.CruiseSpeedMS
		} else if !isProp && pt.TW > 0 && pt.PW <= 0 {
			pt.PW = pt.TW * in.CruiseSpeedMS / etaCr
		}
	}

	type rawItem struct {
		id, name, short string
		reqTW, reqPW    float64
	}
	items := []rawItem{
		{"takeoff", "起飞滑跑约束", "TO", pc.takeoffTW, pc.takeoffPW},
		{"cruise", "巡航速度约束", "CR", pc.cruiseTW, pc.cruisePW},
		{"climb", "爬升率约束", "CLB", pc.climbTW, pc.climbPW},
		{"ceiling", "实用升限约束", "CEIL", pc.ceilingTW, pc.ceilingPW},
		{"turn", "盘旋机动约束", "TRN", pc.turnTW, pc.turnPW},
	}
	if in.EnableOEI && in.NumEngines >= 2 {
		items = append(items, rawItem{"oei", "一发失效爬升 (OEI)", "OEI", pc.oeiTW, pc.oeiPW})
	}

	margins := make([]ConstraintMargin, 0, len(items)+2)
	feasible := true
	govIdx := -1
	maxReq := -1.0

	for idx, it := range items {
		mTW := pt.TW - it.reqTW
		mPW := pt.PW - it.reqPW
		sat := mTW >= -1e-4
		reqMetric := it.reqTW
		if isProp {
			sat = mPW >= -1e-3
			reqMetric = it.reqPW
		}
		if !sat {
			feasible = false
		}
		if reqMetric > maxReq {
			maxReq = reqMetric
			govIdx = idx
		}
		margins = append(margins, ConstraintMargin{
			ID:         it.id,
			Name:       it.name,
			ShortLabel: it.short,
			Kind:       "curve",
			RequiredTW: it.reqTW,
			RequiredPW: it.reqPW,
			MarginTW:   mTW,
			MarginPW:   mPW,
			Satisfied:  sat,
		})
	}
	if govIdx >= 0 {
		margins[govIdx].Governing = true
	}

	stallMargin := wsStall - pt.WS
	landMargin := wsLand - pt.WS
	if stallMargin < -1e-2 || landMargin < -1e-2 || (wsTurnStall > 0 && wsTurnStall-pt.WS < -1e-2) {
		feasible = false
	}
	margins = append(margins,
		ConstraintMargin{
			ID: "stall", Name: "失速翼载上限", ShortLabel: "STALL", Kind: "vertical",
			LimitWS: wsStall, MarginWS: stallMargin, Satisfied: stallMargin >= -1e-2,
			Governing: wsStall <= wsLand,
		},
		ConstraintMargin{
			ID: "landing", Name: "着陆场长上限", ShortLabel: "LAND", Kind: "vertical",
			LimitWS: wsLand, MarginWS: landMargin, Satisfied: landMargin >= -1e-2,
			Governing: wsLand < wsStall,
		},
	)

	w0N := weights.W0Kg * G0
	wingArea := w0N / pt.WS
	wingspan := math.Sqrt(in.AspectRatio * wingArea)
	meanChord := wingArea / wingspan
	thrustSL := pt.TW * w0N
	powerSLW := pt.PW * w0N
	powerSLKW := powerSLW / 1000.0
	powerSLHP := powerSLKW * 1.34102209
	pwLoading := 0.0
	if powerSLKW > 0 {
		pwLoading = weights.W0Kg / powerSLKW
	}

	return SizingSummary{
		DesignPoint:      pt,
		Feasible:         feasible,
		WingAreaM2:       wingArea,
		WingspanM:        wingspan,
		MeanChordM:       meanChord,
		ThrustSLN:        thrustSL,
		PowerSLKW:        powerSLKW,
		PowerSLHP:        powerSLHP,
		WingLoadingKgM2:  pt.WS / G0,
		PowerLoadingKgKW: pwLoading,
		Margins:          margins,
	}
}
