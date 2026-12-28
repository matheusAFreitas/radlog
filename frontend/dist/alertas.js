// Página Alertas: títulos e textos dos alertas, a lista (com os episódios
// que se encostam juntos numa linha) e o gráfico detalhado de cada alerta.
// Saiu do app.js na 2.20, sem mudar nada na tela.
//
// Usa os globais do app.js (state, api, $, fmt, hhmm...). Este arquivo é
// carregado antes do app.js e nada aqui roda na carga: só funções e
// constantes que as funções usam depois. O estado da página (state.alertSel,
// state.alertFilter, state.activeAlerts) é criado no app.js.

// ---------- alertas ----------
// Uma lista só (2.65): o que está ativo em cima, a lista por dia à esquerda e
// o detalhe do escolhido à direita (spec ux/alertas2.html).

const lvlCls = (e) => e.level || (/^(\[demo\] )?Perigo/.test(e.text) ? "perigo" : /^(\[demo\] )?Alarme/.test(e.text) ? "alarme" : "atencao");
const lvlName = (e) => ({ perigo: "Perigo", alarme: "Alarme" }[lvlCls(e)] || "Atenção");

function fmtDur(ms) {
  const m = Math.round(ms / 60000);
  if (m < 1) return "menos de 1 min";
  if (m < 60) return m + " min";
  const h = Math.floor(m / 60), r = m % 60;
  if (h < 48) return r ? `${h} h ${pad(r)} min` : `${h} h`;
  return Math.round(h / 24) + " dias";
}

function whenLabel(ms) {
  return isToday(ms) ? "hoje " + hhmm(ms) : isYesterday(ms) ? "ontem " + hhmm(ms) : ddmm(ms) + " " + hhmm(ms);
}

// alertas do Radiacode: valores em µSv/h
const isRcEv = (e) => !!e && e.device === "radiacode";
const usvVal = (v) => `${fmt(v, usvDigits(v))} µSv/h`;
// GMC em µSv/h desde a 2.29: o servidor manda o pico (peakUSv) e o valor do
// começo (usv) já convertidos pela calibração da hora; CPM só sem eles
const evVal = (e, v) => (isRcEv(e) ? usvVal(v)
  : v === e.peak && e.peakUSv ? usvVal(e.peakUSv)
  : v === e.cpm && e.usv ? usvVal(e.usv)
  : `${fmt(v, 0)} CPM`);
const evSig = (e, v) => (isRcEv(e) ? "" : sigTxt(v));

function alertTitle(e) {
  const demo = e.demo || /^\[demo\] /.test(e.text) ? " (demo)" : "";
  if (e.members && isRcEv(e)) return `${lvlName(e)} no RC102: pico de ${evVal(e, e.peak)}${demo}`;
  if (e.members) return `${lvlName(e)}: pico de ${evVal(e, e.peak)}${demo}`;
  if (e.retro) return `${lvlName(e)}: pico de ${evVal(e, e.peak)}${demo}`;
  // alertas antigos diziam "(acima de 50)" mesmo com 50: o certo é "a partir de"
  let t = e.text.replace(/^\[demo\] /, "").replace(/\(acima de (\d+)\)/, "(a partir de $1)");
  // alertas do GMC gravados em CPM (antes da 2.29): mostra em µSv/h, com a
  // calibração da hora do alerta (a mesma razão do usv/cpm do evento)
  const k = isRcEv(e) ? 0 : e.usvPerCPM || (e.usv && e.cpm ? e.usv / e.cpm : 0);
  if (k) t = t.replace(/^(\S+): (\d+) CPM \((limite|a partir de) (\d+)\)/, (m, lv, v, w, lim) => `${lv}: ${usvVal(+v * k)} (${w} ${fmt(+lim * k, usvDigits(+lim * k))})`);
  return t + demo;
}

function alertSub(e) {
  const parts = [];
  if (e.startedAs) parts.push(`${e.startedAs.level === "alarme" ? "alarme" : "atenção"} às ${hhmm(e.startedAs.time)} → ${lvlName(e).toLowerCase()} às ${hhmm(e.upAt)}`);
  if (e.end) parts.push(`${hhmm(e.time)}–${hhmm(e.end)} · durou ${fmtDur(e.end - e.time)}`);
  else if (!e.active && e.level) parts.push("fim não registrado");
  if (e.peak && (e.retro || e.peak > (e.cpm || 0))) parts.push(`pico ${evVal(e, e.peak)}${evSig(e, e.peak)} às ${(e.retro ? hhmm : hhmmss)(e.peakAt || e.time)}`);
  if (e.breaks && e.breaks.length) parts.push(e.breaks.length === 1 ? `sem leitura por ${fmtDur(e.breaks[0].to - e.breaks[0].from)} no meio` : `${e.breaks.length} trechos sem leitura no meio`);
  if (e.endReason && !e.active) parts.push(`terminou sem leitura (${e.endReason})`);
  return parts.join(" · ");
}

// ---------- episódios: atenção que virou alarme/perigo vira uma linha só ----------
// Os alertas continuam gravados separados (cada um com o seu gráfico); só a
// lista junta os que se encostam no tempo. A linha mostra o nível mais alto,
// o começo do primeiro, o fim do último e o maior pico.
const LVL_RANK = { atencao: 1, alarme: 2, perigo: 3 };
function groupEpisodes(list) {
  const asc = (list || []).slice().sort((x, y) => x.time - y.time);
  const now = Date.now();
  const eps = [];
  let cur = null;
  for (const e of asc) {
    const end = e.active ? now : (e.end || e.time);
    // desconectou com o alerta aberto e voltou alto em até 15 min: mesmo episódio (2.5)
    const gap = cur && cur.endReason && cur.endReason !== "app fechado" ? 15 * 60e3 : 60e3;
    if (cur && !!e.demo === cur.demo && !!e.retro === cur.retro && (e.device || "") === cur.device && (e.fp || "") === cur.fp && e.time <= cur.until + gap) {
      cur.members.push(e);
      if (cur.endReason && e.time > cur.until + 60e3) cur.breaks.push({ from: cur.until, to: e.time, reason: cur.endReason });
      if (end >= cur.until) cur.endReason = e.endReason || "";
      cur.until = Math.max(cur.until, end);
      continue;
    }
    cur = { members: [e], until: end, demo: !!e.demo, retro: !!e.retro, device: e.device || "", fp: e.fp || "", endReason: e.endReason || "", breaks: [] };
    eps.push(cur);
  }
  return eps.map((g) => {
    const ms = g.members;
    if (ms.length === 1) return ms[0];
    const extra = { breaks: g.breaks, endReason: g.endReason };
    const top = ms.reduce((b, x) => ((LVL_RANK[lvlCls(x)] || 0) > (LVL_RANK[lvlCls(b)] || 0) ? x : b), ms[0]);
    const pk = ms.reduce((b, x) => ((x.peak || 0) > (b.peak || 0) ? x : b), ms[0]);
    const first = ms[0];
    const active = ms.some((x) => x.active);
    const ended = ms.every((x) => x.end || x.active);
    return Object.assign({}, top, {
      time: first.time,
      end: active || !ended ? 0 : Math.max(...ms.map((x) => x.end)),
      active,
      peak: pk.peak, peakAt: pk.peakAt, peakUSv: pk.peakUSv,
      startedAs: lvlCls(first) !== lvlCls(top) ? { level: lvlCls(first), time: first.time } : null,
      upAt: top.time,
      members: ms,
    }, extra);
  }).sort((x, y) => y.time - x.time);
}

// linha da lista (2.65, spec ux/alertas2.html): 1ª linha hora, nível e pico;
// 2ª duração e marcas. O resto (σ, limite, horários) fica no detalhe.
function alertLi(e, other) {
  const li = document.createElement("li");
  const d = document.createElement("span");
  d.className = "dot-a";
  d.innerHTML = (e.fp ? lvIconHollow : lvIcon)({ perigo: "perigo", alarme: "alarme" }[lvlCls(e)] || "atencao", 12);
  const t = document.createElement("time");
  t.className = "mono";
  t.dateTime = new Date(e.time).toISOString();
  t.textContent = hhmm(e.time);
  const box = document.createElement("span");
  box.className = "a-text";
  const ttl = document.createElement("span");
  ttl.className = "a-ttl";
  const demo = e.demo || /^\[demo\] /.test(e.text || "") ? " (demo)" : "";
  ttl.textContent = e.peak ? `${lvlName(e)} · pico ${evVal(e, e.peak)}${demo}` : alertTitle(e);
  if (e.active) ttl.append(" · ativo agora");
  if (isRcEv(e) && !other) {
    const tag = document.createElement("span");
    tag.className = "tag-retro tag-rc";
    tag.textContent = "RC102";
    ttl.appendChild(tag);
  }
  const ap = periodAt(e.time);
  if (ap) {
    const tag = document.createElement("span");
    tag.className = "tag-retro tag-away";
    tag.textContent = pNameTxt(ap.name);
    tag.title = "Aconteceu num período marcado como fora de casa";
    ttl.appendChild(tag);
  }
  box.appendChild(ttl);
  const sub = document.createElement("span");
  sub.className = "a-sub";
  const dur = document.createElement("span");
  dur.textContent = e.end ? fmtDur(e.end - e.time) : e.active ? `desde ${hhmm(e.time)}` : "fim não registrado";
  sub.appendChild(dur);
  if (e.retro) {
    const tag = document.createElement("span");
    tag.className = "tag-retro";
    tag.textContent = "achado depois"; // 2.92 (G6)
    tag.title = "Achado no histórico baixado do contador";
    sub.appendChild(tag);
  }
  if (e.fp) {
    const tag = document.createElement("span");
    tag.className = "tag-retro tag-fp";
    tag.textContent = "falso positivo";
    tag.title = "Marcado como falso positivo: fica fora da dose, dos picos, das contas e do PDF";
    sub.appendChild(tag);
  } else if (other) {
    const tag = document.createElement("span");
    tag.className = "al-other-tag";
    tag.textContent = isRcEv(e) ? "do RC102 · o GMC-800 confirmou" : "do GMC-800 · o RC102 confirmou";
    sub.appendChild(tag);
  } else {
    const cx = typeof cxSlot === "function" ? cxSlot(e) : null;
    if (cx) sub.appendChild(cx);
  }
  box.appendChild(sub);
  li.append(d, t, box);
  if (other) li.classList.add("other");
  if (e.fp) li.classList.add("fp");
  return li;
}

function renderActive() {
  const ul = $("activeAlerts");
  const list = state.activeAlerts || [];
  renderAlertMarks();
  ul.textContent = "";
  if (!list.length) {
    ul.innerHTML = `<li class="none">${lvIcon("seguro", 12)}<b>Nenhum alerta agora</b></li>`;
    return;
  }
  const now = Date.now();
  // num episódio os níveis de baixo vêm junto: mostra só o mais alto de cada
  // fonte (real/demo), com a hora em que os de baixo começaram
  const rank = { atencao: 1, alarme: 2, perigo: 3 };
  const src = (x) => (x.demo ? "demo" : isRcEv(x) ? "rc" : "gmc");
  const top = (s) => Math.max(0, ...list.filter((x) => src(x) === s).map((x) => rank[x.level] || 1));
  const shown = list.filter((e) => (rank[e.level] || 1) === top(src(e)));
  for (const e of shown) {
    const li = document.createElement("li");
    li.className = "on " + lvlCls(e);
    const demo = e.demo ? " (demo)" : "";
    const rc = isRcEv(e), rl = (state.rc.st && state.rc.st.limits) || {};
    const lim = rc ? ({ atencao: rl.attn, alarme: rl.alarm, perigo: rl.danger }[lvlCls(e)] || null)
      : e.level === "alarme" ? alarmUSv() : e.level === "perigo" ? dangerUSv() : null;
    li.innerHTML = `<span class="a-title"><span class="pulse">${lvIcon(lvlCls(e) in { alarme: 1, perigo: 1 } ? lvlCls(e) : "atencao", 12)}</span></span><span class="a-meta"></span>`;
    li.querySelector(".a-title").append(`${lvlName(e)} agora${rc ? " no RC102" : ""}${demo}`);
    li.querySelector(".a-meta").textContent =
      `desde ${hhmm(e.time)} (${fmtDur(now - e.time)}) · pico ${evVal(e, e.peak)}${evSig(e, e.peak)}` +
      (lim ? ` · limite ${usvVal(+lim)}` : "");
    for (const lower of list.filter((x) => src(x) === src(e) && (rank[x.level] || 1) < (rank[e.level] || 1)).sort((a, b) => a.time - b.time)) {
      if (lower.time < e.time) li.querySelector(".a-meta").textContent += ` · ${lvlName(lower).toLowerCase()} desde ${hhmm(lower.time)}`;
    }
    ul.appendChild(li);
  }
}

let lastActiveTick = 0;
function tickActive() {
  if (!(state.activeAlerts || []).length) return;
  const n = Date.now();
  if (n - lastActiveTick < 15000) return;
  lastActiveTick = n;
  renderActive();
}

// alertas de um aparelho confirmados pelo outro (id → true/false): no filtro
// de um aparelho entram também os do outro que ele confirmou (ACE, 11/11)
const AL_CX_OK = new Map();
let alCxBusy = false;
async function alCxFetch(eps, all, dv) {
  if (alCxBusy || !api.GetCrossChecks) return;
  const otherDev = (e) => (dv === "radiacode" ? !isRcEv(e) : isRcEv(e));
  const need = eps.filter((e) => otherDev(e) && !e.fp && !e.retro && !e.active && !(e.demo && hasGo) && !AL_CX_OK.has(e.id));
  if (!need.length) return;
  alCxBusy = true;
  let res = [];
  try { res = await api.GetCrossChecks(need.map((e) => ({ dev: isRcEv(e) ? "radiacode" : "gmc", from: e.time, to: e.end || 0 }))); } catch (err) { res = []; }
  alCxBusy = false;
  need.forEach((e, i) => AL_CX_OK.set(e.id, !!(res[i] && res[i].state === "ok")));
  if ((state.alertDev || "") === dv && need.some((e) => AL_CX_OK.get(e.id))) renderAlertHistory(all);
}

// abaixo de 900 px o detalhe vai para baixo do alerta escolhido
const AL_NARROW = window.matchMedia ? window.matchMedia("(max-width: 900px)") : null;
function alPlaceDetail() {
  const det = $("aDetail"), grid = det && det.parentNode && det.closest(".a-grid");
  if (!det) return;
  const li = AL_NARROW && AL_NARROW.matches ? document.querySelector("#alertHistList li.pick.sel") : null;
  if (li) { if (li.nextSibling !== det) li.after(det); }
  else { const g = document.querySelector("#pageAlertas .a-grid"); if (det.parentNode !== g) g.appendChild(det); }
}
if (AL_NARROW && AL_NARROW.addEventListener) AL_NARROW.addEventListener("change", alPlaceDetail);

// 3.6.2 (ACE, 21/12): o alerta marcado como falso positivo continua na lista,
// com o ícone vazado e a etiqueta "falso positivo". Vem à parte
// (GetFalsePosAlerts, id negativo): não entra em conta nenhuma.
const LV_HOLLOW = {
  atencao: '<path d="M8 1.9 14.6 14H1.4Z"/>',
  alarme: '<path d="M8 1.3 14.7 8 8 14.7 1.3 8Z"/>',
  perigo: '<path d="M5.2 1.5h5.6l3.7 3.7v5.6l-3.7 3.7H5.2l-3.7-3.7V5.2Z"/><path d="M4.6 8h6.8"/>',
};
function lvIconHollow(level, size = 12) {
  return `<svg class="lv-ico ${level}" width="${size}" height="${size}" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linejoin="round" aria-hidden="true">${LV_HOLLOW[level] || LV_HOLLOW.atencao}</svg>`;
}
let fpAlSeq = 0;
async function fpAlertsSync() {
  if (!api.GetFalsePosAlerts) return;
  const my = ++fpAlSeq;
  let l = [];
  try { l = (await api.GetFalsePosAlerts()) || []; } catch (x) { l = []; }
  if (my !== fpAlSeq) return;
  const k = JSON.stringify(l.map((e) => [e.id, e.fp]));
  if (k === state.fpAlertsKey) return;
  state.fpAlerts = l;
  state.fpAlertsKey = k;
  if (state.view === "alertas" && state.alertAll) renderAlertHistory(state.alertAll, true);
}

function renderAlertHistory(all, fpFresh) {
  state.alertAll = all;
  if (!fpFresh) fpAlertsSync();
  const box = $("alertHistList");
  const f = state.alertFilter;
  $("alertFilter").value = f || "";
  const dv = state.alertDev || "";
  document.querySelectorAll("#alertDevFilter button").forEach((b) => b.setAttribute("aria-pressed", String(b.dataset.adev === dv)));
  const rg = state.alertRange;
  const chip = $("alertRangeChip");
  chip.hidden = !rg;
  if (rg) chip.firstElementChild.textContent = rg.label;
  const eps = groupEpisodes((all || []).concat(state.fpAlerts || []));
  if (dv) alCxFetch(eps, all, dv);
  const own = (e) => !dv || (dv === "radiacode" ? isRcEv(e) : !isRcEv(e));
  const devOk = (e) => own(e) || AL_CX_OK.get(e.id) === true;
  const list = eps.filter((e) => (!f || (f === "retro" ? e.retro : f === "live" ? !e.retro : lvlCls(e) !== "atencao"))
    && devOk(e) && (!rg || (e.time >= rg.from && e.time < rg.to)));
  const nFp = list.filter((e) => e.fp).length;
  const nOwn = list.filter((e) => own(e) && !e.fp).length, nOt = list.length - nOwn - nFp;
  $("alertCount").textContent = (nOwn === 1 ? "1 alerta" : `${nOwn} alertas`) + (nOt === 1 ? " + 1 confirmado" : nOt ? ` + ${nOt} confirmados` : "");
  if (nFp) {
    const fpc = document.createElement("span");
    fpc.textContent = nFp === 1 ? "+ 1 falso positivo" : `+ ${nFp} falsos positivos`;
    $("alertCount").append(" ", fpc);
  }
  // o detalhe sai da lista antes de limpar (abaixo de 900 px ele mora nela)
  const det = $("aDetail");
  if (box.contains(det)) document.querySelector("#pageAlertas .a-grid").appendChild(det);
  box.textContent = "";
  // lista vazia: o detalhe diz que não tem nada (o alerta de antes não fica)
  if (!list.length) {
    box.innerHTML = '<p class="muted small">Nenhum alerta aqui.</p>';
    state.alertSel = null; state.ad = null; adSeq++;
    alDetailEmpty(true);
    return;
  }
  alDetailEmpty(false);
  let day = "", ul = null;
  for (const e of list) {
    const dt = new Date(e.time);
    const key = dt.toDateString();
    if (key !== day) {
      day = key;
      const h = document.createElement("h3");
      h.textContent = isToday(e.time) ? "Hoje" : isYesterday(e.time) ? "Ontem" :
        dt.toLocaleDateString(LOCALE, { weekday: "long" }) + ", " + (dt.getFullYear() === new Date().getFullYear() ? ddmm(e.time) : ddmmyyyy(e.time));
      ul = document.createElement("ul");
      ul.className = "events alerts";
      box.append(h, ul);
    }
    const li = alertLi(e, !own(e));
    li.classList.add("pick");
    li.classList.toggle("sel", e.id === state.alertSel);
    li.tabIndex = 0;
    li.addEventListener("click", () => selectAlert(e.id));
    li.addEventListener("keydown", (ev) => { if (ev.key === "Enter" || ev.key === " ") { ev.preventDefault(); selectAlert(e.id); } });
    li.dataset.id = e.id;
    ul.appendChild(li);
  }
  state.alertList = list;
  if (!list.some((e) => e.id === state.alertSel)) selectAlert(list[0].id);
  else {
    alPlaceDetail();
    if (!state.ad || state.ad.event.id !== state.alertSel || state.ad.event.active || list.find((e) => e.id === state.alertSel).active) loadAlertDetail();
  }
}

function alDetailEmpty(on) {
  $("adEmpty").hidden = !on;
  $("adBody").hidden = on;
  $("adTitle").parentNode.hidden = on;
}

// ---------- gráfico detalhado do alerta (tela Alertas) ----------

const LVL_COLOR = { atencao: COR.att, alarme: COR.alarm, perigo: COR.warn };

function selectAlert(id) {
  state.alertSel = id;
  document.querySelectorAll("#alertHistList li.pick").forEach((li) => li.classList.toggle("sel", +li.dataset.id === id));
  alPlaceDetail();
  loadAlertDetail();
}

let adSeq = 0;
async function loadAlertDetail() {
  if (state.alertSel == null) return;
  const my = ++adSeq;
  let d;
  try { d = await api.GetAlertDetail(state.alertSel); } catch (e) { d = null; }
  if (my !== adSeq) return;
  drawAlertDetail(d);
}

function drawAlertDetail(d) {
  state.ad = d;
  if (typeof cxDetail === "function") cxDetail(d);
  const svg = $("adChart");
  $("adPeak").hidden = true;
  $("btnAdOpen").hidden = !d;
  $("btnAdWhy").hidden = !d || !api.GetWhyRise;
  // alerta encerrado: pode ser marcado como falso positivo (3.1.2)
  $("btnAdFp").hidden = !d || !api.MarkFalsePositive || d.event.active || !(d.event.end || d.event.retro);
  // 3.6.2: o marcado mostra a faixa e o botão vira "Desfazer falso positivo"
  const fpOn = !!(d && d.event.fp);
  $("btnAdFp").textContent = fpOn ? "Desfazer falso positivo" : "Falso positivo";
  $("btnAdFp").title = fpOn ? "O alerta volta a contar, aqui e no celular" : "Leitura errada do aparelho, não radiação";
  $("adFpBan").hidden = !fpOn;
  $("aDetail").classList.toggle("fp", fpOn);
  if (fpOn) {
    $("btnAdWhy").hidden = true;
    $("adFpBan").innerHTML = `${lvIconHollow(lvlCls(d.event) in LV_HOLLOW ? lvlCls(d.event) : "atencao", 14)}<span><b></b> </span>`;
    $("adFpBan").querySelector("b").textContent = d.event.fpAt ? `Marcado como falso positivo em ${ddmm(d.event.fpAt)}.` : "Marcado como falso positivo.";
    $("adFpBan").querySelector("span").append("Leitura errada do aparelho, não radiação. Fica de fora da dose, dos picos, da contagem de alertas e do PDF.");
  }
  if (!d) {
    svg.innerHTML = "";
    $("adTitle").textContent = "Detalhe do alerta";
    $("adWhen").textContent = "";
    for (const k of ["adPk", "adDur", "adLim"]) $(k).textContent = "—";
    $("adSub").textContent = "Não achei esse alerta.";
    $("adNote").hidden = true;
    return;
  }
  const e = d.event, lv = lvlCls(e), color = LVL_COLOR[lv] || LVL_COLOR.atencao;
  const rc = d.device === "radiacode";
  // o detalhe do GMC vem em µSv/h (unit "usv"); o pico do evento segue em
  // CPM (para o σ) e tem o peakUSv ao lado
  const inUSv = rc || d.unit === "usv";
  const val = (v) => (inUSv ? usvVal(v) : `${fmt(v, 0)} CPM`);
  const peakV = rc || !inUSv ? e.peak : e.peakUSv || e.peak;
  $("adTitle").textContent = `${lvlName(e)} no ${rc ? "RC102" : "GMC-800"}` + (e.active ? " · ativo agora" : "");
  if (e.fp) $("adTitle").insertAdjacentHTML("afterbegin", lvIconHollow(lv in LV_HOLLOW ? lv : "atencao", 14));
  const dt = new Date(e.time);
  $("adWhen").textContent = `${dt.toLocaleDateString(LOCALE, { weekday: "long" })}, ${ddmm(e.time)} ${hhmm(e.time)}`;
  // os 3 números: pico, duração e limite
  const num = (v) => (inUSv ? rateNum(v, usvDigits(v)) : fmt(v, 0));
  $("adPk").textContent = e.peak ? num(peakV) : "—";
  $("adPkSub").textContent = e.peak ? `${inUSv ? rateLbl() : "CPM"} às ${hhmmss(e.peakAt || e.time)}` : "";
  $("adDur").textContent = fmtDur(d.end - e.time);
  $("adDurSub").textContent = e.active ? `desde ${hhmm(e.time)}` : `${hhmm(e.time)}–${hhmm(d.end)}`;
  $("adLim").textContent = d.limit ? num(d.limit) : "—";
  $("adLim").nextElementSibling.textContent = inUSv ? rateLbl() : "CPM";
  const sub = [];
  if (e.startedAs) sub.push(`${e.startedAs.level === "alarme" ? "alarme" : "atenção"} às ${hhmm(e.startedAs.time)} → ${lvlName(e).toLowerCase()} às ${hhmm(e.upAt)}`);
  // 2.92 (G6): em palavras; o σ fica no detalhe do alerta
  if (e.peak && !rc && bgNow()) {
    const z = sigmaOf(e.peak, bgNow()), bgT = inUSv ? usvVal(bgNow() * calK()) : fmt(bgNow(), 0);
    sub.push(z >= 4 ? `pico bem acima do fundo de ${bgT}` : z >= 2 ? `pico acima do fundo de ${bgT}` : `pico dentro do vai e vem do fundo de ${bgT}`);
  }
  const ep = d.episode;
  if (ep && ep.n) {
    const unit = ep.src === "segundos" ? (ep.n === 1 ? "segundo" : "segundos") : ep.n === 1 ? "minuto" : "minutos";
    sub.push(`mín ${val(ep.min)} · média ${val(ep.mean)} (${fmt(ep.n, 0)} ${unit})`);
  }
  $("adSub").textContent = sub.join(" · ");
  $("adSub").hidden = !sub.length;

  const secs = d.seconds || [], mins = d.minutes || [];
  const t0 = d.from, t1 = Math.max(d.to, t0 + 60e3);
  let top = Math.max(d.limit || 0, peakV || 0);
  for (const p of secs) top = Math.max(top, p.cpm);
  for (const p of mins) top = Math.max(top, p.cpm);
  top = niceN(top * 1.12, 3);
  const x = (t) => Math.max(0, Math.min(W, ((t - t0) / (t1 - t0)) * W));
  const y = (v) => H - (Math.min(top, Math.max(0, v)) / top) * H;
  const ys = $("adY").children;
  for (let i = 0; i < 4; i++) { const v = top - (top / 3) * i; ys[i].textContent = inUSv ? axRate(v, v === 0 ? 0 : usvDigits(top)) : fmt(v, 0); }
  let out = [0, 1, 2, 3].map((i) => {
    const gy = i === 3 ? H - 0.5 : i === 0 ? 0.5 : (H / 3) * i;
    return `<line x1="0" y1="${gy}" x2="${W}" y2="${gy}" stroke="${COR.grid}" stroke-width="1" vector-effect="non-scaling-stroke"/>`;
  }).join("");
  // faixa do alerta
  const xa = x(e.time), xb = x(d.end);
  out += `<rect x="${xa.toFixed(1)}" y="0" width="${Math.max(1.5, xb - xa).toFixed(1)}" height="${H}" fill="${color}" fill-opacity="0.13"/>`;
  // limite
  const yl = y(d.limit).toFixed(1);
  out += `<line x1="0" y1="${yl}" x2="${W}" y2="${yl}" stroke="${color}" stroke-width="1.5" stroke-dasharray="6 4" vector-effect="non-scaling-stroke"/>`;
  // por minuto (degraus); mais apagado quando há os segundos
  if (mins.length) {
    const d1 = mins.map((p, i) => {
      const a = x(Math.max(p.t, t0)), b = x(p.t + 60e3), yy = y(p.cpm).toFixed(1);
      const cont = i && mins[i - 1].t + 60e3 === p.t;
      return `${cont ? "L" : "M"}${a.toFixed(1)} ${yy}L${b.toFixed(1)} ${yy}`;
    }).join("");
    out += secs.length
      ? `<path d="${d1}" fill="none" stroke="${COR.muted}" stroke-opacity="0.55" stroke-width="1.5" vector-effect="non-scaling-stroke"/>`
      : `<path d="${d1}" fill="none" stroke="${rc ? COR.rc : COR.gmc}" stroke-width="2" vector-effect="non-scaling-stroke"/>`;
  }
  if (secs.length > 1) {
    const d2 = secs.map((p, i) => (i && p.t - secs[i - 1].t <= 10e3 ? "L" : "M") + `${x(p.t).toFixed(1)} ${y(p.cpm).toFixed(1)}`).join("");
    out += `<path d="${d2}" fill="none" stroke="${rc ? COR.rc : COR.gmc}" stroke-width="1.6" stroke-linejoin="round" vector-effect="non-scaling-stroke"/>`;
  }
  svg.innerHTML = out;
  // pico (bolinha em HTML para não esticar)
  if (e.peak && e.peakAt) {
    const pk = $("adPeak");
    pk.hidden = false;
    pk.style.left = (x(e.peakAt) / W) * 100 + "%";
    pk.style.top = (y(peakV) / H) * 100 + "%";
    pk.style.background = color;
    pk.title = `pico ${val(peakV)} às ${hhmmss(e.peakAt)}`;
  }
  const xl = t1 - t0 <= 20 * 60e3 ? hhmmss : hhmm;
  const xs = $("adX").children;
  xs[0].textContent = xl(t0); xs[1].textContent = xl(t0 + (t1 - t0) / 2); xs[2].textContent = xl(t1);
  $("adLegend").innerHTML =
    (rc ? (secs.length ? '<span class="key" data-u="rate"><i style="border-color:' + COR.rc + '"></i>leitura ao vivo do RC102 (µSv/h)</span><span class="key"><i style="border-color:' + COR.muted + '"></i>valor do minuto</span>'
      : '<span class="key" data-u="rate"><i style="border-color:' + COR.rc + '"></i>valor do minuto do RC102 (µSv/h)</span>')
      : secs.length ? '<span class="key" data-u="rate"><i style="border-color:' + (rc ? COR.rc : COR.gmc) + '"></i>leitura a cada segundo (µSv/h)</span><span class="key"><i style="border-color:' + COR.muted + '"></i>valor do minuto (gráfico principal)</span>'
      : '<span class="key"><i style="border-color:' + (rc ? COR.rc : COR.gmc) + '"></i>valor do minuto (gráfico principal)</span>') +
    `<span class="key"><i style="border-color:${color};border-top-style:dashed"></i>limite</span>` +
    `<span class="key"><b class="sw" style="background:${color}"></b>alerta</span>`;
  const note = $("adNote");
  const notes = [];
  if (!(secs.length && d.detailed)) notes.push(e.retro ? "Alerta achado no histórico do contador: só há o valor de cada minuto."
    : !secs.length && rc ? "Só há o valor de cada minuto do RC102."
    : !secs.length ? "Só há o valor de cada minuto. O detalhe por segundo é guardado nos alertas ao vivo a partir da versão 0.22.0."
    : "O detalhe por segundo não cobre o alerta inteiro (o app foi fechado ou reaberto no meio).");
  if (ep && ep.alerts > 1) notes.push(`Faz parte de um episódio de ${ep.alerts} alertas, ${hhmm(ep.from)}–${hhmm(ep.to)} (nível mais alto: ${({ perigo: "perigo", alarme: "alarme" })[ep.level] || "atenção"}); o mínimo e a média são do episódio inteiro.`);
  for (const b of (ep && ep.breaks) || []) notes.push(`Sem leitura de ${hhmm(b.from)} a ${hhmm(b.to)} (${b.reason}). Ao voltar, a leitura ainda estava alta: o alerta seguiu no mesmo episódio. O tempo sem leitura não entra no mínimo nem na média.`);
  if (ep && ep.endReason && !e.active) notes.push(`O episódio terminou porque parou de chegar leitura (${ep.endReason}) às ${hhmm(ep.to)}, não porque a contagem voltou ao normal. Se baixar o histórico do contador, os minutos depois disso aparecem no gráfico.`);
  note.hidden = !notes.length;
  note.textContent = notes.join(" ");
}

function setupAlertDetail() {
  const plot = $("adPlot");
  plot.addEventListener("mousemove", (ev) => {
    const d = state.ad;
    if (!d) return;
    const r = plot.getBoundingClientRect();
    const t0 = d.from, t1 = Math.max(d.to, t0 + 60e3);
    const t = t0 + ((ev.clientX - r.left) / r.width) * (t1 - t0);
    const src = (d.seconds || []).length ? d.seconds : (d.minutes || []).map((p) => ({ t: p.t + 30e3, cpm: p.cpm, m: p.t }));
    if (!src.length) return;
    const p = src.reduce((a, q) => (Math.abs(q.t - t) < Math.abs(a.t - t) ? q : a), src[0]);
    $("adCursor").hidden = false;
    $("adCursor").style.left = ((p.t - t0) / (t1 - t0)) * 100 + "%";
    const tip = $("adTip");
    tip.hidden = false;
    const v = d.device === "radiacode" || d.unit === "usv" ? usvVal(p.cpm) : `${fmt(p.cpm, 0)} CPM`;
    tip.textContent = p.m != null ? `${hhmm(p.m)} · ${v} (minuto)` : `${hhmmss(p.t)} · ${v}`;
    tip.style.left = Math.max(0, Math.min(ev.clientX - r.left + 12, r.width - tip.offsetWidth - 4)) + "px";
  });
  plot.addEventListener("mouseleave", () => { $("adCursor").hidden = true; $("adTip").hidden = true; });
  $("btnAdOpen").addEventListener("click", () => { const d = state.ad; if (d) showRange(d.from, Math.max(d.to, d.from + 2 * 60e3)); });
  $("btnAdWhy").addEventListener("click", () => {
    const d = state.ad;
    if (!d) return;
    const e = (state.alertList || []).find((x) => x.id === state.alertSel) || d.event;
    whyFromAlert(e);
  });
  $("btnAdFp").addEventListener("click", async () => {
    const d = state.ad;
    if (!d) return;
    if (!d.event.fp) return fpMark(d);
    if (await askConfirm({ title: "Desfazer o falso positivo?", text: "O alerta volta a contar aqui e no celular, e o minuto volta como estava.", ok: "Desfazer" })) fpUndo(d.event.fp);
  });
  // alerta ativo: atualiza o gráfico a cada 5 s enquanto a tela Alertas estiver aberta
  setInterval(() => { if (state.view === "alertas" && state.ad && state.ad.event.active) loadAlertDetail(); }, 5000);
}

async function refreshAlerts() {
  const [all, active] = await Promise.all([api.GetEvents("alerta"), api.GetActiveAlerts()]);
  state.activeAlerts = active || [];
  renderActive();
  renderAlertMarks();
  if (state.view === "alertas") renderAlertHistory(all || []);
}

async function openAlertHistory() {
  renderAlertHistory(await api.GetEvents("alerta"));
  showView("alertas", true);
}

function wireAlertHistory() {
  wireBackup();
  wireLogs();
  wireReports();
  wireNotes();
  setupAlertDetail();
  setupRainImpact();
  setupSummary();
  $("btnEvents").addEventListener("click", openEvents);
  $("alertFilter").addEventListener("change", async () => {
    state.alertFilter = $("alertFilter").value;
    renderAlertHistory(await api.GetEvents("alerta"));
  });
  $("alertRangeChip").addEventListener("click", async () => {
    state.alertRange = null;
    renderAlertHistory(await api.GetEvents("alerta"));
  });
  document.querySelectorAll("#alertDevFilter button").forEach((b) => b.addEventListener("click", async () => {
    state.alertDev = b.dataset.adev;
    renderAlertHistory(await api.GetEvents("alerta"));
  }));
}

// ---------- falso positivo (3.1.2) ----------
// O alerta que não foi radiação (leitura torta do aparelho) sai das
// contas e do PDF (na lista fica vazado desde a 3.6.2), aqui e no celular. No RC102 o minuto é refeito sem a
// leitura errada. Desfaz em Configurações › Níveis e alarmes › Falsos positivos.
async function fpMark(d) {
  const e = d.event, rc = d.device === "radiacode";
  const peak = rc ? e.peak : e.peakUSv || 0;
  const text = [`O alerta de ${lvlName(e)} das ${hhmm(e.time)} (${ddmm(e.time)}) continua na lista, vazado, mas sai da dose, dos picos, das contas e do PDF, aqui e no celular.`];
  if (rc && peak) text.push(`O minuto ${hhmm(e.peakAt || e.time)} é refeito sem a leitura de ${usvVal(peak)}.`);
  text.push("Dá para desfazer no próprio alerta ou em Configurações › Níveis e alarmes › Falsos positivos.");
  if (!(await askConfirm({ title: "Marcar como falso positivo?", text, ok: "Marcar" }))) return;
  let f;
  try { f = await call(api.MarkFalsePositive, e.id); } catch (x) { return; }
  toastBox("Marcado como falso positivo", "O alerta continua na lista, vazado, e saiu das contas aqui e no celular.", { action: ["Desfazer", () => fpUndo(f.id)] });
  await fpRefreshKeep(f.id);
  fpLoadList();
}
// depois de marcar ou desfazer, o mesmo alerta continua escolhido
async function fpRefreshKeep(fp, was) {
  await refreshAlerts();
  await fpAlertsSync();
  // desfeito: volta a ser um alerta comum (às vezes junto do episódio dele)
  const ep = (state.alertList || []).find((x) => (fp ? x.fp === fp
    : !x.fp && was && (x.device || "") === (was.device || "") && x.time <= was.time && was.time <= (x.end || x.time)));
  if (ep && ep.id !== state.alertSel) selectAlert(ep.id);
}
async function fpUndo(id) {
  const was = (state.alertList || []).find((x) => x.fp === id);
  try { await call(api.UnmarkFalsePositive, id); } catch (x) { return; }
  toast("O alerta voltou a contar.");
  await fpRefreshKeep("", was);
  fpLoadList();
}
async function fpLoadList() {
  const ul = $("fpList");
  if (!ul || !api.GetFalsePositives) return;
  let list = [];
  try { list = (await api.GetFalsePositives()) || []; } catch (x) { list = []; }
  ul.replaceChildren();
  for (const f of list) {
    const li = document.createElement("li");
    const info = document.createElement("div");
    const t = document.createElement("span");
    t.textContent = `${lvlName(f)} no ${f.device === "radiacode" ? "RC102" : "GMC-800"}`;
    const w = document.createElement("span");
    w.className = "small muted mono";
    w.textContent = `${ddmm(f.time)} ${hhmm(f.time)}`;
    info.append(t, w);
    if (f.peakUSv) {
      const s = document.createElement("span");
      s.className = "small muted mono";
      s.textContent = `pico ${usvVal(f.peakUSv)}`;
      info.append(s);
    }
    const b = document.createElement("button");
    b.type = "button"; b.className = "btn small"; b.textContent = "Desfazer";
    b.addEventListener("click", async () => {
      if (await askConfirm({ title: "Desfazer o falso positivo?", text: "O alerta volta a contar aqui e no celular, e o minuto volta como estava.", ok: "Desfazer" })) fpUndo(f.id);
    });
    li.append(info, b);
    ul.appendChild(li);
  }
  $("fpEmpty").hidden = list.length > 0;
}

async function refreshEventsList() { renderList($("eventsList"), await api.GetEvents("evento"), 1000, "Nada por enquanto.", false); }
async function refreshEvents() {
  await refreshAlerts();
  if ($("eventsDlg").open) await refreshEventsList();
}
function openEvents() { refreshEventsList(); showEvTab(state.evTab || "log"); $("eventsDlg").showModal(); }
