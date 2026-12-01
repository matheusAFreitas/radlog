"use strict";

// GQ RadonScan (2.105.0): radônio no ar. Página própria em Aparelhos e um
// cartão pequeno no Agora. O aparelho manda pCi/L; a tela mostra Bq/m³ (SI)
// com pCi/L pequeno do lado. Não entra na dose e não tem alarme: é o ar que
// se respira, não radiação gama no corpo.

const RN_BQ = 37; // 1 pCi/L = 37 Bq/m³
// referências: OMS 100 Bq/m³; EPA (EUA) 4 pCi/L = 148 Bq/m³; 300 = teto da OMS e da UE
const RN_REF = [{ v: 100, t: "referência OMS" }, { v: 148, t: "EPA" }, { v: 300, t: "alto" }];
const RN_MAX = 400; // fim da régua
// 2.107.0: os cômodos vêm do Go (st.rooms): os três padrão (nome traduzido,
// a menos que a pessoa tenha renomeado) e os que a pessoa criou ("c1"…)
const RN_DEF = { sala: ["Sala", "Na Sala", "na Sala"], quarto: ["Quarto", "No Quarto", "no Quarto"], outro: ["Outro", "Em Outro", "em Outro"] };
const RN_NCOL = 6; // cores dos cômodos criados (rn-k-c0…rn-k-c5)
const RN_DAY = 864e5;


const rnBq = (pci) => pci * RN_BQ;
const rnNum = (bq) => Math.round(bq).toLocaleString(LOCALE);
// 2.105.2: o aparelho só manda pCi/L com 2 casas (0,01 pCi/L = 0,37 Bq/m³);
// abaixo de 100 Bq/m³ uma casa decimal fica mais perto da tela dele
const rnBqTxt = (bq) => bq < 100 ? bq.toLocaleString(LOCALE, { minimumFractionDigits: 1, maximumFractionDigits: 1 }) : rnNum(bq);
const rnPci = (pci) => pci.toLocaleString(LOCALE, { minimumFractionDigits: 2, maximumFractionDigits: 2 });
function rnLevel(bq) {
  if (bq >= 300) return { cls: "rn-alto", word: "Alto" };
  if (bq >= 100) return { cls: "rn-mod", word: "Moderado" };
  return { cls: "rn-baixo", word: "Baixo" };
}
const rnRoom = (id) => ((state.radon && state.radon.rooms) || []).find((r) => r.id === id) || { id, name: "", default: !!RN_DEF[id] };
// nome do cômodo em HTML: o que a pessoa escreveu não passa pelo tradutor
function rnName(id) {
  if (!id) return "—";
  const r = rnRoom(id);
  if (r.name) return `<span data-no-tr>${escHtml(r.name)}</span>`;
  return RN_DEF[id] ? RN_DEF[id][0] : `<span data-no-tr>${escHtml(id)}</span>`;
}
// "No Quarto" / "Em ⁨Cozinha⁩" (cap: começo de frase)
function rnIn(id, cap) {
  const r = rnRoom(id);
  if (!r.name && RN_DEF[id]) return `<b>${RN_DEF[id][cap ? 1 : 2]}</b>`;
  return `<span>${cap ? "Em" : "em"}</span> <b>${rnName(id)}</b>`;
}
function rnColor(id) {
  if (!id) return "rn-k-none";
  if (RN_DEF[id]) return `rn-k-${id}`;
  const own = ((state.radon && state.radon.rooms) || []).filter((r) => !r.default);
  const i = Math.max(0, own.findIndex((r) => r.id === id));
  return `rn-k-c${i % RN_NCOL}`;
}
const rnDot = (id) => `<span class="rn-dot-k ${rnColor(id)}" aria-hidden="true"></span>`;

function rnHours(h) {
  if (h < 1) return `${Math.max(1, Math.round(h * 60))} min`;
  if (h < 48) return `${Math.round(h)} h`;
  const d = Math.floor(h / 24), r = Math.round(h % 24);
  return r ? `${d} d ${r} h` : `${d} d`;
}

// "pronta em": a média só fecha o período dela depois desse tempo medindo
function rnTile(label, pci, span, first) {
  const left = span ? first + span - Date.now() : 0;
  const wait = span && first && left > 0;
  const sub = wait ? `pronta em ${rnHours(left / 36e5)}` : `${rnPci(pci)} pCi/L`;
  const prog = wait ? `<span class="rn-prog"><i style="width:${Math.max(2, Math.min(100, 100 * (1 - left / span))).toFixed(0)}%"></i></span>` : "";
  return `<div class="rn-tile${wait ? " rn-wait" : ""}"><span class="tile-label">${label}</span><span class="mono rn-tv">${rnBqTxt(rnBq(pci))}</span><span class="tile-sub">${sub}</span>${prog}</div>`;
}

function rnBar(bq) {
  const pos = (v) => (100 * Math.min(v, RN_MAX) / RN_MAX).toFixed(1);
  const ticks = RN_REF.map((r) => `<span style="left:${pos(r.v)}%"><i class="rn-tw-t">${r.t}</i> <b class="mono">${r.v}</b></span>`).join("");
  return `<div class="rn-bar" aria-hidden="true"><span class="rn-z0" style="width:${pos(100)}%"></span><span class="rn-z1" style="width:${(pos(300) - pos(100)).toFixed(1)}%"></span><span class="rn-z2"></span><i class="rn-pin" style="left:${pos(bq)}%"></i></div><div class="rn-ticks">${ticks}</div>`;
}

// gráfico dos últimos 7 dias: a média de 1 hora e, em cima, onde estava
function rnChart(rows, stretches) {
  if (!rows || rows.length < 2) return `<p class="small muted">O gráfico aparece depois de algumas horas de leitura.</p>`;
  const W = 760, H = 200, L = 40, R = 10, T = 28, B = 26;
  const t0 = rows[0].t, t1 = Math.max(rows[rows.length - 1].t, t0 + 36e5);
  const ys = rows.map((r) => rnBq(r.hour));
  const top = Math.max(40, Math.ceil(Math.max(...ys) / 40) * 40);
  const x = (t) => L + (W - L - R) * (t - t0) / (t1 - t0);
  const y = (v) => T + (H - T - B) * (1 - v / top);
  let s = "";
  for (let k = 0; k <= 4; k++) {
    const v = top * k / 4;
    s += `<line x1="${L}" x2="${W - R}" y1="${y(v).toFixed(1)}" y2="${y(v).toFixed(1)}" class="rn-grid"/><text x="${L - 6}" y="${(y(v) + 4).toFixed(1)}" text-anchor="end">${rnNum(v)}</text>`;
  }
  // faixas de cômodo (2.107.0: os trechos do Go, já corrigidos; clicar
  // numa abre a correção dela na lista)
  (stretches || []).forEach((g, k) => {
    if (!g.place || g.to <= t0) return;
    const a = x(Math.max(g.from, t0)), b = x(Math.min(g.to, t1));
    const nm = rnName(g.place), plain = nm.replace(/<[^>]+>/g, "");
    s += `<rect x="${a.toFixed(1)}" y="6" width="${Math.max(2, b - a - 2).toFixed(1)}" height="14" rx="3" class="rn-band ${rnColor(g.place)}" data-rn-band="${k}" tabindex="0" role="button" aria-label="Corrigir: ${escHtml(plain)}, ${rnWhen(g.from)} a ${g.now ? "agora" : rnWhen(g.to)}"><title>${escHtml(plain)} · de ${rnWhen(g.from)} a ${g.now ? "agora" : rnWhen(g.to)}</title></rect>` +
      (b - a > 46 ? `<text x="${(a + 5).toFixed(1)}" y="16.5" class="rn-band-t">${nm.includes("data-no-tr") ? `<tspan data-no-tr>${escHtml(plain)}</tspan>` : nm}</text>` : "");
  });
  // linha (quebra nos buracos de mais de 2 h); trecho que toca hora da
  // memória do aparelho sai tracejado (2.106.0)
  let d = "", dm = "";
  rows.forEach((r, k) => {
    if (!k || r.t - rows[k - 1].t > 2 * 36e5) return;
    const p = rows[k - 1], seg = `M${x(p.t).toFixed(1)} ${y(rnBq(p.hour)).toFixed(1)}L${x(r.t).toFixed(1)} ${y(rnBq(r.hour)).toFixed(1)}`;
    if (r.mem || p.mem) dm += seg; else d += seg;
  });
  s += `<path d="${d}" class="rn-line"/>`;
  if (dm) s += `<path d="${dm}" class="rn-line rn-line-mem"/>`;
  rows.forEach((r) => {
    if (!r.mem) return;
    const tip = `${ddmm(r.t - 36e5)} ${hhmm(r.t - 36e5)}–${hhmm(r.t)} · ${rnBqTxt(rnBq(r.hour))} Bq/m³ · ${r.counts === 1 ? "1 contagem" : `${r.counts || 0} contagens`}`;
    s += `<circle cx="${x(r.t).toFixed(1)}" cy="${y(rnBq(r.hour)).toFixed(1)}" r="3" class="rn-mem-pt"><title>${tip}</title></circle>`;
  });
  // dias embaixo
  const day0 = new Date(t0); day0.setHours(24, 0, 0, 0);
  for (let t = day0.getTime(); t < t1; t += RN_DAY) {
    s += `<line x1="${x(t).toFixed(1)}" x2="${x(t).toFixed(1)}" y1="${T}" y2="${H - B}" class="rn-grid"/><text x="${(x(t) + 3).toFixed(1)}" y="${H - 8}">${isToday(t) ? "hoje" : isYesterday(t) ? "ontem" : ddmm(t)}</text>`;
  }
  s += `<text x="${L - 6}" y="${T - 10}" text-anchor="end" class="rn-u">Bq/m³</text>`;
  const legend = rows.some((r) => r.mem) ? `<div class="rn-legend small muted"><span><i class="rn-lg"></i>lido ao vivo</span><span><i class="rn-lg rn-lg-mem"></i>da memória do aparelho (uma média por hora)</span></div>` : "";
  return `<div class="rn-chart"><svg viewBox="0 0 ${W} ${H}" width="100%" role="img" aria-label="Radônio por hora nos últimos 7 dias">${s}</svg></div>${legend}`;
}

// 2.106.0: botão da memória do aparelho, aviso do buraco e resultado
let rnMemBusy = false;
// início e fim de um trecho ("24/11 01:04" e "10:04"; o dia só se mudar)
const rnEnds = (a, b) => [`${ddmm(a)} ${hhmm(a)}`, `${ddmm(b) === ddmm(a) ? "" : ddmm(b) + " "}${hhmm(b)}`];
function rnMemBox(st) {
  const on = st.state === "conectado";
  const btn = `<button type="button" class="btn${st.gaps && st.gaps.length && on ? " accent" : ""}" data-rn-mem ${on && !rnMemBusy ? "" : "disabled"}><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d="M12 4v11"/><path d="m7 10 5 5 5-5"/><path d="M5 20h14"/></svg><span>${rnMemBusy ? "Baixando…" : "Baixar da memória do aparelho"}</span></button>`;
  const m = st.memLast, gap = st.gaps && st.gaps.length ? st.gaps[st.gaps.length - 1] : null;
  let note = "";
  if (m && m.hours > 0) {
    const [ra, rb] = rnEnds(m.from, m.to);
    note = `<p class="rn-mem-ok"><span>${m.hours === 1 ? `1 hora trazida da memória (${ra} a ${rb}).` : `${m.hours} horas trazidas da memória (${ra} a ${rb}).`}</span> <span>Média dessas horas: <b class="mono">${rnBqTxt(rnBq(m.mean))} Bq/m³</b>.</span></p>`;
  } else if (gap && on && !(m && m.at >= gap.to)) {
    const h = (gap.to - gap.from) / 36e5, [ga, gb] = rnEnds(gap.from, gap.to);
    note = `<p class="notice rn-mem-gap"><span>${rnHours(h)} sem leitura (${ga} a ${gb}).</span> <span>O RadonScan guarda a contagem de cada hora: dá pra trazer.</span></p>`;
  } else if (m && m.err) {
    note = `<p class="small muted">${escHtml(m.err)}</p>`;
  } else if (m) {
    note = `<p class="small muted">A memória do aparelho não tinha horas novas pra trazer.</p>`;
  }
  return { btn, note };
}

function rnPlacesTable(places) {
  const rows = (places || []).filter((p) => p.hours > 0);
  if (!rows.length) return `<p class="small muted">Escolha onde o RadonScan está (em "Trocar cômodo", em cima). Com pelo menos um dia em cada cômodo, o radônio de cada um aparece aqui junto do fundo do GMC-800 no mesmo período.</p>`;
  const body = rows.map((p) => `<tr><td>${rnDot(p.place)}${rnName(p.place)}</td><td class="mono">${rnHours(p.hours)}</td><td class="mono">${rnBqTxt(rnBq(p.pciL))} Bq/m³</td><td class="mono">${p.gmcMin ? countTxt(p.gmcCpm) : "—"}</td></tr>`).join("");
  const short = rows.some((p) => p.hours < 24);
  return `<div class="rn-tw"><table class="rn-table"><thead><tr><th>Cômodo</th><th>Tempo</th><th>Radônio médio</th><th>Fundo GMC-800</th></tr></thead><tbody>${body}</tbody></table></div>` +
    `<p class="small muted">${short ? "<span>Menos de um dia num cômodo ainda é pouco: o radônio muda bastante entre o dia e a noite.</span> " : ""}<span>O fundo do GMC-800 conta só os minutos em que ele estava em casa, fora das medições de objeto.</span></p>`;
}

// ---------- 2.107.0: trocar cômodo, corrigir trechos, cômodos da pessoa ----------
// rnUi guarda o que está aberto: com o painel ou uma linha em edição, o
// evento de cada minuto não redesenha a página (perderia o que foi digitado)
const rnUi = { panel: null, edit: null, undo: null, note: null, backDone: 0 };
const RN_MIN = 6e4;

// "hoje 21:40", "ontem 21:40", "24/11 21:40"
const rnWhen = (t) => `${isToday(t) ? "hoje" : isYesterday(t) ? "ontem" : ddmm(t)} ${hhmm(t)}`;
const rnDur = (ms) => rnHours(Math.max(0, ms) / 36e5);
// a hora "HH:MM" no mesmo dia de base
function rnAt(base, v) {
  const [h, m] = String(v || "").split(":").map(Number);
  if (!Number.isFinite(h) || !Number.isFinite(m)) return NaN;
  const d = new Date(base); d.setHours(h, m, 0, 0);
  return d.getTime();
}
const rnHHMM = (t) => hhmm(t);

function rnPanelSince(p) {
  const now = Date.now();
  if (p.when === "gap") return p.gapFrom;
  if (p.when === "x") {
    let t = rnAt(now, p.time);
    if (t > now) t -= RN_DAY;
    return t;
  }
  return p.when ? now - p.when * RN_MIN : 0;
}

function rnPanelHtml() {
  const p = rnUi.panel, st = state.radon || {};
  if (!p) return "";
  const rooms = st.rooms || [];
  const chips = rooms.map((r) => `<button type="button" class="rn-chip" data-rn-pick="${r.id}" aria-pressed="${p.place === r.id}">${rnDot(r.id)}${rnName(r.id)}</button>`).join("") +
    (p.newOpen ? "" : `<button type="button" class="rn-chip rn-chip-new" data-rn-new>+ Novo cômodo</button>`);
  const mk = p.newOpen ? `<div class="rn-row"><input type="text" class="rn-in" id="rnNewName" maxlength="30" placeholder="Nome do cômodo" aria-label="Nome do cômodo novo" value="${escHtml(p.newName || "")}"><button type="button" class="btn small accent" data-rn-create>Criar</button><button type="button" class="btn small" data-rn-new-cancel>Cancelar</button></div>` : "";
  // 2.107.1 (decisão do ACE): no buraco, só as horas dele mudam; sem "desde quando"
  const whens = [[0, "agora"], [30, "há 30 min"], [60, "há 1 h"], ["x", "outro horário"]];
  const when = whens.map(([k, t]) => `<button type="button" class="rn-chip" data-rn-when="${k}" aria-pressed="${String(p.when) === String(k)}">${t}</button>`).join("") +
    (p.when === "x" ? `<input type="time" class="rn-in mono" id="rnTime" value="${escHtml(p.time || "")}" aria-label="Desde que horas">` : "");
  const since = rnPanelSince(p), name = p.place ? `<b>${rnName(p.place)}</b>` : "";
  let prev = "";
  const cur = st.place ? ` <span>O cômodo de agora continua</span> <b>${rnName(st.place)}</b><span>.</span>` : "";
  if (!p.place) prev = "Escolha o cômodo.";
  else if (p.gapFrom) prev = `<span>As horas sem leitura (de ${rnWhen(p.gapFrom)} a ${rnWhen(p.gapTo)}, ${rnDur(p.gapTo - p.gapFrom)}) passam a contar como</span> ${name}<span>.</span>${cur}`;
  else if (!since) prev = `<span>Passa a contar como</span> ${name} <span>a partir de agora.</span>`;
  else if (!(since < Date.now())) prev = "Escolha um horário que já passou.";
  else prev = `<span>As leituras desde <b>${rnWhen(since)}</b> (${rnDur(Date.now() - since)}) passam a contar como</span> ${name}<span>.</span>`;
  const edit = p.rooms ? rnRoomsHtml(p) : "";
  return `<h3 class="rn-ph">${p.gapFrom ? "Onde ele estava?" : "Trocar cômodo"}</h3>` +
    `<div class="rn-row"><span class="rn-lbl">Para onde foi</span><span class="rn-chips">${chips}</span></div>${mk}` +
    `<div class="rn-row"><span class="rn-lbl"></span><button type="button" class="link-btn small" data-rn-rooms aria-expanded="${!!p.rooms}">Editar cômodos</button></div>${edit}` +
    (p.gapFrom ? "" : `<div class="rn-row"><span class="rn-lbl">Desde quando</span><span class="rn-chips">${when}</span></div>`) +
    `<p class="rn-prev small muted">${prev}</p>` +
    `<div class="rn-row"><button type="button" class="btn small accent" data-rn-ok ${p.place && (p.gapFrom || !since || since < Date.now()) ? "" : "disabled"}>Confirmar</button><button type="button" class="btn small" data-rn-cancel>Cancelar</button></div>`;
}

function rnRoomsHtml(p) {
  const st = state.radon || {};
  const rows = (st.rooms || []).map((r) => {
    const canDel = !r.default && !(r.hours > 0) && st.place !== r.id;
    const nm = p.renaming === r.id
      ? `<input type="text" class="rn-in" id="rnRename" maxlength="30" aria-label="Nome novo" value="${escHtml(r.name || (RN_DEF[r.id] ? tr(RN_DEF[r.id][0]) : ""))}"> <button type="button" class="btn small accent" data-rn-rename-ok="${r.id}">Salvar</button> <button type="button" class="btn small" data-rn-rename-cancel>Cancelar</button>`
      : `${rnDot(r.id)}${rnName(r.id)}`;
    const acts = p.renaming === r.id ? "" : `<button type="button" class="btn small" data-rn-rename="${r.id}">Renomear</button>${canDel ? ` <button type="button" class="btn small" data-rn-del="${r.id}">Apagar</button>` : ""}`;
    return `<tr><td>${nm}</td><td class="mono">${r.hours > 0 ? rnHours(r.hours) : "—"}</td><td class="rn-acts">${acts}</td></tr>`;
  }).join("");
  return `<div class="rn-rooms"><div class="rn-tw"><table class="rn-table"><tbody>${rows}</tbody></table></div>` +
    `<p class="small muted">Apagar só aparece em cômodo sem horas. Um cômodo com horas não some: os trechos dele mudam de cômodo pela lista "Onde esteve".</p></div>`;
}

function rnPanelRender() {
  const el = $("rnPanel");
  if (!el) return;
  el.hidden = !rnUi.panel;
  el.innerHTML = rnPanelHtml();
}

function rnOpenPanel(gap) {
  const st = state.radon || {};
  rnUi.edit = null;
  rnUi.panel = gap ? { place: "", when: "gap", gapFrom: gap.from, gapTo: gap.to, time: rnHHMM(gap.from) }
    : { place: "", when: 0, time: rnHHMM(Date.now() - 30 * RN_MIN) };
  rnRender();
  const f = $("rnPanel") && $("rnPanel").querySelector("[data-rn-pick]");
  if (f) f.focus();
}

// "Onde esteve": um trecho por linha, o mais novo em cima
function rnListHtml(st) {
  const ss = st.stretches || [];
  if (!ss.length) return "";
  const rows = ss.map((g, i) => [g, i]).reverse().map(([g, i]) => {
    const ed = rnUi.edit && rnUi.edit.i === i;
    if (!ed) return `<tr><td>${rnDot(g.place)}${rnName(g.place)}</td><td class="mono">${rnWhen(g.from)}</td><td class="mono">${g.now ? "agora" : rnWhen(g.to)}</td><td class="mono">${rnDur(g.to - g.from)}</td><td class="rn-acts"><button type="button" class="btn small" data-rn-fix="${i}">Corrigir</button></td></tr>`;
    const e = rnUi.edit;
    // trecho sem cômodo: o seletor mostra "—" (sem ele, mostraria o primeiro cômodo e o Salvar mandaria "")
    const opts = (g.place ? "" : `<option value="" ${e.place ? "" : "selected"}>—</option>`) +
      (st.rooms || []).map((r) => `<option value="${r.id}" ${r.id === e.place ? "selected" : ""}>${r.name ? escHtml(r.name) : tr(RN_DEF[r.id] ? RN_DEF[r.id][0] : r.id)}</option>`).join("");
    const day = (t) => `<span class="mono small">${isToday(t) ? "hoje" : isYesterday(t) ? "ontem" : ddmm(t)}</span>`;
    return `<tr class="rn-ed"><td><select class="rn-in" id="rnEdPlace" aria-label="Cômodo" data-no-tr>${opts}</select></td>` +
      `<td>${day(g.from)} <input type="time" class="rn-in mono" id="rnEdA" value="${escHtml(e.a)}" aria-label="Começo"></td>` +
      `<td>${g.now ? `<span class="mono small">agora</span>` : `${day(g.to)} <input type="time" class="rn-in mono" id="rnEdB" value="${escHtml(e.b)}" aria-label="Fim">`}</td>` +
      `<td class="mono">${rnDur(g.to - g.from)}</td><td class="rn-acts"><button type="button" class="btn small accent" data-rn-fix-ok>Salvar</button> <button type="button" class="btn small" data-rn-fix-cancel>Cancelar</button></td></tr>`;
  }).join("");
  const err = rnUi.edit && rnUi.edit.err ? `<p class="small warn-text">${escHtml(rnUi.edit.err)}</p>` : "";
  return `<h3 class="rn-h rn-h3">Onde esteve</h3><div class="rn-tw"><table class="rn-table rn-where-t"><thead><tr><th>Cômodo</th><th>De</th><th>Até</th><th>Tempo</th><th></th></tr></thead><tbody>${rows}</tbody></table></div>${err}`;
}

function rnOpenEdit(i) {
  const st = state.radon || {}, g = (st.stretches || [])[i];
  if (!g) return;
  rnUi.panel = null;
  rnUi.edit = { i, from0: g.from, to0: g.to, now: !!g.now, place: g.place, a: rnHHMM(g.from), b: rnHHMM(g.to) };
  rnRender();
  const row = document.querySelector(".rn-ed");
  if (row) { row.scrollIntoView({ block: "nearest" }); const s = $("rnEdPlace"); if (s) s.focus(); }
}

// aviso curto com "Desfazer" (some sozinho)
let rnUndoTimer = 0;
function rnSetUndo(u) {
  rnUi.undo = u;
  clearTimeout(rnUndoTimer);
  if (u) rnUndoTimer = setTimeout(() => { rnUi.undo = null; rnRender(); }, 12e3);
}
function rnUndoHtml(where) {
  const u = rnUi.undo;
  if (!u || u.where !== where) return rnUi.note && rnUi.note.where === where ? `<p class="rn-toast small">${rnUi.note.html}</p>` : "";
  return `<p class="rn-toast small">${u.html} <button type="button" class="link-btn" data-rn-undo>Desfazer</button></p>`;
}

function rnBackHtml(st) {
  const b = st.back;
  if (!b || rnUi.backDone >= b.to || rnUi.panel) return "";
  return `<div class="notice rn-back"><span class="rn-back-t"><b>Voltou depois de ${rnHours((b.to - b.from) / 36e5)} sem leitura</b> <span>(de ${rnWhen(b.from)} a ${rnWhen(b.to)})</span>. <span>Ele continuou</span> ${rnIn(b.place, false)}<span>?</span></span>` +
    `<button type="button" class="btn small" data-rn-back="yes">Sim</button><button type="button" class="btn small" data-rn-back="no">Estava em outro cômodo…</button></div>`;
}

function rnRender() { renderRadon(null, true); }

function renderRadon(st, force) {
  if (st) state.radon = st;
  st = state.radon;
  const nav = $("navRadon");
  if (nav) {
    nav.hidden = !(st && st.seen);
    $("navRadonDot").hidden = !(st && st.state === "erro");
  }
  renderRadonAgora();
  const box = $("rnTop");
  if (!box || !st) return;
  // com o painel ou uma linha abertos, só redesenha quando a pessoa mexe
  if (!force && (rnUi.panel || rnUi.edit)) return;
  const on = st.state === "conectado";
  const conn = on ? `<span class="rn-via mono">· ${escHtml(st.port)}</span>` : `<span class="rn-off">${st.state === "erro" ? "erro" : "procurando no USB…"}</span>`;
  const where = st.place ? `<span class="rn-where">${rnIn(st.place, true)}${st.since ? ` <span class="muted">· desde ${rnWhen(st.since)}</span>` : ""}</span>` : `<span class="rn-where muted">Cômodo não escolhido</span>`;
  box.innerHTML = `<div class="rn-head"><span class="eyebrow">GQ RadonScan</span>${conn}<span class="rn-fill"></span>${where}<button type="button" class="btn small" data-rn-open aria-expanded="${!!rnUi.panel}">Trocar cômodo</button></div>` +
    rnBackHtml(st) + rnUndoHtml("top");
  rnPanelRender();
  const body = $("rnBody");
  const l = st.last;
  if (!l) {
    body.innerHTML = `<div class="empty rn-empty"><span>${on ? "Esperando a primeira leitura do RadonScan…" : "Ligue o RadonScan no USB do PC. O app acha ele sozinho."}</span></div>`;
    $("rnWeek").hidden = $("rnPlaces").hidden = true;
    return;
  }
  const bq = rnBq(l.hour), lv = rnLevel(bq);
  const when = st.readAt && on ? `atualizado ${hhmm(st.readAt)}` : `última leitura ${whenLabel(l.t)}`;
  body.innerHTML = `<div class="value-row"><span class="value">${rnBqTxt(bq)}</span><span class="unit">Bq/m³</span><span class="hero-lv ${lv.cls}">${lv.word}</span></div>` +
    `<p class="rn-alt mono">${rnPci(l.hour)} pCi/L · média da última hora · ${when}</p>` + rnBar(bq) +
    `<p class="small muted">Ar de dentro de casa costuma ficar entre 10 e 50 Bq/m³. Acima de 100 vale ventilar mais; acima de 300 é alto.</p>` +
    `<div class="rn-tiles">${rnTile("1 hora", l.hour, 0, 0)}${rnTile("1 dia", l.day, RN_DAY, st.first)}${rnTile("1 semana", l.week, 7 * RN_DAY, st.first)}${rnTile("Longo prazo", l.long, 0, 0)}</div>` +
    `<p class="small muted">O RadonScan recalcula o radônio de hora em hora. "Pronta em" conta desde que o app começou a ler o aparelho.</p>`;
  const mb = rnMemBox(st);
  $("rnWeek").innerHTML = `<div class="rn-wh"><h2 class="rn-h">Última semana, média de 1 hora</h2>${mb.btn}</div>${mb.note}` + rnChart(st.rows, st.stretches) +
    `<p class="small muted">${(st.stretches || []).length ? `<span>Clique numa faixa de cômodo (ou em "Corrigir" na lista) para mudar aquele trecho.</span> ` : ""}<span>Só lê, não muda nada no aparelho. Quando ele reconecta depois de um buraco, o app já baixa sozinho.</span></p>` +
    rnListHtml(st) + rnUndoHtml("list");
  $("rnPlaces").innerHTML = `<h2 class="rn-h">Radônio e fundo por cômodo</h2>` + rnPlacesTable(st.places);
  $("rnWeek").hidden = $("rnPlaces").hidden = false;
}

function renderRadonAgora() {
  const card = $("agRadon");
  if (!card) return;
  const st = state.radon, l = st && st.last;
  card.hidden = !(st && st.seen && l);
  if (card.hidden) return;
  const bq = rnBq(l.hour), lv = rnLevel(bq);
  const where = st.place ? ` · ${rnName(st.place)}` : "";
  const on = st.state === "conectado";
  const when = on && st.readAt ? `média 1 h · atualizado ${hhmm(st.readAt)}` : `desconectado · última ${whenLabel(l.t)}`;
  card.innerHTML = `<button type="button" class="rn-card" data-view="radonscan"><span class="rn-card-n"><span class="dot rn-dot${on ? "" : " off"}" aria-hidden="true"></span><span>GQ RadonScan</span>${where}</span>` +
    `<span class="mono rn-card-v">${rnBqTxt(bq)}</span><span class="rn-card-u">Bq/m³</span><span class="hero-lv ${lv.cls}">${lv.word}</span><span class="rn-card-w small muted">${when}</span></button>`;
}

async function refreshRadon() {
  if (!api.GetRadonScan) return;
  try { renderRadon(await api.GetRadonScan()); } catch (e) { /* sem RadonScan */ }
}

// chama o Go e redesenha; erro vai pro toast
async function rnCall(fn, ...args) {
  try { const st = await fn(...args); state.radon = st; return st; } catch (err) { toast(String(err.message || err), true); return null; }
}

async function rnConfirm() {
  const p = rnUi.panel, st0 = state.radon || {};
  if (!p || !p.place || !api.SetRadonPlaceSince) return;
  if (p.gapFrom && api.FixRadonGap) {
    const st = await rnCall(api.FixRadonGap, p.place, p.gapFrom, p.gapTo);
    if (!st) return;
    rnUi.backDone = p.gapTo;
    rnUi.panel = null;
    rnSetUndo(st.undoId ? { where: "top", id: st.undoId, html: `<span>As horas sem leitura ficaram</span> ${rnIn(p.place, false)}<span>.</span>` } : null);
    rnRender();
    return;
  }
  const since = rnPanelSince(p);
  if (since && !(since < Date.now())) return;
  const prev = st0.place || "";
  const st = await rnCall(api.SetRadonPlaceSince, p.place, since || 0);
  if (!st) return;
  const msg = `<span>Agora</span> ${rnIn(p.place, false)}${since ? ` <span>desde ${rnWhen(since)}</span>` : ""}<span>.</span>`;
  rnUi.panel = null;
  rnSetUndo(st.undoId ? { where: "top", id: st.undoId, html: msg } : prev !== p.place ? { where: "top", prev, html: msg } : null);
  rnRender();
}

async function rnSaveEdit() {
  const e = rnUi.edit, g = e && (state.radon.stretches || [])[e.i];
  if (!g || !api.EditRadonStretch) return;
  const a = rnAt(g.from, e.a), b = e.now ? Date.now() : rnAt(g.to, e.b);
  if (!Number.isFinite(a) || !Number.isFinite(b) || b <= a) { e.err = "O fim precisa ser depois do começo."; rnRender(); return; }
  const st = await rnCall(api.EditRadonStretch, e.from0, e.to0, e.place, a, b);
  if (!st) return;
  rnUi.edit = null;
  rnSetUndo(st.undoId ? { where: "list", id: st.undoId, html: "Trecho corrigido." } : null);
  rnRender();
}

function wireRadon() {
  on("radonscan", renderRadon);
  document.addEventListener("click", async (e) => {
    const t = e.target;
    const mbtn = t.closest("[data-rn-mem]");
    if (mbtn && api.DownloadRadonMemory && !rnMemBusy) {
      rnMemBusy = true;
      renderRadon(null, true);
      try { rnMemBusy = false; renderRadon(await api.DownloadRadonMemory(), true); } catch (err) { rnMemBusy = false; renderRadon(null, true); toast(String(err.message || err), true); }
      return;
    }
    if (!t.closest("#rnMain, #rnWeek")) return;
    let b;
    if (t.closest("[data-rn-open]")) { if (rnUi.panel) { rnUi.panel = null; rnRender(); } else rnOpenPanel(null); return; }
    if ((b = t.closest("[data-rn-back]"))) {
      const bk = state.radon && state.radon.back;
      if (!bk) return;
      if (b.dataset.rnBack === "no") { rnOpenPanel(bk); return; }
      rnUi.backDone = bk.to;
      await rnCall(api.AnswerRadonBack, bk.to);
      rnUi.note = { where: "top", html: `<span>Certo: as ${rnHours((bk.to - bk.from) / 36e5)} ficam</span> ${rnIn(bk.place, false)}<span>.</span>` };
      setTimeout(() => { rnUi.note = null; rnRender(); }, 8e3);
      rnRender();
      return;
    }
    const p = rnUi.panel;
    if (p) {
      if ((b = t.closest("[data-rn-pick]"))) { p.place = b.dataset.rnPick; rnPanelRender(); return; }
      if ((b = t.closest("[data-rn-when]"))) {
        const w = b.dataset.rnWhen;
        p.when = w === "x" || w === "gap" ? w : +w;
        rnPanelRender();
        if (w === "x" && $("rnTime")) $("rnTime").focus();
        return;
      }
      if (t.closest("[data-rn-new]")) { p.newOpen = true; p.newName = ""; rnPanelRender(); $("rnNewName").focus(); return; }
      if (t.closest("[data-rn-new-cancel]")) { p.newOpen = false; rnPanelRender(); return; }
      if (t.closest("[data-rn-create]")) {
        const st = await rnCall(api.AddRadonRoom, ($("rnNewName") || {}).value || "");
        if (st) { p.newOpen = false; if (st.newRoom) p.place = st.newRoom; rnPanelRender(); }
        return;
      }
      if (t.closest("[data-rn-rooms]")) { p.rooms = !p.rooms; p.renaming = null; rnPanelRender(); return; }
      if ((b = t.closest("[data-rn-rename]"))) { p.renaming = b.dataset.rnRename; rnPanelRender(); const i = $("rnRename"); if (i) { i.focus(); i.select(); } return; }
      if (t.closest("[data-rn-rename-cancel]")) { p.renaming = null; rnPanelRender(); return; }
      if ((b = t.closest("[data-rn-rename-ok]"))) {
        const st = await rnCall(api.RenameRadonRoom, b.dataset.rnRenameOk, ($("rnRename") || {}).value || "");
        if (st) { p.renaming = null; rnRender(); }
        return;
      }
      if ((b = t.closest("[data-rn-del]"))) {
        const st = await rnCall(api.DeleteRadonRoom, b.dataset.rnDel);
        if (st) { if (p.place === b.dataset.rnDel) p.place = ""; rnRender(); }
        return;
      }
      if (t.closest("[data-rn-ok]")) { await rnConfirm(); return; }
      if (t.closest("[data-rn-cancel]")) {
        // "Estava em outro cômodo…" e depois Cancelar: a pergunta volta
        rnUi.panel = null; rnRender(); return;
      }
    }
    if ((b = t.closest("[data-rn-fix]"))) { rnOpenEdit(+b.dataset.rnFix); return; }
    if ((b = t.closest("[data-rn-band]"))) { rnOpenEdit(+b.dataset.rnBand); return; }
    if (t.closest("[data-rn-fix-cancel]")) { rnUi.edit = null; rnRender(); return; }
    if (t.closest("[data-rn-fix-ok]")) { await rnSaveEdit(); return; }
    if (t.closest("[data-rn-undo]")) {
      const u = rnUi.undo;
      rnSetUndo(null);
      if (!u) return;
      if (u.id) await rnCall(api.UndoRadonEdit, u.id);
      else await rnCall(api.SetRadonPlace, u.prev);
      rnRender();
    }
  });
  // o que é digitado fica guardado (o painel é redesenhado a cada clique)
  document.addEventListener("input", (e) => {
    const t = e.target, p = rnUi.panel, ed = rnUi.edit;
    if (p && t.id === "rnTime") { p.time = t.value; const pv = document.querySelector("#rnPanel .rn-prev"); if (pv) { const h = document.createElement("div"); h.innerHTML = rnPanelHtml(); const n = h.querySelector(".rn-prev"); pv.innerHTML = n.innerHTML; } const ok = document.querySelector("#rnPanel [data-rn-ok]"); if (ok) { const s = rnPanelSince(p); ok.disabled = !(p.place && (!s || s < Date.now())); } }
    if (p && t.id === "rnNewName") p.newName = t.value;
    if (ed && t.id === "rnEdA") ed.a = t.value;
    if (ed && t.id === "rnEdB") ed.b = t.value;
    if (ed && t.id === "rnEdPlace") ed.place = t.value;
  });
  document.addEventListener("change", (e) => { if (rnUi.edit && e.target.id === "rnEdPlace") rnUi.edit.place = e.target.value; });
  document.addEventListener("keydown", (e) => {
    if (e.key === "Enter" && e.target.id === "rnNewName") { e.preventDefault(); const c = document.querySelector("[data-rn-create]"); if (c) c.click(); }
    if (e.key === "Enter" && e.target.id === "rnRename") { e.preventDefault(); const c = document.querySelector("[data-rn-rename-ok]"); if (c) c.click(); }
    const band = (e.key === "Enter" || e.key === " ") && e.target.closest && e.target.closest("[data-rn-band]");
    if (band) { e.preventDefault(); rnOpenEdit(+band.dataset.rnBand); return; }
    if (e.key === "Escape" && (rnUi.panel || rnUi.edit) && e.target.closest && e.target.closest("#rnMain, #rnWeek")) { rnUi.panel = null; rnUi.edit = null; rnRender(); }
  });
  refreshRadon();
  setInterval(refreshRadon, 5 * 60e3); // o gráfico e o "pronta em" andam
}
