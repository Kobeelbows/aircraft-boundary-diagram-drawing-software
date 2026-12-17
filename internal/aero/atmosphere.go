package aero

import "math"

const (
	G0            = 9.80665   // Standard gravity [m/s^2]
	EarthRadiusM  = 6356766.0 // Mean earth radius for geopotential altitude [m]
	T0            = 288.15    // Sea-level ISA temperature [K]
	P0            = 101325.0  // Sea-level ISA pressure [Pa]
	Rho0          = 1.2250    // Sea-level ISA air density [kg/m^3]
	RAir          = 287.05287 // Specific gas constant for dry air [J/(kg·K)]
	GammaAir      = 1.4       // Ratio of specific heats for dry air
	LapseRate     = -0.0065   // Troposphere temperature lapse rate [K/m]
	TropopauseH   = 11000.0   // Tropopause geopotential altitude [m]
	StratBaseH    = 20000.0   // Upper isothermal stratosphere base [m]
	StratLapse    = 0.001     // Lower stratosphere (20-32 km) lapse rate [K/m]
	T11           = 216.65    // Tropopause temperature [K]
)

var (
	// Dynamically computed layer boundary pressures ensure C0 continuity to machine precision.
	P11 = P0 * math.Pow(T11/T0, -G0/(LapseRate*RAir))
	P20 = P11 * math.Exp(-G0*(StratBaseH-TropopauseH)/(RAir*T11))
)

// AtmosphereState holds ISA atmospheric properties at a given geometric altitude.
type AtmosphereState struct {
	AltitudeM    float64 `json:"altitude_m"`
	Geopotential float64 `json:"geopotential_m"`
	TemperatureK float64 `json:"temperature_k"`
	PressurePa   float64 `json:"pressure_pa"`
	DensityKgM3  float64 `json:"density_kg_m3"`
	SpeedOfSound float64 `json:"speed_of_sound_ms"`
	Sigma        float64 `json:"sigma"`
	Delta        float64 `json:"delta"`
	Theta        float64 `json:"theta"`
}

// ISA computes the U.S. Standard Atmosphere 1976 / ISO 2533 properties for -1000 <= z <= 32000 m.
// Input altitudeM is geometric altitude; internally converted to geopotential altitude.
func ISA(altitudeM float64) AtmosphereState {
	z := altitudeM
	if z < -1000 {
		z = -1000
	}
	if z > 32000 {
		z = 32000
	}

	// Geopotential altitude h = R_e * z / (R_e + z)
	h := (EarthRadiusM * z) / (EarthRadiusM + z)

	var t, p float64
	switch {
	case h <= TropopauseH:
		t = T0 + LapseRate*h
		exponent := -G0 / (LapseRate * RAir)
		p = P0 * math.Pow(t/T0, exponent)
	case h <= StratBaseH:
		t = T11
		p = P11 * math.Exp(-G0*(h-TropopauseH)/(RAir*T11))
	default:
		t = T11 + StratLapse*(h-StratBaseH)
		exponent := -G0 / (StratLapse * RAir)
		p = P20 * math.Pow(t/T11, exponent)
	}

	rho := p / (RAir * t)
	a := math.Sqrt(GammaAir * RAir * t)
	return AtmosphereState{
		AltitudeM:    z,
		Geopotential: h,
		TemperatureK: t,
		PressurePa:   p,
		DensityKgM3:  rho,
		SpeedOfSound: a,
		Sigma:        rho / Rho0,
		Delta:        p / P0,
		Theta:        t / T0,
	}
}
