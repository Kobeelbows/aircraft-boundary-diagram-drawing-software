package aero

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strings"
)

// ExportCSV generates a UTF-8 BOM CSV table of all sampled constraint curves and the feasible envelope.
func ExportCSV(res SolveResult) []byte {
	var buf bytes.Buffer
	// UTF-8 BOM so Microsoft Excel on Windows displays Chinese headers cleanly
	buf.Write([]byte{0xEF, 0xBB, 0xBF})
	w := csv.NewWriter(&buf)

	var activeCurves []ConstraintCurve
	for _, c := range res.Curves {
		if c.Kind == "curve" && len(c.Points) > 0 {
			activeCurves = append(activeCurves, c)
		}
	}

	header := []string{"翼载 W/S (N/m²)", "翼载 W/S (kg/m²)"}
	for _, c := range activeCurves {
		header = append(header, fmt.Sprintf("%s T/W", c.ShortLabel), fmt.Sprintf("%s P/W (W/N)", c.ShortLabel))
	}
	header = append(header, "包络线 T/W", "包络线 P/W (W/N)", "是否在可行域内")
	_ = w.Write(header)

	if len(activeCurves) == 0 {
		w.Flush()
		return buf.Bytes()
	}

	n := len(activeCurves[0].Points)
	for i := 0; i < n; i++ {
		ws := activeCurves[0].Points[i].WS
		row := []string{
			fmt.Sprintf("%.2f", ws),
			fmt.Sprintf("%.2f", ws/G0),
		}
		envTW := 0.0
		envPW := 0.0
		for _, c := range activeCurves {
			pt := c.Points[i]
			row = append(row, fmt.Sprintf("%.5f", pt.TW), fmt.Sprintf("%.3f", pt.PW))
			if pt.TW > envTW {
				envTW = pt.TW
			}
			if pt.PW > envPW {
				envPW = pt.PW
			}
		}
		feas := "否"
		if ws <= res.MaxFeasibleWS {
			feas = "是"
		}
		row = append(row, fmt.Sprintf("%.5f", envTW), fmt.Sprintf("%.3f", envPW), feas)
		_ = w.Write(row)
	}

	w.Flush()
	return buf.Bytes()
}

// ExportMarkdownReport generates a structured Chinese conceptual design sizing calculation sheet (计算说明书).
func ExportMarkdownReport(res SolveResult) string {
	var sb strings.Builder
	in := res.Input
	wt := res.Weights
	sz := res.ActiveSizing

	engineLabel := map[EngineType]string{
		EnginePistonNA:    "自然吸气活塞发动机 (Gagg-Farrar 高度衰减)",
		EnginePistonTurbo: "涡轮增压活塞发动机 (临界高度平额定)",
		EngineTurboprop:   "涡桨发动机 (平额定临界高度 + σ^0.75)",
		EngineTurbofan:    "高涵道比涡扇发动机 (Mattingly 马赫与总压衰减)",
	}[in.Engine]

	catLabel := CategoryRegressions[in.Category].Label
	if catLabel == "" {
		catLabel = string(in.Category)
	}

	fmt.Fprintf(&sb, "# %s — 飞机总体参数估算与约束分析计算说明书\n\n", in.Name)
	sb.WriteString("## 1. 设计任务要求与基本假设\n\n")
	sb.WriteString("| 参数 | 数值 | 单位 |\n|---|---:|---|\n")
	fmt.Fprintf(&sb, "| 飞机类别 | %s | — |\n", catLabel)
	fmt.Fprintf(&sb, "| 动力装置 | %s（%d 发） | — |\n", engineLabel, in.NumEngines)
	fmt.Fprintf(&sb, "| 有效载荷 / 机组重量 | %.1f / %.1f | kg |\n", in.PayloadKg, in.CrewKg)
	fmt.Fprintf(&sb, "| 巡航速度 / 巡航高度 | %.1f m/s (%.1f km/h) / %.0f m | SI |\n", in.CruiseSpeedMS, in.CruiseSpeedMS*3.6, in.CruiseAltM)
	fmt.Fprintf(&sb, "| 设计航程 / 待机时间 | %.0f km / %.0f min | SI |\n", in.RangeKm, in.LoiterMin)
	fmt.Fprintf(&sb, "| 起飞滑跑距离 / 着陆距离 | %.0f m / %.0f m (%s) | SI |\n", in.TakeoffDistM, in.LandingDistM, strings.ToUpper(string(in.LandingRule)))
	fmt.Fprintf(&sb, "| 失速速度 / 爬升率 / 实用升限 | %.1f m/s / %.2f m/s / %.0f m | SI |\n", in.StallSpeedMS, in.ClimbRateMS, in.CeilingAltM)
	fmt.Fprintf(&sb, "| 展弦比 AR / 零升阻力 CD0 / Oswald e | %.2f / %.4f / %.3f | — |\n", in.AspectRatio, in.CD0, res.EffectiveOswaldE)
	fmt.Fprintf(&sb, "| 最大升力系数 (光洁/起飞/着陆) | %.2f / %.2f / %.2f | — |\n\n", in.CLMaxClean, in.CLMaxTakeoff, in.CLMaxLanding)

	sb.WriteString("## 2. ISA 标准大气与起飞总重迭代收敛结果\n\n")
	fmt.Fprintf(&sb, "- 巡航高度大气密度 $\\rho_{cr} = %.4f\\ \\text{kg/m}^3$（$\\sigma_{cr} = %.4f$），声速 $a_{cr} = %.1f\\ \\text{m/s}$\n", res.CruiseAtmo.DensityKgM3, res.CruiseAtmo.Sigma, res.CruiseAtmo.SpeedOfSound)
	fmt.Fprintf(&sb, "- 实用升限大气密度 $\\rho_{ceil} = %.4f\\ \\text{kg/m}^3$（$\\sigma_{ceil} = %.4f$）\n", res.CeilingAtmo.DensityKgM3, res.CeilingAtmo.Sigma)
	fmt.Fprintf(&sb, "- 空重回归模型：$W_e/W_0 = %.4f \\cdot W_0^{%.4f}$（迭代 **%d** 次收敛）\n", wt.RegA, wt.RegC, wt.Iterations)
	fmt.Fprintf(&sb, "- 最大升阻比 $(L/D)_{\\max} = %.2f$，巡航 $(L/D)_{cr} = %.2f$，待机 $(L/D)_{loiter} = %.2f$\n\n", wt.LDMax, wt.LDCruise, wt.LDLoiter)

	sb.WriteString("| 重量分量 | 质量 (kg) | 占起飞总重比例 |\n|---|---:|---:|\n")
	fmt.Fprintf(&sb, "| 最大起飞总重 $W_0$ | %.1f | 100.0%% |\n", wt.W0Kg)
	fmt.Fprintf(&sb, "| 结构空重 $W_e$ | %.1f | %.2f%% |\n", wt.WeKg, wt.WeFrac*100)
	fmt.Fprintf(&sb, "| 任务燃油重量 $W_f$（含 %.0f%% 备份油） | %.1f | %.2f%% |\n", (in.ReserveFactor-1)*100, wt.WfKg, wt.WfFrac*100)
	fmt.Fprintf(&sb, "| 有效载荷 $W_{payload}$ | %.1f | %.2f%% |\n", in.PayloadKg, in.PayloadKg/wt.W0Kg*100)
	fmt.Fprintf(&sb, "| 机组重量 $W_{crew}$ | %.1f | %.2f%% |\n\n", in.CrewKg, in.CrewKg/wt.W0Kg*100)

	sb.WriteString("## 3. 选定设计点与总体几何/动力初步参数\n\n")
	status := "满足全部约束（可行）"
	if !sz.Feasible {
		status = "存在未满足约束（不可行）"
	}
	fmt.Fprintf(&sb, "- 设计点状态：**%s**（类型：%s）\n", status, sz.DesignPoint.Label)
	fmt.Fprintf(&sb, "- 设计翼载：$W/S = %.1f\\ \\text{N/m}^2$（$%.1f\\ \\text{kg/m}^2$）\n", sz.DesignPoint.WS, sz.WingLoadingKgM2)
	if res.IsPropeller {
		fmt.Fprintf(&sb, "- 海平面功重比：$P_{SL}/W = %.2f\\ \\text{W/N}$（功率载荷 $W/P = %.2f\\ \\text{kg/kW}$）\n", sz.DesignPoint.PW, sz.PowerLoadingKgKW)
		fmt.Fprintf(&sb, "- 海平面所需总功率：$P_{SL} = %.1f\\ \\text{kW}$（$%.1f\\ \\text{hp}$）\n", sz.PowerSLKW, sz.PowerSLHP)
	} else {
		fmt.Fprintf(&sb, "- 海平面推重比：$T_{SL}/W = %.4f$\n", sz.DesignPoint.TW)
		fmt.Fprintf(&sb, "- 海平面所需总推力：$T_{SL} = %.2f\\ \\text{kN}$（$%.0f\\ \\text{N}$）\n", sz.ThrustSLN/1000.0, sz.ThrustSLN)
	}
	fmt.Fprintf(&sb, "- 机翼面积 $S = %.2f\\ \\text{m}^2$，翼展 $b = %.2f\\ \\text{m}$，平均几何弦长 $\\bar{c} = %.2f\\ \\text{m}$\n\n", sz.WingAreaM2, sz.WingspanM, sz.MeanChordM)

	sb.WriteString("## 4. 各单项约束裕度校核\n\n")
	sb.WriteString("| 约束项 | 类型 | 需求值 / 上限 | 裕度 Δ | 校核结果 |\n|---|---|---:|---:|---|\n")
	for _, m := range sz.Margins {
		pass := "通过"
		if !m.Satisfied {
			pass = "未通过"
		}
		if m.Governing {
			pass += "（主导）"
		}
		if m.Kind == "vertical" {
			fmt.Fprintf(&sb, "| %s (%s) | 翼载上限 | ≤ %.1f N/m² | %+.1f N/m² | %s |\n", m.Name, m.ShortLabel, m.LimitWS, m.MarginWS, pass)
		} else if res.IsPropeller {
			fmt.Fprintf(&sb, "| %s (%s) | 功重比下限 | ≥ %.2f W/N | %+.2f W/N | %s |\n", m.Name, m.ShortLabel, m.RequiredPW, m.MarginPW, pass)
		} else {
			fmt.Fprintf(&sb, "| %s (%s) | 推重比下限 | ≥ %.4f | %+.4f | %s |\n", m.Name, m.ShortLabel, m.RequiredTW, m.MarginTW, pass)
		}
	}

	return sb.String()
}
