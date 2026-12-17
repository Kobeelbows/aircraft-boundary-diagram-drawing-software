// AeroBound Frontend Controller & Monochrome SVG Constraint Diagram Engine

const G0 = 9.80665;
const KG_TO_LB = 2.20462262;
const M_TO_FT = 3.2808399;
const MS_TO_KT = 1.94384449;
const KM_TO_NM = 0.5399568;
const NM2_TO_PSF = 0.020885434;
const KW_TO_HP = 1.34102209;
const N_TO_LBF = 0.22480894;

// ISO 128-2 inspired monochrome line styles for 7+ distinct curves
const CURVE_STYLES = {
  takeoff: { dash: "", width: 1.85, stroke: "#111111", labelFrac: 0.22 },
  cruise:  { dash: "8,4", width: 1.85, stroke: "#111111", labelFrac: 0.44 },
  climb:   { dash: "2,3", width: 1.95, stroke: "#111111", labelFrac: 0.62, cap: "round" },
  ceiling: { dash: "14,4", width: 1.65, stroke: "#262626", labelFrac: 0.78 },
  turn:    { dash: "10,3,2,3", width: 1.75, stroke: "#222222", labelFrac: 0.33 },
  oei:     { dash: "10,3,2,3,2,3", width: 1.75, stroke: "#333333", labelFrac: 0.54 },
  stall:   { dash: "6,3", width: 2.0, stroke: "#000000" },
  landing: { dash: "2,3", width: 2.0, stroke: "#3a3a3a", cap: "round" },
};

const state = {
  presets: [],
  activePreset: null,
  input: null,
  result: null,
  unitSystem: "si",   // "si" | "metric" | "imperial"
  yAxisMode: "pw",    // "pw" | "tw" | "wp"
  visibleCurves: {
    takeoff: true,
    cruise: true,
    climb: true,
    ceiling: true,
    turn: true,
    oei: true,
    stall: true,
    landing: true,
  },
  baseline: null,     // pinned SolveResult snapshot for trade-study overlay
  view: null,         // { xMin, xMax, yMin, yMax } in current display units
  defaultView: null,
  draggingPoint: false,
  panning: false,
  panStart: null,
  solveTimer: null,
};

const $ = (id) => document.getElementById(id);

// Unit converters between canonical SI and display units
const UnitConv = {
  mass: {
    si: { label: "kg", toDisp: (v) => v, toSI: (v) => v },
    metric: { label: "kg", toDisp: (v) => v, toSI: (v) => v },
    imperial: { label: "lb", toDisp: (v) => v * KG_TO_LB, toSI: (v) => v / KG_TO_LB },
  },
  speed: {
    si: { label: "m/s", toDisp: (v) => v, toSI: (v) => v },
    metric: { label: "km/h", toDisp: (v) => v * 3.6, toSI: (v) => v / 3.6 },
    imperial: { label: "kt", toDisp: (v) => v * MS_TO_KT, toSI: (v) => v / MS_TO_KT },
  },
  alt: {
    si: { label: "m", toDisp: (v) => v, toSI: (v) => v },
    metric: { label: "m", toDisp: (v) => v, toSI: (v) => v },
    imperial: { label: "ft", toDisp: (v) => v * M_TO_FT, toSI: (v) => v / M_TO_FT },
  },
  dist: {
    si: { label: "m", toDisp: (v) => v, toSI: (v) => v },
    metric: { label: "m", toDisp: (v) => v, toSI: (v) => v },
    imperial: { label: "ft", toDisp: (v) => v * M_TO_FT, toSI: (v) => v / M_TO_FT },
  },
  range: {
    si: { label: "km", toDisp: (v) => v, toSI: (v) => v },
    metric: { label: "km", toDisp: (v) => v, toSI: (v) => v },
    imperial: { label: "nm", toDisp: (v) => v * KM_TO_NM, toSI: (v) => v / KM_TO_NM },
  },
};

function wsToDisplay(wsNM2) {
  if (state.unitSystem === "metric") return wsNM2 / G0;
  if (state.unitSystem === "imperial") return wsNM2 * NM2_TO_PSF;
  return wsNM2;
}

function wsFromDisplay(wsDisp) {
  if (state.unitSystem === "metric") return wsDisp * G0;
  if (state.unitSystem === "imperial") return wsDisp / NM2_TO_PSF;
  return wsDisp;
}

function wsUnitLabel() {
  if (state.unitSystem === "metric") return "kg/m²";
  if (state.unitSystem === "imperial") return "lb/ft²";
  return "N/m²";
}

function yToDisplay(tw, pwWN) {
  if (state.yAxisMode === "tw") return tw;
  if (state.yAxisMode === "pw") {
    if (state.unitSystem === "metric") return (pwWN * G0) / 1000.0; // kW/kg
    if (state.unitSystem === "imperial") return ((pwWN * G0) / 1000.0) * KW_TO_HP / KG_TO_LB; // hp/lb
    return pwWN; // W/N
  }
  // W/P Power Loading
  const kwPerKg = (pwWN * G0) / 1000.0;
  if (kwPerKg <= 1e-6) return 0;
  const kgPerKW = 1.0 / kwPerKg;
  if (state.unitSystem === "imperial") return kgPerKW * KG_TO_LB / KW_TO_HP; // lb/hp
  return kgPerKW; // kg/kW
}

function yFromDisplay(yDisp) {
  if (state.yAxisMode === "tw") return { tw: yDisp, pw: 0 };
  if (state.yAxisMode === "pw") {
    let pwWN = yDisp;
    if (state.unitSystem === "metric") pwWN = (yDisp * 1000.0) / G0;
    else if (state.unitSystem === "imperial") pwWN = ((yDisp * KG_TO_LB) / KW_TO_HP) * 1000.0 / G0;
    return { tw: 0, pw: pwWN };
  }
  // W/P -> P/W
  let kgPerKW = yDisp;
  if (state.unitSystem === "imperial") kgPerKW = (yDisp * KW_TO_HP) / KG_TO_LB;
  const pwWN = kgPerKW > 1e-6 ? 1000.0 / (kgPerKW * G0) : 0;
  return { tw: 0, pw: pwWN };
}

function yAxisLabel() {
  if (state.yAxisMode === "tw") return "海平面推重比 T_SL / W (-)";
  if (state.yAxisMode === "pw") {
    if (state.unitSystem === "metric") return "海平面功重比 P_SL / m (kW/kg)";
    if (state.unitSystem === "imperial") return "Power-to-Weight P_SL / W (hp/lb)";
    return "海平面功重比 P_SL / W (W/N)";
  }
  if (state.unitSystem === "imperial") return "Power Loading W / P_SL (lb/hp)";
  return "功率载荷 W / P_SL (kg/kW)";
}

function yAxisUnitShort() {
  if (state.yAxisMode === "tw") return "";
  if (state.yAxisMode === "pw") {
    if (state.unitSystem === "metric") return "kW/kg";
    if (state.unitSystem === "imperial") return "hp/lb";
    return "W/N";
  }
  return state.unitSystem === "imperial" ? "lb/hp" : "kg/kW";
}

function showToast(msg) {
  const el = $("toast");
  el.textContent = msg;
  el.classList.remove("hidden");
  clearTimeout(el._t);
  el._t = setTimeout(() => el.classList.add("hidden"), 3200);
}

// Field binding definitions
const NUM_FIELDS = [
  { id: "in_num_engines", key: "num_engines", unit: null, dec: 0 },
  { id: "in_critical_alt_m", key: "critical_alt_m", unit: "alt", dec: 0 },
  { id: "in_cruise_throttle", key: "cruise_throttle", unit: null, dec: 2 },
  { id: "in_payload_kg", key: "payload_kg", unit: "mass", dec: 1 },
  { id: "in_crew_kg", key: "crew_kg", unit: "mass", dec: 1 },
  { id: "in_cruise_speed_ms", key: "cruise_speed_ms", unit: "speed", dec: 1 },
  { id: "in_cruise_alt_m", key: "cruise_alt_m", unit: "alt", dec: 0 },
  { id: "in_range_km", key: "range_km", unit: "range", dec: 0 },
  { id: "in_loiter_min", key: "loiter_min", unit: null, dec: 0 },
  { id: "in_sfc", key: "sfc", unit: null, dec: 4 },
  { id: "in_prop_eff_cruise", key: "prop_eff_cruise", unit: null, dec: 2 },
  { id: "in_prop_eff_takeoff", key: "prop_eff_takeoff", unit: null, dec: 2 },
  { id: "in_landing_wt_ratio", key: "landing_wt_ratio", unit: null, dec: 2 },
  { id: "in_aspect_ratio", key: "aspect_ratio", unit: null, dec: 2 },
  { id: "in_cd0", key: "cd0", unit: null, dec: 4 },
  { id: "in_oswald_e", key: "oswald_e", unit: null, dec: 3 },
  { id: "in_cl_max_takeoff", key: "cl_max_takeoff", unit: null, dec: 2 },
  { id: "in_cl_max_landing", key: "cl_max_landing", unit: null, dec: 2 },
  { id: "in_cl_takeoff", key: "cl_takeoff", unit: null, dec: 2 },
  { id: "in_delta_cd0_takeoff", key: "delta_cd0_takeoff", unit: null, dec: 3 },
  { id: "in_runway_mu", key: "runway_mu", unit: null, dec: 3 },
  { id: "in_stall_speed_ms", key: "stall_speed_ms", unit: "speed", dec: 1 },
  { id: "in_takeoff_dist_m", key: "takeoff_dist_m", unit: "dist", dec: 0 },
  { id: "in_landing_dist_m", key: "landing_dist_m", unit: "dist", dec: 0 },
  { id: "in_climb_rate_ms", key: "climb_rate_ms", unit: null, dec: 2 },
  { id: "in_ceiling_alt_m", key: "ceiling_alt_m", unit: "alt", dec: 0 },
  { id: "in_turn_load_factor", key: "turn_load_factor", unit: null, dec: 2 },
  { id: "in_turn_speed_ms", key: "turn_speed_ms", unit: "speed", dec: 1 },
  { id: "in_turn_alt_m", key: "turn_alt_m", unit: "alt", dec: 0 },
  { id: "in_oei_gradient", key: "oei_gradient", unit: null, dec: 3 },
];

function syncFormFromState() {
  const inp = state.input;
  $("in_name").value = inp.name || "";
  $("in_category").value = inp.category;
  $("in_engine").value = inp.engine;
  $("in_landing_rule").value = inp.landing_rule;
  $("in_auto_oswald").checked = !!inp.auto_oswald;
  $("in_enable_oei").checked = !!inp.enable_oei;
  $("in_oswald_e").disabled = !!inp.auto_oswald;

  const isProp = inp.engine !== "turbofan";
  $("lbl_sfc").innerHTML = isProp
    ? `耗油率 BSFC <em>kg/(kW·h)</em>`
    : `耗油率 TSFC <em>kg/(N·h)</em>`;
  $("wrap_eta_cr").style.opacity = isProp ? "1" : "0.45";
  $("wrap_eta_to").style.opacity = isProp ? "1" : "0.45";
  $("wrap_crit_alt").style.opacity = (inp.engine === "piston_turbo" || inp.engine === "turboprop") ? "1" : "0.45";

  document.querySelectorAll("em[data-u]").forEach((em) => {
    const kind = em.dataset.u;
    if (UnitConv[kind]) em.textContent = UnitConv[kind][state.unitSystem].label;
  });

  for (const f of NUM_FIELDS) {
    let val = inp[f.key] ?? 0;
    if (f.unit) val = UnitConv[f.unit][state.unitSystem].toDisp(val);
    $(f.id).value = Number(val).toFixed(f.dec);
  }
}

function readFormToState() {
  const inp = state.input;
  inp.name = $("in_name").value.trim() || "未命名方案";
  inp.category = $("in_category").value;
  inp.engine = $("in_engine").value;
  inp.landing_rule = $("in_landing_rule").value;
  inp.auto_oswald = $("in_auto_oswald").checked;
  inp.enable_oei = $("in_enable_oei").checked;
  $("in_oswald_e").disabled = inp.auto_oswald;

  for (const f of NUM_FIELDS) {
    const raw = parseFloat($(f.id).value);
    if (!Number.isFinite(raw)) continue;
    inp[f.key] = f.unit ? UnitConv[f.unit][state.unitSystem].toSI(raw) : raw;
  }
  inp.num_engines = Math.max(1, Math.round(inp.num_engines));
}

async function solveNow(resetView = false) {
  if (!state.input) return;
  try {
    const resp = await fetch("/api/solve", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(state.input),
    });
    const res = await resp.json();
    state.result = res;
    if (res.effective_oswald_e && state.input.auto_oswald) {
      $("in_oswald_e").value = res.effective_oswald_e.toFixed(3);
    }
    if (resetView || !state.view) {
      computeDefaultView();
      state.view = { ...state.defaultView };
    }
    renderAll();
  } catch (err) {
    showToast("求解请求失败: " + err.message);
  }
}

function scheduleSolve() {
  clearTimeout(state.solveTimer);
  state.solveTimer = setTimeout(() => solveNow(false), 120);
}

function computeDefaultView() {
  const res = state.result;
  if (!res || !res.ok) return;
  const xMin = 0;
  const xMax = wsToDisplay(res.ws_domain_max);

  let yMax = 0;
  for (const c of res.curves) {
    if (c.kind !== "curve" || !state.visibleCurves[c.id]) continue;
    for (const pt of c.points) {
      if (pt.ws < res.ws_domain_max * 0.15) continue;
      const yv = yToDisplay(pt.tw, pt.pw);
      if (Number.isFinite(yv) && yv < 500) {
        if (yv > yMax) yMax = yv;
      }
    }
  }
  const opt = res.optimal_point;
  const optY = yToDisplay(opt.tw, opt.pw);
  if (state.yAxisMode === "wp") {
    yMax = Math.max(optY * 2.2, 10);
  } else {
    yMax = Math.min(Math.max(optY * 2.4, yMax * 0.85), Math.max(optY * 3.5, 0.8));
  }
  if (!Number.isFinite(yMax) || yMax <= 0) yMax = 1.0;
  state.defaultView = { xMin, xMax, yMin: 0, yMax: niceCeil(yMax) };
}

function niceCeil(val) {
  const mag = Math.pow(10, Math.floor(Math.log10(val)));
  const norm = val / mag;
  if (norm <= 1.2) return 1.2 * mag;
  if (norm <= 1.5) return 1.5 * mag;
  if (norm <= 2.0) return 2.0 * mag;
  if (norm <= 2.5) return 2.5 * mag;
  if (norm <= 3.0) return 3.0 * mag;
  if (norm <= 4.0) return 4.0 * mag;
  if (norm <= 5.0) return 5.0 * mag;
  if (norm <= 6.0) return 6.0 * mag;
  if (norm <= 8.0) return 8.0 * mag;
  return 10 * mag;
}

function niceTicks(min, max, count = 6) {
  const span = max - min;
  if (span <= 0) return [min];
  const rawStep = span / count;
  const mag = Math.pow(10, Math.floor(Math.log10(rawStep)));
  const norm = rawStep / mag;
  let step = mag;
  if (norm > 5) step = 10 * mag;
  else if (norm > 2) step = 5 * mag;
  else if (norm > 1) step = 2 * mag;

  const ticks = [];
  const start = Math.ceil(min / step) * step;
  for (let v = start; v <= max + step * 1e-6; v += step) {
    ticks.push(Math.abs(v) < 1e-10 ? 0 : v);
  }
  return ticks;
}

function fmtTick(v) {
  if (Math.abs(v) >= 100) return v.toFixed(0);
  if (Math.abs(v) >= 10) return v.toFixed(1);
  if (Math.abs(v) >= 1) return v.toFixed(2);
  return v.toFixed(3);
}

// =========================================================================
// SVG Constraint Diagram Renderer
// =========================================================================
const PAD = { left: 68, right: 26, top: 24, bottom: 48 };

function getPlotGeom() {
  const svg = $("matchingChart");
  const rect = svg.getBoundingClientRect();
  const W = Math.max(rect.width || 720, 420);
  const H = Math.max(rect.height || 480, 320);
  return { W, H, pw: W - PAD.left - PAD.right, ph: H - PAD.top - PAD.bottom };
}

function dataToPx(xDisp, yDisp, g, view) {
  const px = PAD.left + ((xDisp - view.xMin) / (view.xMax - view.xMin)) * g.pw;
  const py = PAD.top + (1 - (yDisp - view.yMin) / (view.yMax - view.yMin)) * g.ph;
  return [px, py];
}

function pxToData(px, py, g, view) {
  const xDisp = view.xMin + ((px - PAD.left) / g.pw) * (view.xMax - view.xMin);
  const yDisp = view.yMin + (1 - (py - PAD.top) / g.ph) * (view.yMax - view.yMin);
  return [xDisp, yDisp];
}

function renderChart() {
  const svg = $("matchingChart");
  const res = state.result;
  if (!res || !res.ok || !state.view) {
    svg.innerHTML = `<text x="50%" y="50%" text-anchor="middle" fill="#666" font-size="13">当前参数无法求解，请检查右侧诊断信息</text>`;
    return;
  }

  const g = getPlotGeom();
  const view = state.view;
  svg.setAttribute("viewBox", `0 0 ${g.W} ${g.H}`);

  const parts = [];
  parts.push(`
    <defs>
      <clipPath id="plotClip">
        <rect x="${PAD.left}" y="${PAD.top}" width="${g.pw}" height="${g.ph}" />
      </clipPath>
      <pattern id="hatch-feasible" width="7" height="7" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
        <line x1="0" y1="0" x2="0" y2="7" stroke="#c8c8c8" stroke-width="1" />
      </pattern>
      <pattern id="hatch-infeasible" width="9" height="9" patternUnits="userSpaceOnUse" patternTransform="rotate(-45)">
        <line x1="0" y1="0" x2="0" y2="9" stroke="#d4d4d4" stroke-width="1" stroke-dasharray="2,2" />
      </pattern>
      <marker id="deltaArrow" markerWidth="8" markerHeight="8" refX="6" refY="3" orient="auto">
        <path d="M0,0 L6,3 L0,6 Z" fill="#000000" />
      </marker>
    </defs>
    <rect x="0" y="0" width="${g.W}" height="${g.H}" fill="#ffffff" />
  `);

  // Gridlines
  const xTicks = niceTicks(view.xMin, view.xMax, 7);
  const yTicks = niceTicks(view.yMin, view.yMax, 6);

  parts.push(`<g class="grid-layer">`);
  for (const xt of xTicks) {
    const [px] = dataToPx(xt, 0, g, view);
    parts.push(`<line x1="${px.toFixed(1)}" y1="${PAD.top}" x2="${px.toFixed(1)}" y2="${PAD.top + g.ph}" stroke="#e9e9e9" stroke-width="1" />`);
  }
  for (const yt of yTicks) {
    const [, py] = dataToPx(0, yt, g, view);
    parts.push(`<line x1="${PAD.left}" y1="${py.toFixed(1)}" x2="${PAD.left + g.pw}" y2="${py.toFixed(1)}" stroke="#e9e9e9" stroke-width="1" />`);
  }
  parts.push(`</g>`);

  // Clipped data layer
  parts.push(`<g clip-path="url(#plotClip)">`);

  // 1. Infeasible W/S right-hand zone
  const maxWSDisp = wsToDisplay(res.max_feasible_ws);
  const [wsLimPx] = dataToPx(maxWSDisp, 0, g, view);
  if (wsLimPx < PAD.left + g.pw) {
    const x0 = Math.max(wsLimPx, PAD.left);
    const wEx = PAD.left + g.pw - x0;
    parts.push(`<rect x="${x0.toFixed(1)}" y="${PAD.top}" width="${wEx.toFixed(1)}" height="${g.ph}" fill="url(#hatch-infeasible)" />`);
    if (wEx > 34) {
      const tx = x0 + Math.min(18, wEx / 2);
      const ty = PAD.top + g.ph / 2;
      parts.push(`<text x="${tx.toFixed(1)}" y="${ty.toFixed(1)}" transform="rotate(-90 ${tx.toFixed(1)} ${ty.toFixed(1)})" text-anchor="middle" font-size="10" font-weight="600" letter-spacing="1.4" fill="#666666">不可行区 · 失速/着陆限制</text>`);
    }
  }

  // 2. Feasible design region polygon (respecting visible curves)
  const activeEnvelope = computeVisibleEnvelope(res);
  if (activeEnvelope.length >= 2) {
    const polyPts = [];
    const envLinePts = [];
    for (const pt of activeEnvelope) {
      const [px, py] = dataToPx(wsToDisplay(pt.ws), yToDisplay(pt.tw, pt.pw), g, view);
      polyPts.push(`${px.toFixed(1)},${py.toFixed(1)}`);
      envLinePts.push(`${px.toFixed(1)},${py.toFixed(1)}`);
    }
    const lastX = dataToPx(wsToDisplay(activeEnvelope[activeEnvelope.length - 1].ws), 0, g, view)[0];
    const firstX = dataToPx(wsToDisplay(activeEnvelope[0].ws), 0, g, view)[0];
    // For T/W and P/W, feasible is ABOVE envelope; for W/P, feasible is BELOW envelope
    const boundY = state.yAxisMode === "wp" ? (PAD.top + g.ph) : PAD.top;
    polyPts.push(`${lastX.toFixed(1)},${boundY.toFixed(1)}`);
    polyPts.push(`${firstX.toFixed(1)},${boundY.toFixed(1)}`);

    parts.push(`<polygon points="${polyPts.join(" ")}" fill="url(#hatch-feasible)" opacity="0.85" />`);
    parts.push(`<polyline points="${envLinePts.join(" ")}" fill="none" stroke="#000000" stroke-width="2.6" />`);

    // Label inside feasible region
    const midIdx = Math.floor(activeEnvelope.length * 0.55);
    const midPt = activeEnvelope[midIdx];
    const [mx, my] = dataToPx(wsToDisplay(midPt.ws), yToDisplay(midPt.tw, midPt.pw), g, view);
    const labelY = state.yAxisMode === "wp" ? Math.min(my + 26, PAD.top + g.ph - 14) : Math.max(my - 26, PAD.top + 22);
    parts.push(`<text x="${mx.toFixed(1)}" y="${labelY.toFixed(1)}" text-anchor="middle" font-size="11" font-weight="700" letter-spacing="1.2" fill="#111111" stroke="#ffffff" stroke-width="4" paint-order="stroke">可行设计域 FEASIBLE</text>`);
  }

  // 3. Pinned Baseline ghost overlay
  if (state.baseline && state.baseline.ok && state.baseline.envelope?.length >= 2) {
    const bPts = state.baseline.envelope.map((pt) => {
      const [px, py] = dataToPx(wsToDisplay(pt.ws), yToDisplay(pt.tw, pt.pw), g, view);
      return `${px.toFixed(1)},${py.toFixed(1)}`;
    });
    parts.push(`<polyline points="${bPts.join(" ")}" fill="none" stroke="#8a8a8a" stroke-width="1.3" stroke-dasharray="4,4" />`);
    const bOpt = state.baseline.optimal_point;
    const [bx, by] = dataToPx(wsToDisplay(bOpt.ws), yToDisplay(bOpt.tw, bOpt.pw), g, view);
    const [cx, cy] = dataToPx(wsToDisplay(res.optimal_point.ws), yToDisplay(res.optimal_point.tw, res.optimal_point.pw), g, view);
    parts.push(`<circle cx="${bx.toFixed(1)}" cy="${by.toFixed(1)}" r="4.5" fill="#ffffff" stroke="#777777" stroke-width="1.5" />`);
    if (Math.hypot(cx - bx, cy - by) > 10) {
      parts.push(`<line x1="${bx.toFixed(1)}" y1="${by.toFixed(1)}" x2="${cx.toFixed(1)}" y2="${cy.toFixed(1)}" stroke="#000000" stroke-width="1.2" stroke-dasharray="3,2" marker-end="url(#deltaArrow)" />`);
    }
  }

  // 4. Individual constraint curves & vertical limits
  for (const c of res.curves) {
    if (!state.visibleCurves[c.id]) continue;
    const st = CURVE_STYLES[c.id] || { dash: "", width: 1.5, stroke: "#222" };

    if (c.kind === "vertical") {
      const [vx] = dataToPx(wsToDisplay(c.limit_ws), 0, g, view);
      const dashAttr = st.dash ? `stroke-dasharray="${st.dash}"` : "";
      const capAttr = st.cap ? `stroke-linecap="${st.cap}"` : "";
      parts.push(`<line x1="${vx.toFixed(1)}" y1="${PAD.top}" x2="${vx.toFixed(1)}" y2="${PAD.top + g.ph}" stroke="${st.stroke}" stroke-width="${st.width}" ${dashAttr} ${capAttr} />`);
      const ly = c.id === "stall" ? PAD.top + 18 : PAD.top + 36;
      parts.push(`<text x="${(vx - 6).toFixed(1)}" y="${ly}" text-anchor="end" font-family="Consolas, monospace" font-size="10.5" font-weight="700" fill="${st.stroke}" stroke="#ffffff" stroke-width="4" paint-order="stroke">${c.short_label} (${fmtTick(wsToDisplay(c.limit_ws))})</text>`);
      continue;
    }

    if (!c.points || c.points.length < 2) continue;
    const pathPts = [];
    for (const pt of c.points) {
      const yv = yToDisplay(pt.tw, pt.pw);
      if (!Number.isFinite(yv) || yv > view.yMax * 4) continue;
      const [px, py] = dataToPx(wsToDisplay(pt.ws), yv, g, view);
      pathPts.push(`${px.toFixed(1)},${py.toFixed(1)}`);
    }
    if (pathPts.length < 2) continue;

    const dashAttr = st.dash ? `stroke-dasharray="${st.dash}"` : "";
    const capAttr = st.cap ? `stroke-linecap="${st.cap}"` : "";
    parts.push(`<polyline points="${pathPts.join(" ")}" fill="none" stroke="${st.stroke}" stroke-width="${st.width}" ${dashAttr} ${capAttr} />`);

    // Direct inline label along curve
    const idx = Math.min(c.points.length - 1, Math.max(1, Math.floor(c.points.length * (st.labelFrac || 0.5))));
    const lpt = c.points[idx];
    const lyv = yToDisplay(lpt.tw, lpt.pw);
    if (lyv >= view.yMin && lyv <= view.yMax) {
      const [lx, ly] = dataToPx(wsToDisplay(lpt.ws), lyv, g, view);
      parts.push(`<text x="${lx.toFixed(1)}" y="${(ly - 5).toFixed(1)}" text-anchor="middle" font-family="Consolas, monospace" font-size="10.5" font-weight="700" fill="${st.stroke}" stroke="#ffffff" stroke-width="4" paint-order="stroke">${c.short_label}</text>`);
    }
  }

  // 5. Active Design Point Reticle
  const dp = res.active_sizing.design_point;
  const dpXDisp = wsToDisplay(dp.ws);
  const dpYDisp = yToDisplay(dp.tw, dp.pw);
  const [dpx, dpy] = dataToPx(dpXDisp, dpYDisp, g, view);
  const isFeas = res.active_sizing.feasible;

  parts.push(`
    <g id="designPointHandle" style="cursor: grab;">
      <line x1="${dpx.toFixed(1)}" y1="${PAD.top + g.ph}" x2="${dpx.toFixed(1)}" y2="${dpy.toFixed(1)}" stroke="#000000" stroke-width="0.9" stroke-dasharray="2,2" opacity="0.55" />
      <line x1="${PAD.left}" y1="${dpy.toFixed(1)}" x2="${dpx.toFixed(1)}" y2="${dpy.toFixed(1)}" stroke="#000000" stroke-width="0.9" stroke-dasharray="2,2" opacity="0.55" />
      <circle cx="${dpx.toFixed(1)}" cy="${dpy.toFixed(1)}" r="10" fill="transparent" />
      <circle cx="${dpx.toFixed(1)}" cy="${dpy.toFixed(1)}" r="6.5" fill="#ffffff" stroke="#000000" stroke-width="2" ${isFeas ? "" : 'stroke-dasharray="2,2"'} />
      <circle cx="${dpx.toFixed(1)}" cy="${dpy.toFixed(1)}" r="2.4" fill="#000000" />
    </g>
  `);

  // Callout tag for design point
  const tagW = 166;
  const tagH = 34;
  const tagX = dpx + 14 + tagW > PAD.left + g.pw ? dpx - tagW - 14 : dpx + 14;
  const tagY = Math.max(PAD.top + 8, Math.min(dpy - 18, PAD.top + g.ph - tagH - 8));
  const tagTitle = dp.label === "custom" ? "手动设计点" : "自动最优点";
  parts.push(`
    <g pointer-events="none">
      <rect x="${tagX.toFixed(1)}" y="${tagY.toFixed(1)}" width="${tagW}" height="${tagH}" fill="#ffffff" stroke="#000000" stroke-width="1.2" />
      <text x="${(tagX + 7).toFixed(1)}" y="${(tagY + 13).toFixed(1)}" font-size="10" font-weight="700" fill="#000000">${tagTitle} · ${isFeas ? "可行" : "超限"}</text>
      <text x="${(tagX + 7).toFixed(1)}" y="${(tagY + 27).toFixed(1)}" font-family="Consolas, monospace" font-size="10.5" fill="#222222">W/S=${fmtTick(dpXDisp)}  Y=${fmtTick(dpYDisp)}</text>
    </g>
  `);

  // Crosshair placeholder (updated dynamically on pointermove)
  parts.push(`
    <g id="crosshairGroup" visibility="hidden" pointer-events="none">
      <line id="chV" x1="0" y1="${PAD.top}" x2="0" y2="${PAD.top + g.ph}" stroke="#666666" stroke-width="0.8" stroke-dasharray="3,3" />
      <line id="chH" x1="${PAD.left}" y1="0" x2="${PAD.left + g.pw}" y2="0" stroke="#666666" stroke-width="0.8" stroke-dasharray="3,3" />
    </g>
  `);

  parts.push(`</g>`); // end clip-path

  // Scientific 4-sided frame + inward ticks + axis labels
  parts.push(`<rect x="${PAD.left}" y="${PAD.top}" width="${g.pw}" height="${g.ph}" fill="none" stroke="#000000" stroke-width="1.25" />`);

  for (const xt of xTicks) {
    const [px] = dataToPx(xt, 0, g, view);
    parts.push(`<line x1="${px.toFixed(1)}" y1="${PAD.top + g.ph}" x2="${px.toFixed(1)}" y2="${PAD.top + g.ph - 5}" stroke="#000000" stroke-width="1" />`);
    parts.push(`<text x="${px.toFixed(1)}" y="${PAD.top + g.ph + 16}" text-anchor="middle" font-family="Consolas, monospace" font-size="11" fill="#111111">${fmtTick(xt)}</text>`);
  }
  for (const yt of yTicks) {
    const [, py] = dataToPx(0, yt, g, view);
    parts.push(`<line x1="${PAD.left}" y1="${py.toFixed(1)}" x2="${PAD.left + 5}" y2="${py.toFixed(1)}" stroke="#000000" stroke-width="1" />`);
    parts.push(`<text x="${PAD.left - 8}" y="${(py + 4).toFixed(1)}" text-anchor="end" font-family="Consolas, monospace" font-size="11" fill="#111111">${fmtTick(yt)}</text>`);
  }

  parts.push(`<text x="${(PAD.left + g.pw / 2).toFixed(1)}" y="${g.H - 10}" text-anchor="middle" font-size="12" font-weight="600" fill="#000000">翼载荷 Wing Loading W/S (${wsUnitLabel()})</text>`);
  parts.push(`<text x="16" y="${(PAD.top + g.ph / 2).toFixed(1)}" transform="rotate(-90 16 ${(PAD.top + g.ph / 2).toFixed(1)})" text-anchor="middle" font-size="12" font-weight="600" fill="#000000">${yAxisLabel()}</text>`);

  svg.innerHTML = parts.join("\n");
}

function computeVisibleEnvelope(res) {
  const activeCurves = res.curves.filter((c) => c.kind === "curve" && state.visibleCurves[c.id] && c.points?.length);
  if (activeCurves.length === 0) return [];
  let maxWS = res.ws_domain_max;
  for (const c of res.curves) {
    if (c.kind === "vertical" && state.visibleCurves[c.id]) {
      maxWS = Math.min(maxWS, c.limit_ws);
    }
  }
  const n = activeCurves[0].points.length;
  const out = [];
  for (let i = 0; i < n; i++) {
    const ws = activeCurves[0].points[i].ws;
    if (ws > maxWS) break;
    let tw = 0, pw = 0;
    for (const c of activeCurves) {
      if (c.points[i].tw > tw) tw = c.points[i].tw;
      if (c.points[i].pw > pw) pw = c.points[i].pw;
    }
    out.push({ ws, tw, pw });
  }
  return out;
}

// =========================================================================
// Right Dock & Toggle Bar Rendering
// =========================================================================
function renderRightDock() {
  const res = state.result;
  const diagBox = $("diagBox");
  if (!res) return;

  if (res.diagnostics && res.diagnostics.length > 0) {
    diagBox.classList.remove("hidden");
    diagBox.innerHTML = res.diagnostics.map((d) => `
      <div class="diag-item">
        <span class="diag-tag ${d.level}">${d.level === "error" ? "错误" : "提示"}</span>
        <span>${d.message}</span>
      </div>
    `).join("");
  } else {
    diagBox.classList.add("hidden");
  }

  const badge = $("chartStatusBadge");
  if (!res.ok) {
    badge.textContent = "求解失败";
    badge.classList.add("infeasible");
    return;
  }

  const sz = res.active_sizing;
  const wt = res.weights;
  badge.textContent = sz.feasible ? "可行域已闭合" : "设计点超限";
  badge.classList.toggle("infeasible", !sz.feasible);
  $("pointModeTag").textContent = sz.design_point.label === "custom" ? "手动选点" : "自动最优点";

  const isImp = state.unitSystem === "imperial";
  $("kpi_w0").textContent = isImp ? `${(wt.w0_kg * KG_TO_LB).toFixed(0)} lb` : `${wt.w0_kg.toFixed(0)} kg`;
  $("kpi_w0_sub").textContent = `We ${(wt.we_frac * 100).toFixed(1)}% · Wf ${(wt.wf_frac * 100).toFixed(1)}%`;

  if (res.is_propeller) {
    $("kpi_prop_label").textContent = "海平面所需功率 PSL";
    $("kpi_prop").textContent = isImp ? `${sz.power_sl_hp.toFixed(0)} hp` : `${sz.power_sl_kw.toFixed(1)} kW`;
    $("kpi_prop_sub").textContent = isImp
      ? `${sz.power_sl_kw.toFixed(1)} kW · P/W ${sz.design_point.pw.toFixed(2)} W/N`
      : `${sz.power_sl_hp.toFixed(0)} hp · W/P ${sz.power_loading_kg_kw.toFixed(2)} kg/kW`;
  } else {
    $("kpi_prop_label").textContent = "海平面所需推力 TSL";
    $("kpi_prop").textContent = isImp
      ? `${(sz.thrust_sl_n * N_TO_LBF).toFixed(0)} lbf`
      : `${(sz.thrust_sl_n / 1000).toFixed(2)} kN`;
    $("kpi_prop_sub").textContent = `T/W = ${sz.design_point.tw.toFixed(4)}`;
  }

  $("kpi_s").textContent = isImp ? `${(sz.wing_area_m2 * 10.7639).toFixed(1)} ft²` : `${sz.wing_area_m2.toFixed(2)} m²`;
  $("kpi_ws_sub").textContent = `W/S = ${fmtTick(wsToDisplay(sz.design_point.ws))} ${wsUnitLabel()}`;

  $("kpi_b").textContent = isImp ? `${(sz.wingspan_m * M_TO_FT).toFixed(1)} ft` : `${sz.wingspan_m.toFixed(2)} m`;
  $("kpi_c_sub").textContent = `平均弦长 c̄ = ${isImp ? (sz.mean_chord_m * M_TO_FT).toFixed(2) + " ft" : sz.mean_chord_m.toFixed(2) + " m"}`;

  // Weight breakdown
  $("weightBreakdown").innerHTML = [
    ["结构空重 We", `${wt.we_kg.toFixed(1)} kg (${(wt.we_frac * 100).toFixed(1)}%)`],
    ["任务燃油 Wf", `${wt.wf_kg.toFixed(1)} kg (${(wt.wf_frac * 100).toFixed(1)}%)`],
    ["最大升阻比 (L/D)max", `${wt.ld_max.toFixed(2)} (巡航 ${wt.ld_cruise.toFixed(2)})`],
    ["诱导阻力因子 k", `${res.induced_k.toFixed(4)} (e = ${res.effective_oswald_e.toFixed(3)})`],
    ["巡航大气 ρ / σ", `${res.cruise_atmo.density_kg_m3.toFixed(4)} kg/m³ / ${res.cruise_atmo.sigma.toFixed(3)}`],
    ["重量迭代收敛", `${wt.iterations} 次 (A=${wt.reg_a.toFixed(3)}, C=${wt.reg_c.toFixed(2)})`],
  ].map(([k, v]) => `<div class="kv-row"><span>${k}</span><span>${v}</span></div>`).join("");

  // Constraint margins
  $("marginTableBody").innerHTML = sz.margins.map((m) => {
    let reqStr = "", marStr = "";
    if (m.kind === "vertical") {
      reqStr = `≤${fmtTick(wsToDisplay(m.limit_ws))}`;
      const d = wsToDisplay(m.margin_ws);
      marStr = `${d >= 0 ? "+" : ""}${fmtTick(d)}`;
    } else if (state.yAxisMode === "tw") {
      reqStr = `≥${m.required_tw.toFixed(3)}`;
      marStr = `${m.margin_tw >= 0 ? "+" : ""}${m.margin_tw.toFixed(3)}`;
    } else {
      const reqY = yToDisplay(m.required_tw, m.required_pw);
      const actY = yToDisplay(sz.design_point.tw, sz.design_point.pw);
      const diff = state.yAxisMode === "wp" ? (reqY - actY) : (actY - reqY);
      reqStr = `${state.yAxisMode === "wp" ? "≤" : "≥"}${fmtTick(reqY)}`;
      marStr = `${diff >= 0 ? "+" : ""}${fmtTick(diff)}`;
    }
    const cls = !m.satisfied ? "margin-fail" : m.governing ? "margin-gov" : "";
    const statusTxt = !m.satisfied ? "超限" : m.governing ? "主导" : "通过";
    return `<tr class="${cls}"><td>${m.short_label} ${m.name.replace("约束", "")}</td><td class="num">${reqStr}</td><td class="num">${marStr}</td><td class="num">${statusTxt}</td></tr>`;
  }).join("");

  // Baseline delta
  const bCard = $("baselineDeltaCard");
  if (state.baseline && state.baseline.ok) {
    bCard.classList.remove("hidden");
    const dw0 = wt.w0_kg - state.baseline.weights.w0_kg;
    const ds = sz.wing_area_m2 - state.baseline.active_sizing.wing_area_m2;
    const dp = sz.power_sl_kw - state.baseline.active_sizing.power_sl_kw;
    const dt = (sz.thrust_sl_n - state.baseline.active_sizing.thrust_sl_n) / 1000;
    $("baselineDeltaBody").innerHTML = [
      ["Δ 最大起飞重量 W0", `${dw0 >= 0 ? "+" : ""}${dw0.toFixed(1)} kg`],
      ["Δ 机翼面积 S", `${ds >= 0 ? "+" : ""}${ds.toFixed(2)} m²`],
      res.is_propeller
        ? ["Δ 所需功率 PSL", `${dp >= 0 ? "+" : ""}${dp.toFixed(1)} kW`]
        : ["Δ 所需推力 TSL", `${dt >= 0 ? "+" : ""}${dt.toFixed(2)} kN`],
    ].map(([k, v]) => `<div class="kv-row"><span>${k}</span><span>${v}</span></div>`).join("");
  } else {
    bCard.classList.add("hidden");
  }

  // Reference aircraft comparison
  const rCard = $("refCompareCard");
  if (state.activePreset) {
    const p = state.activePreset;
    rCard.classList.remove("hidden");
    const rows = [
      ["参考机型", p.title],
      ["公布 MTOW", `${p.ref_mtow_kg.toFixed(0)} kg (误差 ${((wt.w0_kg - p.ref_mtow_kg) / p.ref_mtow_kg * 100).toFixed(1)}%)`],
      ["公布机翼面积 S", `${p.ref_wing_m2.toFixed(2)} m²`],
      ["公布翼载 W/S", `${p.ref_ws_nm2.toFixed(1)} N/m²`],
    ];
    if (p.ref_power_kw > 0) rows.push(["公布装机功率", `${p.ref_power_kw.toFixed(1)} kW`]);
    if (p.ref_thrust_kn > 0) rows.push(["公布海平面推力", `${p.ref_thrust_kn.toFixed(2)} kN`]);
    $("refCompareBody").innerHTML = rows.map(([k, v]) => `<div class="kv-row"><span>${k}</span><span>${v}</span></div>`).join("");
  } else {
    rCard.classList.add("hidden");
  }
}

function renderToggleBar() {
  const res = state.result;
  if (!res || !res.curves) return;
  const bar = $("curveToggleBar");
  bar.innerHTML = res.curves.map((c) => {
    const st = CURVE_STYLES[c.id] || { dash: "", width: 1.5, stroke: "#111" };
    const on = state.visibleCurves[c.id] !== false;
    const dashAttr = st.dash ? `stroke-dasharray="${st.dash}"` : "";
    return `
      <button class="curve-pill ${on ? "" : "off"}" data-cid="${c.id}">
        <svg class="pill-swatch" viewBox="0 0 22 8">
          <line x1="0" y1="4" x2="22" y2="4" stroke="${st.stroke}" stroke-width="${st.width}" ${dashAttr} />
        </svg>
        <span>${c.short_label} ${c.name.replace("约束", "")}</span>
      </button>
    `;
  }).join("");

  bar.querySelectorAll(".curve-pill").forEach((btn) => {
    btn.addEventListener("click", () => {
      const id = btn.dataset.cid;
      state.visibleCurves[id] = !state.visibleCurves[id];
      renderToggleBar();
      renderChart();
    });
  });
}

function renderAll() {
  renderChart();
  renderRightDock();
  renderToggleBar();
}

// =========================================================================
// Chart Pointer Interactions (Crosshair, Drag Point, Pan, Wheel Zoom)
// =========================================================================
function setupChartInteractions() {
  const svg = $("matchingChart");

  function getLocalPx(e) {
    const rect = svg.getBoundingClientRect();
    return [e.clientX - rect.left, e.clientY - rect.top];
  }

  function applyCustomPointAtPx(px, py, snapShift) {
    const res = state.result;
    if (!res || !res.ok || !state.view) return;
    const g = getPlotGeom();
    let [xDisp, yDisp] = pxToData(px, py, g, state.view);
    xDisp = Math.max(wsToDisplay(res.ws_domain_min), Math.min(wsToDisplay(res.ws_domain_max), xDisp));
    yDisp = Math.max(state.view.yMin + 1e-4, Math.min(state.view.yMax, yDisp));

    const wsSI = wsFromDisplay(xDisp);
    let { tw, pw } = yFromDisplay(yDisp);

    if (snapShift && res.envelope?.length) {
      // Snap to nearest point on feasible envelope
      let best = res.envelope[0];
      let bestDist = Infinity;
      for (const pt of res.envelope) {
        const d = Math.abs(pt.ws - wsSI);
        if (d < bestDist) {
          bestDist = d;
          best = pt;
        }
      }
      state.input.custom_point = { ws: best.ws, tw: best.tw, pw: best.pw, label: "custom" };
    } else {
      state.input.custom_point = { ws: wsSI, tw, pw, label: "custom" };
    }
    scheduleSolve();
  }

  svg.addEventListener("pointerdown", (e) => {
    if (!state.result?.ok || !state.view) return;
    const [px, py] = getLocalPx(e);
    const g = getPlotGeom();
    if (px < PAD.left || px > PAD.left + g.pw || py < PAD.top || py > PAD.top + g.ph) return;

    const dp = state.result.active_sizing.design_point;
    const [dpx, dpy] = dataToPx(wsToDisplay(dp.ws), yToDisplay(dp.tw, dp.pw), g, state.view);

    // Drag design point if clicking near reticle or holding Alt, or left-click directly
    if (e.button === 1 || (e.button === 0 && e.ctrlKey)) {
      state.panning = true;
      state.panStart = { px, py, view: { ...state.view } };
      svg.setPointerCapture(e.pointerId);
    } else if (e.button === 0) {
      if (Math.hypot(px - dpx, py - dpy) <= 18) {
        state.draggingPoint = true;
        svg.setPointerCapture(e.pointerId);
      } else {
        applyCustomPointAtPx(px, py, e.shiftKey);
        state.draggingPoint = true;
        svg.setPointerCapture(e.pointerId);
      }
    }
  });

  svg.addEventListener("pointermove", (e) => {
    if (!state.result?.ok || !state.view) return;
    const [px, py] = getLocalPx(e);
    const g = getPlotGeom();

    if (state.panning && state.panStart) {
      const dx = ((px - state.panStart.px) / g.pw) * (state.panStart.view.xMax - state.panStart.view.xMin);
      const dy = ((py - state.panStart.py) / g.ph) * (state.panStart.view.yMax - state.panStart.view.yMin);
      state.view = {
        xMin: Math.max(0, state.panStart.view.xMin - dx),
        xMax: Math.max(10, state.panStart.view.xMax - dx),
        yMin: Math.max(0, state.panStart.view.yMin + dy),
        yMax: Math.max(0.05, state.panStart.view.yMax + dy),
      };
      renderChart();
      return;
    }

    if (state.draggingPoint) {
      applyCustomPointAtPx(px, py, e.shiftKey);
    }

    const ch = $("crosshairGroup");
    if (ch && px >= PAD.left && px <= PAD.left + g.pw && py >= PAD.top && py <= PAD.top + g.ph) {
      ch.setAttribute("visibility", "visible");
      $("chV").setAttribute("x1", px.toFixed(1));
      $("chV").setAttribute("x2", px.toFixed(1));
      $("chH").setAttribute("y1", py.toFixed(1));
      $("chH").setAttribute("y2", py.toFixed(1));
      const [xd, yd] = pxToData(px, py, g, state.view);
      $("cursorReadout").textContent = `W/S = ${fmtTick(xd)} ${wsUnitLabel()}   |   Y = ${fmtTick(yd)} ${yAxisUnitShort()}`;
    } else if (ch) {
      ch.setAttribute("visibility", "hidden");
    }
  });

  svg.addEventListener("pointerup", (e) => {
    state.draggingPoint = false;
    state.panning = false;
    state.panStart = null;
    if (svg.hasPointerCapture(e.pointerId)) svg.releasePointerCapture(e.pointerId);
  });

  svg.addEventListener("wheel", (e) => {
    if (!state.view) return;
    e.preventDefault();
    const [px, py] = getLocalPx(e);
    const g = getPlotGeom();
    const [cx, cy] = pxToData(px, py, g, state.view);
    const factor = e.deltaY > 0 ? 1.14 : 0.88;
    const nxMin = Math.max(0, cx - (cx - state.view.xMin) * factor);
    const nxMax = Math.max(nxMin + 20, cx + (state.view.xMax - cx) * factor);
    const nyMin = Math.max(0, cy - (cy - state.view.yMin) * factor);
    const nyMax = Math.max(nyMin + 0.05, cy + (state.view.yMax - cy) * factor);
    state.view = { xMin: nxMin, xMax: nxMax, yMin: nyMin, yMax: nyMax };
    renderChart();
  }, { passive: false });

  svg.addEventListener("dblclick", () => {
    if (state.defaultView) {
      state.view = { ...state.defaultView };
      renderChart();
    }
  });

  window.addEventListener("resize", () => renderChart());
}

// =========================================================================
// Exports & Persistence
// =========================================================================
async function saveExportToDisk(filename, content, isBase64 = false) {
  const resp = await fetch("/api/save-file", {
    method: "POST",
    headers: { "Content-Type": "application/json" },
    body: JSON.stringify({ filename, content, is_base64: isBase64 }),
  });
  const data = await resp.json();
  if (data.ok) showToast(data.msg);
  else showToast("保存失败: " + (data.error || "未知错误"));
}

function buildStandaloneSVGString() {
  const svg = $("matchingChart");
  const clone = svg.cloneNode(true);
  const ch = clone.querySelector("#crosshairGroup");
  if (ch) ch.remove();
  clone.setAttribute("xmlns", "http://www.w3.org/2000/svg");
  return `<?xml version="1.0" encoding="UTF-8"?>\n` + new XMLSerializer().serializeToString(clone);
}

async function handleExport(kind) {
  const base = (state.input?.name || "aircraft").replace(/[^\w\u4e00-\u9fa5-]+/g, "_");
  if (kind === "svg") {
    const svgStr = buildStandaloneSVGString();
    await saveExportToDisk(`${base}_constraint.svg`, svgStr, false);
  } else if (kind === "png") {
    const svgStr = buildStandaloneSVGString();
    const g = getPlotGeom();
    const scale = 3; // 300 DPI equivalent
    const img = new Image();
    const blob = new Blob([svgStr], { type: "image/svg+xml;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    img.onload = async () => {
      const canvas = document.createElement("canvas");
      canvas.width = Math.round(g.W * scale);
      canvas.height = Math.round(g.H * scale);
      const ctx = canvas.getContext("2d");
      ctx.fillStyle = "#ffffff";
      ctx.fillRect(0, 0, canvas.width, canvas.height);
      ctx.scale(scale, scale);
      ctx.drawImage(img, 0, 0);
      URL.revokeObjectURL(url);
      const dataUrl = canvas.toDataURL("image/png");
      const b64 = dataUrl.split(",")[1];
      await saveExportToDisk(`${base}_constraint_300dpi.png`, b64, true);
    };
    img.src = url;
  } else if (kind === "csv") {
    const resp = await fetch("/api/export/csv", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(state.input),
    });
    const text = await resp.text();
    await saveExportToDisk(`${base}_curves.csv`, text, false);
  } else if (kind === "report") {
    const resp = await fetch("/api/export/report", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(state.input),
    });
    const text = await resp.text();
    await saveExportToDisk(`${base}_计算说明书.md`, text, false);
  }
}

// =========================================================================
// Initialization
// =========================================================================
function selectPresetById(id) {
  const p = state.presets.find((x) => x.id === id) || state.presets[0];
  if (!p) return;
  state.activePreset = p;
  state.input = JSON.parse(JSON.stringify(p.input));
  state.input.custom_point = null;
  state.yAxisMode = p.input.engine === "turbofan" ? "tw" : "pw";
  document.querySelectorAll("[data-yaxis]").forEach((b) => {
    b.classList.toggle("active", b.dataset.yaxis === state.yAxisMode);
  });
  syncFormFromState();
  solveNow(true);
}

async function boot() {
  const resp = await fetch("/api/presets");
  const data = await resp.json();
  state.presets = data.presets || [];

  const sel = $("presetSelect");
  sel.innerHTML = state.presets.map((p) => `<option value="${p.id}">${p.title}</option>`).join("");
  sel.addEventListener("change", () => selectPresetById(sel.value));

  // Unit switch
  document.querySelectorAll("[data-unit]").forEach((btn) => {
    btn.addEventListener("click", () => {
      readFormToState();
      state.unitSystem = btn.dataset.unit;
      document.querySelectorAll("[data-unit]").forEach((b) => b.classList.toggle("active", b === btn));
      syncFormFromState();
      computeDefaultView();
      state.view = { ...state.defaultView };
      renderAll();
    });
  });

  // Y-axis switch
  document.querySelectorAll("[data-yaxis]").forEach((btn) => {
    btn.addEventListener("click", () => {
      state.yAxisMode = btn.dataset.yaxis;
      document.querySelectorAll("[data-yaxis]").forEach((b) => b.classList.toggle("active", b === btn));
      computeDefaultView();
      state.view = { ...state.defaultView };
      renderAll();
    });
  });

  // Form inputs
  const onFieldChange = () => {
    readFormToState();
    state.activePreset = null;
    syncFormFromState();
    scheduleSolve();
  };
  document.querySelectorAll(".dock-left input, .dock-left select").forEach((el) => {
    el.addEventListener("change", onFieldChange);
    if (el.type === "number") el.addEventListener("input", () => { readFormToState(); scheduleSolve(); });
  });

  $("btnRecalc").addEventListener("click", () => { readFormToState(); solveNow(false); });
  $("btnResetPoint").addEventListener("click", () => {
    if (!state.input) return;
    state.input.custom_point = null;
    solveNow(false);
  });
  $("btnResetZoom").addEventListener("click", () => {
    computeDefaultView();
    state.view = { ...state.defaultView };
    renderChart();
  });

  // Baseline pin
  $("btnPinBaseline").addEventListener("click", () => {
    const btn = $("btnPinBaseline");
    if (state.baseline) {
      state.baseline = null;
      btn.classList.remove("btn-active");
      btn.textContent = "固定基线";
      showToast("已清除对比基线");
    } else if (state.result?.ok) {
      state.baseline = JSON.parse(JSON.stringify(state.result));
      btn.classList.add("btn-active");
      btn.textContent = "清除基线";
      showToast("已固定当前包络线作为对比基线，调整参数即可查看差值");
    }
    renderAll();
  });

  // Save/Load JSON
  $("btnSaveJson").addEventListener("click", async () => {
    readFormToState();
    const base = (state.input.name || "project").replace(/[^\w\u4e00-\u9fa5-]+/g, "_");
    await saveExportToDisk(`${base}_project.json`, JSON.stringify(state.input, null, 2), false);
  });
  $("btnLoadJson").addEventListener("click", () => $("fileLoadJson").click());
  $("fileLoadJson").addEventListener("change", async (e) => {
    const file = e.target.files?.[0];
    if (!file) return;
    try {
      const obj = JSON.parse(await file.text());
      state.input = obj;
      state.activePreset = null;
      syncFormFromState();
      await solveNow(true);
      showToast(`已导入工程：${file.name}`);
    } catch (err) {
      showToast("工程文件解析失败: " + err.message);
    }
    e.target.value = "";
  });

  // Export dropdown
  const menu = $("exportMenu");
  $("btnExportMenu").addEventListener("click", (e) => {
    e.stopPropagation();
    menu.classList.toggle("hidden");
  });
  document.addEventListener("click", () => menu.classList.add("hidden"));
  menu.querySelectorAll("button[data-export]").forEach((b) => {
    b.addEventListener("click", () => {
      menu.classList.add("hidden");
      handleExport(b.dataset.export);
    });
  });

  setupChartInteractions();
  if (state.presets.length > 0) selectPresetById(state.presets[0].id);
}

boot();
