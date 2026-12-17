package aero

// AircraftCategory enumerates supported Raymer/Roskam empty-weight regression categories.
type AircraftCategory string

const (
	CategoryGASingle     AircraftCategory = "ga_single"
	CategoryGATwin       AircraftCategory = "ga_twin"
	CategoryAgricultural AircraftCategory = "agricultural"
	CategoryTurboprop    AircraftCategory = "twin_turboprop"
	CategoryBusinessJet  AircraftCategory = "business_jet"
	CategoryJetTransport AircraftCategory = "jet_transport"
	CategoryUAV          AircraftCategory = "uav_sailplane"
	CategoryUAVSmall     AircraftCategory = "uav_small"
	CategoryUAVHighAlt   AircraftCategory = "uav_high_alt"
)

// EngineType enumerates propulsion models.
type EngineType string

const (
	EnginePistonNA    EngineType = "piston_na"    // Naturally aspirated piston (Gagg-Farrar lapse)
	EnginePistonTurbo EngineType = "piston_turbo" // Turbocharged piston (flat-rated to critical alt)
	EngineTurboprop   EngineType = "turboprop"    // Turboprop (flat-rated to critical alt, then sigma^0.75)
	EngineTurbofan    EngineType = "turbofan"     // High-bypass turbofan (Mattingly Mach & delta0 lapse)
)

// LandingRule selects FAR 23 vs FAR 25 landing distance correlation.
type LandingRule string

const (
	LandingFAR23 LandingRule = "far23"
	LandingFAR25 LandingRule = "far25"
)

// DesignInput stores all canonical SI parameters for conceptual sizing & constraint analysis.
type DesignInput struct {
	Name           string           `json:"name"`
	Category       AircraftCategory `json:"category"`
	Engine         EngineType       `json:"engine"`
	NumEngines     int              `json:"num_engines"`
	LandingRule    LandingRule      `json:"landing_rule"`
	CriticalAltM   float64          `json:"critical_alt_m"`  // Flat-rating / critical altitude [m] (turbo piston & turboprop)
	CruiseThrottle float64          `json:"cruise_throttle"` // Fraction of available power/thrust used in cruise (0..1)

	// Mission & Weights (SI)
	PayloadKg         float64 `json:"payload_kg"`
	CrewKg            float64 `json:"crew_kg"`
	InitialW0Kg       float64 `json:"initial_w0_kg"`
	CruiseSpeedMS     float64 `json:"cruise_speed_ms"`
	CruiseAltM        float64 `json:"cruise_alt_m"`
	RangeKm           float64 `json:"range_km"`
	LoiterMin         float64 `json:"loiter_min"`
	SFC               float64 `json:"sfc"`                 // Prop: kg/(kW·h); Jet: cruise TSFC kg/(N·h)
	PropEffCruise     float64 `json:"prop_eff_cruise"`     // Propeller efficiency in cruise (0.75-0.88)
	PropEffClimb      float64 `json:"prop_eff_climb"`      // Optional climb prop efficiency (0 = auto: etaCr - 0.06)
	PropEffTakeoff    float64 `json:"prop_eff_takeoff"`    // Propeller efficiency in takeoff (0.55-0.70)
	W1W0              float64 `json:"w1_w0"`               // Warmup & takeoff weight fraction (default 0.970)
	W2W1              float64 `json:"w2_w1"`               // Climb weight fraction (default 0.985)
	W5W4              float64 `json:"w5_w4"`               // Descent & landing weight fraction (default 0.995)
	ReserveFactor     float64 `json:"reserve_factor"`      // Reserve & trapped fuel multiplier (default 1.06)
	LandingWtRatio    float64 `json:"landing_wt_ratio"`    // W_L / W_0 (default 1.0 for GA, 0.88 for transport)
	CompositeFactor   float64 `json:"composite_factor"`    // Optional structural factor (default 1.0; ~0.95 composite)
	CruiseWeightFrac  float64 `json:"cruise_weight_frac"`  // Optional beta_cr = W_cr/W_0 (0 = auto from W1W0*W2W1)
	CeilingWeightFrac float64 `json:"ceiling_weight_frac"` // Optional beta_ceil (0 = default 0.92)
	TurnWeightFrac    float64 `json:"turn_weight_frac"`    // Optional beta_turn (0 = default 0.95)

	// Empty weight regression overrides (if UseCustomAC is true)
	UseCustomAC bool    `json:"use_custom_ac"`
	CustomA     float64 `json:"custom_a"`
	CustomC     float64 `json:"custom_c"`

	// Aerodynamics
	AspectRatio        float64 `json:"aspect_ratio"`
	WingSweepDeg       float64 `json:"wing_sweep_deg"`        // Optional leading-edge sweep angle [deg]
	CD0                float64 `json:"cd0"`
	OswaldE            float64 `json:"oswald_e"`
	AutoOswald         bool    `json:"auto_oswald"`
	CLMaxClean         float64 `json:"cl_max_clean"`
	CLMaxTakeoff       float64 `json:"cl_max_takeoff"`
	CLMaxLanding       float64 `json:"cl_max_landing"`
	CLTakeoff          float64 `json:"cl_takeoff"`            // Ground-roll attitude CL (typical 0.35-0.55)
	DeltaCD0Takeoff    float64 `json:"delta_cd0_takeoff"`
	RunwayMu           float64 `json:"runway_mu"`
	GroundEffectHOverB float64 `json:"ground_effect_h_over_b"` // Wing height-to-span ratio h/b (0 = default 0.15)
	FieldAltM          float64 `json:"field_alt_m"`            // Airport elevation [m] (0 = sea level)

	// Performance Constraints (SI)
	StallSpeedMS   float64 `json:"stall_speed_ms"`
	TakeoffDistM   float64 `json:"takeoff_dist_m"` // Takeoff ground roll S_G [m]
	LandingDistM   float64 `json:"landing_dist_m"` // FAR 23 unfactored 50-ft S_L or FAR 25 factored S_FL [m]
	ClimbRateMS    float64 `json:"climb_rate_ms"`
	ClimbAltM      float64 `json:"climb_alt_m"`
	CeilingAltM    float64 `json:"ceiling_alt_m"`
	CeilingROCMS   float64 `json:"ceiling_roc_ms"` // Default 0.508 m/s (prop) or 1.524 m/s (jet)
	TurnLoadFactor float64 `json:"turn_load_factor"`
	TurnSpeedMS    float64 `json:"turn_speed_ms"`
	TurnAltM       float64 `json:"turn_alt_m"`
	EnableOEI      bool    `json:"enable_oei"`
	OEIGradient    float64 `json:"oei_gradient"` // e.g. 0.024 (2.4%)

	// Chart Domain & Custom Point
	WSMaxOverride float64      `json:"ws_max_override"` // 0 = auto
	CustomPoint   *DesignPoint `json:"custom_point,omitempty"`
}

// DesignPoint represents a point on the constraint diagram in canonical SI units.
type DesignPoint struct {
	WS    float64 `json:"ws"`    // Wing loading [N/m^2]
	TW    float64 `json:"tw"`    // Sea-level Thrust-to-Weight ratio [-]
	PW    float64 `json:"pw"`    // Sea-level Power-to-Weight ratio [W/N]
	Label string  `json:"label"` // "optimal" or "custom"
}

// WeightIterationStep records one step of the W0 convergence loop.
type WeightIterationStep struct {
	Iteration int     `json:"iteration"`
	W0Kg      float64 `json:"w0_kg"`
	WeFrac    float64 `json:"we_frac"`
	RelError  float64 `json:"rel_error"`
}

// WeightResult summarizes the conceptual weight sizing closure.
type WeightResult struct {
	Converged   bool                  `json:"converged"`
	Iterations  int                   `json:"iterations"`
	W0Kg        float64               `json:"w0_kg"`
	WeKg        float64               `json:"we_kg"`
	WfKg        float64               `json:"wf_kg"`
	WeFrac      float64               `json:"we_frac"`
	WfFrac      float64               `json:"wf_frac"`
	RegA        float64               `json:"reg_a"`
	RegC        float64               `json:"reg_c"`
	W3W2Cruise  float64               `json:"w3_w2_cruise"`
	W4W3Loiter  float64               `json:"w4_w3_loiter"`
	W5W0Mission float64               `json:"w5_w0_mission"`
	LDMax       float64               `json:"ld_max"`
	LDCruise    float64               `json:"ld_cruise"`
	LDLoiter    float64               `json:"ld_loiter"`
	History     []WeightIterationStep `json:"history"`
}

// CurvePoint stores a single sampled point on a constraint curve.
type CurvePoint struct {
	WS float64 `json:"ws"` // N/m^2
	TW float64 `json:"tw"` // dimensionless
	PW float64 `json:"pw"` // W/N
}

// ConstraintCurve describes one named performance constraint curve.
type ConstraintCurve struct {
	ID         string       `json:"id"`
	Name       string       `json:"name"`
	ShortLabel string       `json:"short_label"`
	Kind       string       `json:"kind"` // "curve" or "vertical"
	Active     bool         `json:"active"`
	LimitWS    float64      `json:"limit_ws,omitempty"` // Only for vertical constraints
	Points     []CurvePoint `json:"points,omitempty"`
}

// ConstraintMargin gives the required vs actual value at a chosen design point.
type ConstraintMargin struct {
	ID         string  `json:"id"`
	Name       string  `json:"name"`
	ShortLabel string  `json:"short_label"`
	Kind       string  `json:"kind"` // "curve" or "vertical"
	RequiredTW float64 `json:"required_tw"`
	RequiredPW float64 `json:"required_pw"`
	LimitWS    float64 `json:"limit_ws"`
	MarginTW   float64 `json:"margin_tw"` // actual - required (>= 0 satisfied)
	MarginPW   float64 `json:"margin_pw"` // actual - required (>= 0 satisfied)
	MarginWS   float64 `json:"margin_ws"` // limit - actual (>= 0 satisfied)
	Satisfied  bool    `json:"satisfied"`
	Governing  bool    `json:"governing"`
}

// SizingSummary contains derived aircraft geometry and propulsion at the active design point.
type SizingSummary struct {
	DesignPoint      DesignPoint        `json:"design_point"`
	Feasible         bool               `json:"feasible"`
	WingAreaM2       float64            `json:"wing_area_m2"`
	WingspanM        float64            `json:"wingspan_m"`
	MeanChordM       float64            `json:"mean_chord_m"`
	ThrustSLN        float64            `json:"thrust_sl_n"`
	PowerSLKW        float64            `json:"power_sl_kw"`
	PowerSLHP        float64            `json:"power_sl_hp"`
	WingLoadingKgM2  float64            `json:"wing_loading_kg_m2"`
	PowerLoadingKgKW float64            `json:"power_loading_kg_kw"`
	Margins          []ConstraintMargin `json:"margins"`
}

// DiagnosticMessage carries validation errors or engineering plausibility warnings.
type DiagnosticMessage struct {
	Level   string `json:"level"` // "error" or "warning"
	Code    string `json:"code"`
	Message string `json:"message"`
}

// SolveResult is the full JSON payload returned by the solver.
type SolveResult struct {
	OK               bool                `json:"ok"`
	IsPropeller      bool                `json:"is_propeller"`
	Input            DesignInput         `json:"input"`
	EffectiveOswaldE float64             `json:"effective_oswald_e"`
	InducedK         float64             `json:"induced_k"`
	CruiseAtmo       AtmosphereState     `json:"cruise_atmo"`
	CeilingAtmo      AtmosphereState     `json:"ceiling_atmo"`
	Weights          WeightResult        `json:"weights"`
	Curves           []ConstraintCurve   `json:"curves"`
	Envelope         []CurvePoint        `json:"envelope"`
	MaxFeasibleWS    float64             `json:"max_feasible_ws"`
	WSDomainMin      float64             `json:"ws_domain_min"`
	WSDomainMax      float64             `json:"ws_domain_max"`
	FeasibleExists   bool                `json:"feasible_exists"`
	OptimalPoint     DesignPoint         `json:"optimal_point"`
	ActiveSizing     SizingSummary       `json:"active_sizing"`
	Diagnostics      []DiagnosticMessage `json:"diagnostics"`
}

// Preset bundles a validated aircraft template with real-world reference numbers for comparison.
type Preset struct {
	ID          string      `json:"id"`
	Title       string      `json:"title"`
	Subtitle    string      `json:"subtitle"`
	RefMTOWKg   float64     `json:"ref_mtow_kg"`
	RefWingM2   float64     `json:"ref_wing_m2"`
	RefWSNM2    float64     `json:"ref_ws_nm2"`
	RefPowerKW  float64     `json:"ref_power_kw"`
	RefThrustKN float64     `json:"ref_thrust_kn"`
	Input       DesignInput `json:"input"`
}
