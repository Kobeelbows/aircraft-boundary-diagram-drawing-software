package aero

import (
	"math"
	"testing"
)

func TestISA(t *testing.T) {
	sl := ISA(0)
	if math.Abs(sl.DensityKgM3-1.225) > 1e-4 {
		t.Fatalf("sea-level density mismatch: got %.5f", sl.DensityKgM3)
	}
	if math.Abs(sl.SpeedOfSound-340.29) > 0.1 {
		t.Fatalf("sea-level speed of sound mismatch: got %.2f", sl.SpeedOfSound)
	}

	// Verify C0 continuity across tropopause (geopotential h = 11000 m -> z ~ 11019.06 m)
	zTrop := (TropopauseH * EarthRadiusM) / (EarthRadiusM - TropopauseH)
	below := ISA(zTrop - 0.01)
	above := ISA(zTrop + 0.01)
	if math.Abs(below.PressurePa-above.PressurePa) > 0.1 {
		t.Fatalf("tropopause pressure discontinuity: below=%.4f above=%.4f", below.PressurePa, above.PressurePa)
	}
	if math.Abs(above.TemperatureK-216.65) > 0.01 {
		t.Fatalf("tropopause T mismatch: got %.2f", above.TemperatureK)
	}

	// Lower stratosphere (25 km): temperature must rise above 216.65 K
	hi := ISA(25000)
	if hi.TemperatureK <= T11 {
		t.Fatalf("expected stratosphere T > 216.65 K at 25 km, got %.2f K", hi.TemperatureK)
	}
	if hi.DensityKgM3 >= above.DensityKgM3 {
		t.Fatalf("expected 25 km density < tropopause density")
	}
}

func TestMattinglyTurbofanLapse(t *testing.T) {
	a11 := ISA(11000)
	alpha11 := PowerOrThrustLapse(EngineTurbofan, 11000, 0, 0.75*a11.SpeedOfSound)
	if alpha11 < 0.17 || alpha11 > 0.21 {
		t.Fatalf("expected Mattingly turbofan lapse ~0.187 at 11 km M0.75, got %.4f", alpha11)
	}

	a137 := ISA(13716)
	alpha137 := PowerOrThrustLapse(EngineTurbofan, 13716, 0, 0.73*a137.SpeedOfSound)
	if alpha137 < 0.10 || alpha137 > 0.14 {
		t.Fatalf("expected Mattingly turbofan lapse ~0.121 at 13.7 km M0.73, got %.4f", alpha137)
	}
}

func TestJetClimbBeatsVmd(t *testing.T) {
	in := BuiltinPresets()[4].Input // Citation CJ3
	effE := RaymerOswald(in.AspectRatio, 0)
	k := 1.0 / (math.Pi * effE * in.AspectRatio)
	ws := 2200.0
	twOpt, vOpt := solveJetClimbOptimalTW(in, k, ws, 1.0, 0, 20.0)
	vMD := math.Sqrt((2.0 * ws / Rho0) * math.Sqrt(k/in.CD0))
	if vOpt <= vMD {
		t.Fatalf("expected jet optimal climb speed V_Y (%.2f) > V_md (%.2f)", vOpt, vMD)
	}
	qMD := 0.5 * Rho0 * vMD * vMD
	twMD := (20.0/vMD + (qMD*in.CD0)/ws + (k*ws)/qMD) / PowerOrThrustLapse(in.Engine, 0, 0, vMD)
	if twOpt >= twMD {
		t.Fatalf("expected optimized jet climb T/W (%.4f) < V_md T/W (%.4f)", twOpt, twMD)
	}
}

func TestSweptOswald(t *testing.T) {
	e0 := RaymerOswald(9.0, 0)
	e35 := RaymerOswald(9.0, 35)
	if e35 >= e0-0.15 {
		t.Fatalf("expected 35-deg swept wing Oswald e (%.3f) significantly below unswept (%.3f)", e35, e0)
	}
}

func TestAllPresetsConvergeAndFeasible(t *testing.T) {
	presets := BuiltinPresets()
	if len(presets) < 5 {
		t.Fatalf("expected at least 5 presets, got %d", len(presets))
	}

	for _, p := range presets {
		res := Solve(p.Input)
		if !res.OK {
			t.Fatalf("preset %s failed to solve: %+v", p.ID, res.Diagnostics)
		}
		if !res.Weights.Converged {
			t.Fatalf("preset %s weight iteration did not converge", p.ID)
		}
		if !res.FeasibleExists {
			t.Fatalf("preset %s has no feasible region", p.ID)
		}
		if !res.ActiveSizing.Feasible {
			t.Fatalf("preset %s optimal point reported infeasible", p.ID)
		}
		if res.ActiveSizing.WingAreaM2 <= 1.0 || res.ActiveSizing.WingspanM <= 1.0 {
			t.Fatalf("preset %s produced invalid geometry: S=%.2f b=%.2f", p.ID, res.ActiveSizing.WingAreaM2, res.ActiveSizing.WingspanM)
		}
		t.Logf("%-15s | W0=%5.0f kg (ref %4.0f) | W/S=%6.1f N/m2 | S=%5.2f m2 | P=%6.1f kW (ref %6.1f) | T=%5.2f kN (ref %5.2f)",
			p.ID, res.Weights.W0Kg, p.RefMTOWKg,
			res.ActiveSizing.DesignPoint.WS, res.ActiveSizing.WingAreaM2,
			res.ActiveSizing.PowerSLKW, p.RefPowerKW,
			res.ActiveSizing.ThrustSLN/1000.0, p.RefThrustKN)
	}
}

func TestCSVAndReportExport(t *testing.T) {
	p := BuiltinPresets()[0]
	res := Solve(p.Input)
	csvBytes := ExportCSV(res)
	if len(csvBytes) < 200 {
		t.Fatalf("CSV export unexpectedly short: %d bytes", len(csvBytes))
	}
	md := ExportMarkdownReport(res)
	if len(md) < 400 {
		t.Fatalf("Markdown report unexpectedly short: %d chars", len(md))
	}
}
