// RadLog no Android: a tela (Agora, Alertas, Ajustes e a primeira vez).
// O motor é o mesmo do desktop (Go): RadLogNative.call chama os métodos do
// App e as respostas voltam por __rl.done; os eventos (leitura nova, nuvem)
// chegam por __rl.event. Fora do Android (navegador, para conferir o
// visual) a página usa dados de exemplo.
"use strict";

const $ = (id) => document.getElementById(id);
const esc = (s) => String(s == null ? "" : s).replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c]));

// ---------------- ponte com o Android ----------------
const native = window.RadLogNative || null;
const waits = new Map();
let seq = 0;
const evHandlers = {};
window.__rl = {
  done(id, res) {
    const w = waits.get(id);
    if (!w) return;
    waits.delete(id);
    if (res && res.e) w.reject(new Error(res.e)); else w.resolve(res ? res.r : null);
  },
  event(name, data) { (evHandlers[name] || []).forEach((f) => { try { f(data); } catch (e) { console.error(e); } }); },
  back() { if (!$("sheet").hidden) closeSheet(); else if (viewBack()) return; else if (state.tab !== "agora") go("agora"); else nat("exit"); },
};
const on = (name, f) => (evHandlers[name] = evHandlers[name] || []).push(f);
function call(method, ...args) {
  if (!native) return mock.call(method, args);
  return new Promise((resolve, reject) => {
    const id = "c" + ++seq;
    waits.set(id, { resolve, reject });
    native.call(id, method, JSON.stringify(args));
  });
}
function nat(name, arg) {
  if (!native) return mock.native(name, arg);
  return new Promise((resolve, reject) => {
    const id = "n" + ++seq;
    waits.set(id, { resolve, reject });
    native.native(id, name, arg == null ? "" : String(arg));
  });
}

// ---------------- números e textos ----------------
let lang = "pt";
const nfs = {};
const nf = (d) => (nfs[lang + d] = nfs[lang + d] || new Intl.NumberFormat(lang === "en" ? "en-US" : "pt-BR", { minimumFractionDigits: d, maximumFractionDigits: d }));
const fmt = (v, d) => (v == null || !isFinite(v) ? "—" : nf(d).format(v));
const usvDigits = (v) => (v < 1 ? 3 : v < 10 ? 2 : 1); // o mesmo do desktop
const usv = (v) => fmt(v, usvDigits(v));
const pad = (n) => String(n).padStart(2, "0");
const hhmm = (ms) => { const t = new Date(ms); return pad(t.getHours()) + ":" + pad(t.getMinutes()); };
const ddmm = (ms) => { const t = new Date(ms); return pad(t.getDate()) + "/" + pad(t.getMonth() + 1); };
const sameDay = (a, b) => new Date(a).toDateString() === new Date(b).toDateString();
const when = (ms) => (sameDay(ms, Date.now()) ? hhmm(ms) : ddmm(ms) + " " + hhmm(ms));
function T(s, ...a) {
  let out = lang === "en" && window.I18N_EN && I18N_EN[s] ? I18N_EN[s] : s;
  a.forEach((x, i) => { out = out.split("{" + i + "}").join(x); });
  return out;
}

// ---------------- desenho ----------------
const ARCS = "M34.07 40.11A19 19 0 0 1 13.93 40.11M5.01 24.66A19 19 0 0 1 15.08 7.22M32.92 7.22A19 19 0 0 1 42.99 24.66";
const SH = {
  seguro: '<circle cx="8" cy="8" r="6.5"/>',
  atencao: '<path d="M8 1.2 15.2 14.4H.8Z"/>',
  alarme: '<path d="M8 .6 15.4 8 8 15.4.6 8Z"/>',
  perigo: '<path d="M5 .8h6L15.2 5v6L11 15.2H5L.8 11V5Z"/>',
};
const COL = { seguro: "#6EE7A0", atencao: "#F5B84A", alarme: "#F28C38", perigo: "#F0656A", off: "#5D666E" };
const LBL = () => ({ seguro: T("Seguro"), atencao: T("Atenção"), alarme: T("Alarme"), perigo: T("Perigo") });
const AWAY = '<svg viewBox="0 0 16 16" fill="none" stroke="#B79CFF" stroke-width="1.5"><path d="M2.5 8.2 8 3.2l5.5 5"/><path d="M4.5 7v6h7V7"/><path d="M11 1.8l3.2 3.2"/></svg>';
const RCICO = '<svg viewBox="0 0 28 28" fill="none" stroke="#F472B6" stroke-width="1.6"><rect x="7" y="3" width="14" height="22" rx="3"/><circle cx="14" cy="10" r="3"/><path d="M10 18h8M10 21h5"/></svg>';

// botão de escolha (6 h | 24 h…): o marcado também é dito ao leitor de tela
const pick = (attr, on, label) => `<button ${attr} class="${on ? "on" : ""}" aria-pressed="${!!on}">${esc(label)}</button>`;
// "?" que abre a explicação numa folha, em vez de deixar o texto na tela
const ask = (id, t) => `<button class="ask" id="${id}"><i aria-hidden="true">?</i>${esc(t)}</button>`;
const askSheet = (t, ps) => sheet(`<h3>${esc(t)}</h3>${ps.map((p) => `<p>${esc(p)}</p>`).join("")}<button class="btn pri" onclick="closeSheet()">${esc(T("Entendi"))}</button>`);

// ---------------- estado ----------------
const state = {
  tab: "agora", paired: false, rc: null, chart: null, span: "6h", events: [], cloud: null, settings: null,
  where: null, alarm: { sev: null, quiet: false }, perms: null, scan: null, scanning: false, scanErr: "", pick: "",
  info: null, err: "",
};

function lvOf(rc) {
  if (!rc || rc.state !== "conectado") return rc && (rc.off || rc.state === "off") ? "off" : "off";
  return rc.alertLevel || "seguro";
}
const isOff = (rc) => !!rc && (rc.off || rc.state === "off");
const todayDose = (rc) => (rc ? (rc.todayDevOK ? rc.todayDev : rc.today) : 0);

function toast(msg, btn, fn) {
  const t = $("toast");
  t.textContent = msg;
  if (btn) {
    const b = document.createElement("button");
    b.textContent = btn;
    b.onclick = () => { t.hidden = true; fn(); };
    t.appendChild(b);
  }
  t.hidden = false;
  clearTimeout(toast.t);
  toast.t = setTimeout(() => (t.hidden = true), btn ? 6000 : 3500);
}
const errText = (e) => (e && e.message) || String(e);

// ---------------- cabeçalho, faixa e navegação ----------------
// 3.2.0: o topo diz em que aba você está (o logo fica só no Agora); a pílula
// leva a bateria do RC102, que saiu do pé do Agora; em Ajustes ela some
const TITLES = () => ({ agora: "RadLog", rc102: "Radiacode 102", alertas: T("Alertas"), ajustes: T("Ajustes") });
// 3.5.0: nas telas de dentro (Espectro, Medir, detalhe do alerta…) o topo leva
// a seta de voltar e o nome da tela, no lugar de dois títulos empilhados
function view() {
  if (!state.paired) return null;
  if (state.tab === "alertas" && state.alertView && ad.ev) {
    const lv = lvlOf(ad.ev);
    return { html: `${ad.ev.fp ? shHollow(lv) : `<svg viewBox="0 0 16 16" fill="${COL[lv]}" aria-hidden="true">${SH[lv]}</svg>`}${esc(LBL()[lv])} · ${ad.ev.device === "radiacode" ? "RC102" : "GMC-800"}`, back: adClose };
  }
  if (state.tab !== "rc102") return null;
  switch (state.rcView) {
    case "espectro": { const s = sp.mode === "acc" ? sp.acc : sp.cur; return { html: esc(T("Espectro")), back: spClose, pill: s ? T("juntando há {0}", spDur(s.seconds)) : "" }; }
    case "sgram": return { html: esc(T("Espectrograma")), back: () => { state.rcView = ""; render(); } };
    case "medir": return { html: esc(T("Medir objeto")), back: mdClose };
    case "busca": return { html: esc(T("Buscar fonte")), back: bsClose };
    case "trilha": return { html: esc(T("Trilha")), back: tkClose, rec: !!tk.cur };
    case "trilhaDet": if (tk.det) { const s = tk.det.sum; return { html: `${esc(tkDay(s.start))} · ${esc(tkDur(Math.max(1, tkEnd(s) - s.start)))}`, back: tkDetClose, info: tkKm(s.dist) }; }
  }
  return null;
}
function viewBack() { const v = view(); if (v) v.back(); return !!v; }
$("tBack").onclick = viewBack;

function renderConn() {
  const rc = state.rc, el = $("conn"), v = view();
  const tab = state.paired ? state.tab : "agora";
  const ttl = v ? v.html : esc(TITLES()[tab] || "RadLog");
  if ($("ttl").dataset.h !== ttl) { $("ttl").dataset.h = ttl; $("ttl").innerHTML = ttl; }
  $("tBack").hidden = !v;
  $("tBack").setAttribute("aria-label", T("Voltar"));
  $("lg").style.display = tab === "agora" ? "" : "none";
  el.hidden = tab === "ajustes";
  if (v && (v.rec || v.info)) { // Trilha: gravando, ou a distância da trilha aberta
    el.className = "conn " + (v.rec ? "err" : "plain");
    el.lastElementChild.textContent = v.rec ? T("gravando") : v.info;
    return;
  }
  let cls = "", txt = "";
  if (!state.paired) { cls = "off"; txt = T("Radiacode 102"); }
  else if (isOff(rc)) { cls = "off"; txt = T("RC102 com o PC"); }
  else if (rc && rc.state === "conectado") txt = v && v.pill ? v.pill : rc.battery > 0 ? T("RC102 · BT · {0}%", fmt(rc.battery, 0)) : T("RC102 · Bluetooth");
  else if (rc && rc.state === "erro") { cls = "err"; txt = T("RC102 · erro"); }
  else { cls = "wait"; txt = rc && rc.state === "conectando" ? T("Conectando…") : T("Procurando…"); }
  el.className = "conn " + cls;
  el.lastElementChild.textContent = txt;
}

function renderBand() {
  const b = $("band"), a = state.alarm, rc = state.rc;
  // a faixa fica no lugar do cabeçalho (não empurra a tela) e não repete o
  // número, que já está grande logo embaixo (3.2.0)
  if (!a.sev || !rc) { b.hidden = true; $("top").hidden = false; return; }
  $("top").hidden = !view(); // numa tela de dentro o topo fica: é nele que está o voltar
  const perigo = a.sev === "perigo";
  const lim = (rc.limits || {})[perigo ? "danger" : "alarm"];
  b.className = "band " + a.sev;
  b.innerHTML = `<svg viewBox="0 0 16 16" fill="currentColor">${SH[a.sev]}</svg>`
    + `<b>${esc(perigo ? T("Perigo no RC102") : T("Alarme no RC102"))}</b>`
    + `<span class="bm">${esc(T("Afaste-se."))}</span>`
    + `<div class="ba"><button id="bWhat">${esc(T("O que fazer"))}</button><button class="s" id="bSil">${esc(a.quiet ? (perigo ? T("Silenciado") : T("Tocar de novo")) : T("Silenciar"))}</button></div>`;
  b.hidden = false;
  $("bSil").onclick = () => nat("silence");
  $("bWhat").onclick = () => sheet(`<h3>${esc(T("O que fazer"))}</h3><p class="steps">${esc(T("1. Afaste-se de onde subiu."))}<br>${esc(T("2. Longe dali e ainda alto? A fonte está com você."))}${lim ? "<br>" + esc(T("3. Limite: {0} µSv/h.", usv(lim))) : ""}</p><button class="btn pri" onclick="closeSheet()">${esc(T("Entendi"))}</button>`);
}

function go(tab) {
  if (state.rcView && tab !== "rc102") { clearInterval(sp.timer); sp.timer = 0; if (state.rcView === "busca") bsStop(); if (state.rcView === "trilha" || state.rcView === "trilhaDet") tkStop(); state.rcView = ""; }
  if (state.alertView && tab !== "alertas") { clearInterval(ad.timer); ad.timer = 0; state.alertView = ""; }
  if (tab === "alertas" && state.tab === "alertas" && state.alertView) { adClose(); return; }
  state.tab = tab;
  if (tab === "rc102") state.rcUnitAsk = false; // relê a unidade do aparelho (pode ter mudado nele)
  document.querySelectorAll(".nav button").forEach((b) => b.classList.toggle("on", b.dataset.tab === tab));
  render();
  $("main").scrollTop = 0;
  if (tab === "alertas") loadEvents();
  if (tab === "ajustes") loadSettings();
}
document.querySelectorAll(".nav button").forEach((b) => (b.onclick = () => go(b.dataset.tab)));

function sheet(html) {
  const s = $("sheet");
  s.innerHTML = `<div class="scrim" onclick="closeSheet()"></div><div class="sheet"><div class="grab"></div>${html}</div>`;
  s.hidden = false;
}
function closeSheet() { $("sheet").hidden = true; $("sheet").innerHTML = ""; }
window.closeSheet = closeSheet;

function render() {
  renderConn();
  renderBand();
  $("nav").hidden = !state.paired;
  document.body.dataset.lv = state.paired ? lvOf(state.rc) : "off"; // a luz do fundo segue o nível
  const m = $("main");
  if (!state.paired) m.innerHTML = firstRun();
  else if (state.tab === "alertas") m.innerHTML = state.alertView && ad.ev ? alertaDet() : alertas();
  else if (state.tab === "ajustes") m.innerHTML = ajustes();
  else if (state.tab === "rc102") m.innerHTML = state.rcView === "espectro" ? espectro() : state.rcView === "medir" ? medir() : state.rcView === "sgram" ? sgram() : state.rcView === "busca" ? busca() : state.rcView === "trilha" ? trilha() : state.rcView === "trilhaDet" && tk.det ? trilhaDet() : rc102();
  else m.innerHTML = agora();
  bind();
  glassLayout();
}

// ---------------- vidro (3.6.0) ----------------
// Visual de vidro, nasce ligado e desliga em Ajustes › Celular. O desfoque de verdade fica só
// no que flutua (barra de baixo, topo, folha, aviso): nos cartões é só um
// véu claro, porque desfocar cada cartão pesa na WebView e o número grande
// precisa de fundo parado. A faixa do alarme continua cheia, sem vidro.
const glass = { on: true, w: 0 };
try { glass.on = localStorage.getItem("glass") !== "0"; } catch (e) { /* */ }
function glassApply() {
  document.body.classList.toggle("glass", glass.on);
  glass.w = 0;
  glassLayout();
}
// a tela rola por baixo do topo e da barra: o recuo é a altura deles
function glassLayout() {
  if (!glass.on) return;
  const h = (el) => (el.hidden ? 0 : el.offsetHeight), st = document.documentElement.style;
  st.setProperty("--topH", h($("band")) + h($("top")) + "px");
  const n = $("nav");
  if (n.hidden || (n.offsetWidth === glass.w && glass.h === n.offsetHeight)) return;
  glass.w = n.offsetWidth; glass.h = n.offsetHeight;
  glassLens(glass.w, glass.h);
}
// a borda da barra entorta o que passa atrás, como uma lente: um mapa de
// deslocamento do tamanho dela (vermelho = x, verde = y, 128 = parado)
function glassLens(w, h) {
  const c = document.createElement("canvas"); c.width = w; c.height = h;
  const g = c.getContext("2d"), im = g.createImageData(w, h), R0 = h / 2, B = Math.min(18, R0);
  for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
    const cx = Math.max(R0, Math.min(w - R0, x + 0.5)), dx = x + 0.5 - cx, dy = y + 0.5 - R0, d = Math.hypot(dx, dy) || 1;
    const t = Math.max(0, Math.min(1, (d - (R0 - B)) / B)), k = t * t, o = (y * w + x) * 4;
    im.data[o] = 128 - (dx / d) * k * 127; im.data[o + 1] = 128 - (dy / d) * k * 127; im.data[o + 2] = 128; im.data[o + 3] = 255;
  }
  g.putImageData(im, 0, 0);
  let f = $("lensBox");
  if (!f) { f = document.createElement("div"); f.id = "lensBox"; f.setAttribute("aria-hidden", "true"); document.body.appendChild(f); }
  f.innerHTML = `<svg width="0" height="0"><filter id="lens" x="0" y="0" width="${w}" height="${h}" filterUnits="userSpaceOnUse" color-interpolation-filters="sRGB"><feImage href="${c.toDataURL()}" x="0" y="0" width="${w}" height="${h}" result="m"/><feDisplacementMap in="SourceGraphic" in2="m" scale="36" xChannelSelector="R" yChannelSelector="G"/></filter></svg>`;
}
new ResizeObserver(glassLayout).observe($("top"));
new ResizeObserver(glassLayout).observe($("nav"));
new ResizeObserver(glassLayout).observe($("band"));

// ---------------- Agora ----------------
// 3.2.0: o trifólio do PC (a forma do nível no meio) com o número ao lado,
// grande; embaixo a cor e o nome do nível e quantas vezes o fundo de casa
function trefoil(lv) {
  const c = COL[lv] || COL.off;
  const mid = lv === "off" ? `<circle cx="24" cy="24" r="4.4" fill="${c}"/>`
    : `<g transform="translate(18.5 18.5) scale(.6875)" fill="${c}">${SH[lv]}</g>`;
  return `<svg class="tf" viewBox="0 0 48 48" aria-hidden="true"><path d="${ARCS}" fill="none" stroke="${c}" stroke-width="5.5" stroke-linecap="round"/><circle cx="24" cy="24" r="9.4" fill="none" stroke="#2A3136" stroke-width="2.4"/>${mid}</svg>`;
}

function hero(v, lv, sub) {
  const c = COL[lv] || COL.off;
  const lvl = lv === "off"
    ? `<span class="lv" style="color:#8C969E">${esc(sub)}</span>`
    : `<span class="lv" style="color:${c}"><svg viewBox="0 0 16 16" fill="${c}">${SH[lv]}</svg>${esc(LBL()[lv])}${sub ? ` <small>· ${esc(sub)}</small>` : ""}</span>`;
  return `<div class="hero">${trefoil(lv)}<div class="hv"><span class="big" style="color:${lv === "off" ? "#8C969E" : "#E7ECEF"}">${v}</span><span class="unit">µSv/h</span>${lvl}</div></div>`;
}

// série do RC102 no gráfico (µSv/h), com o máximo e quando foi
function rcSeries() {
  const c = state.chart;
  if (!c || !c.rc) return { pts: [], max: null, maxAt: 0 };
  const pts = [];
  let max = null, maxAt = 0;
  c.rc.forEach((v, i) => {
    if (v == null) { pts.push(null); return; }
    pts.push([c.times[i], v]);
    if (max == null || v > max) { max = v; maxAt = c.times[i]; }
  });
  return { pts, max, maxAt };
}

// escala do gráfico do Agora: começa no zero (como no PC) e vai até um pouco
// acima do maior valor; a linha de atenção entra quando não achata a curva
// (até 6× o maior valor). Passou da atenção: entra também a de alarme.
const CH_W = 300, CH_H = 150;
function chScale(vals) {
  const lim = (state.rc && state.rc.limits) || {};
  const max = Math.max(...vals);
  const lines = [];
  if (lim.attn > 0 && lim.attn < max * 6) lines.push(["atencao", lim.attn]);
  if (lim.alarm > 0 && max >= (lim.attn || lim.alarm)) lines.push(["alarme", lim.alarm]);
  let hi = max * 1.15;
  for (const [, v] of lines) hi = Math.max(hi, v * 1.3);
  hi = hi || 0.1;
  return { hi, lines, y: (v) => CH_H - 2 - (Math.max(0, v) / hi) * (CH_H - 8) };
}

function chartSvg() {
  const c = state.chart;
  const W = CH_W, H = CH_H;
  if (!c || !c.times || !c.times.length) return `<div class="empty">${esc(T("Sem minutos gravados ainda."))}</div>`;
  const { pts } = rcSeries();
  const vals = pts.filter(Boolean).map((p) => p[1]);
  if (!vals.length) return `<div class="empty">${esc(T("Sem minutos do RC102 neste período."))}</div>`;
  const sc = chScale(vals), y = sc.y;
  const x0 = c.from, x1 = c.to;
  const x = (t) => ((t - x0) / (x1 - x0)) * W;
  let g = "";
  // grade: topo, meio e zero
  for (const f of [1, 0.5, 0]) g += `<line x1="0" x2="${W}" y1="${y(sc.hi * f).toFixed(1)}" y2="${y(sc.hi * f).toFixed(1)}" stroke="#1E252B"/>`;
  // fora de casa: faixa lilás
  for (const p of state.periods || []) {
    const a = Math.max(p.from, x0), b = Math.min(p.to || Date.now(), x1);
    if (b > a) g += `<rect x="${x(a).toFixed(1)}" y="0" width="${(x(b) - x(a)).toFixed(1)}" height="${H}" fill="#B79CFF" fill-opacity=".08"/>`;
  }
  for (const [k, v] of sc.lines) g += `<line x1="0" x2="${W}" y1="${y(v).toFixed(1)}" y2="${y(v).toFixed(1)}" stroke="${COL[k]}" stroke-dasharray="4 4" opacity=".75"/>`;
  // a área embaixo da linha, pedaço por pedaço (um buraco sem leitura corta)
  let d = "", area = "", run = [];
  const flush = () => {
    if (run.length > 1) area += `M${run[0][0]} ${y(0).toFixed(1)}` + run.map((q) => `L${q[0]} ${q[1]}`).join("") + `L${run[run.length - 1][0]} ${y(0).toFixed(1)}Z`;
    run = [];
  };
  let pen = false;
  for (const p of pts) {
    if (!p) { pen = false; flush(); continue; }
    const px = x(p[0]).toFixed(1), py = y(p[1]).toFixed(1);
    d += (pen ? "L" : "M") + px + " " + py;
    run.push([px, py]);
    pen = true;
  }
  flush();
  g += `<path d="${area}" fill="#F472B6" fill-opacity=".12"/>`;
  g += `<path d="${d}" fill="none" stroke="#F472B6" stroke-width="1.8" stroke-linejoin="round"/>`;
  g += `<g id="chCur" hidden><line id="chLine" y1="0" y2="${H}" stroke="#A3ADB4" stroke-width=".8"/><circle id="chDot" r="3" fill="#F472B6"/></g>`;
  // números do eixo: o topo, a linha de atenção (na cor dela) e o zero
  const lab = (v, top, col) => `<span style="top:${((top / H) * 100).toFixed(1)}%${col ? ";color:" + col : ""}">${usv(v)}</span>`;
  let ylab = lab(sc.hi, y(sc.hi)) + lab(0, y(0));
  for (const [k, v] of sc.lines) if (Math.abs(y(v) - y(sc.hi)) > 15 && Math.abs(y(v) - y(0)) > 15) ylab += lab(v, y(v), COL[k]);
  return `<div class="chPlot"><div class="chY">${ylab}</div><svg id="chSvg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" aria-label="${esc(T("Leitura das últimas horas"))}">${g}</svg></div>`
    + `<div class="ax chX"><span>${hhmm(x0)}</span><span>${hhmm((x0 + x1) / 2)}</span><span>${esc(T("agora"))}</span></div>`;
}

// cor do pico na faixa: a do nível que ele alcançou
function peakCol(v) {
  const lim = (state.rc && state.rc.limits) || {};
  if (v == null) return "";
  if (lim.danger > 0 && v >= lim.danger) return COL.perigo;
  if (lim.alarm > 0 && v >= lim.alarm) return COL.alarme;
  if (lim.attn > 0 && v >= lim.attn) return COL.atencao;
  return "";
}

const ICO_OUT = '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M9 3H3v10h6M7 8h7M11.5 5.5 14 8l-2.5 2.5"/></svg>';
const ICO_IN = '<svg viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round"><path d="M7 3h6v10H7M2 8h7M6.5 5.5 9 8l-2.5 2.5"/></svg>';

// título do gráfico; com o dedo no gráfico, dá lugar à hora e ao valor
const chLabel = () => T("Últimas {0}", state.span === "6h" ? T("6 h") : T("24 h"));
function agora() {
  const rc = state.rc || {};
  const lv = lvOf(rc);
  const off = isOff(rc);
  const live = rc.state === "conectado";
  const val = live ? rc.usvh : rc.lastUSv;
  const bg = rc.stats && rc.stats.bgUSv;
  let sub;
  if (live) sub = bg > 0 ? T("{0}× casa", fmt(val / bg, 1)) : T("ainda sem fundo de casa");
  else if (off) sub = T("O RC102 está com o PC");
  else sub = rc.state === "erro" ? rc.err || T("erro") : rc.state === "conectando" ? T("Conectando ao RC102…") : T("Procurando o Radiacode 102…");
  let h = hero(val > 0 || live ? usv(val || 0) : "—", lv, sub);
  if (!live && rc.lastT) h += `<div class="small" style="margin-top:-6px">${esc(T("última leitura às {0}", when(rc.lastT)))}</div>`;
  const w = state.where;
  if (w && w.open && w.radiacode === "comigo") {
    h += `<div class="away">${AWAY}<button class="since" id="bSince">${esc(T("Fora de casa desde {0}", when(w.since || w.open.from)))}</button>${off ? `<button id="bBack">${esc(T("Voltei"))}</button>` : ""}</div>`; // com o RC102 aqui, o "Voltei" é o botão de baixo
  }
  if (off) {
    h += `<div class="card" style="gap:8px"><b style="font-size:14px">${esc(T("O RC102 está com o PC"))}</b><span class="small">${esc(T("O celular não tenta conectar até você pegar de volta. Nada se perde: o RC102 guarda o histórico e o PC lê quando conectar."))}</span><button class="btn pri" id="bTake">${esc(T("Pegar o RC102"))}</button></div>`;
  }
  let { max, maxAt } = rcSeries();
  // o gráfico tem um valor por minuto (média): o pico ao vivo de um alarme
  // fica maior que ele e o cartão mostrava menos que o número grande (01/12)
  const spanMs = (state.span === "24h" ? 24 : 6) * 3600e3;
  const lp = (state.livePeaks || []).find((x) => Date.now() - x.t < spanMs); // o maior dentro do período
  if (lp && (max == null || lp.v > max)) { max = lp.v; maxAt = lp.t; }
  const today = todayDose(rc);
  const pc = peakCol(max);
  h += `<div class="card stats">`
    + `<div><span class="k">${esc(T("Dose hoje"))}</span><b>${fmt(today, today < 10 ? 2 : 1)}</b><small>µSv</small></div>`
    + `<div><span class="k">${esc(T("Pico {0}", state.span === "6h" ? T("6 h") : T("24 h")))}</span><b${pc ? ` style="color:${pc}"` : ""}>${max != null ? usv(max) : "—"}</b><small>${max != null ? esc(T("às {0}", hhmm(maxAt))) : "&nbsp;"}</small></div>`
    + `<div><span class="k">${esc(T("Casa"))}</span><b>${bg > 0 ? usv(bg) : "—"}</b><small>µSv/h</small></div></div>`;
  h += `<div class="card ch"><div class="chhead"><span class="k" id="chTip">${esc(chLabel())}</span><span class="seg">${pick('data-span="6h"', state.span === "6h", T("6 h"))}${pick('data-span="24h"', state.span === "24h", T("24 h"))}</span></div>${chartSvg()}</div>`;
  if (!off) {
    // ACE 14/12: o "Soltar o RC102" fica no Agora, menor, embaixo do "Saí de casa"
    const back = w && w.open;
    h += `<button class="btn ico" id="bAway">${back ? ICO_IN : ICO_OUT}${esc(back ? T("Voltei") : T("Saí de casa"))}</button>`
      + `<button class="btn lite" id="bRelease">${esc(T("Soltar o RC102"))}</button>`;
  }
  return h;
}

// ---------------- RC102 ----------------
// o aparelho em detalhe: leitura com a margem, contagem, bateria, temperatura,
// a dose de hoje e o acumulado do aparelho (só leitura: o app não zera nem muda),
// e a configuração dele
async function loadRcUnit() {
  try {
    const s = await call("GetRcSettings");
    const cpm = !!(s && s.unitCPM);
    if (cpm !== !!state.rcCPM) { state.rcCPM = cpm; if (state.tab === "rc102" && !state.rcView) render(); }
  } catch (e) { state.rcUnitAsk = false; }
}

// 3.2.0: as quatro telas viram quatro botões com ícone; o acumulado numa
// linha curta; bateria, temperatura e firmware numa linha, com Reconectar e
// Soltar juntos embaixo
const RC_TILES = () => [
  ["rTrilha", T("Trilha"), T("caminho no mapa"), '<circle cx="6" cy="18" r="2"/><circle cx="18" cy="6" r="2"/><path d="M8 18h6a3 3 0 0 0 0-6h-4a3 3 0 0 1 0-6h6"/>'],
  ["rBusca", T("Buscar fonte"), T("leitura rápida e som"), '<circle cx="12" cy="12" r="7"/><circle cx="12" cy="12" r="2.5"/><path d="M12 2v3M12 19v3M2 12h3M19 12h3"/>'],
  ["rSpec", T("Espectro"), T("picos e isótopos"), '<path d="M3 20h18M4 18c2 0 2-10 4-10s2 6 4 6 2-11 4-11 2 15 4 15"/>'],
  ["rSgram", T("Espectrograma"), T("ao longo do tempo"), '<rect x="3" y="4" width="18" height="16" rx="2"/><path d="M3 9h18M3 14h18M9 4v16"/>'],
  ["rMeas", T("Medir objeto"), T("fundo, objeto, resultado"), '<circle cx="12" cy="12" r="8"/><circle cx="12" cy="12" r="2.6" fill="currentColor"/>'],
  ["rCfg", T("Configurar"), T("alarmes, som, tela"), '<path d="M4 7h10M18 7h2M4 17h4M12 17h8"/><circle cx="16" cy="7" r="2"/><circle cx="10" cy="17" r="2"/>'],
];
function rc102() {
  const rc = state.rc || {};
  const live = rc.state === "conectado";
  const off = isOff(rc);
  const age = live && rc.time ? Math.max(0, Math.round((Date.now() - rc.time) / 1000)) : null;
  const st = off ? T("O RC102 está com o PC") : live ? (age != null ? T("há {0} s", age) : "") : rc.state === "erro" ? rc.err || T("erro") : rc.state === "conectando" ? T("Conectando ao RC102…") : T("Procurando o Radiacode 102…");
  const v = live ? rc.usvh : null;
  // 19/11 (ACE): a contagem segue a unidade que o RC102 usa na tela dele
  if (live && !state.rcUnitAsk) { state.rcUnitAsk = true; loadRcUnit(); }
  const cnt = state.rcCPM ? `${fmt(rc.cps * 60, 0)} CPM` : `${fmt(rc.cps, rc.cps < 100 ? 1 : 0)} CPS`;
  const det = live ? [cnt, rc.usvhErr > 0 ? `± ${fmt(rc.usvhErr, 0)}%` : "", `${fmt(v / 10, v < 1 ? 4 : 3)} mrem/h`].filter(Boolean).join(" · ") : "";
  let h = `<div class="card rcnow"><div class="row big"><span class="n">${v != null ? usv(v) : "—"}</span><span class="u">µSv/h</span><span class="k st">${esc(st)}</span></div>`
    + (det ? `<span class="mono small">${esc(det)}</span>` : "") + `</div>`;
  const today = todayDose(rc);
  const acc = rc.doseLive || rc.dose;
  h += `<div class="card">`
    + `<div class="row"><span>${esc(T("Dose hoje"))}</span><span class="m">${fmt(today, today < 10 ? 2 : 1)} µSv</span></div>`
    + `<div class="row"><span>${esc(T("Acumulado do aparelho"))}</span><span class="m">${acc > 0 ? (acc >= 1000 ? `${fmt(acc / 1000, 3)} mSv` : `${fmt(acc, acc < 10 ? 2 : 1)} µSv`) : "—"}</span></div>`
    + `<span class="k">${esc(T("somado pelo RC102; o app nunca zera"))}${rc.todayDevOK ? "" : " · " + esc(T("dose de hoje pelo que o app gravou"))}</span></div>`;
  h += `<div class="tiles">${RC_TILES().map(([id, t, s, ic]) => `<button class="tile" id="${id}"><svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.7" stroke-linecap="round" stroke-linejoin="round">${ic}</svg><b>${esc(t)}</b><small>${esc(s)}</small></button>`).join("")}</div>`;
  const info = [live && rc.battery > 0 ? T("bateria {0}%", fmt(rc.battery, 0)) : "", live && rc.tempC ? `${fmt(rc.tempC, 0)} °C` : "", rc.firmware ? T("firmware {0}", rc.firmware) : ""].filter(Boolean).join(" · ");
  h += `<div class="card">${info ? `<span class="mono small">${esc(info)}</span>` : ""}<div class="acts">`
    + (off ? `<button class="btn sm pri" id="bTake">${esc(T("Pegar o RC102"))}</button>`
      : `<button class="btn sm" id="rRecon">${esc(T("Reconectar"))}</button><button class="btn sm" id="rRelease">${esc(T("Soltar o RC102"))}</button>`)
    + `</div></div>`;
  return h;
}

// ---------------- Trilha com GPS (3.4.0) ----------------
// O motor grava a trilha (track.go) com os pontos do GPS que o serviço do
// Android manda e a taxa do RC102 de cada instante. Aqui: a trilha que está
// gravando, num mapa com as ruas do OpenStreetMap (sem internet, só o
// desenho), a lista das salvas e, em cada uma, o corte (o que pode sair do
// celular) e o exportar GPX. A cor compara com a própria trilha: verde é a
// média, vermelho o ponto mais quente.
const tk = { list: [], cur: null, det: null, detId: 0, timer: 0, busy: false, prefs: null, mp: null, drag: null, evAt: 0 };

async function tkLoadList() {
  try { tk.list = (await call("GetTracks")) || []; } catch (e) { tk.list = []; }
  try { tk.prefs = await call("GetTrackPrefs"); } catch (e) { /* */ }
}
async function tkOpen() {
  state.rcView = "trilha";
  tk.cur = null; tk.mp = null;
  await tkLoadList();
  if (tk.list[0] && tk.list[0].rec) await tkPollCur(true);
  render(); $("main").scrollTop = 0;
  clearInterval(tk.timer);
  tk.timer = setInterval(() => tkPollCur(false), 3000);
}
function tkStop() { clearInterval(tk.timer); tk.timer = 0; tk.drag = null; }
function tkClose() { tkStop(); state.rcView = ""; render(); }

// a trilha que está gravando: só os pontos novos a cada vez
async function tkPollCur(first) {
  if (state.rcView !== "trilha" || tk.busy) return;
  tk.busy = true;
  let v = null;
  const since = !first && tk.cur && tk.cur.pts.length ? tk.cur.pts[tk.cur.pts.length - 1].t : 0;
  try { v = await call("GetTrack", 0, since); } catch (e) { v = null; }
  tk.busy = false;
  if (state.rcView !== "trilha") return;
  const was = !!tk.cur;
  if (!v) { if (was) { tk.cur = null; await tkLoadList(); tkRedraw(); } return; }
  if (!tk.cur || tk.cur.sum.id !== v.sum.id || first) tk.cur = v;
  else { tk.cur.sum = v.sum; tk.cur.marks = v.marks; tk.cur.pts.push(...v.pts); }
  if (!was && !first) tkRedraw(); else tkUpdateLive();
}
// "track" do motor: começou/parou (Saí de casa, Voltei, outro botão)
on("track", (ev) => {
  if (state.rcView === "trilha") {
    const rec = !!(ev && ev.rec);
    if (rec !== !!tk.cur) { tk.cur = null; tk.mp = null; tkLoadList().then(() => (rec ? tkPollCur(true).then(tkRedraw) : tkRedraw())); }
  }
});
function tkRedraw() { if (state.tab === "rc102" && (state.rcView === "trilha" || state.rcView === "trilhaDet") && $("sheet").hidden) { const y = $("main").scrollTop; render(); $("main").scrollTop = y; } }

// ---------- números ----------
const tkKm = (m) => (m >= 1000 ? `${fmt(m / 1000, 1)} km` : `${fmt(m, 0)} m`);
function tkDur(ms) {
  const m = Math.max(0, Math.round(ms / 60000));
  return m < 60 ? `${m} min` : `${Math.floor(m / 60)} h ${pad(m % 60)}`;
}
const tkEnd = (s) => s.end || Date.now();
function tkDay(ms) {
  if (sameDay(ms, Date.now())) return T("Hoje");
  if (sameDay(ms, Date.now() - 864e5)) return T("Ontem");
  return ddmm(ms);
}

// ---------- cor: verde na média da trilha, vermelho no ponto mais quente ----------
const TK_STOPS = [[0, [110, 231, 160]], [0.4, [245, 184, 74]], [0.7, [242, 140, 56]], [1, [240, 101, 106]]];
function tkColor(v, avg, peak) {
  if (!(v > 0)) return "#5D666E";
  const t = peak > avg * 1.02 ? Math.max(0, Math.min(1, (v - avg) / (peak - avg))) : 0;
  let i = 0;
  while (i < TK_STOPS.length - 2 && t > TK_STOPS[i + 1][0]) i++;
  const [t0, c0] = TK_STOPS[i], [t1, c1] = TK_STOPS[i + 1], f = (t - t0) / (t1 - t0);
  return `rgb(${c0.map((c, k) => Math.round(c + (c1[k] - c) * f)).join(",")})`;
}
const tkLegend = (s) => `<div class="tklg"><div class="bar"></div><div class="mlab"><span>${esc(T("média {0}", usv(s.avg || 0)))}</span><span>${esc(T("mais quente {0}", usv(s.peak || 0)))}</span></div></div>`;

// ---------- mapa (tiles do OpenStreetMap + desenho da trilha por cima) ----------
const TILE = 256;
const mX = (lon, z) => ((lon + 180) / 360) * TILE * 2 ** z;
const mY = (lat, z) => { const s = Math.sin((lat * Math.PI) / 180); return (0.5 - Math.log((1 + s) / (1 - s)) / (4 * Math.PI)) * TILE * 2 ** z; };
function mapNew() { return { z: 15, cx: 0, cy: 0, fit: false, follow: true }; }
function mapFit(m, pts, w, h) {
  if (!pts.length) return false;
  let a = 90, b = -90, c = 180, d = -180;
  for (const p of pts) { a = Math.min(a, p.lat); b = Math.max(b, p.lat); c = Math.min(c, p.lon); d = Math.max(d, p.lon); }
  let z = 18;
  while (z > 3 && (mX(d, z) - mX(c, z) > w - 56 || mY(a, z) - mY(b, z) > h - 56)) z--;
  m.z = z; m.cx = (mX(c, z) + mX(d, z)) / 2; m.cy = (mY(a, z) + mY(b, z)) / 2; m.fit = true;
  return true;
}
function mapCenterOn(m, p) { m.cx = mX(p.lon, m.z); m.cy = mY(p.lat, m.z); }
function mapZoom(m, dz) {
  const z = Math.max(3, Math.min(19, m.z + dz));
  const k = 2 ** (z - m.z);
  m.cx *= k; m.cy *= k; m.z = z;
}
// opts: { pts, marks, sum, cut: [from, to] (cinza fora), live: true (posição de agora) }
function mapDraw(el, m, o) {
  if (!el) return;
  const w = el.clientWidth || 344, h = el.clientHeight || 300;
  if (!m.fit) mapFit(m, o.pts, w, h);
  // ao vivo: segue a posição só quando ela chega perto da borda (a trilha inteira continua à vista)
  if (o.live && m.follow && o.pts.length) {
    const q = o.pts[o.pts.length - 1], dx = mX(q.lon, m.z) - m.cx, dy = mY(q.lat, m.z) - m.cy;
    if (Math.abs(dx) > w * 0.38 || Math.abs(dy) > h * 0.38) mapCenterOn(m, q);
  }
  const x0 = m.cx - w / 2, y0 = m.cy - h / 2, n = 2 ** m.z;
  // tiles: só troca os que mudaram (não pisca a cada ponto novo)
  const lay = el.querySelector(".tiles"), have = {};
  lay.querySelectorAll("img").forEach((im) => (have[im.dataset.k] = im));
  const want = {};
  for (let tx = Math.floor(x0 / TILE); tx <= Math.floor((x0 + w) / TILE); tx++) {
    for (let ty = Math.floor(y0 / TILE); ty <= Math.floor((y0 + h) / TILE); ty++) {
      if (ty < 0 || ty >= n) continue;
      const k = `${m.z}/${((tx % n) + n) % n}/${ty}`;
      want[k] = true;
      let im = have[k];
      if (!im) {
        im = document.createElement("img");
        im.dataset.k = k; im.alt = ""; im.draggable = false;
        im.onerror = () => { im.style.visibility = "hidden"; };
        im.src = `https://tile.openstreetmap.org/${k}.png`;
        lay.appendChild(im);
      }
      im.style.left = `${(tx * TILE - x0).toFixed(1)}px`; im.style.top = `${(ty * TILE - y0).toFixed(1)}px`;
    }
  }
  for (const k in have) if (!want[k]) have[k].remove();
  // trilha
  const P = (p) => [mX(p.lon, m.z) - x0, mY(p.lat, m.z) - y0];
  const s = o.sum || {}, all = o.pts, pts = all.filter((p) => !p.weak);
  let g = "";
  // 3.9.0: GPS fraco vira bolinha apagada, fora da linha
  for (const p of all) if (p.weak) { const [x, y] = P(p); g += `<circle cx="${x.toFixed(1)}" cy="${y.toFixed(1)}" r="3.5" fill="none" stroke="#6B747C" stroke-width="1.5"/>`; }
  for (let i = 1; i < pts.length; i++) {
    const a = pts[i - 1], b = pts[i];
    if (b.t - a.t > 5 * 60e3) continue; // lacuna grande (sem GPS): não liga
    const [x1, y1] = P(a), [x2, y2] = P(b);
    const out = o.cut && (a.t < o.cut[0] || b.t > o.cut[1]);
    const v = Math.max(a.usv || 0, b.usv || 0);
    const gap = b.t - a.t > 20e3; // pulou pontos fracos ou ficou sem GPS: reta tracejada, sem inventar rota
    g += out || gap ? `<line x1="${x1.toFixed(1)}" y1="${y1.toFixed(1)}" x2="${x2.toFixed(1)}" y2="${y2.toFixed(1)}" stroke="#8C969E" stroke-width="${out ? 4 : 3}" stroke-dasharray="5 6" stroke-linecap="round"/>`
      : `<line x1="${x1.toFixed(1)}" y1="${y1.toFixed(1)}" x2="${x2.toFixed(1)}" y2="${y2.toFixed(1)}" stroke="${tkColor(v, s.avg, s.peak)}" stroke-width="6" stroke-linecap="round"/>`;
  }
  if (pts.length) {
    const [sx, sy] = P(pts[0]);
    g += `<circle cx="${sx.toFixed(1)}" cy="${sy.toFixed(1)}" r="6" fill="#0B0E10" stroke="#E7ECEF" stroke-width="2"/>`;
    if (o.cut) for (const t of o.cut) {
      const p = pts.find((q) => q.t >= t) || pts[pts.length - 1], [cx, cy] = P(p);
      g += `<circle cx="${cx.toFixed(1)}" cy="${cy.toFixed(1)}" r="7" fill="#E7ECEF" stroke="#0B0E10" stroke-width="2"/>`;
    }
    for (const mk of o.marks || []) {
      const [mx, my] = P(mk);
      g += `<g transform="translate(${mx.toFixed(1)} ${my.toFixed(1)})"><circle r="8" fill="#12161A" stroke="#B79CFF" stroke-width="2"/><text y="4" fill="#B79CFF" font-size="10" font-weight="600" text-anchor="middle">${mk.n}</text></g>`;
    }
    if (s.peak > 0) {
      const pk = pts.find((q) => q.t === s.peakAt);
      if (pk && !(o.cut && (pk.t < o.cut[0] || pk.t > o.cut[1]))) {
        const [px, py] = P(pk);
        g += `<g transform="translate(${px.toFixed(1)} ${py.toFixed(1)})"><path d="M0 -4 l-6 -10 h12z" fill="#F0656A"/><rect x="-30" y="-34" width="60" height="20" rx="5" fill="#12161A" stroke="#F0656A"/><text y="-20" fill="#F0656A" font-size="11" font-weight="600" text-anchor="middle" style="font-family:var(--mono)">${esc(usv(pk.usv))}</text></g>`;
      }
    }
    if (o.live) {
      const [lx, ly] = P(pts[pts.length - 1]);
      g += `<circle cx="${lx.toFixed(1)}" cy="${ly.toFixed(1)}" r="12" fill="rgba(124,199,255,.2)"/><circle cx="${lx.toFixed(1)}" cy="${ly.toFixed(1)}" r="6" fill="#7CC7FF" stroke="#0B0E10" stroke-width="2"/>`;
    }
  }
  el.querySelector("svg.trk").innerHTML = g;
  el.querySelector("svg.trk").setAttribute("viewBox", `0 0 ${w} ${h}`);
}
const mapHTML = (id, badge) => `<div class="map" id="${id}"><div class="tiles"></div><svg class="trk"></svg>`
  + (badge || "")
  + `<div class="mbtn"><button data-z="1" aria-label="+">+</button><button data-z="-1" aria-label="−">−</button><button data-z="0" aria-label="${esc(T("Centralizar"))}"><svg viewBox="0 0 24 24" width="18" height="18" fill="none" stroke="currentColor" stroke-width="1.8"><circle cx="12" cy="12" r="3"/><path d="M12 2v4M12 18v4M2 12h4M18 12h4"/></svg></button></div>`
  + `<span class="osm">© OpenStreetMap</span></div>`;
// arrastar com um dedo; pinça com dois; botões + − e centralizar
function mapBind(el, m, redraw) {
  if (!el) return;
  const ptr = new Map();
  let base = 0;
  el.addEventListener("pointerdown", (e) => {
    if (e.target.closest(".mbtn")) return;
    el.setPointerCapture(e.pointerId);
    ptr.set(e.pointerId, [e.clientX, e.clientY]);
    if (ptr.size === 2) { const [a, b] = [...ptr.values()]; base = Math.hypot(a[0] - b[0], a[1] - b[1]); }
  });
  el.addEventListener("pointermove", (e) => {
    const old = ptr.get(e.pointerId); if (!old) return;
    if (ptr.size === 1) {
      m.cx -= e.clientX - old[0]; m.cy -= e.clientY - old[1]; m.follow = false;
      ptr.set(e.pointerId, [e.clientX, e.clientY]); redraw();
    } else {
      ptr.set(e.pointerId, [e.clientX, e.clientY]);
      const [a, b] = [...ptr.values()], d = Math.hypot(a[0] - b[0], a[1] - b[1]);
      if (base > 0 && (d / base > 1.6 || d / base < 0.62)) { mapZoom(m, d > base ? 1 : -1); base = d; redraw(); }
    }
  });
  const up = (e) => { ptr.delete(e.pointerId); if (ptr.size < 2) base = 0; };
  el.addEventListener("pointerup", up); el.addEventListener("pointercancel", up);
  el.querySelectorAll(".mbtn button").forEach((b) => (b.onclick = () => {
    const dz = +b.dataset.z;
    if (dz) mapZoom(m, dz); else { m.fit = false; m.follow = true; }
    redraw();
  }));
}

// ---------- a trilha que está gravando + a lista ----------
function trilha() {
  const p = state.perms || {}, cur = tk.cur, s = cur && cur.sum;
  let h = "";
  if (p.location === false) {
    h += `<div class="card"><span>${esc(T("A trilha precisa da sua localização enquanto o app está em uso."))}</span><span class="small">${esc(T("Ela fica só neste celular. Nada vai para a nuvem, para o PC ou para o PDF."))}</span><button class="btn pri" id="tkPerm">${esc(T("Permitir localização"))}</button></div>`;
  }
  if (s) {
    const last = cur.pts.length ? cur.pts[cur.pts.length - 1] : null;
    const badge = last ? `<span class="mapbadge" id="tkNow" style="color:${tkColor(last.usv, s.avg, s.peak)}">${last.usv > 0 ? esc(usv(last.usv)) + " µSv/h" : esc(T("sem leitura do RC102"))}</span>` : `<span class="mapbadge">${esc(T("Esperando o GPS…"))}</span>`;
    h += mapHTML("tkMap", badge) + `<div id="tkLg">${tkLegend(s)}</div>`;
    h += `<div class="tkStats" id="tkStats">${tkStats(s)}</div>`;
    h += `<div class="acts"><button class="btn sm" id="tkMark">${esc(T("Marcar ponto"))}</button><button class="btn sm stop" id="tkStopB">${esc(T("Parar"))}</button></div>`;
    h += `<span class="small" id="tkFoot">${esc(tkFoot(s))}</span>`;
  } else {
    const auto = !tk.prefs || tk.prefs.auto;
    h += `<div class="card"><span>${esc(T("Nenhuma trilha gravando."))}</span><span class="small">${esc(auto ? T("Ela começa sozinha quando você aperta \"Saí de casa\" e para no \"Voltei\".") : T("Começar sozinha no \"Saí de casa\" está desligado em Ajustes."))}</span><button class="btn pri" id="tkStart">${esc(T("Começar trilha"))}</button></div>`;
  }
  const saved = tk.list.filter((x) => !x.rec);
  if (saved.length) {
    h += `<div class="k" style="padding:6px 2px 0">${esc(T("Trilhas salvas"))}</div><div class="list">`;
    for (const x of saved) {
      h += `<button class="li" data-tk="${x.id}"><span class="t">${esc(tkDay(x.start))} · ${esc(hhmm(x.start))} · ${esc(tkDur(tkEnd(x) - x.start))} · ${esc(tkKm(x.dist))}</span><span class="mono small">${x.peak > 0 ? esc(T("pico {0}", usv(x.peak))) : ""}</span></button>`;
    }
    h += `</div>`;
  }
  return h;
}
function tkStats(s) {
  return `<div><div class="k">${esc(T("Tempo"))}</div><div class="v">${esc(tkDur(tkEnd(s) - s.start))}</div><div class="d">${esc(T("desde {0}", hhmm(s.start)))}</div></div>`
    + `<div><div class="k">${esc(T("Distância"))}</div><div class="v">${esc(tkKm(s.dist))}</div><div class="d">${esc(T("{0} pontos", s.n))}</div></div>`
    + `<div><div class="k">${esc(T("Pico"))}</div><div class="v" style="color:${s.peak > 0 ? "#F0656A" : "inherit"}">${s.peak > 0 ? esc(usv(s.peak)) : "—"}</div><div class="d">${s.peak > 0 ? esc("µSv/h · " + hhmm(s.peakAt)) : ""}</div></div>`;
}
const tkFoot = (s) => [T("Dose na trilha {0} µSv", fmt(s.dose || 0, (s.dose || 0) < 1 ? 2 : 1)), s.auto ? T("começou sozinha no \"Saí de casa\"") : ""].filter(Boolean).join(" · ");
function tkUpdateLive() {
  if (state.rcView !== "trilha" || !tk.cur) return;
  if (!$("tkMap")) { tkRedraw(); return; }
  const s = tk.cur.sum;
  const set1 = (id, html) => { const el = $(id); if (el && el.innerHTML !== html) el.innerHTML = html; };
  set1("tkStats", tkStats(s)); set1("tkLg", tkLegend(s)); set1("tkFoot", esc(tkFoot(s)));
  const last = tk.cur.pts[tk.cur.pts.length - 1], b = $("tkNow");
  if (last && b) { b.textContent = last.usv > 0 ? `${usv(last.usv)} µSv/h` : T("sem leitura do RC102"); b.style.color = tkColor(last.usv, s.avg, s.peak); }
  else if (last && !b) { tkRedraw(); return; }
  mapDraw($("tkMap"), tk.mp, { pts: tk.cur.pts, marks: tk.cur.marks, sum: s, live: true });
}
async function tkAskLoc() {
  try { state.perms = await nat("askLocation"); } catch (e) { /* */ }
  if (state.perms && state.perms.location === false) {
    toast(T("Sem a localização a trilha não grava."), T("Ajustes"), () => nat("openLocation"));
    return false;
  }
  return true;
}
function bindTrilha() {
  const q = (id, f) => { const el = $(id); if (el) el.onclick = f; };
  q("tkPerm", async () => { await tkAskLoc(); render(); });
  q("tkStart", async () => {
    if ((state.perms || {}).location === false && !(await tkAskLoc())) return;
    try { await call("StartTrack"); } catch (e) { toast(errText(e)); return; }
    tk.cur = null; tk.mp = null; await tkLoadList(); await tkPollCur(true); tkRedraw();
  });
  q("tkStopB", () => {
    sheet(`<h3>${esc(T("Parar a trilha?"))}</h3><p class="small">${esc(T("Ela fica salva na lista. Para gravar de novo, comece outra."))}</p><div class="acts"><button class="btn sm" onclick="closeSheet()">${esc(T("Continuar"))}</button><button class="btn sm stop" id="tkStopOk">${esc(T("Parar"))}</button></div>`);
    $("tkStopOk").onclick = async () => { closeSheet(); try { await call("StopTrack"); } catch (e) { toast(errText(e)); } tk.cur = null; tk.mp = null; await tkLoadList(); tkRedraw(); };
  });
  q("tkMark", async () => { try { const n = await call("MarkTrackPoint"); toast(T("Ponto {0} marcado", n)); tkPollCur(false); } catch (e) { toast(errText(e)); } });
  document.querySelectorAll("[data-tk]").forEach((b) => (b.onclick = () => tkDetOpen(+b.dataset.tk)));
  if ($("tkMap") && tk.cur) {
    tk.mp = tk.mp || mapNew();
    const redraw = () => mapDraw($("tkMap"), tk.mp, { pts: tk.cur.pts, marks: tk.cur.marks, sum: tk.cur.sum, live: true });
    mapBind($("tkMap"), tk.mp, redraw);
    redraw();
  }
}

// ---------- uma trilha salva: cortar e exportar ----------
async function tkDetOpen(id) {
  let v = null;
  try { v = await call("GetTrack", id, 0); } catch (e) { toast(errText(e)); return; }
  tkStop();
  tk.det = v; tk.detId = id; tk.mp = null;
  state.rcView = "trilhaDet";
  render(); $("main").scrollTop = 0;
}
function tkDetClose() { tk.det = null; tkOpen(); }
function trilhaDet() {
  const v = tk.det, s = v.sum, span = Math.max(1, tkEnd(s) - s.start), cutMin = (tk.prefs || {}).cutMin ?? 10;
  const pc = (t) => (((t - s.start) / span) * 100).toFixed(2);
  let h = "";
  h += mapHTML("tkdMap", `<span class="mapbadge" style="color:#A3ADB4">${esc(T("cinza = não sai do celular"))}</span>`) + tkLegend(s);
  h += `<div class="card" style="gap:10px"><div class="chhead"><span class="k">${esc(T("Trecho que sai do celular"))}</span><span class="small mono" id="tkdRange">${esc(hhmm(s.cutFrom))} → ${esc(hhmm(s.cutTo))}</span></div>`
    + `<div class="rng" id="tkdRng"><div class="rl"></div><div class="rf" style="left:${pc(s.cutFrom)}%;right:${(100 - pc(s.cutTo)).toFixed(2)}%"></div><button class="rh" data-h="0" style="left:${pc(s.cutFrom)}%" aria-label="${esc(T("Começo"))}"></button><button class="rh" data-h="1" style="left:${pc(s.cutTo)}%" aria-label="${esc(T("Fim"))}"></button></div>`
    + `<div class="mlab"><span>${esc(hhmm(s.start))}${s.auto ? " " + esc(T("saí de casa")) : ""}</span><span>${esc(hhmm(tkEnd(s)))} ${esc(T("fim"))}</span></div>`
    + `<span class="small">${esc(s.cutSet ? T("Corte escolhido por você.") : T("Corte automático: {0} min no começo e no fim.", cutMin))} ${esc(T("Arraste as bolinhas pra cortar mais."))}${s.cutSet ? ` <button class="lnk" id="tkdAuto">${esc(T("Voltar ao automático"))}</button>` : ""}</span></div>`;
  h += `<div class="tkStats"><div><div class="k">${esc(T("Pico"))}</div><div class="v" style="color:${s.peak > 0 ? "#F0656A" : "inherit"}">${s.peak > 0 ? esc(usv(s.peak)) : "—"}</div><div class="d">${s.peak > 0 ? esc("µSv/h · " + hhmm(s.peakAt)) : ""}</div></div>`
    + `<div><div class="k">${esc(T("Média"))}</div><div class="v">${s.avg > 0 ? esc(usv(s.avg)) : "—"}</div><div class="d">µSv/h</div></div>`
    + `<div><div class="k">${esc(T("Dose"))}</div><div class="v">${esc(fmt(s.dose || 0, (s.dose || 0) < 1 ? 2 : 1))}</div><div class="d">µSv</div></div></div>`;
  h += `<div style="display:flex;gap:8px"><button class="btn" style="flex:1" id="tkdGpx">GPX</button><button class="btn" style="flex:1" id="tkdRc">Radiaverse (.rctrk)</button></div>`;
  // 3.9.0 (ACE): GPS fraco fica fora da linha e dos arquivos; a chave leva junto
  const nWeak = v.pts.filter((p) => p.weak && p.t >= s.cutFrom && p.t <= s.cutTo).length;
  if (nWeak) h += `<div class="list"><button class="li" id="tkdWeak" aria-pressed="${!!tk.weakExp}"><span class="t">${esc(T("Levar os pontos de GPS fraco ({0})", nWeak))}</span><span class="s">${esc(T("Posição imprecisa (túnel, prédios). No mapa são as bolinhas apagadas."))}</span><span class="sw ${tk.weakExp ? "on" : ""}"></span></button></div>`;
  h += `<span class="small">${esc(T("Os dois vão para Downloads › RadLog e levam só o trecho verde. O .rctrk é o formato do app oficial: suba em radiaverse.com."))}</span>`;
  h += `<button class="btn ghost danger" id="tkdDel">${esc(T("Apagar trilha"))}</button>`;
  return h;
}
function bindTrilhaDet() {
  const q = (id, f) => { const el = $(id); if (el) el.onclick = f; };
  const v = tk.det; if (!v) return;
  const s = v.sum;
  q("tkdAuto", async () => { try { tk.det.sum = await call("SetTrackCut", s.id, 0, 0); } catch (e) { toast(errText(e)); } tkRedraw(); });
  // 3.7.2 (ACE): salva direto em Downloads/RadLog; compartilhar fica no aviso.
  // 3.8.0: o mesmo para o .rctrk (app oficial), que sobe no Radiaverse
  const exp = async (fmt) => {
    let f;
    try { f = await call("ExportTrack", s.id, fmt, !!tk.weakExp); } catch (e) { toast(errText(e)); return; }
    const share = () => nat("share", JSON.stringify(f)).catch((e) => toast(errText(e)));
    try {
      const r = await nat("saveDownload", JSON.stringify(f));
      toast(T("Salvo em Downloads › RadLog: {0}", (r && r.name) || f.name), T("Compartilhar"), share);
    } catch (e) {
      toast(T("Não deu para salvar em Downloads: {0}", T(errText(e))), T("Compartilhar"), share);
    }
  };
  q("tkdGpx", () => exp("gpx"));
  q("tkdRc", () => exp("rctrk"));
  q("tkdWeak", () => { tk.weakExp = !tk.weakExp; const b = $("tkdWeak"); b.setAttribute("aria-pressed", tk.weakExp); b.querySelector(".sw").classList.toggle("on", tk.weakExp); });
  q("tkdDel", () => {
    sheet(`<h3>${esc(T("Apagar esta trilha?"))}</h3><p class="small">${esc(T("Não dá para desfazer."))}</p><div class="acts"><button class="btn sm" onclick="closeSheet()">${esc(T("Cancelar"))}</button><button class="btn sm stop" id="tkdDelOk">${esc(T("Apagar"))}</button></div>`);
    $("tkdDelOk").onclick = async () => { closeSheet(); try { await call("DeleteTrack", s.id); tkDetClose(); } catch (e) { toast(errText(e)); } };
  });
  tk.mp = tk.mp || mapNew();
  let cut = [s.cutFrom, s.cutTo];
  const redraw = () => mapDraw($("tkdMap"), tk.mp, { pts: v.pts, marks: v.marks, sum: s, cut });
  mapBind($("tkdMap"), tk.mp, redraw);
  redraw();
  // as bolinhas do corte
  const rng = $("tkdRng"), span = Math.max(1, tkEnd(s) - s.start);
  rng.querySelectorAll(".rh").forEach((hd) => {
    hd.addEventListener("pointerdown", (e) => { hd.setPointerCapture(e.pointerId); tk.drag = +hd.dataset.h; });
    hd.addEventListener("pointermove", (e) => {
      if (tk.drag !== +hd.dataset.h) return;
      const r = rng.getBoundingClientRect(), f = Math.max(0, Math.min(1, (e.clientX - r.left) / r.width));
      const t = Math.round(s.start + f * span);
      if (tk.drag === 0) cut[0] = Math.min(t, cut[1] - 60e3); else cut[1] = Math.max(t, cut[0] + 60e3);
      const pc = (x) => ((x - s.start) / span) * 100;
      rng.querySelector('[data-h="0"]').style.left = pc(cut[0]) + "%";
      rng.querySelector('[data-h="1"]').style.left = pc(cut[1]) + "%";
      rng.querySelector(".rf").style.left = pc(cut[0]) + "%";
      rng.querySelector(".rf").style.right = 100 - pc(cut[1]) + "%";
      $("tkdRange").textContent = `${hhmm(cut[0])} → ${hhmm(cut[1])}`;
      redraw();
    });
    const end = async () => {
      if (tk.drag == null) return;
      tk.drag = null;
      try { tk.det.sum = await call("SetTrackCut", s.id, cut[0], cut[1]); } catch (e) { toast(errText(e)); }
      tkRedraw();
    };
    hd.addEventListener("pointerup", end); hd.addEventListener("pointercancel", end);
  });
}

// ---------------- Buscar fonte (3.3.0) ----------------
// O mesmo modo busca do PC (GetRcSearch): a cada 0,5 s pergunta o que chegou
// do aparelho (amostras curtas de ~0,5 s) e mostra a contagem com uma média
// que se adapta. Fundo: o de casa (convertido para CPS) ou o marcado aqui.
// Som pelo celular: um clique por contagem ou um tom que sobe com "× o
// fundo". Nada é gravado; a tela fica acesa enquanto a busca está aberta.
// (O radar com bússola entra depois, embaixo do gráfico.)
const bs = { timer: 0, busy: false, live: false, raw: true, ble: false, pts: [], hist: [], last: 0, sm: 0, win: 0, k: 0, ref24: 0, myRef: 0, max: 0, maxAt: 0, ctx: null, osc: null, gain: null, buf: null };
const BS_KEEP = 40e3, BS_CHART = 30e3;
const bsPref = (k, d, ok) => { try { const v = localStorage.getItem(k); return ok.includes(v) ? v : d; } catch (e) { return d; } };
bs.avg = bsPref("bsAvg", "auto", ["rapida", "auto", "lenta"]);
bs.sound = bsPref("bsSound", "", ["", "tique", "tom"]);

function bsOpen() {
  state.rcView = "busca";
  Object.assign(bs, { live: !!(state.rc && state.rc.state === "conectado"), redraw: true, pts: [], hist: [], last: 0, sm: 0, win: 0, myRef: 0, max: 0, maxAt: 0 });
  render(); $("main").scrollTop = 0;
  nat("keepOn", "true").catch(() => {});
  if (bs.sound) bsSound(bs.sound); // o toque no botão libera o som
  clearInterval(bs.timer);
  bs.timer = setInterval(bsTick, 500);
  bsTick();
}
function bsStop() {
  clearInterval(bs.timer); bs.timer = 0;
  bsSoundOff();
  nat("keepOn", "false").catch(() => {});
}
function bsClose() { bsStop(); state.rcView = ""; render(); }

// fundo: o marcado aqui, ou o de casa (µSv/h da mediana de 7 dias, em CPS
// pela razão CPS/µSv/h do aparelho agora); sem casa, a mediana de 24 h
function bsRef() {
  if (bs.myRef > 0) return bs.myRef;
  const home = ((state.rc && state.rc.stats) || {}).bgUSv;
  if (home > 0 && bs.k > 0) return home / bs.k;
  return bs.ref24;
}
// média: Rápida = último 1 s; Lenta = 10 s; Auto = a maior janela (até
// 10 s) que ainda combina com o último segundo (3σ), como no PC
function bsSmooth() {
  const p = bs.pts; if (!p.length) return { v: 0, s: 0 };
  let c1 = 0, s1 = 0;
  for (let i = p.length - 1; i >= 0 && s1 < 0.99; i--) { c1 += p[i].cps * p[i].sec; s1 += p[i].sec; }
  const fast = c1 / s1;
  if (bs.avg === "rapida") return { v: fast, s: s1 };
  let best = { v: fast, s: s1 }, c = 0, s = 0;
  for (let j = p.length - 1; j >= 0 && s < 9.99; j--) {
    c += p[j].cps * p[j].sec; s += p[j].sec;
    const m = c / s;
    if (bs.avg === "auto" && Math.abs(fast - m) > 3 * Math.sqrt(Math.max(m, 0.5) / s1)) break;
    best = { v: m, s };
  }
  return best;
}
// seta: últimos 3 s contra os 10 s antes deles
function bsTrend() {
  const p = bs.pts; if (!p.length) return "";
  const end = p[p.length - 1].t;
  let c1 = 0, s1 = 0, c0 = 0, s0 = 0;
  for (let i = p.length - 1; i >= 0; i--) {
    const age = end - p[i].t;
    if (age < 3000) { c1 += p[i].cps * p[i].sec; s1 += p[i].sec; } else if (age < 13000) { c0 += p[i].cps * p[i].sec; s0 += p[i].sec; } else break;
  }
  if (s1 < 2 || s0 < 5) return "";
  const r1 = c1 / s1, r0 = c0 / s0, sig = Math.sqrt(Math.max(r1, 0.5) / s1 + Math.max(r0, 0.5) / s0);
  if (r1 - r0 > 2.5 * sig && r1 > r0 * 1.05) return "up";
  if (r0 - r1 > 2.5 * sig && r1 < r0 * 0.95) return "down";
  return "flat";
}

async function bsTick() {
  if (state.rcView !== "busca" || bs.busy) return;
  bs.busy = true;
  let r = null;
  try { r = await call("GetRcSearch", bs.last || Date.now() - BS_KEEP); } catch (e) { r = null; }
  bs.busy = false;
  if (state.rcView !== "busca") return;
  const was = bs.live;
  bs.live = !!(r && r.live);
  if (!bs.live) { bsSoundGain(0); if (was) bsRedraw(); return; }
  bs.raw = r.raw; bs.ble = r.ble; bs.ref24 = r.refCps || 0;
  if (r.cps > 0 && r.usv > 0) bs.k = r.usv / r.cps;
  else if (!bs.k && r.refCps > 0) bs.k = r.refUsv / r.refCps;
  const fresh = r.pts || [];
  for (const p of fresh) {
    if (bs.pts.length && p.t - bs.pts[bs.pts.length - 1].t > 3000) { bs.pts = []; bs.hist = []; } // caiu: recomeça
    bs.pts.push(p);
  }
  if (fresh.length) bs.last = fresh[fresh.length - 1].t;
  const cut = r.now - BS_KEEP;
  while (bs.pts.length && bs.pts[0].t < cut) bs.pts.shift();
  const m = bsSmooth();
  bs.sm = m.v; bs.win = m.s;
  if (fresh.length) { bs.hist.push({ t: bs.last, v: bs.sm }); while (bs.hist.length && bs.hist[0].t < cut) bs.hist.shift(); }
  if (bs.sm > bs.max) { bs.max = bs.sm; bs.maxAt = Date.now(); }
  bsPlay(fresh);
  // a 1ª leitura traz o fundo e a razão µSv/h por CPS: redesenha tudo uma vez
  if (!was || bs.redraw) { bs.redraw = false; bsRedraw(); } else bsUpdate();
}
function bsRedraw() { if (state.tab === "rc102" && state.rcView === "busca" && $("sheet").hidden) { const y = $("main").scrollTop; render(); $("main").scrollTop = y; } }

const bsNum = (v) => fmt(v, v < 100 ? 1 : 0);
function bsChart() {
  const W = 344, H = 80, end = bs.pts.length ? bs.pts[bs.pts.length - 1].t : Date.now(), ref = bsRef();
  const raw = bs.pts.filter((p) => p.t > end - BS_CHART), sm = bs.hist.filter((p) => p.t > end - BS_CHART);
  const top = Math.max(5, ref * 1.6, ...raw.map((p) => p.cps), ...sm.map((p) => p.v)) * 1.08;
  const x = (t) => (W - ((end - t) / BS_CHART) * W).toFixed(1), y = (v) => (H - 3 - (v / top) * (H - 6)).toFixed(1);
  const line = (a, f) => a.map((p, i) => `${i ? "L" : "M"}${x(p.t)} ${y(f(p))}`).join("");
  return `<svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" style="width:100%;height:${H}px;display:block">`
    + (ref > 0 ? `<line x1="0" x2="${W}" y1="${y(ref)}" y2="${y(ref)}" stroke="#8C969E" stroke-dasharray="4 4" vector-effect="non-scaling-stroke"/>` : "")
    + (raw.length > 1 ? `<path d="${line(raw, (p) => p.cps)}" fill="none" stroke="#5D666E" stroke-width="1" vector-effect="non-scaling-stroke"/>` : "")
    + (sm.length > 1 ? `<path d="${line(sm, (p) => p.v)}" fill="none" stroke="#F472B6" stroke-width="2" vector-effect="non-scaling-stroke"/>` : "")
    + `</svg>`;
}
// cor da barra: quantas vezes o fundo. Até 1,5× é verde (na média Rápida o
// fundo sozinho já balança uns 30%); laranja a partir de 3×; sem fundo, cinza
const bsCol = (r) => (!(r > 0) ? "var(--dim)" : r < 1.5 ? "var(--accent)" : r < 3 ? "var(--att)" : "var(--alarm)");
// partes que mudam a cada 0,5 s (sem redesenhar a tela: o toque nos botões não se perde)
function bsParts() {
  const v = bs.sm, ref = bsRef(), ratio = ref > 0 ? v / ref : 0, tr = bsTrend();
  const err = bs.win > 0 && v > 0 ? 100 / Math.sqrt(v * bs.win) : 0;
  const sub = [ref > 0 ? `<b class="mono" style="color:var(--fg)">${esc(T("{0}× o fundo", fmt(ratio, ratio < 10 ? 1 : 0)))}</b>` : esc(T("sem fundo ainda")),
    bs.k > 0 ? `${usv(v * bs.k)} µSv/h` : "", err > 0 ? `±${fmt(Math.min(err, 99), 0)}%` : ""].filter(Boolean).join(" · ");
  const topV = Math.max(ref * 2, bs.max * 1.15, v * 1.15, 1), pc = (x) => Math.max(0, Math.min(100, (x / topV) * 100)).toFixed(1);
  const age = bs.max > 0 ? Math.max(0, Math.round((Date.now() - bs.maxAt) / 1000)) : 0;
  return {
    bsN: `<span class="${bsNum(v).length > 4 ? "long" : ""}">${bsNum(v)}</span>`,
    bsTr: tr === "up" ? `<span style="color:#F5B84A">▲ ${esc(T("subindo"))}</span>` : tr === "down" ? `<span style="color:#7CC7FF">▼ ${esc(T("descendo"))}</span>` : tr === "flat" ? `<span style="color:var(--dim)">● ${esc(T("estável"))}</span>` : "",
    bsSub: sub,
    bsBar: `<div class="f" style="width:${pc(v)}%;background:${bsCol(ratio)}"></div>` + (ref > 0 ? `<div class="mk ref" style="left:${pc(ref)}%"></div>` : "") + (bs.max > 0 ? `<div class="mk" style="left:${pc(bs.max)}%"></div>` : ""),
    bsLab: `<span>${ref > 0 ? esc(T("fundo {0}", bsNum(ref))) : ""}</span><span>${bs.max > 0 ? esc(T("pico {0} · há {1} s", bsNum(bs.max), age)) : ""}</span>`,
    bsCh: bsChart(),
  };
}
function bsUpdate() {
  if (state.rcView !== "busca" || !$("bsN")) return;
  const p = bsParts();
  for (const id in p) { const el = $(id); if (el && el.innerHTML !== p[id]) el.innerHTML = p[id]; }
}

function busca() {
  let h = "";
  if (!bs.live) {
    const rc = state.rc || {};
    const msg = isOff(rc) ? T("O RC102 está com o PC") : rc.state === "conectando" ? T("Conectando ao RC102…") : T("Conecte o RC102 para buscar.");
    return h + `<div class="card"><span>${esc(msg)}</span><span class="small">${esc(T("A busca começa sozinha quando ele conectar."))}</span></div>`;
  }
  const p = bsParts(), ref = bsRef();
  const seg = (id, cur, label, opts) => `<span class="k">${esc(label)}</span><span class="seg big" id="${id}" role="group" aria-label="${esc(label)}">${opts.map(([v, l]) => pick(`data-v="${v}"`, v === cur, l)).join("")}</span>`;
  h += `<div class="card bs">`
    + `<div class="bsTop"><span class="bsN" id="bsN">${p.bsN}</span><span class="small">CPS</span><span class="bsTr" id="bsTr">${p.bsTr}</span></div>`
    + `<div class="small" id="bsSub">${p.bsSub}</div>`
    + `<div class="meter" id="bsBar">${p.bsBar}</div>`
    + `<div class="mlab" id="bsLab">${p.bsLab}</div></div>`;
  h += `<div class="card"><div class="chhead"><span class="k">${esc(T("Últimos 30 s"))}</span><span class="small">${esc(T("tracejado = fundo"))}</span></div><div id="bsCh">${p.bsCh}</div></div>`;
  h += `<div class="card" style="gap:8px">`
    + seg("bsSound", bs.sound, T("Som"), [["", T("Mudo")], ["tique", T("Tique")], ["tom", T("Tom")]])
    + seg("bsAvg", bs.avg, T("Média"), [["rapida", T("Rápida")], ["auto", T("Auto")], ["lenta", T("Lenta")]])
    + (bs.myRef > 0 ? `<span class="small">${esc(T("Fundo marcado aqui."))} <button class="lnk" id="bsHome">${esc(T("Voltar ao de casa"))}</button></span>` : "") + `</div>`;
  h += `<div class="acts tall"><button class="btn sm" id="bsMark">${esc(T("Marcar fundo aqui"))}</button>`
    + `<button class="btn sm" id="bsZero">${esc(T("Zerar pico"))}</button></div>`;
  return h + (ref > 0 ? "" : `<span class="small">${esc(T("Ainda não há fundo de casa: use \"Marcar fundo aqui\" longe da fonte."))}</span>`);
}
function bindBusca() {
  const q = (id, f) => { const el = $(id); if (el) el.onclick = f; };
  q("bsZero", () => { bs.max = bs.sm; bs.maxAt = Date.now(); bsUpdate(); });
  q("bsMark", () => {
    // média dos últimos 10 s
    const p = bs.pts, end = p.length ? p[p.length - 1].t : 0;
    let c = 0, s = 0;
    for (let i = p.length - 1; i >= 0 && end - p[i].t < 10000; i--) { c += p[i].cps * p[i].sec; s += p[i].sec; }
    if (s < 3) { toast(T("Espere alguns segundos de leitura.")); return; }
    bs.myRef = c / s; bsRedraw(); toast(T("Fundo marcado: {0} CPS", bsNum(bs.myRef)));
  });
  q("bsHome", () => { bs.myRef = 0; bsRedraw(); });
  document.querySelectorAll("#bsSound button").forEach((b) => (b.onclick = () => { bs.sound = b.dataset.v; try { localStorage.setItem("bsSound", bs.sound); } catch (e) { /* */ } bsSound(bs.sound); bsRedraw(); }));
  document.querySelectorAll("#bsAvg button").forEach((b) => (b.onclick = () => { bs.avg = b.dataset.v; try { localStorage.setItem("bsAvg", bs.avg); } catch (e) { /* */ } const m = bsSmooth(); bs.sm = m.v; bs.win = m.s; bsRedraw(); }));
}

// som: cliques (um por contagem, espalhados no tempo da amostra, até ~50/s)
// ou um tom que fica mais agudo quanto mais acima do fundo
function bsAudio() {
  if (!bs.ctx) { try { bs.ctx = new (window.AudioContext || window.webkitAudioContext)(); } catch (e) { return null; } }
  bs.ctx.resume();
  return bs.ctx;
}
function bsSoundOff() {
  if (bs.osc) { try { bs.osc.stop(); } catch (e) { /* já parou */ } bs.osc = null; bs.gain = null; }
  if (bs.ctx) bs.ctx.suspend();
}
function bsSound(mode) {
  bsSoundOff();
  if (!mode) return;
  const ctx = bsAudio(); if (!ctx) return;
  if (mode === "tom") {
    bs.osc = ctx.createOscillator(); bs.gain = ctx.createGain();
    bs.osc.type = "sine"; bs.gain.gain.value = 0;
    bs.osc.connect(bs.gain).connect(ctx.destination); bs.osc.start();
  }
}
function bsSoundGain(g) { if (bs.gain && bs.ctx) bs.gain.gain.setTargetAtTime(g, bs.ctx.currentTime, 0.05); }
function bsClicks(n, dur) {
  const ctx = bs.ctx, now = ctx.currentTime;
  if (!bs.buf) { const b = ctx.createBuffer(1, Math.round(ctx.sampleRate * 0.002), ctx.sampleRate); const d = b.getChannelData(0); for (let i = 0; i < d.length; i++) d[i] = (Math.random() * 2 - 1) * (1 - i / d.length); bs.buf = b; }
  for (let k = 0; k < n; k++) { const s = ctx.createBufferSource(); s.buffer = bs.buf; const g = ctx.createGain(); g.gain.value = 0.35; s.connect(g).connect(ctx.destination); s.start(now + Math.random() * dur); }
}
function bsPlay(fresh) {
  if (!bs.sound || !bs.ctx || document.hidden) { bsSoundGain(0); return; }
  if (bs.sound === "tique") {
    for (const p of fresh) { const n = Math.min(Math.round(50 * p.sec), Math.round(p.cps * p.sec)); if (n > 0) bsClicks(n, p.sec); }
  } else if (bs.osc) {
    const ref = bsRef() || bs.sm || 1, r = Math.max(0.5, bs.sm / ref);
    bs.osc.frequency.setTargetAtTime(Math.min(1760, 220 * Math.pow(2, Math.log2(r) * 1.5 + 1)), bs.ctx.currentTime, 0.12);
    bsSoundGain(0.06);
  }
}
// tela fora de vista (outro app, tela apagada): som para; ao voltar, segue
document.addEventListener("visibilitychange", () => {
  if (state.rcView !== "busca" || !bs.ctx) return;
  if (document.hidden) { bsSoundGain(0); bs.ctx.suspend(); } else if (bs.sound) bs.ctx.resume();
});

// ---------------- Espectro ----------------
// O RC102 junta dois espectros: o da tela dele (recomeça quando zera) e o
// acumulado do aparelho (horas em casa, não dá para zerar). A tela mostra um
// dos dois, com os picos achados no Go (o mesmo do PC): na tela do RC102, o
// que subiu acima do acumulado (o fundo da casa); no acumulado, o que sobe
// acima do contínuo. Pelo Bluetooth cada leitura é pesada: relê a cada 10 s,
// e o acumulado (fundo) a cada 10 min, só com a tela aberta.
const sp = { mode: "tela", log: true, cur: null, acc: null, accAt: 0, peaks: [], timer: 0, busy: false, err: "", tip: "" };
const SP_W = 344, SP_H = 250, SP_L = 30, SP_B = 20, SP_T = 22, SP_EMAX = 3000, SP_MINW = 40;
// faixa de energia à vista (zoom com dois dedos, arrastar com um quando ampliado)
sp.v0 = 0; sp.v1 = SP_EMAX;

function spOpen() {
  state.rcView = "espectro";
  sp.cur = null; sp.peaks = []; sp.err = ""; sp.tip = "";
  render(); $("main").scrollTop = 0;
  spTick(true);
  clearInterval(sp.timer);
  sp.timer = setInterval(() => spTick(false), 10000);
}
function spClose() {
  clearInterval(sp.timer); sp.timer = 0;
  state.rcView = "";
  render();
}

async function spTick(force) {
  if (state.rcView !== "espectro" || sp.busy) return;
  if (!state.rc || state.rc.state !== "conectado") { sp.err = T("Conecte o RC102 para ver o espectro."); spRedraw(); return; }
  sp.busy = true;
  try {
    if (!sp.acc || force || Date.now() - sp.accAt > (sp.mode === "acc" ? 60e3 : 10 * 60e3)) {
      const a = await call("GetRcSpectrum", true);
      if (a && a.counts && a.counts.length) { sp.acc = a; sp.accAt = Date.now(); }
    }
    if (sp.mode === "tela") {
      const s = await call("GetRcSpectrum", false);
      if (s && s.counts && s.counts.length) sp.cur = s;
    }
    const shown = sp.mode === "acc" ? sp.acc : sp.cur;
    sp.peaks = [];
    if (shown && shown.seconds > 60) {
      const zero = new Array(shown.counts.length).fill(0);
      const bg = sp.mode === "tela" && sp.acc ? sp.acc : null;
      sp.peaks = (await call("AnalyzeSpectrum", { a: shown.a, obj: shown.counts, objSec: shown.seconds, bg: bg ? bg.counts : zero, bgSec: bg ? bg.seconds : 1 })) || [];
    }
    sp.err = "";
  } catch (e) { sp.err = errText(e); }
  sp.busy = false;
  spRedraw();
}

// Gradua os picos que o Go achou. O σ sozinho não serve: com 1 h de espectro
// qualquer diferença pequena entre a tela e o acumulado (radônio que muda de
// lugar para lugar, deriva do ganho com a temperatura) passa de 5σ. Então
// pesa também quanto o pico sobe acima do que tem embaixo (net ÷ cont) e se
// outra linha da mesma série apareceu junto.
// - 186 keV: o Ra-226 também solta 186,2 keV e está em qualquer coisa com
//   urânio; U-235 só se desse para ver o 143,8 keV (que não é procurado),
//   então vira Ra-226 (ou U-235).
// - Linha sozinha na tela que sobe pouco (< 10% do que tem embaixo) ou não
//   passa de 5σ é ruído ou deriva: não aparece (abaixo de 100 keV pede mais).
function spGrade(peaks, tela) {
  const ps = (peaks || []).map((p) => (Math.abs(p.kev - 185.7) < 1
    ? { ...p, nuclide: "Ra-226 (ou U-235)", group: "Rádio-226 (série do urânio)" } : { ...p }));
  const n = {};
  for (const p of ps) n[p.group] = (n[p.group] || 0) + 1;
  const out = [];
  for (const p of ps) {
    const r = p.cont > 0 ? p.net / p.cont : 1, conf = n[p.group] > 1;
    // sozinha: tem que subir 10% e passar de 5σ; embaixo de 100 keV (raios X
    // e retroespalhamento, onde o Am-241 de 60 keV cai) pede 10σ e 30%
    if (tela && !conf && (r < 0.1 || p.sigma < 5 || (p.kev < 100 && (p.sigma < 10 || r < 0.3)))) continue;
    p.lv = p.sigma >= 10 && r >= 0.3 && (conf || r >= 0.6) ? "forte" : p.sigma >= 5 && (r >= 0.1 || conf) ? "provável" : "fraco";
    out.push(p);
  }
  const rank = { forte: 0, "provável": 1, fraco: 2 };
  return out.sort((a, b) => rank[a.lv] - rank[b.lv] || b.sigma - a.sigma);
}

// Detalhe do isótopo, com o mesmo texto do desktop (iso.js, gerado do
// radiacode.js): natural ou não, o que solta, de onde vem, meia-vida, onde
// aparece e as linhas dele neste espectro.
function isoSheet(label) {
  const I = window.ISO;
  if (!I) return;
  const keys = label.startsWith("Ra-226") ? ["Ra-226", "U-235"] : [label];
  const peaks = spGrade(sp.peaks, sp.mode === "tela");
  let h = "";
  keys.forEach((k, ki) => {
    const o = I.origin[k];
    if (!o) return;
    if (ki) h += `<p class="hint">${esc(T("Na mesma energia (186 keV):"))}</p>`;
    h += `<h3>${esc(k)} <span class="small">${esc(T(o[1]))}</span></h3>`;
    h += `<div class="small">${esc(o[0] ? T("Natural") : T("Feito pelo homem"))} · ${esc(T("meia-vida {0}", T(o[3])))}</div>`;
    h += `<p>${esc(T(o[2]))}</p>`;
    h += `<p><b>${esc(T("Onde aparece"))}:</b> ${esc(T(o[4]))}</p>`;
    const em = [...(I.emit[k] || "")];
    if (em.length) h += `<div class="isoem">${em.map((x) => `<div><b>${x === "x" ? "rX" : x}</b><span>${esc(T(I.tip[x]))}</span></div>`).join("")}</div>`;
  });
  const mine = peaks.filter((p) => p.nuclide === label);
  const fam = I.fam[keys[0]];
  const kin = peaks.filter((p) => p.nuclide !== label && ((fam && I.fam[p.nuclide.split(" ")[0]] === fam) || p.group === (mine[0] && mine[0].group)));
  if (mine.length) {
    h += `<p><b>${esc(T("Neste espectro"))}:</b> ${mine.map((p) => esc(T("{0} keV ({1}, {2} σ)", fmt(p.kev, 0), T(p.lv), fmt(p.sigma, 0)))).join(" · ")}</p>`;
    h += `<p class="hint">${esc(kin.length ? T("Outras linhas da mesma série apareceram junto ({0}): isso confirma.", kin.map((p) => p.nuclide.split(" ")[0] + " " + fmt(p.kev, 0)).join(", ")) : T("Só esta linha apareceu. Pode ser outra coisa na mesma energia; com mais tempo fica mais claro."))}</p>`;
  }
  sheet(h + `<button class="btn ghost" onclick="closeSheet()">${esc(T("Fechar"))}</button>`);
}

function spRedraw() { if (state.tab === "rc102" && state.rcView === "espectro" && $("sheet").hidden) { const y = $("main").scrollTop; render(); $("main").scrollTop = y; } }

const spEn = (a, i) => a[0] + a[1] * (i + 0.5) + a[2] * (i + 0.5) * (i + 0.5);
const spX = (e) => SP_L + ((Math.min(Math.max(e, sp.v0), sp.v1) - sp.v0) / (sp.v1 - sp.v0)) * (SP_W - SP_L - 4);
const spE = (x) => sp.v0 + ((x - SP_L) / (SP_W - SP_L - 4)) * (sp.v1 - sp.v0);
const spZoomed = () => sp.v0 > 0 || sp.v1 < SP_EMAX;
function spView(a, b) {
  let w = Math.min(SP_EMAX, Math.max(SP_MINW, b - a));
  a = Math.max(0, Math.min(a, SP_EMAX - w));
  sp.v0 = a; sp.v1 = a + w;
}
// marcas do eixo: passo redondo para a faixa à vista
function spTicks() {
  const w = sp.v1 - sp.v0, st = [10, 20, 50, 100, 200, 250, 500, 1000].find((x) => w / x <= 4) || 1000;
  const out = [];
  for (let e = Math.ceil(sp.v0 / st) * st; e <= sp.v1 + 1e-6; e += st) out.push(e);
  return out;
}

// média de contagens por canal em cada coluna da tela
function spCols(s) {
  const n = SP_W - SP_L - 4, sum = new Float64Array(n), cnt = new Uint16Array(n);
  // o último canal junta tudo que passou do fim da escala (estouro): não é
  // espectro e faria um "pico" falso em ~3.000 keV
  for (let i = 0; i < s.counts.length - 1; i++) {
    const e = spEn(s.a, i);
    if (e < sp.v0 || e > sp.v1) continue;
    const k = Math.min(n - 1, Math.floor(spX(e) - SP_L));
    sum[k] += s.counts[i]; cnt[k]++;
  }
  return Array.from(sum, (v, k) => (cnt[k] ? v / cnt[k] : null));
}

function spDur(sec) {
  const m = Math.floor(sec / 60), h = Math.floor(m / 60);
  return h ? T("{0} h {1} min", h, m % 60) : m ? T("{0} min", m) : T("{0} s", Math.round(sec));
}

// nome do isótopo em cima da linha do pico: centrado, ou puxado para um dos
// lados quando o vizinho está perto. Entre as combinações sem nome por cima de
// nome, fica a que mostra os picos mais certos (os outros estão na lista)
function spNames(peaks) {
  const it = [];
  for (const p of peaks) {
    const n = p.nuclide.split(" ")[0], x = spX(p.kev);
    if (!it.some((q) => q.n === n && Math.abs(q.x - x) < 40)) it.push({ n, x, w: n.length * 7 });
  }
  let best = [], top = -1;
  const go1 = (i, out, score) => {
    if (i === it.length) { if (score > top) { top = score; best = out; } return; }
    const { n, x, w } = it[i];
    for (const [a, pts] of [[x - w / 2, 1], [x - 5, 0], [x - w + 5, 0]]) {
      if (a < 0 || a + w > SP_W || out.some((q) => a < q[0] + q[2] + 5 && a + w + 5 > q[0])) continue;
      go1(i + 1, [...out, [a, n, w]], score + 10 * 2 ** (it.length - i) + pts);
    }
    go1(i + 1, out, score);
  };
  go1(0, [], 0);
  return best;
}

function spSvg(s) {
  const cols = spCols(s);
  const vals = cols.filter((v) => v != null && v > 0);
  const hi = vals.length ? Math.max(...vals) : 1;
  const y = (v) => {
    const f = sp.log ? Math.log10(1 + v) / Math.log10(1 + hi) : v / hi;
    return SP_H - SP_B - f * (SP_H - SP_B - SP_T);
  };
  let d = "";
  cols.forEach((v, k) => { if (v != null) d += `${d ? "L" : "M"}${(SP_L + k + 0.5).toFixed(1)} ${y(v).toFixed(1)}`; });
  const grid = [0.25, 0.5, 0.75, 1].map((f) => `M${SP_L} ${(SP_H - SP_B - f * (SP_H - SP_B - SP_T)).toFixed(0)}H${SP_W - 4}`).join("");
  const ticks = spTicks().map((e) => `<text x="${spX(e)}" y="${SP_H - 5}" text-anchor="${spX(e) < SP_L + 12 ? "start" : spX(e) > SP_W - 16 ? "end" : "middle"}">${e}</text>`).join("");
  const shown = spGrade(sp.peaks, sp.mode === "tela").slice(0, 6).filter((p) => p.kev >= sp.v0 && p.kev <= sp.v1);
  const marks = shown.map((p) => `<path d="M${spX(p.kev).toFixed(1)} ${SP_H - SP_B}V${SP_T - 5}" class="pk"/>`).join("")
    + spNames(shown).map(([x, n]) => `<text x="${x.toFixed(1)}" y="12" class="pkn">${esc(n)}</text>`).join("");
  return `<svg id="spSvg" viewBox="0 0 ${SP_W} ${SP_H}" role="img" aria-label="${esc(T("Espectro"))}"><path d="${grid}" class="gr"/>${marks}<path d="${d}" class="ln"/><g class="ax">${ticks}<text x="${SP_W - 4}" y="${SP_T + 13}" text-anchor="end">${esc(sp.log ? T("contagens (log)") : T("contagens"))}</text></g><line id="spCur" y1="${SP_T - 5}" y2="${SP_H - SP_B}" class="cur" visibility="hidden"/></svg>`;
}

function espectro() {
  const s = sp.mode === "acc" ? sp.acc : sp.cur;
  const seg = (k, t) => pick(`data-spm="${k}"`, sp.mode === k, t);
  let h = "";
  h += `<div class="chips"><span class="seg">${seg("tela", T("Tela do RC102"))}${seg("acc", T("Acumulado"))}</span><span class="seg" role="group" aria-label="${esc(T("Escala"))}">${pick('data-splog="1"', sp.log, T("log"))}${pick('data-splog=""', !sp.log, T("linear"))}</span></div>`;
  if (sp.err) h += `<div class="card"><span class="err">${esc(sp.err)}</span></div>`;
  h += `<div class="card sp">${spZoomed() ? `<div class="spz"><span class="small">${esc(T("{0} a {1} keV", fmt(sp.v0, 0), fmt(sp.v1, 0)))}</span><button id="spAll">${esc(T("Ver tudo"))}</button></div>` : ""}<div id="spBox">${s ? spSvg(s) : `<span class="small">${esc(T("Lendo o espectro do RC102…"))}</span>`}</div><div class="small" id="spTip">${sp.tip || esc(T("Toque no gráfico para ver a energia e a contagem. Dois dedos ampliam."))}</div></div>`;
  const pk = spGrade(sp.peaks, sp.mode === "tela").slice(0, 8);
  h += `<div class="card"><span class="k">${esc(sp.mode === "tela" ? T("Picos acima do fundo de casa") : T("Picos achados"))}</span>`
    + (pk.length ? pk.map((p) => `<div class="pkrow" data-pk="${esc(p.nuclide)}"><span class="m">${fmt(p.kev, 0)} keV</span><span>${esc(T(p.nuclide))}${p.group && p.group !== p.nuclide ? `<i>${esc(T(p.group))}</i>` : ""}</span><span class="small lv-${p.lv}">${esc(T(p.lv))}</span></div>`).join("")
      : `<span class="small">${esc(s && s.seconds <= 60 ? T("Ainda pouco tempo: os picos aparecem depois de 1 min.") : T("Nenhum pico conhecido acima do esperado."))}</span>`)
    + `</div>`;
  h += ask("spAsk", T("Tela do RC102 ou Acumulado?"));
  if (sp.mode === "tela") h += `<button class="btn lite danger" id="spReset">${esc(T("Zerar o espectro da tela…"))}</button>`;
  return h;
}

function bindSpectrum() {
  const q = (id, f) => { const el = $(id); if (el) el.onclick = f; };
  document.querySelectorAll("[data-splog]").forEach((b) => (b.onclick = () => { sp.log = !!b.dataset.splog; spRedraw(); }));
  q("spAsk", () => askSheet(T("Tela do RC102 ou Acumulado?"), [T("A tela do RC102 é o espectro que aparece nele e recomeça quando zera. O acumulado junta tudo desde que o aparelho foi zerado e serve de fundo de casa."), T("O acumulado é o espectro que o RC102 junta sozinho. O app só mostra, não zera.")]));
  document.querySelectorAll("[data-pk]").forEach((b) => (b.onclick = () => isoSheet(b.dataset.pk)));
  document.querySelectorAll("[data-spm]").forEach((b) => (b.onclick = () => { if (sp.mode === b.dataset.spm) return; sp.mode = b.dataset.spm; sp.peaks = []; sp.tip = ""; spRedraw(); spTick(false); }));
  q("spReset", () => {
    sheet(`<h3>${esc(T("Zerar o espectro da tela do RC102?"))}</h3><p>${esc(T("O aparelho recomeça o espectro que aparece na tela dele. As contagens não se perdem: continuam no acumulado."))}</p><span class="err" id="zErr"></span><button class="btn danger" id="zOk">${esc(T("Zerar"))}</button><button class="btn ghost" onclick="closeSheet()">${esc(T("Cancelar"))}</button>`);
    $("zOk").onclick = async () => {
      $("zOk").disabled = true;
      try { await call("ResetRcSpectrum"); closeSheet(); toast(T("Espectro da tela zerado.")); sp.cur = null; sp.peaks = []; sp.tip = ""; spRedraw(); spTick(false); }
      catch (e) { $("zErr").textContent = errText(e); $("zOk").disabled = false; }
    };
  });
  q("spAll", () => { spView(0, SP_EMAX); spRedraw(); });
  const box = $("spBox");
  const s = sp.mode === "acc" ? sp.acc : sp.cur;
  if (!box || !s || !$("spSvg")) return;
  let cols = spCols(s);
  const svgX = (cx) => { const r = $("spSvg").getBoundingClientRect(); return ((cx - r.left) / r.width) * SP_W; };
  const draw = () => {
    box.innerHTML = spSvg(s); cols = spCols(s);
    const z = document.querySelector(".spz .small");
    if (z) z.textContent = T("{0} a {1} keV", fmt(sp.v0, 0), fmt(sp.v1, 0));
  };
  const cursor = (cx) => {
    const x = svgX(cx), k = Math.round(x - SP_L - 0.5);
    if (k < 0 || k >= cols.length) return;
    const c = $("spCur");
    c.setAttribute("x1", x); c.setAttribute("x2", x); c.setAttribute("visibility", "visible");
    const pk = spGrade(sp.peaks, sp.mode === "tela").slice(0, 6).map((p) => [Math.abs(spX(p.kev) - x), p.nuclide]).sort((a, b) => a[0] - b[0])[0];
    sp.tip = esc(T("{0} keV · {1} contagens por canal", fmt(spE(x), 0), fmt(cols[k] || 0, cols[k] < 10 ? 1 : 0))) + (pk && pk[0] < 7 ? ` · <b>${esc(T(pk[1]))}</b>` : "");
    $("spTip").innerHTML = sp.tip;
  };
  // dedos na tela: um mostra a energia (ou arrasta, quando ampliado); dois
  // ampliam em volta do meio; toque duplo volta a ver tudo
  const pts = new Map();
  let g = null, lastTap = 0;
  const start = () => {
    const p = [...pts.values()];
    if (p.length >= 2) {
      const a = svgX(p[0].x), b = svgX(p[1].x);
      g = { pinch: true, d: Math.max(8, Math.abs(a - b)), e: spE((a + b) / 2), v0: sp.v0, v1: sp.v1 };
    } else if (p.length === 1) g = { x: p[0].x, v0: sp.v0, v1: sp.v1, pan: false };
  };
  box.addEventListener("pointerdown", (e) => {
    try { box.setPointerCapture(e.pointerId); } catch (_) { /* */ }
    pts.set(e.pointerId, { x: e.clientX });
    start();
    if (pts.size === 1) {
      if (Date.now() - lastTap < 300 && spZoomed()) { spView(0, SP_EMAX); spRedraw(); return; }
      lastTap = Date.now();
      cursor(e.clientX);
    }
  });
  box.addEventListener("pointermove", (e) => {
    if (!pts.has(e.pointerId)) { if (e.pointerType === "mouse" && e.buttons) cursor(e.clientX); return; }
    pts.get(e.pointerId).x = e.clientX;
    if (!g) return;
    const p = [...pts.values()];
    if (g.pinch && p.length >= 2) {
      const a = svgX(p[0].x), b = svgX(p[1].x), d = Math.max(8, Math.abs(a - b));
      const w = ((g.v1 - g.v0) * g.d) / d, f = ((a + b) / 2 - SP_L) / (SP_W - SP_L - 4);
      spView(g.e - f * w, g.e - f * w + w);
      draw();
    } else if (!g.pinch) {
      const dx = svgX(e.clientX) - svgX(g.x);
      if (spZoomed() && (g.pan || Math.abs(dx) > 10)) {
        g.pan = true;
        const de = (dx / (SP_W - SP_L - 4)) * (g.v1 - g.v0);
        spView(g.v0 - de, g.v1 - de);
        draw();
      } else cursor(e.clientX);
    }
  });
  const end = (e) => {
    pts.delete(e.pointerId);
    if (g && g.pinch && pts.size < 2) { g = null; spRedraw(); return; } // marcas e faixa no lugar
    if (g && g.pan && !pts.size) { g = null; spRedraw(); return; }
    if (!pts.size) g = null;
  };
  box.addEventListener("pointerup", end);
  box.addEventListener("pointercancel", end);
}

// ---------------- Medir objeto ----------------
// O mesmo cálculo do Medir objeto do PC (no Go), com o RC102: primeiro o
// fundo sem o objeto, depois o objeto encostado, cada fase com o mesmo tempo.
// O resultado fica guardado no celular. O motor manda o estado a cada segundo
// (evento "measure").
const md = { secs: 120, name: "" };

async function mdOpen() {
  state.rcView = "medir";
  try { state.meas = await call("GetMeasure"); } catch (e) { state.meas = null; }
  render(); $("main").scrollTop = 0;
}
function mdClose() { state.rcView = ""; render(); }

const mdK = (m) => (m && m.bg && m.bg.cpm > 0 ? m.bg.usv / m.bg.cpm : 0); // µSv/h por CPM do fundo
const mdClock = (s) => `${Math.floor(s / 60)}:${pad(s % 60)}`;
const mdUsv = (v) => (v == null || !isFinite(v) ? "—" : usv(Math.abs(v)));

// st: "on" (medindo ou a vez dele), "ok" (pronto) ou "" (ainda não começou)
function mdStep(n, title, sub, val, st, prog) {
  return `<div class="card mstep ${st}"><div class="row"><span class="num">${st === "ok" ? "✓" : n}</span><div class="grow"><div>${esc(title)}</div><div class="small">${esc(sub)}</div></div>${val ? `<span class="m">${val}</span>` : ""}</div>${prog != null ? `<div class="bar"><i style="width:${Math.round(prog * 100)}%"></i></div>` : ""}</div>`;
}

// 3.5.0: a resposta primeiro (é radioativo?), depois quantas vezes o fundo e
// as duas barras; na medição do objeto, o mesmo cartão sem a resposta
function mdResult(m, r, done) {
  const lv = done ? r.level : "";
  const [title, text] = { sim: [T("Radioativo"), T("A diferença para o fundo é clara.")], talvez: [T("Provavelmente um pouco radioativo"), T("Meça por mais tempo para confirmar.")], nada: [T("Igual ao fundo"), T("Nenhuma diferença que dê para separar do fundo.")] }[lv] || ["", ""];
  const bg = m.bg.usv, obj = done && m.obj ? m.obj.usv : bg + r.netUSv, top = Math.max(bg, obj, 1e-9);
  const bar = (name, v, cls) => `<span>${esc(name)}</span><span class="mb"><i class="${cls}" style="width:${Math.max(1, (Math.max(0, v) / top) * 100).toFixed(1)}%"></i></span><b class="mono">${mdUsv(v)}</b>`;
  return `<div class="card mres ${lv}">`
    + (title ? `<b class="vd">${esc(title)}</b><span>${esc(text)}</span>` : `<span class="k">${esc(done ? T("Resultado") : T("Resultado (parcial)"))}</span>`)
    + `<div class="row big"><span class="n">${fmt(r.ratio, 1)}×</span><span class="small">${esc(T("o fundo"))}</span></div>`
    + `<div class="mbars">${bar(T("Fundo"), bg, "")}${bar(T("Objeto"), obj, "o")}</div>`
    + `<span class="small">${esc(T("µSv/h · diferença {0} ± {1}", (r.netUSv < 0 ? "−" : "+") + mdUsv(r.netUSv), mdUsv(r.netErrUSv > 0 ? r.netErrUSv : r.netErr * mdK(m))))}</span>`
    + (done ? `<span class="small">${esc(T("medido por {0} no fundo e {1} no objeto", mdClock((m.bg && m.bg.seconds) || 0), mdClock((m.obj && m.obj.seconds) || 0)))}</span>` : "") + `</div>`;
}

function medir() {
  const m = state.meas || {};
  const ph = m.phase || "";
  let h = "";
  if (!ph) {
    const opt = (s) => `<option value="${s}"${s === md.secs ? " selected" : ""}>${esc(T("{0} min cada fase", s / 60))}</option>`;
    h += `<div class="card"><span class="small">${esc(T("Primeiro o RC102 mede o fundo, com o objeto longe. Depois você encosta o objeto nele e mede pelo mesmo tempo. O app compara os dois e diz se o objeto é radioativo."))}</span></div>`;
    h += `<div class="list"><label class="li sel"><span class="t">${esc(T("Nome da amostra"))}</span><input id="mdName" class="txt" value="${esc(md.name)}" placeholder="${esc(T("Amostra"))}"></label><label class="li sel"><span class="t">${esc(T("Tempo"))}</span><select id="mdSecs">${[60, 120, 300, 600].map(opt).join("")}</select></label></div>`;
    h += `<span class="err" id="mdErr"></span><button class="btn pri" id="mdGo">${esc(T("Medir o fundo"))}</button>`;
    return h;
  }
  if (ph === "pronto" && m.result) return h + mdResult(m, m.result, true) + `<button class="btn pri" id="mdNew">${esc(T("Medir outro objeto"))}</button>`;
  const prog = (el, tot) => Math.min(1, el / Math.max(tot, 1));
  const left = mdClock(Math.max(0, (m.seconds || 0) - (m.elapsed || 0)));
  h += mdStep(1, T("Fundo, sem o objeto"),
    ph === "fundo" ? T("faltam {0} · deixe o objeto longe", left) : T("{0} · pronto", mdClock((m.bg && m.bg.seconds) || 0)),
    m.bg && ph !== "fundo" ? `${mdUsv(m.bg.usv)} µSv/h` : "", ph === "fundo" ? "on" : "ok", ph === "fundo" ? prog(m.elapsed || 0, m.seconds) : null);
  h += mdStep(2, T("Objeto encostado no RC102"),
    ph === "objeto" ? T("faltam {0} · deixe o objeto encostado", left) : ph === "fundo" ? T("depois do fundo: encoste o objeto") : ph === "pronto" ? T("{0} · pronto", mdClock((m.obj && m.obj.seconds) || 0)) : T("encoste o objeto no RC102 e toque em Medir o objeto"),
    "", ph === "objeto" || ph === "fundo-pronto" ? "on" : ph === "pronto" ? "ok" : "", ph === "objeto" ? prog(m.elapsed || 0, m.seconds) : null);
  if (ph === "objeto" && m.live && m.bg && m.elapsed > 0) h += mdResult(m, m.live, false);
  if (ph === "fundo") h += `<button class="btn ghost" id="mdCancel">${esc(T("Cancelar"))}</button>`;
  if (ph === "fundo-pronto") h += `<span class="err" id="mdErr"></span><button class="btn pri" id="mdObj">${esc(T("Medir o objeto"))}</button><button class="btn ghost" id="mdCancel">${esc(T("Cancelar"))}</button>`;
  if (ph === "objeto") h += `<div class="two"><button class="btn ghost" id="mdCancel">${esc(T("Cancelar"))}</button><button class="btn pri" id="mdStop"${(m.elapsed || 0) < 5 ? " disabled" : ""}>${esc(T("Terminar agora"))}</button></div>`;
  if (ph === "pronto") h += `<button class="btn pri" id="mdNew">${esc(T("Medir outro objeto"))}</button>`;
  return h;
}

function bindMedir() {
  const q = (id, f) => { const el = $(id); if (el) el.onclick = f; };
  const act = async (f) => { try { state.meas = await f(); } catch (e) { if ($("mdErr")) $("mdErr").textContent = errText(e); else toast(errText(e)); return; } render(); };
  if ($("mdName")) $("mdName").oninput = () => { md.name = $("mdName").value; };
  if ($("mdSecs")) $("mdSecs").onchange = () => { md.secs = +$("mdSecs").value; };
  q("mdGo", () => act(() => call("StartMeasure", { name: md.name.trim(), device: "radiacode", seconds: md.secs, auto: false, homeBg: false })));
  q("mdObj", () => act(() => call("StartMeasurePhase", "objeto", md.secs, md.name.trim())));
  q("mdStop", () => act(() => call("StopMeasure")));
  q("mdCancel", () => act(() => call("CancelMeasure")));
  q("mdNew", () => act(() => call("CancelMeasure")));
}

// ---------------- Espectrograma ----------------
// O espectro ao longo do tempo, montado no Go com o que o app grava a cada
// minuto (o mesmo do PC): cada linha é um intervalo, de cima (mais antigo)
// para baixo (agora); a cor é a contagem por minuto em cada faixa de energia,
// com as cores originais do PC. Intervalo sem leitura sai mais escuro (média).
const SG_SPANS = { "6h": [6, 120], "24h": [24, 300], "7d": [168, 1800] };
const SG_CMAP = [[0, [6, 6, 26]], [0.15, [26, 26, 168]], [0.35, [31, 111, 224]], [0.5, [25, 195, 214]], [0.65, [78, 227, 106]], [0.78, [242, 227, 58]], [0.9, [242, 139, 43]], [1, [232, 49, 122]]];
const sg = { span: "24h", data: null, max: 1, busy: false, err: "", tip: "" };

function sgCmap(v) {
  v = Math.max(0, Math.min(1, v));
  for (let k = 1; k < SG_CMAP.length; k++) if (v <= SG_CMAP[k][0]) {
    const [a, ca] = SG_CMAP[k - 1], [b, cb] = SG_CMAP[k], u = (v - a) / (b - a);
    return ca.map((c, j) => Math.round(c + (cb[j] - c) * u));
  }
  return SG_CMAP[SG_CMAP.length - 1][1];
}

function sgOpen() { state.rcView = "sgram"; sg.tip = ""; render(); $("main").scrollTop = 0; sgLoad(); }

async function sgLoad() {
  if (sg.busy) return;
  sg.busy = true; sg.err = "";
  const [h, row] = SG_SPANS[sg.span], to = Date.now();
  try {
    const d = await call("GetRcSpectrogram", to - h * 3600e3, to, row, 1500);
    sg.data = d && d.rows ? d : null;
    // a cor vai até o 99,5% (um pico raro não apaga o resto)
    const v = [];
    if (sg.data) for (const r of sg.data.rows) if (r) for (const x of r) if (x > 0) v.push(x);
    v.sort((a, b) => a - b);
    sg.max = v.length ? v[Math.min(v.length - 1, Math.floor(v.length * 0.995))] : 1;
  } catch (e) { sg.err = errText(e); sg.data = null; }
  sg.busy = false;
  if (state.tab === "rc102" && state.rcView === "sgram") render();
}

function sgram() {
  const seg = (k, t) => pick(`data-sgs="${k}"`, sg.span === k, t);
  const d = sg.data;
  const any = d && d.rows.some(Boolean);
  let h = "";
  h += `<div class="chips"><span class="seg">${seg("6h", T("6 h"))}${seg("24h", T("24 h"))}${seg("7d", T("7 dias"))}</span></div>`;
  if (sg.err) h += `<div class="card"><span class="err">${esc(sg.err)}</span></div>`;
  h += `<div class="card sgc">`;
  if (!d) h += `<span class="small">${esc(sg.busy ? T("Montando o espectrograma…") : T("Sem dados."))}</span>`;
  else {
    const t0 = d.from, t1 = d.to, long = t1 - t0 > 26 * 3600e3;
    const lbl = (t) => (long ? ddmm(t) + " " : "") + hhmm(t);
    h += `<div class="sgwrap"><div class="sgy"><span>${lbl(t0)}</span><span>${lbl((t0 + t1) / 2)}</span><span>${esc(T("agora"))}</span></div><canvas id="sgCv"></canvas></div>`
      + `<div class="sgx"><span>0</span><span>500</span><span>1000</span><span>1500 keV</span></div>`
      + `<div class="sgl"><span>${esc(T("pouco"))}</span><i style="background:linear-gradient(90deg,${SG_CMAP.map(([p, c]) => `rgb(${c}) ${p * 100}%`).join(",")})"></i><span>${esc(T("muito"))}</span></div>`;
    if (!any) h += `<span class="small">${esc(T("Nada gravado nesse período. O app grava o espectro a cada minuto com o RC102 conectado."))}</span>`;
  }
  h += `<div class="small" id="sgTip">${sg.tip || esc(T("Toque para ver a hora, a energia e a contagem."))}</div></div>`;
  h += ask("sgAsk", T("Como ler este gráfico"));
  return h;
}

function bindSgram() {
  const q = (id, f) => { const el = $(id); if (el) el.onclick = f; };
  q("sgAsk", () => askSheet(T("Como ler este gráfico"), [T("De cima (mais antigo) para baixo (agora). A cor é a contagem por minuto em cada energia: um isótopo aparece como uma faixa em pé, e a chuva acende tudo de uma vez.")]));
  document.querySelectorAll("[data-sgs]").forEach((b) => (b.onclick = () => { if (sg.span === b.dataset.sgs) return; sg.span = b.dataset.sgs; sg.data = null; sg.tip = ""; render(); sgLoad(); }));
  const cv = $("sgCv"), d = sg.data;
  if (!cv || !d) return;
  const W = d.bins, H = d.rows.length;
  cv.width = W; cv.height = H;
  const g = cv.getContext("2d"), img = g.createImageData(W, H), lm = Math.log1p(sg.max);
  for (let y = 0; y < H; y++) {
    const row = d.rows[y], dim = d.gap[y] ? 0.5 : 1;
    for (let x = 0; x < W; x++) {
      const o = (y * W + x) * 4;
      if (!row) { img.data[o] = 13; img.data[o + 1] = 16; img.data[o + 2] = 18; img.data[o + 3] = 255; continue; }
      const [r, gg, b] = sgCmap(Math.log1p(row[x]) / lm);
      img.data[o] = r * dim; img.data[o + 1] = gg * dim; img.data[o + 2] = b * dim; img.data[o + 3] = 255;
    }
  }
  g.putImageData(img, 0, 0);
  const move = (ev) => {
    const r = cv.getBoundingClientRect();
    const k = Math.floor(((ev.clientY - r.top) / r.height) * H), e = Math.max(0, ((ev.clientX - r.left) / r.width) * d.eMax);
    if (k < 0 || k >= H) return;
    const a = d.from + k * d.rowSec * 1000, b = a + d.rowSec * 1000;
    const when = (d.to - d.from > 26 * 3600e3 ? ddmm(a) + " " : "") + hhmm(a) + "–" + hhmm(b);
    const row = d.rows[k];
    const bin = Math.min(d.bins - 1, Math.floor((e / d.eMax) * d.bins));
    sg.tip = esc(row ? T("{0} · {1} keV · {2} por minuto · {3} cps no total", when, fmt(e, 0), fmt(row[bin], row[bin] < 10 ? 2 : 1), fmt(d.cps[k], 1)) : T("{0} · sem dados", when));
    $("sgTip").innerHTML = sg.tip;
  };
  cv.addEventListener("pointerdown", (e) => { cv.setPointerCapture(e.pointerId); move(e); });
  cv.addEventListener("pointermove", (e) => { if (e.buttons || e.pointerType === "touch") move(e); });
}

async function reconnectRc() {
  try { state.rc = await call("ReconnectRadiacode"); toast(T("Reconectando ao RC102…")); } catch (e) { toast(errText(e)); }
  render();
}

function releaseSheet() {
  sheet(`<h3>${esc(T("Soltar o RC102?"))}</h3><p>${esc(T("O celular desconecta o Bluetooth para o PC poder usar o RC102. Ele não tenta conectar de novo até você tocar em \"Pegar o RC102\"."))}</p>`
    + `<div class="tl"><i style="background:var(--accent)"></i><span>${esc(T("Nada se perde: o RC102 guarda o histórico e o PC lê quando conectar."))}</span><i style="background:var(--info)"></i><span>${esc(T("O que o celular já gravou vai para o PC pela nuvem."))}</span></div>`
    + `<button class="btn pri" id="bRelOk">${esc(T("Soltar o RC102"))}</button><button class="btn ghost" onclick="closeSheet()">${esc(T("Cancelar"))}</button>`);
  $("bRelOk").onclick = async () => { closeSheet(); await nat("owner", "pc"); setTimeout(refreshRc, 600); };
}

// 19/11 (ACE): saiu às 5:30 e só tocou às 7:02: ajusta a hora da saída
function sinceSheet() {
  const w = state.where;
  if (!w || !w.open) return;
  const cur = new Date(w.open.from);
  const v = String(cur.getHours()).padStart(2, "0") + ":" + String(cur.getMinutes()).padStart(2, "0");
  sheet(`<h3>${esc(T("Que horas você saiu de casa?"))}</h3><p>${esc(T("As leituras desde essa hora contam como fora de casa e saem do fundo da casa."))}</p>`
    + `<input class="txt" id="sinceT" type="time" value="${v}">`
    + `<button class="btn pri" id="bSinceOk">${esc(T("Salvar"))}</button><button class="btn ghost" onclick="closeSheet()">${esc(T("Cancelar"))}</button>`);
  $("bSinceOk").onclick = async () => {
    const m = /^(\d{1,2}):(\d{2})/.exec($("sinceT").value || "");
    if (!m) return;
    const d = new Date();
    d.setHours(+m[1], +m[2], 0, 0);
    if (d.getTime() > Date.now()) d.setDate(d.getDate() - 1); // depois de agora: foi ontem
    try {
      await call("SavePeriod", Object.assign({}, w.open, { from: d.getTime() }));
      state.where = await call("GetWhereabouts");
      loadPeriods();
      closeSheet();
      toast(T("Saída ajustada para {0}", when(d.getTime())));
    } catch (e) { toast(errText(e)); }
    render();
  };
}

async function toggleAway() {
  try {
    const leaving = !(state.where && state.where.open);
    if (leaving && (state.perms || {}).location === false && !state.locAsked) {
      // 3.4.0: a trilha começa junto com o "Saí de casa"; a permissão é pedida uma vez
      state.locAsked = true;
      let tp = null;
      try { tp = await call("GetTrackPrefs"); } catch (e) { /* */ }
      if (!tp || tp.auto) { try { state.perms = await nat("askLocation"); } catch (e) { /* */ } }
    }
    state.where = leaving ? await call("LeaveHome", false, true) : await call("SetWhere", "casa", "comigo", "");
    loadPeriods();
  } catch (e) { toast(errText(e)); }
  render();
}

function bindChart() {
  const svg = $("chSvg");
  if (!svg) return;
  const c = state.chart;
  const pts = rcSeries().pts.filter(Boolean);
  const move = (ev) => {
    const r = svg.getBoundingClientRect();
    const t = c.from + ((ev.clientX - r.left) / r.width) * (c.to - c.from);
    let best = null;
    for (const p of pts) if (!best || Math.abs(p[0] - t) < Math.abs(best[0] - t)) best = p;
    if (!best) return;
    const sc = chScale(pts.map((p) => p[1]));
    const x = ((best[0] - c.from) / (c.to - c.from)) * CH_W, y = sc.y(best[1]);
    $("chCur").removeAttribute("hidden");
    $("chLine").setAttribute("x1", x); $("chLine").setAttribute("x2", x);
    $("chDot").setAttribute("cx", x); $("chDot").setAttribute("cy", y);
    $("chTip").classList.add("on");
    $("chTip").textContent = `${hhmm(best[0])} · ${usv(best[1])} µSv/h`;
  };
  svg.addEventListener("pointerdown", (e) => { svg.setPointerCapture(e.pointerId); move(e); });
  svg.addEventListener("pointermove", (e) => { if (e.buttons || e.pointerType === "touch") move(e); });
  // soltou: o cursor some depois de 4 s e a tela volta a atualizar ao vivo
  const done = () => {
    clearTimeout(chHide);
    chHide = setTimeout(() => {
      const cur = $("chCur");
      if (!cur) return;
      cur.setAttribute("hidden", "");
      $("chTip").classList.remove("on"); $("chTip").textContent = chLabel();
      if (state.tab === "agora" && $("sheet").hidden) render();
    }, 4000);
  };
  svg.addEventListener("pointerup", done);
  svg.addEventListener("pointercancel", done);
}
let chHide = 0;

// ---------------- Alertas ----------------
// junta os alertas do mesmo episódio numa linha, como o PC (frontend/dist/alertas.js,
// groupEpisodes): mesmo aparelho, um começando até 1 min depois do outro acabar
// (15 min se caiu a conexão); vale o nível mais alto e o maior pico
const LVL_RANK = { atencao: 1, alarme: 2, perigo: 3 };
const lvlOf = (e) => (e.level === "alarme" || e.level === "perigo" ? e.level : "atencao");
function episodes(list) {
  const asc = list.slice().sort((x, y) => x.time - y.time);
  const now = Date.now();
  const eps = [];
  let cur = null;
  for (const e of asc) {
    const end = e.active ? now : (e.end || e.time);
    const gap = cur && cur.endReason && cur.endReason !== "app fechado" ? 15 * 60e3 : 60e3;
    if (cur && !!e.demo === cur.demo && !!e.retro === cur.retro && (e.device || "") === cur.device && (e.fp || "") === cur.fp && e.time <= cur.until + gap) {
      cur.ms.push(e);
      if (end >= cur.until) cur.endReason = e.endReason || "";
      cur.until = Math.max(cur.until, end);
      continue;
    }
    cur = { ms: [e], until: end, demo: !!e.demo, retro: !!e.retro, device: e.device || "", fp: e.fp || "", endReason: e.endReason || "" };
    eps.push(cur);
  }
  return eps.map((g) => {
    const ms = g.ms;
    if (ms.length === 1) return ms[0];
    const top = ms.reduce((b, x) => (LVL_RANK[lvlOf(x)] > LVL_RANK[lvlOf(b)] ? x : b), ms[0]);
    const pk = ms.reduce((b, x) => ((x.peak || 0) > (b.peak || 0) ? x : b), ms[0]);
    const active = ms.some((x) => x.active);
    const ended = ms.every((x) => x.end || x.active);
    return Object.assign({}, top, {
      time: ms[0].time, end: active || !ended ? 0 : Math.max(...ms.map((x) => x.end)), active,
      peak: pk.peak, peakUSv: pk.peakUSv, peakAt: pk.peakAt, endReason: g.endReason,
    });
  }).sort((x, y) => y.time - x.time);
}

// 3.2.0: separado por dia (Hoje, Ontem, 12/12), com filtro por aparelho
// ("Todos" porque mais aparelhos vão entrar); o alerta que ainda está valendo
// fica em cima, com contorno e "agora"; os outros mostram começo e fim
const AL_DEV = { radiacode: "RC102", gmc: "GMC-800" };
const alDev = (e) => (e.device === "radiacode" ? "radiacode" : "gmc");
function alDay(ms) {
  const d = new Date(ms), t = new Date();
  if (sameDay(ms, t)) return T("Hoje");
  t.setDate(t.getDate() - 1);
  if (d.toDateString() === t.toDateString()) return T("Ontem");
  return ddmm(ms);
}
// 3.6.2 (ACE, 21/12): o alerta marcado como falso positivo continua na lista,
// com o ícone vazado e a etiqueta "falso positivo" (vem à parte, por
// GetFalsePosAlerts, e não entra em conta nenhuma)
const SH_HOLLOW = {
  atencao: '<path d="M8 1.9 14.6 14H1.4Z"/>',
  alarme: '<path d="M8 1.3 14.7 8 8 14.7 1.3 8Z"/>',
  perigo: '<path d="M5.2 1.5h5.6l3.7 3.7v5.6l-3.7 3.7H5.2l-3.7-3.7V5.2Z"/>',
};
const shHollow = (lv) => `<svg viewBox="0 0 16 16" fill="none" stroke="${COL[lv]}" stroke-width="1.6" stroke-linejoin="round" aria-hidden="true">${SH_HOLLOW[lv]}</svg>`;
const fpTag = () => `<span class="fpTag">${esc(T("falso positivo"))}</span>`;
function alRow(e) {
  const lv = lvlOf(e);
  const peak = e.device === "radiacode" ? e.peak : e.peakUSv;
  const dur = e.end ? Math.max(1, Math.round((e.end - e.time) / 60000)) : 0;
  const hr = e.active ? hhmm(e.time) + "–" : e.end ? hhmm(e.time) + "–" + hhmm(e.end) : hhmm(e.time);
  const sub = [peak ? T("pico {0} µSv/h", usv(peak)) : "", dur && !e.active ? T("{0} min", dur) : "", e.endReason ? T(e.endReason) : "", e.fp ? T("fora das contas") : ""].filter(Boolean).join(" · ");
  const ico = e.fp ? shHollow(lv) : `<svg viewBox="0 0 16 16" fill="${COL[lv]}">${SH[lv]}</svg>`;
  return `<button class="ev${e.fp ? " fp" : ""}" data-al="${esc(e.id)}">${ico}<span class="t">${esc(LBL()[lv])} · ${AL_DEV[alDev(e)]}${e.fp ? " " + fpTag() : ""}${e.active ? ` <span class="live" style="color:${COL[lv]};border-color:${COL[lv]}">${esc(T("agora"))}</span>` : ""}</span><span class="r">${hr}</span>`
    + `<span class="s">${esc(sub)}</span></button>`;
}
function alertas() {
  const f = state.alFilter || "";
  let h = `<div class="flt">${[["", T("Todos")], ["radiacode", "RC102"], ["gmc", "GMC-800"]].map(([k, t]) => `<button data-alf="${k}" class="${f === k ? "on" : ""}">${esc(t)}</button>`).join("")}</div>`;
  const evs = episodes(state.events.filter((e) => e.kind === "alerta")).filter((e) => !f || alDev(e) === f).slice(0, 200);
  if (!evs.length) return h + `<div class="empty">${esc(f ? T("Nenhum alerta do {0}.", AL_DEV[f]) : T("Nenhum alerta ainda."))}</div>`;
  const act = evs.filter((e) => e.active);
  if (act.length) {
    const lv = act.reduce((b, e) => (LVL_RANK[lvlOf(e)] > LVL_RANK[b] ? lvlOf(e) : b), "atencao");
    h += `<div class="gh">${esc(T("Agora"))}</div><div class="list" style="border-color:${COL[lv]}99">${act.map(alRow).join("")}</div>`;
  }
  let day = "", open = false;
  for (const e of evs) {
    if (e.active) continue;
    const d = alDay(e.time);
    if (d !== day) { if (open) h += "</div>"; h += `<div class="gh">${esc(d)}</div><div class="list">`; day = d; open = true; }
    h += alRow(e);
  }
  return h + (open ? "</div>" : "");
}

// ---------------- Detalhes do alerta (3.1.0) ----------------
// tocar num alerta da lista abre os detalhes: quando foi, pico, dose no trecho,
// quantas vezes o fundo de casa, as leituras em volta (as mesmas do detalhe do
// alerta no PC, GetAlertDetail) e onde você estava. Só mostra o que está
// gravado: não recalcula nem filtra leitura nenhuma.
const ad = { ev: null, d: null, err: "", seq: 0, timer: 0 };
function adOpen(id) {
  const ev = episodes(state.events.filter((e) => e.kind === "alerta")).find((e) => String(e.id) === String(id));
  if (!ev) return;
  ad.ev = ev; ad.d = null; ad.err = "";
  state.alertView = String(id);
  render();
  $("main").scrollTop = 0;
  adLoad();
  clearInterval(ad.timer);
  // alerta ainda valendo: as leituras andam a cada 5 s
  ad.timer = setInterval(() => { if (state.alertView && ad.ev && ad.ev.active) { loadEvents(); adLoad(); } }, 5000);
}
function adClose() { clearInterval(ad.timer); ad.timer = 0; state.alertView = ""; ad.ev = null; ad.d = null; render(); }
async function adLoad() {
  const my = ++ad.seq, id = ad.ev && ad.ev.id;
  let d = null, err = "";
  try { d = await call("GetAlertDetail", id); } catch (e) { err = errText(e); }
  if (my !== ad.seq || !state.alertView) return;
  ad.d = d; ad.err = err;
  adRender();
}
// redesenha a tela do alerta, mas não com o dedo na tela (o toque se perderia)
function adRender() {
  if (!state.alertView || state.tab !== "alertas" || !$("sheet").hidden) return;
  if (touching) { clearTimeout(adRender.t); adRender.t = setTimeout(adRender, 250); return; }
  render();
}

// µSv recebidos entre a e b: soma taxa × tempo. Com os segundos (até 10 s
// entre um e outro); senão, o valor de cada minuto na parte dele que cai no
// trecho. null = sem leitura no trecho.
function adDose(d, a, b) {
  const secs = (d.seconds || []).filter((p) => p.t >= a && p.t <= b);
  // os segundos chegam afinados (o maior de cada grupo) acima de 1500 pontos:
  // aí a soma pelos segundos sairia maior; usa os minutos
  if (secs.length > 1 && secs.length < 1500 && d.detailed) {
    let s = 0;
    for (let i = 1; i < secs.length; i++) {
      const dt = secs[i].t - secs[i - 1].t;
      if (dt > 0 && dt <= 10e3) s += ((secs[i].cpm + secs[i - 1].cpm) / 2) * (dt / 3600e3);
    }
    return s;
  }
  let s = 0, any = false;
  for (const p of d.minutes || []) {
    const ov = Math.min(b, p.t + 60e3) - Math.max(a, p.t);
    if (ov > 0) { s += p.cpm * (ov / 3600e3); any = true; }
  }
  return any ? s : null;
}

// onde estava o aparelho do alerta (trechos "fora de casa")
function adWhere(e) {
  const rc = e.device === "radiacode";
  const p = (state.periods || []).find((x) => e.time >= x.from && (!x.to || e.time < x.to));
  if (!p) return T("em casa");
  const loc = rc ? p.radiacode : p.gmc;
  const s = loc === "casa" ? T("em casa (você estava fora)") : T("fora de casa, com você");
  return p.name ? s + " · " + p.name : s;
}

function adChart(d, e, col) {
  const W = 300, H = 110, L = 0;
  const secs = d.seconds || [], mins = d.minutes || [];
  const t0 = d.from, t1 = Math.max(d.to, t0 + 60e3);
  if (!secs.length && !mins.length) return `<div class="empty">${esc(T("Sem leituras gravadas em volta do alerta."))}</div>`;
  const peakV = e.device === "radiacode" ? e.peak : e.peakUSv || 0;
  let top = Math.max(d.limit || 0, peakV || 0);
  for (const p of secs) top = Math.max(top, p.cpm);
  for (const p of mins) top = Math.max(top, p.cpm);
  top = top * 1.12 || 1;
  const x = (t) => L + Math.max(0, Math.min(W - L, ((t - t0) / (t1 - t0)) * (W - L)));
  const y = (v) => H - 2 - (Math.min(top, Math.max(0, v)) / top) * (H - 6);
  let g = "";
  for (let i = 0; i <= 2; i++) { const gy = (y(top * i / 2)).toFixed(1); g += `<line x1="0" x2="${W}" y1="${gy}" y2="${gy}" stroke="#232A31"/>`; }
  const xa = x(e.time), xb = x(d.end);
  g += `<rect x="${xa.toFixed(1)}" y="0" width="${Math.max(1.5, xb - xa).toFixed(1)}" height="${H}" fill="${col}" fill-opacity=".13"/>`;
  if (d.limit) { const yl = y(d.limit).toFixed(1); g += `<line x1="0" x2="${W}" y1="${yl}" y2="${yl}" stroke="${col}" stroke-dasharray="4 4" opacity=".8"/>`; }
  const stroke = e.device === "radiacode" ? "#F472B6" : "#5EC8F2";
  if (mins.length) {
    let p1 = "";
    mins.forEach((p, i) => {
      const a = x(Math.max(p.t, t0)), b = x(p.t + 60e3), yy = y(p.cpm).toFixed(1);
      p1 += `${i && mins[i - 1].t + 60e3 === p.t ? "L" : "M"}${a.toFixed(1)} ${yy}L${b.toFixed(1)} ${yy}`;
    });
    g += secs.length ? `<path d="${p1}" fill="none" stroke="#8C969E" stroke-opacity=".55" stroke-width="1.3"/>` : `<path d="${p1}" fill="none" stroke="${stroke}" stroke-width="1.8"/>`;
  }
  if (secs.length > 1) {
    const p2 = secs.map((p, i) => (i && p.t - secs[i - 1].t <= 10e3 ? "L" : "M") + `${x(p.t).toFixed(1)} ${y(p.cpm).toFixed(1)}`).join("");
    g += `<path d="${p2}" fill="none" stroke="${stroke}" stroke-width="1.5" stroke-linejoin="round"/>`;
  }
  if (peakV && e.peakAt) g += `<circle cx="${x(e.peakAt).toFixed(1)}" cy="${y(peakV).toFixed(1)}" r="3.2" fill="${col}"/>`;
  const fmtT = t1 - t0 <= 20 * 60e3 ? (t) => hhmm(t) + ":" + pad(new Date(t).getSeconds()) : hhmm;
  const ylab = `<div class="adY"><span>${usv(top)}</span><span>${usv(top / 2)}</span><span>0</span></div>`;
  return `<div class="adPlot">${ylab}<svg viewBox="0 0 ${W} ${H}" preserveAspectRatio="none" role="img" aria-label="${esc(T("Leituras em volta do alerta"))}">${g}</svg></div>`
    + `<div class="ax"><span>${fmtT(t0)}</span><span>${fmtT((t0 + t1) / 2)}</span><span>${fmtT(t1)}</span></div>`
    + `<div class="adKey"><span><i style="border-color:${stroke}"></i>${esc(secs.length > 1 ? T("leitura ao vivo (µSv/h)") : T("valor do minuto (µSv/h)"))}</span>`
    + (secs.length > 1 && mins.length ? `<span><i style="border-color:#8C969E"></i>${esc(T("valor do minuto"))}</span>` : "")
    + (d.limit ? `<span><i style="border-color:${col};border-top-style:dashed"></i>${esc(T("limite {0}", usv(d.limit)))}</span>` : "")
    + `<span><b style="background:${col}"></b>${esc(T("alerta"))}</span></div>`;
}

function alertaDet() {
  const e = ad.ev, d = ad.d;
  const lv = lvlOf(e), col = COL[lv];
  const rc = e.device === "radiacode";
  let h = "";
  const end = e.active ? Date.now() : e.end || (d && d.end) || 0;
  const dur = end ? Math.max(1, Math.round((end - e.time) / 60000)) : 0;
  const day = sameDay(e.time, Date.now()) ? T("hoje") : ddmm(e.time);
  const span = e.active ? T("{0} desde {1} · {2} min", day, hhmm(e.time), dur) : end ? T("{0} {1}–{2} · {3} min", day, hhmm(e.time), hhmm(end), dur) : `${day} ${hhmm(e.time)}`;
  h += `<div class="small mono">${e.active ? `<b style="color:${col}">${esc(T("agora"))}</b> · ` : ""}${esc(span)}${e.fp ? " " + fpTag() : ""}</div>`;
  if (e.fp) {
    h += `<div class="fpBan">${shHollow(lv)}<div><b>${esc(e.fpAt ? T("Marcado como falso positivo em {0}.", ddmm(e.fpAt)) : T("Marcado como falso positivo."))}</b> `
      + `${esc(T("Leitura errada do aparelho, não radiação. Fica de fora da dose, dos picos, da contagem de alertas e do PDF."))}</div></div>`;
  }
  if (!d) return h + `<div class="empty">${esc(ad.err || T("carregando…"))}</div>`;
  const de = d.event || e;
  const peakV = rc ? e.peak : e.peakUSv || de.peakUSv || 0;
  const peakAt = e.peakAt || de.peakAt || 0;
  const dose = adDose(d, e.time, end || d.end);
  const bg = rc ? ((state.rc && state.rc.stats) || {}).bgUSv : 0;
  h += `<div class="three">`
    + `<div class="card"><span class="k">${esc(T("Pico"))}</span><span class="v" style="color:${e.fp ? "#8C969E" : col}">${peakV ? usv(peakV) : "—"}</span><span class="d">${peakV ? esc(peakAt ? T("µSv/h às {0}", hhmm(peakAt)) : "µSv/h") : "&nbsp;"}</span></div>`
    + `<div class="card"><span class="k">${esc(T("Dose no trecho"))}</span><span class="v">${dose != null ? fmt(dose, dose < 0.1 ? 3 : dose < 10 ? 2 : 1) : "—"}</span><span class="d">µSv</span></div>`
    + `<div class="card"><span class="k">${esc(T("Casa"))}</span><span class="v">${bg > 0 ? usv(bg) : "—"}</span><span class="d">${bg > 0 && peakV ? esc(T("µSv/h · pico {0}×", fmt(peakV / bg, peakV / bg < 10 ? 1 : 0))) : "µSv/h"}</span></div>`
    + `</div>`;
  h += `<div class="card"><span class="k">${esc(T("Leituras em volta do alerta"))}</span>${adChart(d, e, col)}</div>`;
  const ep = d.episode;
  const kv = (k, v) => `<div class="kv"><span>${esc(k)}</span><span>${esc(v)}</span></div>`;
  let rows = kv(T("Onde"), adWhere(e));
  if (d.limit) rows += kv(T("Limite"), usv(d.limit) + " µSv/h");
  if (ep && ep.n) rows += kv(T("Mínimo e média no trecho"), `${usv(ep.min)} · ${usv(ep.mean)} µSv/h`);
  if (e.endReason) rows += kv(T("Terminou porque"), T(e.endReason));
  h += `<div class="card">${rows}</div>`;
  const notes = [];
  if (!(d.seconds || []).length) notes.push(T("Só há o valor de cada minuto deste alerta."));
  else if (!d.detailed) notes.push(T("A leitura ao vivo não cobre o alerta inteiro: no resto vale o valor do minuto."));
  if (ep && ep.alerts > 1) notes.push(T("Faz parte de um episódio de {0} alertas, {1}–{2}.", ep.alerts, hhmm(ep.from), hhmm(ep.to)));
  if (notes.length) h += `<div class="small">${notes.map(esc).join(" ")}</div>`;
  // alerta encerrado: pode ser marcado como falso positivo (3.1.2)
  if (e.fp) h += `<button class="btn fpBtn" id="adFp">${esc(T("Desfazer falso positivo"))}<span>${esc(T("O alerta volta a contar, aqui e no PC"))}</span></button>`;
  else if (!e.active && e.end) h += `<button class="btn fpBtn" id="adFp">${esc(T("Falso positivo"))}<span>${esc(T("Leitura errada do aparelho, não radiação"))}</span></button>`;
  return h;
}

// ---------------- falso positivo (3.1.2) ----------------
// o alerta que não foi radiação (leitura torta do aparelho): sai das contas no
// celular e no PC (na lista fica vazado desde a 3.6.2), e no RC102 o minuto é
// refeito sem a leitura errada. Desfaz no próprio alerta ou em Ajustes › Falsos positivos.
function fpSheet(e) {
  const lv = lvlOf(e), rc = e.device === "radiacode";
  const peak = rc ? e.peak : e.peakUSv;
  let p = `<p>${esc(T("O alerta de {0} das {1} continua na lista, vazado, mas sai da dose, dos picos, das contas e do PDF, no celular e no PC.", LBL()[lv], hhmm(e.time)))}</p>`;
  if (rc && peak) p += `<p>${esc(T("O minuto {0} é refeito sem a leitura de {1} µSv/h.", hhmm(e.peakAt || e.time), usv(peak)))}</p>`;
  p += `<p>${esc(T("Dá para desfazer no próprio alerta ou em Ajustes › Falsos positivos."))}</p>`;
  sheet(`<h3>${esc(T("Marcar como falso positivo?"))}</h3>${p}<span class="err" id="fpErr"></span><button class="btn pri" id="fpOk">${esc(T("Marcar"))}</button><button class="btn ghost" onclick="closeSheet()">${esc(T("Cancelar"))}</button>`);
  $("fpOk").onclick = async () => {
    $("fpOk").disabled = true;
    let f;
    try { f = await call("MarkFalsePositive", e.id); } catch (x) { $("fpErr").textContent = errText(x); $("fpOk").disabled = false; return; }
    closeSheet();
    await fpReopen((x) => x.fp === f.id);
    toast(T("Marcado como falso positivo"), T("Desfazer"), () => fpUndo(f.id));
  };
}
async function fpUndo(id) {
  const was = state.events.find((x) => x.fp === id);
  try { await call("UnmarkFalsePositive", id); } catch (x) { toast(errText(x)); return; }
  toast(T("O alerta voltou a contar."));
  // desfeito: volta a ser um alerta comum (às vezes junto do episódio dele)
  if (state.alertView) await fpReopen((x) => !x.fp && was && (x.device || "") === (was.device || "") && x.time <= was.time && was.time <= (x.end || x.time));
  else await loadEvents();
  if (state.tab === "ajustes") await loadFps();
  render();
}
// depois de marcar ou desfazer com o detalhe aberto, ele continua no mesmo
// alerta (que troca de id: o falso positivo tem id negativo)
async function fpReopen(match) {
  adClose();
  await loadEvents();
  const ev = episodes(state.events.filter((e) => e.kind === "alerta")).find(match);
  if (ev) adOpen(ev.id);
  else render();
}
async function loadFps() {
  try { state.fps = (await call("GetFalsePositives")) || []; } catch (x) { state.fps = []; }
}
function fpUndoSheet(id) {
  if ((state.fps || []).some((x) => x.id === id)) fpUndoAsk(id);
}
function fpUndoAsk(id) {
  sheet(`<h3>${esc(T("Desfazer o falso positivo?"))}</h3><p>${esc(T("O alerta volta a contar no celular e no PC, e o minuto volta como estava."))}</p><button class="btn pri" id="fpUn">${esc(T("Desfazer"))}</button><button class="btn ghost" onclick="closeSheet()">${esc(T("Cancelar"))}</button>`);
  $("fpUn").onclick = () => { closeSheet(); fpUndo(id); };
}

// ---------------- Ajustes ----------------
function li(t, s, r, id) {
  const right = r === "on" || r === "off" ? `<span class="sw ${r === "on" ? "on" : ""}"></span>` : r ? `<span class="r">${r}</span>` : "";
  return `<button class="li"${id ? ` id="${id}"` : ""}><span class="t">${esc(t)}</span>${s ? `<span class="s">${esc(s)}</span>` : ""}${right}</button>`;
}

const SOUNDS = () => ({ sirene: T("Sirene"), bipes: T("Bipes"), mudo: T("Mudo") });

function cloudLine() {
  const c = state.cloud;
  if (!c) return [T("Nuvem (Google Drive)"), T("carregando…")];
  const st = {
    off: T("desligada"), wait: T("esperando"), ok: T("em dia"), send: T("enviando…"), offline: T("sem internet"),
    login: T("entre com o Google de novo"), clock: T("relógio do celular errado"), err: T("erro"), dup: T("pausada: aparelho copiado?"),
    old: T("nuvem do formato antigo"), vault: T("esperando a chave"),
  }[c.state] || c.state;
  const last = c.lastSync ? " · " + T("último envio {0}", when(c.lastSync)) : "";
  return [T("Nuvem (Google Drive)"), st + last + (c.err ? " · " + c.err : "")];
}

// 3.2.0: seções com ícone, o valor de cada ajuste à direita e o
// "Sincronizar" como botão na linha da nuvem. "Aparelho" saiu: Soltar e
// Reconectar ficam no Agora e na aba RC102; "Esquecer o RC102" vai pro fim,
// em vermelho, porque desfaz o pareamento.
const SEC_ICO = {
  alarme: '<path d="M4 11V7a4 4 0 0 1 8 0v4l1 1.5H3z"/><path d="M6.5 14h3"/>',
  nuvem: '<path d="M4.5 12.5h7a3 3 0 0 0 .3-6 4 4 0 0 0-7.6 1 2.5 2.5 0 0 0 .3 5z"/>',
  celular: '<rect x="4.5" y="1.5" width="7" height="13" rx="1.5"/>',
  fp: '<path d="M8 1.5 14.5 13H1.5Z"/><path d="M5.8 8.6 7.3 10l3-3"/>',
  sobre: '<circle cx="8" cy="8" r="6.5"/><path d="M8 7.2V11M8 5v.2"/>',
  trilha: '<circle cx="4" cy="12" r="1.5"/><circle cx="12" cy="4" r="1.5"/><path d="M5.5 12h4a2 2 0 0 0 0-4h-3a2 2 0 0 1 0-4h4"/>',
};
const sec = (k, t) => `<div class="sec"><i><svg viewBox="0 0 16 16" fill="none" stroke="#E7ECEF" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">${SEC_ICO[k]}</svg></i>${esc(t)}</div>`;
// uma linha de ajuste: com id, a linha toda é um botão; "right" vai à direita
function set(t, s, right, id, cls) {
  const tag = id ? "button" : "div";
  return `<${tag} class="set${cls ? " " + cls : ""}"${id ? ` id="${id}"` : ""}><span class="tx"><span class="t">${esc(t)}</span>${s ? `<small>${esc(s)}</small>` : ""}</span>${right || ""}</${tag}>`;
}
const val = (v) => `<span class="val">${esc(v)} ›</span>`;
const sw = (on) => `<span class="sw ${on ? "on" : ""}"></span>`;

function ajustes() {
  const rc = state.rc || {}, s = state.settings || {}, lim = rc.limits || {};
  let h = sec("alarme", T("Alarme")) + `<div class="list">`;
  h += set(T("Som do alarme"), T("O perigo tem som próprio, como no PC"), val(SOUNDS()[s.alarmSound || "sirene"] || ""), "sSound");
  h += set(T("Testar o alarme"), T("Toca 5 s no volume de alarme"), `<button class="btn sm" id="sTest">${esc(T("Testar"))}</button>`);
  h += set(T("Limites"), T("atenção {0} · alarme {1} µSv/h", usv(lim.attn || 0), usv(lim.alarm || 0)), val(""), "sRcAlarms");
  h += `</div>`;
  const c = state.cloud, cloudOn = c && c.state !== "off";
  const [ct, cs] = cloudLine();
  h += sec("nuvem", T("Nuvem")) + `<div class="list">`;
  h += `<div class="set"><button class="tx" id="sCloudTx"><span class="t">${esc(ct)}</span><small>${esc(cs)}</small></button>`
    + (cloudOn ? `<button class="btn sm" id="sSync">${esc(T("Sincronizar"))}</button>` : "")
    + `<button id="sCloud" aria-label="${esc(cloudOn ? T("Desligar a nuvem") : T("Ligar a nuvem"))}">${sw(cloudOn)}</button></div>`;
  if (cloudOn) h += set(T("Na rede móvel"), CELL()[s.cloudCell || ""], val(""), "sCell");
  h += `</div>`;
  const p = state.perms || {};
  h += sec("celular", T("Celular")) + `<div class="list">`;
  h += set(T("Sem restrição de bateria"), T("Sem isso, alguns celulares fecham o app de madrugada"), sw(p.battery), "sBattery");
  h += set(T("Alarme por cima da tela bloqueada"), "", sw(p.fullScreen !== false), "sFull");
  h += set(T("Visual de vidro"), T("Barra, topo e folhas translúcidos. Desligue se o celular ficar lento"), sw(glass.on), "sGlass");
  h += set(T("Idioma"), "", val(lang === "en" ? "English" : "Português"), "sLang");
  if (state.wAlpha) h += set(T("Fundo dos widgets"), T("Quanto o papel de parede aparece atrás deles"), val(T("{0}% fechado", state.wAlpha)), "sWAlpha");
  h += `</div>`;
  const tp = state.tkPrefs || { auto: true, cutMin: 10 };
  h += sec("trilha", T("Trilha")) + `<div class="list">`;
  h += set(T("Começar sozinha no \"Saí de casa\""), T("E para no \"Voltei\""), sw(tp.auto), "sTrkAuto");
  h += set(T("Esconder do começo e do fim"), T("Pra não mostrar onde você mora no que sai do celular"), `<span class="cutStep"><button data-cut="-5" aria-label="−">−</button><span class="mono">${esc(T("{0} min", tp.cutMin))}</span><button data-cut="5" aria-label="+">+</button></span>`);
  h += `</div>`;
  const fps = state.fps || []; // a seção só aparece quando há algum marcado
  if (fps.length) h += sec("fp", T("Falsos positivos")) + `<div class="list">`;
  for (const f of fps) {
    const dev = f.device === "radiacode" ? "RC102" : "GMC-800";
    h += `<button class="set" data-fp="${esc(f.id)}"><span class="tx"><span class="t">${esc(LBL()[f.level] || f.level)} · ${dev}</span><small>${esc(ddmm(f.time) + " " + hhmm(f.time))}${f.peakUSv ? " · " + esc(T("pico {0} µSv/h", usv(f.peakUSv))) : ""}</small></span><span class="val">${esc(T("Desfazer"))}</span></button>`;
  }
  if (fps.length) h += `</div>`;
  const inf = state.info || {};
  h += sec("sobre", T("Sobre")) + `<div class="list">`;
  h += set("RadLog " + (inf.app || ""), [inf.model, inf.android ? "Android " + inf.android : ""].filter(Boolean).join(" · "), "");
  h += set(T("Copiar o registro"), T("As últimas 300 linhas, para mandar quando algo der errado"), val(""), "sLog");
  h += set(T("Esquecer o RC102"), T("Desfaz o pareamento e volta para a primeira vez"), "", "sForget", "danger");
  h += `</div>`;
  return h;
}

// ---------------- primeira vez ----------------
function firstRun() {
  const p = state.perms || {};
  const steps = [
    ["bluetooth", T("Dispositivos por perto"), T("Para achar e conectar no RC102 pelo Bluetooth."), "askBluetooth"],
    ["notifications", T("Notificações"), T("A leitura fica numa notificação fixa, e o alarme toca e aparece por cima de tudo."), "askNotifications"],
    ["battery", T("Sem restrição de bateria"), T("Sem isso, alguns celulares fecham o app de madrugada."), "askBattery"],
  ];
  let h = `<h2>${esc(T("Parear o Radiacode 102"))}</h2><p class="lead">${esc(T("Três permissões, uma de cada vez, e depois a busca. O RC102 precisa estar ligado e perto."))}</p><div class="card" style="gap:10px">`;
  let now = true;
  for (const [k, t, d, ask] of steps) {
    const ok = !!p[k];
    const cls = ok ? "ok" : now ? "now" : "";
    h += `<div class="step ${cls}"><span class="n">${ok ? "✓" : steps.findIndex((x) => x[0] === k) + 1}</span><div><b>${esc(t)}</b><p>${esc(d)}</p>${!ok && now ? `<button class="btn pri" data-ask="${ask}">${esc(T("Permitir"))}</button>` : ""}</div></div>`;
    if (!ok) now = false;
  }
  h += "</div>";
  if (p.bluetooth) {
    if (p.btOn === false) {
      h += `<div class="card"><b>${esc(T("O Bluetooth do celular está desligado"))}</b><button class="btn" id="bBtOn">${esc(T("Abrir o Bluetooth"))}</button></div>`;
    } else {
      h += `<div class="gh">${esc(T("Achar o RC102"))}</div>`;
      if (state.scanning) h += `<div class="card"><span><span class="spin"></span>${esc(T("Procurando o Radiacode 102…"))}</span></div>`;
      else if (state.scan) {
        if (!state.scan.length) h += `<div class="empty">${esc(T("Nenhum Radiacode por perto. Confira se ele está ligado e se o app do PC não está conectado nele pelo Bluetooth."))}</div>`;
        for (const d of state.scan) {
          const serial = (d.name.split("#")[1] || "").trim();
          h += `<button class="dev ${state.pick === d.address ? "on" : ""}" data-dev="${esc(d.address)}">${RCICO}<span class="t">Radiacode 102</span><span class="s">${esc(serial || d.name)} · ${esc(d.address)}</span><span class="sig">${d.rssi} dBm</span></button>`;
        }
      }
      if (state.scanErr) h += `<div class="err">${esc(state.scanErr)}</div>`;
      h += `<button class="btn ${state.scan && state.scan.length ? "" : "pri"}" id="bScan" ${state.scanning ? "disabled" : ""}>${esc(state.scan ? T("Procurar de novo") : T("Procurar"))}</button>`;
      if (state.pick) h += `<button class="btn pri" id="bPair">${esc(T("Usar este aparelho"))}</button>`;
    }
  }
  return h;
}

async function doScan() {
  state.scanning = true; state.scanErr = ""; render();
  try { state.scan = (await call("ScanRadiacodeBLE")) || []; if (state.scan.length === 1) state.pick = state.scan[0].address; }
  catch (e) { state.scanErr = errText(e); state.scan = state.scan || []; }
  state.scanning = false; render();
}

async function doPair() {
  try {
    state.rc = await call("SetRadiacode", true, state.pick);
    await nat("paired", "true");
    state.paired = true;
    go("agora");
    refreshAll();
  } catch (e) { toast(errText(e)); }
}

// ---------------- nuvem ----------------
async function cloudToggle() {
  const c = state.cloud || {};
  if (c.state !== "off") {
    sheet(`<h3>${esc(T("Nuvem (Google Drive)"))}</h3><p>${esc(T("Conta: {0}", c.email || "—"))}</p>${(c.devices || []).length ? `<div class="list">${c.devices.map((d) => li(d.name, d.lastUp ? T("último envio {0}", when(d.lastUp)) : "", d.me ? T("este") : "")).join("")}</div>` : ""}`
      + `<button class="btn" id="cSync">${esc(T("Sincronizar agora"))}</button><button class="btn danger" id="cOff">${esc(T("Desconectar do Google"))}</button><button class="btn ghost" onclick="closeSheet()">${esc(T("Fechar"))}</button>`);
    $("cSync").onclick = () => { closeSheet(); syncNow(); };
    $("cOff").onclick = async () => { closeSheet(); try { state.cloud = await call("CloudDisconnect"); } catch (e) { toast(errText(e)); } render(); };
    return;
  }
  sheet(`<h3>${esc(T("Entrar com o Google"))}</h3><p>${esc(T("O celular usa a mesma nuvem do PC: uma pasta do RadLog no seu Google Drive, cifrada. Depois de entrar, digite o código de recuperação que o PC mostrou."))}</p><div id="cMsg" class="small"></div><button class="btn pri" id="cGo">${esc(T("Entrar com o Google"))}</button><button class="btn ghost" onclick="closeSheet()">${esc(T("Cancelar"))}</button>`);
  $("cGo").onclick = async () => {
    $("cGo").disabled = true;
    $("cMsg").innerHTML = `<span class="spin"></span>${esc(T("Esperando o Google no navegador…"))}`;
    try {
      await call("CloudLogin");
      const done = await call("CloudLoginWait");
      if (!done) { closeSheet(); return; }
      state.cloud = done.info;
      if (done.next === "existing") codeSheet("open");
      else if (done.next === "new") newCloudSheet();
      else if (done.next === "old") { closeSheet(); toast(T("A nuvem desta conta é do formato antigo: recomece pelo PC.")); }
      else closeSheet();
    } catch (e) { $("cMsg").innerHTML = `<span class="err">${esc(errText(e))}</span>`; $("cGo").disabled = false; }
    render();
  };
}

function codeSheet() {
  sheet(`<h3>${esc(T("Código de recuperação"))}</h3><p>${esc(T("Digite o código de 24 letras e números que o PC mostrou quando a nuvem foi criada (Configurações › Dados e backup › Nuvem)."))}</p><input class="code" id="cCode" autocomplete="off" autocapitalize="characters" spellcheck="false" placeholder="XXXX-XXXX-XXXX-XXXX-XXXX-XXXX"><div id="cErr" class="err"></div><button class="btn pri" id="cOk">${esc(T("Abrir a nuvem"))}</button><button class="btn ghost" id="cCancel">${esc(T("Cancelar"))}</button>`);
  $("cCode").focus();
  $("cCancel").onclick = async () => { closeSheet(); state.cloud = await call("CloudCancel"); render(); };
  $("cOk").onclick = async () => {
    try {
      const code = await call("CheckCloudCode", $("cCode").value);
      state.cloud = await call("CloudOpen", code);
      closeSheet();
      toast(T("Nuvem ligada. A primeira sincronização começa agora."));
      render();
    } catch (e) { $("cErr").textContent = errText(e); }
  };
}

function newCloudSheet() {
  sheet(`<h3>${esc(T("Esta conta ainda não tem nuvem"))}</h3><p>${esc(T("Crie a nuvem pelo PC (Configurações › Dados e backup › Nuvem) e depois entre aqui com a mesma conta. Assim o código de recuperação fica guardado no PC."))}</p><button class="btn pri" id="cNo">${esc(T("Entendi"))}</button>`);
  $("cNo").onclick = async () => { closeSheet(); state.cloud = await call("CloudCancel"); render(); };
}

async function syncNow() {
  try { state.cloud = await call("CloudSyncNow"); toast(T("Sincronizando…")); } catch (e) { toast(errText(e)); }
  render();
}

// ---------------- ajustes: ações ----------------
function soundSheet() {
  const s = state.settings || {};
  const cur = s.alarmSound || "sirene";
  sheet(`<h3>${esc(T("Som do alarme"))}</h3><div class="list">${Object.entries(SOUNDS()).map(([k, v]) => `<button class="li" data-sound="${k}"><span class="t">${esc(v)}</span><span class="r">${k === cur ? "✓" : ""}</span></button>`).join("")}</div><button class="btn ghost" onclick="closeSheet()">${esc(T("Fechar"))}</button>`);
  document.querySelectorAll("[data-sound]").forEach((b) => (b.onclick = async () => {
    try { state.settings = await call("SaveSettings", Object.assign({}, state.settings, { alarmSound: b.dataset.sound })); } catch (e) { toast(errText(e)); }
    closeSheet(); render();
  }));
}

// Configurar o RC102: os mesmos ajustes do PC (Configurações › Radiacode),
// lidos do aparelho agora. Alarmes de taxa, dose e contagem, som e vibração
// (e o que faz cada um disparar), tela e unidades. Nada vai para o aparelho
// sem "Gravar no RC102", e antes a tela mostra o que muda. O Go guarda a
// cópia de antes, grava só o que mudou e lê de volta; "Desfazer a última"
// grava a cópia de volta. O app usa a taxa 1 e 2 como atenção e alarme.
const RC_CTRL = () => [
  { bit: 1 << 2, name: T("Alarme 1 de taxa") },
  { bit: 1 << 3, name: T("Alarme 2 de taxa") },
  { bit: 1 << 4, name: T("Taxa fora da escala") },
  { bit: 1 << 5, name: T("Alarme 1 de dose") },
  { bit: 1 << 6, name: T("Alarme 2 de dose") },
  { bit: 1 << 7, name: T("Dose fora da escala") },
  { bit: 1 << 0, name: T("Botões") },
];
const RC_CLICK = 1 << 1; // som a cada contagem (só som)
const RC_DOSE_OFF = 9e6; // µSv: acima disso o alarme de dose está desligado
const RC_DIRS = () => [T("Automática"), T("Virada para a direita"), T("Virada para a esquerda")];

const rcDoseTxt = (v) => (v >= RC_DOSE_OFF ? T("desligado") : v >= 1000 ? `${fmt(v / 1000, v % 1000 ? 3 : 0)} mSv` : `${fmt(v, v < 10 ? 2 : 0)} µSv`);
const rcNum = (v, d) => (v > 0 && v < RC_DOSE_OFF ? fmt(v, d) : "");
// número digitado como "0,50", "1500", "1.500" ou "0.5"; vazio = 0
const rcParse = (id) => {
  let t = $(id).value.trim().replace(/\s/g, "");
  if (!t) return 0;
  if (t.includes(",")) t = t.replace(/\./g, "").replace(",", ".");
  else if (/^\d{1,3}(\.\d{3})+$/.test(t)) t = t.replace(/\./g, "");
  const v = Number(t);
  return isFinite(v) ? v : NaN;
};

function rcCfgForm(c) {
  const inp = (id, v, label) => `<input id="${id}" inputmode="decimal" value="${esc(v)}" aria-label="${esc(label)}">`;
  const row = (label, a, b, unit) => `<span class="t">${esc(label)}</span>${a}${b}<i>${esc(unit)}</i>`;
  const sw = (id, on, label, sub) => `<button class="li" id="${id}" data-on="${on ? 1 : 0}" aria-pressed="${!!on}"><span class="t">${esc(label)}</span>${sub ? `<span class="s">${esc(sub)}</span>` : ""}<span class="sw ${on ? "on" : ""}"></span></button>`;
  const sel = (id, opts, v, label) => `<label class="li sel"><span class="t">${esc(label)}</span><select id="${id}">${opts.map((o, i) => `<option value="${i}"${i === v ? " selected" : ""}>${esc(o)}</option>`).join("")}</select></label>`;
  // nível 1 e 2 como o aparelho chama; o símbolo é o do nível no app (ACE 28/12)
  const lvh = (lv, t) => `<span class="h"><svg viewBox="0 0 16 16" fill="${COL[lv]}" aria-hidden="true">${SH[lv]}</svg>${esc(t)}</span>`;
  const offs = c.offTimes && c.offTimes.length ? c.offTimes : ["5 s", "10 s", "15 s", "30 s"];
  const ctrl = RC_CTRL().map((k) => `<span>${esc(k.name)}</span><input type="checkbox" data-snd="${k.bit}"${c.soundCtrl & k.bit ? " checked" : ""} aria-label="${esc(T("Som") + ": " + k.name)}"><input type="checkbox" data-vib="${k.bit}"${c.vibroCtrl & k.bit ? " checked" : ""} aria-label="${esc(T("Vibração") + ": " + k.name)}">`).join("");
  const bg = ((state.rc && state.rc.st && state.rc.st.stats) || {}).bgUSv;
  return `<h3>${esc(T("Configurar o RC102"))}</h3>
<p>${esc(T("Lido do aparelho agora. Fica gravado nele: vale também longe do celular e do PC."))}</p>
<div class="rcg"><span class="h">${esc(T("Alarmes"))}</span>${lvh("atencao", T("nível 1"))}${lvh("alarme", T("nível 2"))}<span></span>
${row(T("Taxa de dose"), inp("cR1", rcNum(c.doseRate1, 2), T("Taxa de dose, nível 1")), inp("cR2", rcNum(c.doseRate2, 2), T("Taxa de dose, nível 2")), "µSv/h")}
${row(T("Dose acumulada"), inp("cD1", rcNum(c.dose1, c.dose1 < 10 ? 2 : 0), T("Dose acumulada, nível 1")), inp("cD2", rcNum(c.dose2, c.dose2 < 10 ? 2 : 0), T("Dose acumulada, nível 2")), "µSv")}
${row(T("Contagem"), inp("cC1", rcNum(c.countRate1 * 60, 0), T("Contagem, nível 1")), inp("cC2", rcNum(c.countRate2 * 60, 0), T("Contagem, nível 2")), "cpm")}
</div>
<p class="hint">${esc(T("O app usa a taxa 1 como atenção e a taxa 2 como alarme. Dose vazia = desligada."))}${bg ? " " + esc(T("Fundo em casa pelo RC102: {0} µSv/h.", usv(bg))) : ""}</p>
<div class="list">${sw("cSnd", c.soundOn, T("Som no aparelho"))}${sw("cVib", c.vibroOn, T("Vibração"))}${sw("cClk", c.soundCtrl & RC_CLICK, T("Clique a cada contagem"))}</div>
<details class="rcd"><summary>${esc(T("O que faz apitar e vibrar"))}</summary><div class="rcc"><span></span><span class="h">${esc(T("Som"))}</span><span class="h">${esc(T("Vibra"))}</span>${ctrl}</div></details>
<div class="list"><label class="li sel"><span class="t">${esc(T("Brilho da tela"))}</span><input id="cBrt" type="range" min="0" max="9" value="${c.brightness}"><span class="r" id="cBrtOut">${c.brightness}</span></label>
${sel("cOff", offs, c.offTime, T("Tela apaga em"))}${sel("cDir", RC_DIRS(), c.direction, T("Orientação"))}
${sel("cUD", ["R (rem)", "Sv"], c.unitSv ? 1 : 0, T("Unidade de dose na tela dele"))}${sel("cUC", ["cps", "cpm"], c.unitCPM ? 1 : 0, T("Unidade de contagem na tela dele"))}</div>
${c.canUndo ? `<button class="btn ghost" id="cUndo">${esc(T("Desfazer a última gravação"))}</button>` : ""}
<div class="cfoot"><span class="err" id="cErr"></span><button class="btn ghost" onclick="closeSheet()">${esc(T("Cancelar"))}</button><button class="btn pri" id="cOk">${esc(T("Gravar no RC102"))}</button></div>`;
}

function rcCfgRead(c) {
  const s = Object.assign({}, c);
  // campo que ficou como veio mantém o valor exato do aparelho (o da tela é arredondado)
  const keep = (id, k, f) => { if ($(id).value !== $(id).defaultValue) s[k] = f(rcParse(id)); };
  keep("cR1", "doseRate1", (v) => v); keep("cR2", "doseRate2", (v) => v);
  keep("cD1", "dose1", (v) => v || 1e7); keep("cD2", "dose2", (v) => v || 1e7);
  keep("cC1", "countRate1", (v) => v / 60); keep("cC2", "countRate2", (v) => v / 60);
  const on = (id) => $(id).dataset.on === "1";
  s.soundOn = on("cSnd"); s.vibroOn = on("cVib");
  let snd = c.soundCtrl & ~0xff, vib = c.vibroCtrl & ~0xfd;
  if (on("cClk")) snd |= RC_CLICK;
  document.querySelectorAll("[data-snd]").forEach((el) => { if (el.checked) snd |= +el.dataset.snd; });
  document.querySelectorAll("[data-vib]").forEach((el) => { if (el.checked) vib |= +el.dataset.vib; });
  s.soundCtrl = snd >>> 0; s.vibroCtrl = vib >>> 0;
  s.brightness = parseInt($("cBrt").value, 10);
  s.offTime = parseInt($("cOff").value, 10);
  s.direction = parseInt($("cDir").value, 10);
  s.unitSv = $("cUD").value === "1";
  s.unitCPM = $("cUC").value === "1";
  return s;
}

function rcCfgCheck(s) {
  const bad = (v) => !(v > 0) || !isFinite(v);
  if (bad(s.doseRate1) || bad(s.doseRate2) || s.doseRate1 < 0.01 || s.doseRate2 > 1000) return T("Os alarmes de taxa de dose precisam ficar entre 0,01 e 1.000 µSv/h.");
  if (s.doseRate2 <= s.doseRate1) return T("O alarme 2 de taxa precisa ser maior que o alarme 1.");
  if (bad(s.dose1) || bad(s.dose2) || s.dose1 < 0.01) return T("Os alarmes de dose começam em 0,01 µSv (ou ficam vazios para desligar).");
  if (s.dose2 < s.dose1) return T("O alarme 2 de dose não pode ser menor que o alarme 1.");
  if (bad(s.countRate1) || bad(s.countRate2) || s.countRate1 < 0.1 || s.countRate2 > 50000) return T("Os alarmes de contagem precisam ficar entre 6 e 3.000.000 cpm.");
  if (s.countRate2 <= s.countRate1) return T("O alarme 2 de contagem precisa ser maior que o alarme 1.");
  return "";
}

// o que muda de a para b: [ajuste, agora, depois]
function rcCfgDiff(a, b) {
  const out = [];
  const f = (name, x, y) => { if (x !== y) out.push([name, x, y]); };
  const u = (v) => `${fmt(v, v < 10 ? 2 : 1)} µSv/h`;
  const cpm = (v) => `${fmt(Math.round(v * 60), 0)} cpm`;
  const lig = (v) => (v ? T("ligado") : T("desligado"));
  f(T("Alarme 1 de taxa"), u(a.doseRate1), u(b.doseRate1));
  f(T("Alarme 2 de taxa"), u(a.doseRate2), u(b.doseRate2));
  f(T("Alarme 1 de dose"), rcDoseTxt(a.dose1), rcDoseTxt(b.dose1));
  f(T("Alarme 2 de dose"), rcDoseTxt(a.dose2), rcDoseTxt(b.dose2));
  f(T("Alarme 1 de contagem"), cpm(a.countRate1), cpm(b.countRate1));
  f(T("Alarme 2 de contagem"), cpm(a.countRate2), cpm(b.countRate2));
  f(T("Som no aparelho"), lig(a.soundOn), lig(b.soundOn));
  f(T("Vibração"), lig(a.vibroOn), lig(b.vibroOn));
  f(T("Clique a cada contagem"), lig(a.soundCtrl & RC_CLICK), lig(b.soundCtrl & RC_CLICK));
  for (const c of RC_CTRL()) {
    f(T("Som em \"{0}\"", c.name), lig(a.soundCtrl & c.bit), lig(b.soundCtrl & c.bit));
    f(T("Vibração em \"{0}\"", c.name), lig(a.vibroCtrl & c.bit), lig(b.vibroCtrl & c.bit));
  }
  f(T("Brilho da tela"), String(a.brightness), String(b.brightness));
  const offs = a.offTimes || [];
  f(T("Tela apaga em"), offs[a.offTime] || String(a.offTime), offs[b.offTime] || String(b.offTime));
  f(T("Orientação"), RC_DIRS()[a.direction] || String(a.direction), RC_DIRS()[b.direction] || String(b.direction));
  f(T("Unidade de dose na tela dele"), a.unitSv ? "Sv" : "R", b.unitSv ? "Sv" : "R");
  f(T("Unidade de contagem na tela dele"), a.unitCPM ? "cpm" : "cps", b.unitCPM ? "cpm" : "cps");
  return out;
}

async function rcConfigSheet() {
  let cur;
  try { cur = await call("GetRcSettings"); } catch (e) { toast(errText(e)); return; }
  sheet(`<div id="cForm">${rcCfgForm(cur)}</div><div id="cAsk" hidden></div>`);
  document.querySelectorAll("#cForm button.li[data-on]").forEach((b) => (b.onclick = () => {
    const on = b.dataset.on !== "1";
    b.dataset.on = on ? "1" : "0"; b.setAttribute("aria-pressed", String(on));
    b.querySelector(".sw").classList.toggle("on", on);
  }));
  $("cBrt").oninput = () => { $("cBrtOut").textContent = $("cBrt").value; };
  const ask = (html, ok) => {
    $("cForm").hidden = true; $("cAsk").hidden = false;
    $("cAsk").innerHTML = html + `<span class="err" id="kErr"></span><button class="btn pri" id="kOk">${esc(ok)}</button><button class="btn ghost" id="kBack">${esc(T("Voltar"))}</button>`;
    $("kBack").onclick = () => { $("cAsk").hidden = true; $("cForm").hidden = false; };
    return $("kOk");
  };
  const run = async (b, fn, done) => {
    b.disabled = true;
    try { await fn(); closeSheet(); toast(done); state.rcUnitAsk = false; refreshRc(); }
    catch (e) { $("kErr").textContent = errText(e); b.disabled = false; }
  };
  $("cOk").onclick = () => {
    const next = rcCfgRead(cur);
    const err = rcCfgCheck(next);
    $("cErr").textContent = err;
    if (err) return;
    const diff = rcCfgDiff(cur, next);
    if (!diff.length) { $("cErr").textContent = T("Nada mudou: o aparelho já está assim."); return; }
    const rows = diff.map(([k, a, b]) => `<div class="li"><span class="t">${esc(k)}</span><span class="s">${esc(a)} → ${esc(b)}</span></div>`).join("");
    const ok = ask(`<h3>${esc(T("Gravar no RC102?"))}</h3><div class="list">${rows}</div><p>${esc(T("Antes de gravar, o app guarda uma cópia do que está agora."))}</p>`, T("Gravar"));
    ok.onclick = () => run(ok, () => call("SetRcSettings", next), T("Gravado no RC102."));
  };
  if ($("cUndo")) $("cUndo").onclick = () => {
    const ok = ask(`<h3>${esc(T("Desfazer a última gravação?"))}</h3><p>${esc(T("O app grava de volta no RC102 os ajustes de antes da última gravação."))}</p>`, T("Desfazer"));
    ok.onclick = () => run(ok, () => call("UndoRcSettings"), T("Ajustes de antes gravados de volta."));
  };
}

// nuvem pela rede móvel (dados pagos): a cada 15 min, de hora em hora ou só no Wi-Fi
const CELL = () => ({ "": T("Enviar a cada 15 min, como no Wi-Fi"), hora: T("Enviar de hora em hora"), wifi: T("Enviar só no Wi-Fi") });
function cellSheet() {
  const cur = (state.settings || {}).cloudCell || "";
  sheet(`<h3>${esc(T("Nuvem na rede móvel"))}</h3><p>${esc(T("Quando o celular está nos dados móveis. No Wi-Fi envia sempre a cada 15 min, e \"Sincronizar agora\" envia na hora em qualquer rede."))}</p><div class="list">${Object.entries(CELL()).map(([k, v]) => `<button class="li" data-cell="${k}"><span class="t">${esc(v)}</span><span class="r">${k === cur ? "✓" : ""}</span></button>`).join("")}</div><button class="btn ghost" onclick="closeSheet()">${esc(T("Fechar"))}</button>`);
  document.querySelectorAll("[data-cell]").forEach((b) => (b.onclick = async () => {
    try { state.settings = await call("SaveSettings", Object.assign({}, state.settings, { cloudCell: b.dataset.cell })); } catch (e) { toast(errText(e)); }
    closeSheet(); render();
  }));
}

async function copyLog() {
  try {
    const r = await call("GetLogs", { from: 0, to: 0, levels: [], comp: "", text: "", limit: 300 });
    const inf = state.info || {};
    const head = `RadLog ${inf.app || ""} · ${inf.model || ""} · Android ${inf.android || ""}\n`;
    const txt = head + (r.entries || []).slice().reverse().map((e) => `${new Date(e.t).toLocaleString("pt-BR")}  ${e.level}  ${e.msg}`).join("\n");
    await navigator.clipboard.writeText(txt);
    toast(T("Registro copiado. Cole na conversa."));
  } catch (e) { toast(errText(e)); }
}

async function setLang(l) {
  try { state.settings = await call("SaveSettings", Object.assign({}, state.settings, { lang: l })); } catch (e) { toast(errText(e)); }
  lang = l; document.documentElement.lang = l === "en" ? "en" : "pt-BR";
  translateStatic(); render();
}

function forgetSheet() {
  sheet(`<h3>${esc(T("Esquecer o RC102?"))}</h3><p>${esc(T("O celular para de procurar o RC102 e volta para a primeira vez. O que já foi gravado continua aqui."))}</p><button class="btn danger" id="fOk">${esc(T("Esquecer"))}</button><button class="btn ghost" onclick="closeSheet()">${esc(T("Cancelar"))}</button>`);
  $("fOk").onclick = async () => {
    closeSheet();
    try { state.rc = await call("SetRadiacode", false, ""); } catch (e) { toast(errText(e)); }
    await nat("paired", "false");
    state.paired = false; state.scan = null; state.pick = "";
    render();
  };
}

// ---------------- ligações ----------------
function bind() {
  const q = (id, f) => { const el = $(id); if (el) el.onclick = f; };
  document.querySelectorAll("[data-ask]").forEach((b) => (b.onclick = async () => { state.perms = await nat(b.dataset.ask); if (b.dataset.ask === "askBattery") setTimeout(loadPerms, 1500); render(); }));
  document.querySelectorAll("[data-dev]").forEach((b) => (b.onclick = () => { state.pick = b.dataset.dev; render(); }));
  document.querySelectorAll("[data-span]").forEach((b) => (b.onclick = () => { state.span = b.dataset.span; loadChart(); }));
  document.querySelectorAll("[data-al]").forEach((b) => (b.onclick = () => adOpen(b.dataset.al)));
  q("adFp", () => (ad.ev.fp ? fpUndoAsk(ad.ev.fp) : fpSheet(ad.ev)));
  document.querySelectorAll("[data-fp]").forEach((b) => (b.onclick = () => fpUndoSheet(b.dataset.fp)));
  q("bScan", doScan);
  q("bPair", doPair);
  q("bBtOn", () => nat("openBluetooth"));
  q("bTake", async () => { await nat("owner", "phone"); setTimeout(refreshRc, 600); });
  q("bRelease", releaseSheet);
  q("rRelease", releaseSheet);
  document.querySelectorAll("[data-alf]").forEach((b) => (b.onclick = () => { state.alFilter = b.dataset.alf; render(); }));
  q("bAway", toggleAway);
  q("bBack", toggleAway);
  q("bSince", sinceSheet);
  q("sForget", forgetSheet);
  q("sSound", soundSheet);
  q("sRcAlarms", rcConfigSheet);
  q("rCfg", rcConfigSheet);
  q("rSpec", spOpen);
  q("rMeas", mdOpen);
  if (state.rcView === "espectro") bindSpectrum();
  if (state.rcView === "medir") bindMedir();
  q("rSgram", sgOpen);
  if (state.rcView === "sgram") bindSgram();
  q("rBusca", bsOpen);
  q("rTrilha", tkOpen);
  if (state.rcView === "trilha") bindTrilha();
  if (state.rcView === "trilhaDet") bindTrilhaDet();
  q("sTrkAuto", async () => { const p = state.tkPrefs || { auto: true, cutMin: 10 }; try { state.tkPrefs = await call("SetTrackPrefs", { auto: !p.auto, cutMin: p.cutMin }); } catch (e) { toast(errText(e)); } render(); });
  document.querySelectorAll("[data-cut]").forEach((b) => (b.onclick = async () => { const p = state.tkPrefs || { auto: true, cutMin: 10 }; try { state.tkPrefs = await call("SetTrackPrefs", { auto: p.auto, cutMin: Math.max(0, Math.min(60, p.cutMin + +b.dataset.cut)) }); } catch (e) { toast(errText(e)); } render(); }));
  if (state.rcView === "busca") bindBusca();
  q("rRecon", reconnectRc);
  q("sGlass", () => { glass.on = !glass.on; try { localStorage.setItem("glass", glass.on ? "1" : "0"); } catch (e) { /* */ } glassApply(); render(); });
  q("sLog", copyLog);
  q("sTest", () => { const m = (state.settings || {}).alarmSound || "sirene"; nat("testAlarm", m === "mudo" ? "sirene" : m).catch(() => {}); });
  q("sCloud", cloudToggle);
  q("sCloudTx", cloudToggle);
  q("sSync", syncNow);
  q("sCell", cellSheet);
  q("sBattery", () => nat("askBattery").then(() => setTimeout(loadPerms, 1500)));
  q("sFull", () => nat("askFullScreen"));
  q("sLang", () => setLang(lang === "en" ? "pt" : "en"));
  q("sWAlpha", widgetAlphaSheet);
  bindChart();
}

function translateStatic() {
  document.querySelectorAll("[data-t]").forEach((el) => {
    el.dataset.pt = el.dataset.pt || el.textContent;
    el.textContent = T(el.dataset.pt);
  });
}

// ---------------- dados ----------------
async function refreshRc() { try { state.rc = await call("GetRadiacode"); } catch (e) { /* motor ainda subindo */ } render(); }
async function loadChart() {
  try { state.chart = await call("GetChart", state.span); } catch (e) { /* sem gráfico */ }
  if (state.tab === "agora" && state.paired) render();
}
async function loadPeriods() { try { state.periods = await call("GetPeriods"); } catch (e) { state.periods = []; } }
async function loadEvents() {
  try { state.events = (await call("GetEvents", "alerta")) || []; } catch (e) { state.events = []; }
  // 3.6.2: os falsos positivos entram só na lista (vazados), com id negativo
  try { state.events = state.events.concat((await call("GetFalsePosAlerts")) || []); } catch (e) { /* versão sem */ }
  if (state.alertView) {
    // o episódio pode trocar de id quando sobe de nível: acha pelo começo
    const eps = episodes(state.events.filter((e) => e.kind === "alerta"));
    const ev = eps.find((e) => String(e.id) === state.alertView) || (ad.ev && eps.find((e) => e.time === ad.ev.time && (e.device || "") === (ad.ev.device || "")));
    if (ev) { ad.ev = ev; state.alertView = String(ev.id); }
  }
  if (state.alertView) adRender();
  else if (state.tab === "alertas") render();
}
async function loadPerms() {
  try { state.perms = await nat("perms"); } catch (e) { /* fora do Android */ }
  try { state.wAlpha = await nat("widgetAlpha", ""); } catch (e) { /* APK antigo ou fora do Android */ }
  render();
}

// 3.7.1 (ACE 28/12): opacidade do fundo dos widgets da tela inicial, com
// prévia num papel de parede claro e outro escuro. Só o fundo muda: o texto
// e o gráfico continuam inteiros.
function widgetAlphaSheet() {
  const lineD = "M0 30 L12 27 L22 29 L34 24 L44 28 L56 25 L66 27 L78 18 L86 26 L98 24 L110 27 L120 25 L132 28 L144 22 L156 26 L168 24";
  const mini = (cls) => `<div class="wpv ${cls}"><div class="wpw"><i class="wpb"></i><div class="wpc"><span class="wpl"><svg width="9" height="9" viewBox="0 0 16 16" fill="${COL.seguro}" aria-hidden="true">${SH.seguro}</svg>${esc(T("Seguro"))}</span><span class="mono">${esc(usv(0.079))}</span><small>µSv/h</small></div><svg viewBox="0 0 168 36" preserveAspectRatio="none"><path d="${lineD}" fill="none" stroke="#6EE7A0" stroke-width="1.8" vector-effect="non-scaling-stroke"/></svg></div></div>`;
  sheet(`<h3>${esc(T("Fundo dos widgets"))}</h3><div class="wpvs">${mini("lt")}${mini("dk")}</div>`
    + `<label class="wpr"><input id="wAl" type="range" min="30" max="100" step="5" value="${state.wAlpha || 90}" aria-label="${esc(T("Fundo dos widgets"))}"><span class="mono" id="wAlOut"></span></label>`
    + `<p>${esc(T("100% deixa o fundo fechado; o texto e o gráfico não ficam transparentes junto."))}</p>`
    + `<button class="btn pri" onclick="closeSheet()">${esc(T("Fechar"))}</button>`);
  const r = $("wAl");
  const show = () => {
    document.querySelectorAll(".wpb").forEach((b) => (b.style.opacity = r.value / 100));
    $("wAlOut").textContent = T("{0}% fechado", r.value);
  };
  show();
  r.oninput = show;
  r.onchange = async () => { try { state.wAlpha = await nat("widgetAlpha", String(r.value)); } catch (e) { toast(errText(e)); } render(); };
}
async function loadSettings() {
  try { state.settings = await call("GetSettings"); } catch (e) { /* */ }
  try { state.cloud = await call("GetCloud"); } catch (e) { /* */ }
  await loadFps();
  try { state.tkPrefs = await call("GetTrackPrefs"); } catch (e) { /* */ }
  await loadPerms();
}
async function refreshAll() {
  await refreshRc();
  try { state.where = await call("GetWhereabouts"); } catch (e) { /* */ }
  await loadPeriods();
  loadChart();
}

// dedo na tela: não troca o conteúdo entre o apertar e o soltar (o toque
// num botão se perderia com o redesenho de cada leitura)
let touching = false;
$("main").addEventListener("pointerdown", () => { touching = true; }, true);
const untouch = () => { setTimeout(() => { touching = false; }, 150); };
window.addEventListener("pointerup", untouch, true);
window.addEventListener("pointercancel", untouch, true);
on("radiacode", (rc) => {
  const was = state.rc && state.rc.state;
  state.rc = rc;
  if (rc.state === "conectado" && rc.usvh > 0) {
    // picos ao vivo das últimas 24 h, do maior (mais antigo) para o menor
    // (mais novo): um pico novo menor que um velho fica guardado, para quando
    // o velho sair das 6 h (QA 3.0.0)
    const lps = state.livePeaks || (state.livePeaks = []), t = rc.time || Date.now();
    while (lps.length && lps[lps.length - 1].v <= rc.usvh) lps.pop();
    lps.push({ v: rc.usvh, t });
    while (lps.length && Date.now() - lps[0].t > 24 * 3600e3) lps.shift();
  }
  if (touching) { renderConn(); renderBand(); }
  else if (state.tab === "agora" && state.paired) {
    // não redesenha o gráfico a cada segundo enquanto a pessoa arrasta
    const tip = $("chTip");
    // (o cursor é um <g> do SVG: lá não existe .hidden, só o atributo)
    if (tip && $("chCur") && !$("chCur").hasAttribute("hidden")) { renderConn(); renderBand(); return; }
    render();
  } else if (state.tab === "rc102" && !state.rcView && $("sheet").hidden) render();
  else { renderConn(); renderBand(); }
  if (was !== rc.state && rc.state === "conectado") loadChart();
});
on("measure", (m) => {
  state.meas = m;
  // não redesenha enquanto a pessoa digita o nome
  if (state.tab === "rc102" && state.rcView === "medir" && $("sheet").hidden && document.activeElement && document.activeElement.id !== "mdName") render();
});
on("alarm", (a) => { state.alarm = a; renderBand(); });
on("cloud", (c) => { state.cloud = c; if (state.tab === "ajustes") render(); });
on("alerts", () => { if (state.tab === "alertas") loadEvents(); });
on("periods", () => loadPeriods());
on("whereabouts", (w) => { state.where = w; if (state.tab === "agora") render(); });
on("resume", () => { loadPerms(); refreshAll(); });

async function boot() {
  glassApply();
  try { state.info = await nat("info"); } catch (e) { /* */ }
  try { state.settings = await call("GetSettings"); lang = state.settings.lang === "en" ? "en" : "pt"; } catch (e) { /* */ }
  if (lang === "en") document.documentElement.lang = "en";
  translateStatic();
  try { state.paired = !!(await nat("isPaired")); } catch (e) { /* */ }
  try { state.alarm = (await nat("alarm")) || state.alarm; } catch (e) { /* */ }
  await loadPerms();
  if (state.paired) { await refreshAll(); go("agora"); } else render();
  setInterval(loadChart, 60000);
}

// ---------------- dados de exemplo (fora do Android) ----------------
const mock = (() => {
  const qs = new URLSearchParams(location.search);
  const scene = qs.get("cena") || "agora";
  const now = Date.now();
  const lvl = scene === "alarme" ? "alarme" : scene === "atencao" ? "atencao" : "";
  const val = scene === "alarme" ? 0.742 : scene === "atencao" ? 0.284 : 0.112;
  const rc = {
    state: scene === "solto" ? "off" : "conectado", off: scene === "solto", via: "bluetooth", serial: "RC-102-000000", ble: "AA:BB:CC:DD:EE:FF",
    usvh: val, cps: 12.3, today: 1.86, todayDev: 1.92, todayDevOK: true, lastT: now - 60000, lastUSv: 0.111, battery: 87, time: now - 1000, tempC: 27, usvhErr: 12, model: "RadiaCode-102", firmware: "4.15", doseLive: 48.7,
    alertLevel: lvl, limits: { attn: 0.25, alarm: 0.56, danger: 10 }, stats: { bgUSv: 0.108 },
  };
  const N = 72, from = now - 6 * 3600e3, times = [], rcs = [];
  let s = 7;
  const r = () => { s = (s * 16807) % 2147483647; return s / 2147483647; };
  for (let i = 0; i < N; i++) {
    times.push(from + i * 300e3);
    let v = 0.11 + (r() - 0.5) * 0.02;
    if (i > 30 && i < 62) v += 0.012;
    if (scene === "alarme" && i >= 68) v = 0.74 + (r() - 0.5) * 0.04;
    rcs.push(v);
  }
  const chart = { from, to: now, times, rc: rcs };
  const events = [
    { id: 3, kind: "alerta", level: "alarme", device: "radiacode", time: now - 3 * 60e3, peak: 0.78, peakAt: now - 2 * 60e3, active: scene === "alarme", end: scene === "alarme" ? 0 : now - 60e3 },
    { id: 2, kind: "alerta", level: "atencao", device: "radiacode", time: now - 26 * 3600e3, end: now - 26 * 3600e3 + 7 * 60e3, peak: 0.31, peakAt: now - 26 * 3600e3 + 3 * 60e3 },
    { id: 1, kind: "alerta", level: "atencao", device: "", time: now - 50 * 3600e3, end: now - 50 * 3600e3 + 3 * 60e3, peak: 52, peakUSv: 0.27, peakAt: now - 50 * 3600e3 + 60e3 },
  ];
  const settings = { alarmSound: "sirene", lang: qs.get("lang") || "pt", levels: { snoozeMin: 5 } };
  const where = scene === "fora" ? { open: { from: now - 2.5 * 3600e3 }, since: now - 2.5 * 3600e3, radiacode: "comigo", gmc: "casa" } : { open: null };
  const cloud = { state: "ok", email: "pessoa@exemplo.com", lastSync: now - 9 * 60e3, devices: [{ name: "PC de casa", lastUp: now - 12 * 60e3 }, { name: "Galaxy Z Flip6", lastUp: now - 9 * 60e3, me: true }] };
  const scan = [{ address: "AA:BB:CC:DD:EE:FF", name: "RadiaCode-102#RC-102-000000", rssi: -58 }];
  // medição de mentira: ?cena=medir-fundo|medir-objeto|medir-pronto
  const bg = { counts: 1600, seconds: 120, cpm: 800, errCPM: 20, usv: 0.11 };
  let meas = scene === "medir-fundo" ? { phase: "fundo", seconds: 120, elapsed: 48, device: "radiacode" }
    : scene === "medir-objeto" ? { phase: "objeto", seconds: 120, elapsed: 84, device: "radiacode", bg, live: { netUSv: 0.35, netErr: 290, ratio: 4.2, netCPM: 2545 } }
    : scene === "medir-pronto" ? { phase: "pronto", seconds: 120, elapsed: 120, device: "radiacode", bg, obj: { seconds: 120, usv: 0.46, cpm: 3345 }, result: { netUSv: 0.35, netErr: 290, ratio: 4.2, netCPM: 2545, level: "sim" } }
    : { phase: "" };
  let rcs2 = {
    doseRate1: 0.5, doseRate2: 2, dose1: 500, dose2: 1000, countRate1: 25, countRate2: 100,
    soundOn: true, soundCtrl: 0x1ffc, vibroOn: true, vibroCtrl: 0x1cfe, brightness: 5, offTime: 3,
    offTimes: ["5 s", "10 s", "15 s", "30 s", "2 min", "5 min"], direction: 0, unitSv: true, unitCPM: true,
    energyA0: 5.43, energyA1: 2.351, energyA2: 0.000381, canUndo: true,
  };
  // ?cena=falso: o Perigo de 143 µSv/h de 4 h atrás marcado como falso positivo
  if (scene === "falso") events.push({ id: 4, kind: "alerta", level: "perigo", device: "radiacode", time: now - 4 * 3600e3, end: now - 4 * 3600e3 + 30e3, peak: 143.1, peakAt: now - 4 * 3600e3 + 12e3 });
  const fpMock = scene === "falso" ? [{ ids: [4], v: { id: "radiacode|1797699219|perigo", on: true, device: "radiacode", level: "perigo", time: now - 4 * 3600e3, end: now - 4 * 3600e3 + 30e3, peak: 143.1, peakUSv: 143.1 } }] : [];
  // trilha de exemplo: uma volta num quarteirão de praça pública (não é lugar de ninguém)
  const tkMock = {
    prefs: { auto: true, cutMin: 10 },
    make(t0, n, auto) {
      const pts = [], P = [[48.8556, 2.2986], [48.8583, 2.2945], [48.8610, 2.2985], [48.8583, 2.3027], [48.8560, 2.2995]];
      for (let i = 0; i < n; i++) {
        const f = (i / Math.max(1, n - 1)) * (P.length - 1), k = Math.min(P.length - 2, Math.floor(f)), u = f - k;
        const hot = Math.exp(-(((i / n) - 0.62) ** 2) / 0.002);
        pts.push({ t: t0 + i * 6000, lat: P[k][0] + (P[k + 1][0] - P[k][0]) * u, lon: P[k][1] + (P[k + 1][1] - P[k][1]) * u, acc: 5, usv: i % 40 === 17 ? 0 : 0.105 + 0.01 * Math.sin(i / 7) + 0.3 * hot, cps: 12 });
        // 3.9.0: um trecho com GPS fraco (pulando pra fora da rua) na trilha salva
        if (n > 600 && i / n > 0.33 && i / n < 0.37) { const p = pts[pts.length - 1]; if (i % 3) { pts.pop(); continue; } p.weak = true; p.acc = 35; p.lat += 0.0009 * Math.sin(i * 2.3); p.lon += 0.0012 * Math.cos(i * 1.7); }
      }
      return { id: t0, start: t0, end: 0, auto, cutFrom: 0, cutTo: 0, pts, marks: n > 120 ? [{ n: 1, t: pts[110].t, lat: pts[110].lat, lon: pts[110].lon }] : [] };
    },
    sum(tr) {
      const end = tr.end || Date.now(), cut = this.prefs.cutMin * 60e3;
      let dist = 0, peak = 0, peakAt = 0, sum = 0, n = 0, dose = 0;
      tr.pts.forEach((p, i) => {
        if (i) { const q = tr.pts[i - 1], dy = (p.lat - q.lat) * 111e3, dx = (p.lon - q.lon) * 73e3; dist += Math.hypot(dx, dy); if (q.usv) dose += q.usv * (p.t - q.t) / 3.6e6; }
        if (p.usv > 0) { sum += p.usv; n++; if (p.usv > peak) { peak = p.usv; peakAt = p.t; } }
      });
      return { id: tr.id, start: tr.start, end: tr.end, rec: !tr.end, auto: tr.auto, n: tr.pts.length, dist, peak, peakAt, avg: n ? sum / n : 0, dose,
        cutFrom: tr.cutFrom || tr.start + cut, cutTo: tr.cutTo || end - cut, cutSet: !!(tr.cutFrom || tr.cutTo), marks: tr.marks.length };
    },
    list() { return [this.rec, ...this.saved].filter(Boolean).map((x) => this.sum(x)); },
  };
  tkMock.rec = scene === "trilha" ? tkMock.make(now - 420 * 6000, 420, true) : null;
  tkMock.saved = [Object.assign(tkMock.make(now - 26 * 3600e3, 650, true), { end: now - 26 * 3600e3 + 650 * 6000 }), Object.assign(tkMock.make(now - 3 * 864e5, 250, false), { end: now - 3 * 864e5 + 250 * 6000 })];
  const ok = (v) => new Promise((res) => setTimeout(() => res(JSON.parse(JSON.stringify(v))), 30));
  return {
    call(m) {
      switch (m) {
        case "GetRadiacode": case "ReconnectRadiacode": return ok(rc);
        // ?cena=trilha: uma trilha gravando (lugar público de exemplo) e duas salvas
        case "GetTrackPrefs": return ok(tkMock.prefs);
        case "SetTrackPrefs": tkMock.prefs = arguments[1][0]; return ok(tkMock.prefs);
        case "GetTracks": return ok(tkMock.list());
        case "GetTrackNow": return ok(tkMock.rec ? tkMock.sum(tkMock.rec) : {});
        case "GetTrack": {
          const [id, since] = arguments[1];
          const tr = id === 0 || (tkMock.rec && id === tkMock.rec.id) ? tkMock.rec : tkMock.saved.find((x) => x.id === id);
          if (!tr) return Promise.reject(new Error("nenhuma trilha gravando"));
          return ok({ sum: tkMock.sum(tr), pts: tr.pts.filter((q) => q.t > (since || 0)), marks: tr.marks });
        }
        case "StartTrack": tkMock.rec = tkMock.make(Date.now(), 0, false); return ok(tkMock.sum(tkMock.rec));
        case "StopTrack": { const r = tkMock.rec; tkMock.rec = null; if (r) { r.end = Date.now(); tkMock.saved.unshift(r); } return ok(r ? tkMock.sum(r) : {}); }
        case "MarkTrackPoint": { const r = tkMock.rec, q = r.pts[r.pts.length - 1]; r.marks.push({ n: r.marks.length + 1, t: q.t, lat: q.lat, lon: q.lon }); return ok(r.marks.length); }
        case "SetTrackCut": { const [id, f, t] = arguments[1]; const tr = tkMock.saved.find((x) => x.id === id); tr.cutFrom = f; tr.cutTo = t; return ok(tkMock.sum(tr)); }
        case "DeleteTrack": tkMock.saved = tkMock.saved.filter((x) => x.id !== arguments[1][0]); return ok(null);
        case "ExportTrack": return (arguments[1] || [])[1] === "rctrk" ? ok({ name: "RadLog-trilha.rctrk", mime: "application/octet-stream", data: "{}" }) : ok({ name: "RadLog-trilha.gpx", mime: "application/gpx+xml", data: "<gpx/>" });
        case "GetRcSearch": { // ?cena=fonte: chegando perto de uma fonte
          const t1 = Date.now(), since = Math.max(arguments[1][0] || 0, t1 - 40e3), pts = [];
          for (let t = Math.ceil((since + 1) / 500) * 500; t <= t1; t += 500) {
            const near = Math.max(0, Math.min(1, ((t % 60000) - 15000) / 30000));
            const lam = (12.3 + near * near * 70) * 0.5;
            let n = 0, L = Math.exp(-lam), q = 1; do { n++; q *= Math.random(); } while (q > L); n--;
            pts.push({ t, sec: 0.5, cps: n / 0.5, usv: (n / 0.5) * 0.0089 });
          }
          return ok({ live: rc.state === "conectado", now: t1, pts, raw: true, cps: 12.3, usv: 0.109, refCps: 12.1, refUsv: 0.108, ble: true });
        }
        case "GetChart": return ok(chart);
        case "GetEvents": return ok(events.filter((e) => !fpMock.some((f) => f.ids.includes(e.id))));
        case "GetFalsePositives": return ok(fpMock.map((f) => f.v));
        case "MarkFalsePositive": {
          const e = events.find((x) => x.id === arguments[1][0]);
          if (!e) return Promise.reject(new Error("alerta não encontrado"));
          if (e.active) return Promise.reject(new Error("o alerta ainda está acontecendo: dá para marcar quando ele acabar"));
          const v = { id: `${e.device}|${Math.floor(e.time / 1000)}|${e.level}`, on: true, t: Date.now(), device: e.device, level: e.level, time: e.time, end: e.end, peak: e.peak, peakUSv: e.device === "radiacode" ? e.peak : e.peakUSv };
          fpMock.push({ ids: [e.id], v });
          return ok(v);
        }
        case "GetFalsePosAlerts": return ok(fpMock.flatMap((f) => events.filter((e) => f.ids.includes(e.id)).map((e) => Object.assign({}, e, { id: -e.id, fp: f.v.id, fpAt: f.v.t || now - 3 * 3600e3 }))));
        case "UnmarkFalsePositive": { const i = fpMock.findIndex((f) => f.v.id === arguments[1][0]); if (i >= 0) fpMock.splice(i, 1); return ok(null); }
        case "GetAlertDetail": {
          // leituras de mentira em volta do alerta: fundo, sobe, pico e volta
          const id0 = arguments[1][0], fpm = id0 < 0 && fpMock.find((f) => f.ids.includes(-id0));
          const e0 = events.find((x) => x.id === Math.abs(id0));
          if (!e0 || (id0 < 0 && !fpm)) return Promise.reject(new Error("alerta não encontrado"));
          const e = fpm ? Object.assign({}, e0, { id: id0, fp: fpm.v.id, fpAt: fpm.v.t }) : e0;
          const rcd = e.device === "radiacode", end = e.active ? now : e.end, pad2 = Math.min(Math.max((end - e.time) / 4, 120e3), 1800e3);
          const from = e.time - pad2, to = Math.min(now, end + pad2), pk = rcd ? e.peak : e.peakUSv;
          const lvl2 = (t) => (e.level === "perigo" ? (Math.abs(t - e.peakAt) < 1000 ? pk : 0.1) // leitura torta: um ponto só
            : t >= e.time && t <= end ? pk * (0.55 + 0.45 * Math.exp(-(((t - e.peakAt) / 50e3) ** 2))) : 0.11);
          const seconds = [], minutes = [];
          if (rcd) for (let t = from; t < to; t += 2000) seconds.push({ t, cpm: lvl2(t) * (1 + (r() - 0.5) * 0.15) });
          for (let t = Math.floor(from / 60e3) * 60e3; t < to; t += 60e3) minutes.push({ t, cpm: lvl2(t + 30e3) });
          return ok({ event: e, from, to, end, seconds, minutes, limit: e.level === "perigo" ? 10 : e.level === "alarme" ? 0.56 : 0.25, detailed: rcd, device: rcd ? "radiacode" : "", unit: rcd ? "" : "usv",
            episode: { from: e.time, to: end, alerts: 1, n: rcd ? seconds.length : minutes.length, min: 0.3, mean: pk * 0.7 } });
        }
        case "GetSettings": return ok(settings);
        case "GetCloud": return ok(cloud);
        case "GetWhereabouts": return ok(where);
        case "SavePeriod": { if (where.open) where.open.from = where.since = arguments[1][0].from; return ok(arguments[1][0]); }
        case "GetPeriods": return ok(scene === "fora" ? [{ from: now - 2.5 * 3600e3, to: 0 }] : []);
        case "ScanRadiacodeBLE": return new Promise((res) => setTimeout(() => res(scan), 800));
        case "GetRcSettings": case "UndoRcSettings": return ok(rcs2);
        case "GetRcSpectrum": {
          // fundo de casa de mentira: contínuo caindo + Pb-214, Bi-214 e K-40
          const acc = arguments[1][0], sec = acc ? 11520 : 600, a = [-6, 2.4, 0.0004];
          const counts = Array.from({ length: 1024 }, (_, i) => {
            const e = a[0] + a[1] * i + a[2] * i * i;
            const g = (c, w, h) => h * Math.exp(-((e - c) ** 2) / (2 * w * w));
            const v = (e < 30 ? e / 30 : 1) * 900 * Math.exp(-e / 260) + 6 + g(352, 14, 60) + g(609, 20, 45) + g(1461, 34, 14);
            return Math.max(0, Math.round((v * sec) / 11520 * (1 + (r() - 0.5) * 0.2)));
          });
          return ok({ seconds: sec, a, counts, accum: !!acc });
        }
        case "GetMeasure": return ok(meas);
        case "StartMeasure": meas = { phase: "fundo", seconds: arguments[1][0].seconds, elapsed: 0, name: arguments[1][0].name, device: "radiacode" }; return ok(meas);
        case "StartMeasurePhase": meas = Object.assign({}, meas, { phase: "objeto", elapsed: 0, live: null }); return ok(meas);
        case "StopMeasure": return ok(meas);
        case "CancelMeasure": meas = { phase: "" }; return ok(meas);
        case "GetRcSpectrogram": {
          const [f, t, rs] = arguments[1], n = Math.ceil((t - f) / (rs * 1000)), rows = [], gap = [], cps = [];
          for (let k = 0; k < n; k++) {
            const rain = k > n * 0.55 && k < n * 0.62 ? 1.8 : 1;
            rows.push(k < n * 0.08 ? null : Array.from({ length: 256 }, (_, b) => { const e = b * 1500 / 256; return rain * (40 * Math.exp(-e / 200) + 0.6 + 6 * Math.exp(-((e - 352) ** 2) / 300) + 5 * Math.exp(-((e - 609) ** 2) / 500)) * (0.8 + r() * 0.4); }));
            gap.push(k > n * 0.3 && k < n * 0.34); cps.push(rows[k] ? 5.8 * rain : 0);
          }
          return ok({ from: f, to: t, rowSec: rs, eMax: 1500, bins: 256, rows, gap, cps, secs: [] });
        }
        case "AnalyzeSpectrum": return ok([ // o caso do ACE em 19/11: escritório × fundo de casa
          { kev: 351.9, nuclide: "Pb-214", group: "Rádio-226 (série do urânio)", sigma: 31, net: 900, cont: 6000 },
          { kev: 295.2, nuclide: "Pb-214", group: "Rádio-226 (série do urânio)", sigma: 19, net: 520, cont: 4800 },
          { kev: 185.7, nuclide: "U-235", group: "Urânio-235", sigma: 8, net: 400, cont: 5200 },
          { kev: 661.7, nuclide: "Cs-137", group: "Césio-137", sigma: 6, net: 150, cont: 3600 },
          { kev: 911.2, nuclide: "Ac-228", group: "Tório-232 (série)", sigma: 5, net: 110, cont: 2300 },
          { kev: 1460.8, nuclide: "K-40", group: "Potássio-40", sigma: 12, net: 700, cont: 1000 },
          { kev: 59.5, nuclide: "Am-241", group: "Amerício-241", sigma: 6, net: 900, cont: 6000 }]);
        case "SetRcSettings": rcs2 = Object.assign({}, arguments[1][0], { canUndo: true }); return ok(rcs2);
        default: return ok(null);
      }
    },
    native(n, a) {
      switch (n) {
        case "widgetAlpha": return ok(a ? Number(a) : 90);
        case "perms": return ok(scene === "primeira" ? { bluetooth: true, btOn: true, notifications: false, battery: false } : { bluetooth: true, notifications: true, battery: true, btOn: true, location: scene !== "sem-gps" });
        case "isPaired": return ok(scene !== "primeira" && scene !== "busca");
        case "alarm": return ok({ sev: lvl === "alarme" ? "alarme" : null, quiet: false });
        case "saveDownload": return ok({ name: JSON.parse(a || "{}").name, dir: "Download/RadLog" });
        case "info": return ok({ app: "3.0.0-alpha.1", model: "Galaxy Z Flip6", android: "17" });
        default: return ok(true);
      }
    },
  };
})();

boot();
if (!native && new URLSearchParams(location.search).get("cena") === "busca") setTimeout(() => { state.perms = { bluetooth: true, notifications: true, battery: true, btOn: true }; doScan(); }, 200);
