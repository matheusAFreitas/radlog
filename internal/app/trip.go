package app

import (
	"errors"
	"math"
	"sort"
	"time"
)

// ---------- resumo da saída (2.67.0) ----------
//
// Quando você volta para casa, o resumo junta o que o RC102 viu enquanto
// você estava fora: dose, média, pico, o gráfico, o espectro da saída
// comparado com o de casa e como o aparelho estava. Tudo é calculado na hora
// com o que já está gravado; só o período (Fora de casa) diz o intervalo.
// Nunca GPS: o lugar é o nome que você dá para a saída.

// TripLine é uma linha gama da saída comparada com a de casa.
type TripLine struct {
	Nuclide string  `json:"nuclide"`
	Group   string  `json:"group"`
	KeV     float64 `json:"kev"`
	Pct     float64 `json:"pct"`  // saída ÷ casa − 1, em %, só o pico (acima do contínuo)
	More    bool    `json:"more"` // o pico passou de 3σ acima do de casa
	Less    bool    `json:"less"` // o pico ficou 3σ abaixo do de casa
	HasHome bool    `json:"hasHome"`
	// contagens por minuto só no pico (acima do contínuo de cada espectro),
	// na saída e em casa: "em casa × fora de casa" (2.69.1)
	Out  float64 `json:"out"`
	Home float64 `json:"home"`
}

// TripEvent é um aviso do aparelho no intervalo.
type TripEvent struct {
	T     int64  `json:"t"`
	Event string `json:"event"`
}

// TripSummary é o resumo de uma saída.
type TripSummary struct {
	Period      Period  `json:"period"`
	From        int64   `json:"from"`
	To          int64   `json:"to"`
	Open        bool    `json:"open"`
	DefaultName bool    `json:"defaultName"` // nome padrão: a tela mostra "Saída de ter 10/11"
	RC          *RcSum  `json:"rc"`
	StepMs      int64   `json:"stepMs"`
	HomeUSv     float64 `json:"homeUSv"` // fundo de casa no dia (µSv/h)
	HomeSrc     string  `json:"homeSrc"` // "gmc" | "rc" | ""
	// espectro: Obj = saída, Bg = casa (24 h antes), Peaks = linhas da saída
	Spec      *MeasureSpectrum `json:"spec"`
	SpecRows  int              `json:"specRows"`
	Lines     []TripLine       `json:"lines"`
	HasBat    bool             `json:"hasBat"`
	Bat0      float64          `json:"bat0"`
	Bat1      float64          `json:"bat1"`
	HasTemp   bool             `json:"hasTemp"`
	TempMin   float64          `json:"tempMin"`
	TempMax   float64          `json:"tempMax"`
	TempMaxAt int64            `json:"tempMaxAt"`
	Events    []TripEvent      `json:"events"`
}

// youOut: você saiu de casa no trecho. É o GMC-800 junto, ou o trecho diz "eu
// não estava em casa" (2.101.8: a mesma regra do awayCheckerFor do RC102).
// Ignorar o GMC-800 ou deixar os dois em casa não é sair.
func youOut(p Period) bool {
	g, _ := periodWhere(p)
	return g == WhereMe || p.NotHome
}

// isTrip: você saiu de casa e o RC102 foi junto (é ele que mede a saída).
func isTrip(p Period) bool {
	_, rc := periodWhere(p)
	return rc == WhereMe && youOut(p)
}

// plannedNameDefault é o nome que o app dá a uma saída programada sem nome
// (2.101.8: conta como nome padrão, e a tela traduz).
const plannedNameDefault = "Saída programada"

// isDefaultPeriodName: o nome ainda é o que o app deu.
func isDefaultPeriodName(name string) bool {
	if name == "" || name == periodNameOut || name == "Fora de casa" || name == plannedNameDefault {
		return true
	}
	ws := []string{WhereHome, WhereMe, WhereOff}
	for _, g := range ws {
		for _, r := range ws {
			if name == periodName(g, r) {
				return true
			}
		}
	}
	return false
}

// tripStep é o passo do gráfico: minuto a minuto até 6 h, depois até ~360 pontos.
func tripStep(span time.Duration) time.Duration {
	st := time.Minute
	if span > 6*time.Hour {
		st = (span / 360).Round(time.Minute)
		if st < time.Minute {
			st = time.Minute
		}
	}
	return st
}

// GetTripSummary monta o resumo da saída id.
func (a *App) GetTripSummary(id int64) (TripSummary, error) {
	a.mu.Lock()
	var p Period
	found := false
	for _, q := range a.periods {
		if q.ID == id {
			p, found = q, true
		}
	}
	a.mu.Unlock()
	if !found {
		return TripSummary{}, errors.New("período não encontrado")
	}
	return a.tripSummary(p, time.Now()), nil
}

func (a *App) tripSummary(p Period, now time.Time) TripSummary {
	out := TripSummary{Period: p, From: p.From, To: p.To, Open: p.To == 0, DefaultName: isDefaultPeriodName(p.Name), Lines: []TripLine{}, Events: []TripEvent{}}
	if out.Open || out.To > now.UnixMilli() {
		out.To = now.UnixMilli()
	}
	from, to := time.UnixMilli(out.From), time.UnixMilli(out.To)
	if !to.After(from) {
		return out
	}
	step := tripStep(to.Sub(from))
	n := int((to.Sub(from) + step - 1) / step)
	out.StepMs = step.Milliseconds()
	out.RC = a.rcSummary(from, to, step, n)

	// fundo de casa no dia: mediana do GMC-800 em casa, pela calibração de agora
	// 2.101.5: o RC102 foi junto e tem fundo de casa: compara com o dele
	d0 := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, from.Location())
	if p.RC == WhereMe && out.RC != nil && out.RC.BgUSv > 0 {
		out.HomeUSv, out.HomeSrc = out.RC.BgUSv, "rc"
	} else if med, nm := a.homeMedian(d0, d0.AddDate(0, 0, 1)); nm >= 60 && med > 0 {
		a.mu.Lock()
		out.HomeUSv = a.convCalLocked().USv(med)
		a.mu.Unlock()
		out.HomeSrc = "gmc"
	} else if out.RC != nil && out.RC.BgUSv > 0 {
		out.HomeUSv, out.HomeSrc = out.RC.BgUSv, "rc"
	}

	a.tripSpectrum(&out)
	a.tripDevice(&out)
	return out
}

// rcSpecEach passa por cada linha gravada do espectrograma que toca
// [fromMs, toMs], sem guardar todas (um mês são dezenas de milhares).
func (a *App) rcSpecEach(fromMs, toMs int64, fn func(r rcSpecRow)) {
	if a.dataDir == "" {
		return
	}
	a.rcSpecFlush()
	names, days := a.rcSpecFiles()
	// linhas de buraco ficam para o fim: tira delas o que as linhas por
	// minuto (de qualquer aparelho) já contam (rcspecdedup.go). Duas
	// passadas para não guardar o mês inteiro na memória.
	var d rcSpecDedup
	pass := func(each func(r rcSpecRow)) {
		for i, name := range names {
			// uma linha que cobre a saída inteira pode ser gravada no dia seguinte
			if days[i].UnixMilli() > toMs+24*3600e3 || days[i].AddDate(0, 0, 1).UnixMilli() < fromMs {
				continue
			}
			for _, r := range a.rcSpecRead(name) {
				if r.T > fromMs && float64(r.T)-r.S*1000 < float64(toMs) {
					each(r)
				}
			}
		}
	}
	pass(func(r rcSpecRow) { d.add(r) })
	pass(func(r rcSpecRow) {
		if rcSpecIsGap(r) {
			return
		}
		fn(r)
		d.fine(r)
	})
	for _, r := range d.done() {
		fn(r)
	}
}

// tripMinHome: com menos que isso de casa nas 24 h antes, procura em 7 dias.
const tripMinHome = 3600.0

// tripExtraMin: a partir disso de casa dentro das linhas da saída (s), tira
// esse pedaço pelo espectro de casa; menos que isso é só o atraso da volta.
const tripExtraMin = 15 * 60.0

// tripSpectrum soma as linhas do espectrograma que caem na saída (com o
// RC102 longe do PC, a primeira linha depois que ele volta cobre a saída
// inteira) e compara com o espectro de casa antes da saída.
func (a *App) tripSpectrum(out *TripSummary) { a.spectrumVsHome(out, false) }

// spectrumVsHome: com inside (o relatório de um período), "em casa" são as
// linhas do próprio período fora das saídas; sem casa suficiente dentro,
// vale o de antes, como na saída.
func (a *App) spectrumVsHome(out *TripSummary, inside bool) {
	inTrip := func(r rcSpecRow) bool {
		r0, r1 := float64(r.T)-r.S*1000, float64(r.T)
		ov := math.Min(r1, float64(out.To)) - math.Max(r0, float64(out.From))
		// conta se a maior parte da linha cai na saída (ou se ela cobre quase toda a saída)
		return ov > 0 && (ov >= 0.5*(r1-r0) || ov >= 0.8*float64(out.To-out.From))
	}
	away := a.rcAwayChecker()
	var (
		nch           int
		ref           [3]float64
		obj, bgIn     []uint32
		objSec, bgIns float64
		bg24, bg7     []uint32
		bg24s, bg7sec float64
		extraSec      float64 // tempo de casa dentro das linhas que contaram na saída
	)
	addTo := func(dst []uint32, c []uint32) {
		for i, v := range c {
			dst[i] += v
		}
	}
	// a linha da volta só é gravada quando o RC102 reconecta: procura até 1 dia depois
	a.rcSpecEach(out.From-7*24*3600e3, out.To+24*3600e3, func(r rcSpecRow) {
		if len(r.C) == 0 {
			return
		}
		if nch == 0 {
			nch = len(r.C)
			obj, bg24, bg7, bgIn = make([]uint32, nch), make([]uint32, nch), make([]uint32, nch), make([]uint32, nch)
		}
		if len(r.C) != nch {
			return
		}
		if inTrip(r) {
			addTo(obj, r.C)
			objSec += r.S
			// a linha da volta pode começar bem antes da saída (o último
			// espectro gravado antes de o RC102 sair do alcance)
			r0, r1 := float64(r.T)-r.S*1000, float64(r.T)
			ov := math.Min(r1, float64(out.To)) - math.Max(r0, float64(out.From))
			extraSec += math.Max(0, r.S-ov/1000)
			ref = r.A
			out.SpecRows++
			if inside && !away(time.UnixMilli(r.T-int64(r.S*500))) {
				addTo(bgIn, r.C)
				bgIns += r.S
			}
			return
		}
		r0 := r.T - int64(r.S*1000)
		if r.T > out.From || away(time.UnixMilli(r.T-int64(r.S*500))) {
			return
		}
		if r0 >= out.From-7*24*3600e3 {
			addTo(bg7, r.C)
			bg7sec += r.S
		}
		if r0 >= out.From-24*3600e3 {
			addTo(bg24, r.C)
			bg24s += r.S
		}
	})
	if objSec <= 0 || ref[1] <= 0 {
		out.SpecRows = 0
		return
	}
	bg, bgSec := bg24, bg24s
	if inside && bgIns >= tripMinHome {
		bg, bgSec = bgIn, bgIns
	} else if bgSec < tripMinHome {
		bg, bgSec = bg7, bg7sec
	}
	// tira das linhas da saída o pedaço de casa que veio junto, pelo espectro
	// de casa (o relatório dizia 14 h de espectro numa saída de 10 h)
	// objF/objVar: a saída sem piso e a variância de cada canal (contagem
	// original + fator²·casa), para a conta das linhas; obj (com piso em 0)
	// fica só para o desenho e a busca de picos (QA, 13/11)
	objF, objVar := make([]float64, nch), make([]float64, nch)
	for i, v := range obj {
		objF[i], objVar[i] = float64(v), float64(v)
	}
	if extraSec >= tripExtraMin && bgSec > 0 && extraSec < objSec {
		f := extraSec / bgSec
		for i := range obj {
			objF[i] -= float64(bg[i]) * f
			objVar[i] += float64(bg[i]) * f * f
			obj[i] = uint32(math.Max(0, math.Round(objF[i])))
		}
		objSec -= extraSec
	}
	sp := &MeasureSpectrum{A: ref, Obj: obj, ObjSec: objSec}
	// as linhas da saída: o SNIP no espectro dela sozinho, como no Acumulado
	alone := &MeasureSpectrum{A: ref, Obj: obj, ObjSec: objSec, Bg: make([]uint32, nch), BgSec: 1}
	sp.Peaks = alone.findPeaks()
	if bgSec > 0 {
		sp.Bg, sp.BgSec = bg, bgSec
		// "mais que em casa": as linhas que passam de 3σ acima de casa
		vs := &MeasureSpectrum{A: ref, Obj: obj, ObjSec: objSec, Bg: bg, BgSec: bgSec}
		more := vs.findPeaks()
		// o pico de cada lado, cada um acima do próprio contínuo: o contínuo da
		// saída e o de casa são diferentes (outro lugar, outro espalhamento), e
		// comparar a janela inteira dava "-20%" num pico que subiu
		objC := (&MeasureSpectrum{A: ref, Obj: obj}).snipContinuum()
		bgC := (&MeasureSpectrum{A: ref, Obj: bg}).snipContinuum()
		seen := map[float64]bool{}
		add := func(pk SpecPeak) {
			if seen[pk.KeV] {
				return
			}
			seen[pk.KeV] = true
			l := TripLine{Nuclide: pk.Nuclide, Group: pk.Group, KeV: pk.KeV, HasHome: true}
			o, oe := tripPeakRate(sp, objF, objVar, objC, objSec, pk.KeV)
			h, he := tripPeakRate(sp, u32f(bg), nil, bgC, bgSec, pk.KeV)
			l.Out, l.Home = math.Max(o, 0), math.Max(h, 0)
			if l.Home > 0 {
				l.Pct = (l.Out/l.Home - 1) * 100
			}
			if e := math.Hypot(oe, he); e > 0 {
				z := (o - h) / e
				l.More, l.Less = z > 3, z < -3
			}
			out.Lines = append(out.Lines, l)
		}
		for _, m := range more {
			add(m)
		}
		for _, pk := range sp.Peaks {
			add(pk)
		}
		sort.SliceStable(out.Lines, func(i, j int) bool {
			if out.Lines[i].More != out.Lines[j].More {
				return out.Lines[i].More
			}
			return out.Lines[i].KeV < out.Lines[j].KeV
		})
	} else {
		for _, pk := range sp.Peaks {
			out.Lines = append(out.Lines, TripLine{Nuclide: pk.Nuclide, Group: pk.Group, KeV: pk.KeV})
		}
	}
	out.Spec = sp
}

// tripPeakRate são as contagens por minuto do pico acima do contínuo (cont,
// do SNIP), e a incerteza, numa janela de ±0,6 FWHM em volta da linha.
// variance nil = contagem pura (variância = y).
func tripPeakRate(s *MeasureSpectrum, y, variance, cont []float64, sec, kev float64) (rate, err float64) {
	if sec <= 0 || len(cont) != len(y) {
		return 0, 0
	}
	h := 0.6 * specFWHM(kev)
	var net, vr float64
	for i := range y {
		if e := s.energy(i); e >= kev-h && e < kev+h {
			net += y[i] - cont[i]
			if variance != nil {
				vr += variance[i]
			} else {
				vr += math.Max(y[i], 0)
			}
		}
	}
	return net / sec * 60, math.Sqrt(vr) / sec * 60
}

// tripWarn são os avisos do aparelho que entram no resumo: alarmes 1 e 2,
// fora de escala, temperatura e bateria (ligar, carregar etc. não entram).
var tripWarn = map[int]bool{2: true, 6: true, 9: true, 10: true, 11: true, 12: true, 13: true, 14: true,
	15: true, 16: true, 20: true, 21: true, 22: true}

// tripDevice: bateria, temperatura e avisos do RC102 no intervalo (rclog).
func (a *App) tripDevice(out *TripSummary) {
	pg := a.GetRcLog(out.From, out.To, []string{"raro", "evento"}, 2000, 0)
	items := pg.Items
	sort.SliceStable(items, func(i, j int) bool { return items[i].T < items[j].T })
	for _, it := range items {
		switch it.Kind {
		case "raro":
			if it.HasBat {
				if !out.HasBat {
					out.Bat0 = it.Battery
				}
				out.HasBat, out.Bat1 = true, it.Battery
			}
			if it.HasTemp {
				if !out.HasTemp || it.Temp < out.TempMin {
					out.TempMin = it.Temp
				}
				if !out.HasTemp || it.Temp > out.TempMax {
					out.TempMax, out.TempMaxAt = it.Temp, it.T
				}
				out.HasTemp = true
			}
		case "evento":
			if tripWarn[it.Code] {
				out.Events = append(out.Events, TripEvent{T: it.T, Event: it.Event})
			}
		}
	}
}

func u32f(v []uint32) []float64 {
	out := make([]float64, len(v))
	for i, x := range v {
		out[i] = float64(x)
	}
	return out
}
