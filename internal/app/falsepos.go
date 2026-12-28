package app

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// ---------- falso positivo (3.1.2) ----------
//
// 3.6.2 (ACE, 21/12): o alerta marcado continua na lista, com o ícone vazado
// e a etiqueta "falso positivo", e abre o detalhe com "Desfazer". Ele segue
// fora de a.events (e por isso fora da dose, dos picos, das contas e do PDF):
// a lista e o detalhe montam a linha pelas linhas guardadas na marca
// (GetFalsePosAlerts, fpEventLocked), com id negativo.
//
// O ACE pediu um botão para o alerta que não foi radiação (19/12: Perigo de
// 143 µSv/h do RC102, uma leitura torta do Bluetooth). Marcar:
//   - tira o alerta (e os outros do mesmo episódio) da lista, das contas e do
//     PDF, aqui e nos outros aparelhos;
//   - no RC102, refaz o minuto sem as leituras erradas (as que passaram do
//     limite dentro do alerta, pelos segundos guardados do alerta);
//   - guarda as linhas dos alertas e dos minutos de antes, para desfazer.
//
// Vai pela nuvem e pelo backup em falsos-positivos.json: cada marca tem a hora
// da última mudança e a mais nova vale (marcar e desfazer). O alerta que chega
// de outro aparelho com marca ligada não entra, e o minuto que chega é trocado
// pelo corrigido: a mescla só acrescenta, então sem isso ele voltaria.

const fpFileName = "falsos-positivos.json"

// FalsePos é um alerta marcado como falso positivo.
type FalsePos struct {
	ID     string  `json:"id"` // chave do primeiro alerta do episódio
	On     bool    `json:"on"`
	T      int64   `json:"t"` // ms da última mudança
	Device string  `json:"device,omitempty"`
	Level  string  `json:"level"`
	Time   int64   `json:"time"`
	End    int64   `json:"end,omitempty"`
	Peak   float64 `json:"peak,omitempty"` // µSv/h no RC102; CPM no GMC
	// pico em µSv/h para a tela (só na lista; no GMC pela calibração da hora)
	PeakUSv float64 `json:"peakUSv,omitempty"`
	// as linhas dos alertas (alertas.csv), para desfazer e para barrar os
	// que chegam de outro aparelho
	Alerts [][]string `json:"alerts"`
	// minutos do RC102 corrigidos
	Minutes []fpMinute `json:"minutes,omitempty"`
}

// fpMinute é um minuto do RC102 refeito: as linhas de antes e a de agora.
type fpMinute struct {
	File string   `json:"file"` // AAAA-MM.csv
	Key  string   `json:"key"`  // hora como está no arquivo
	Orig []string `json:"orig"`
	Fix  string   `json:"fix"`
	Bad  int      `json:"bad"` // leituras tiradas
}

// fpKey identifica o alerta em todos os aparelhos (o texto muda com o idioma).
func fpKey(e Event) string {
	lvl := e.Level
	if lvl == "" {
		lvl = "atencao"
	}
	return fmt.Sprintf("%s|%d|%s", e.Device, e.Time/1000, lvl)
}

func (a *App) fpPath() string { return filepath.Join(a.dataDir, fpFileName) }

// fpLoadLocked lê o arquivo uma vez (precisa de a.mu).
func (a *App) fpLoadLocked() {
	if a.fp != nil {
		return
	}
	a.fp = map[string]*FalsePos{}
	if a.dataDir == "" {
		return
	}
	var list []*FalsePos
	if a.readStateJSON(a.fpPath(), "falsos positivos", &list) {
		for _, f := range list {
			if f != nil && f.ID != "" {
				a.fp[f.ID] = f
			}
		}
	}
}

func (a *App) fpListLocked() []*FalsePos {
	out := make([]*FalsePos, 0, len(a.fp))
	for _, f := range a.fp {
		out = append(out, f)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Time > out[j].Time })
	return out
}

func (a *App) fpSaveLocked() {
	if a.dataDir == "" {
		return
	}
	b, _ := json.MarshalIndent(a.fpListLocked(), "", "  ")
	if err := writeFileAtomic(a.fpPath(), b, 0o644); err != nil {
		a.logf("não consegui gravar os falsos positivos (%v)", err)
	}
}

// fpJSON é o arquivo para o pacote da nuvem e o backup (nil = nenhum).
func (a *App) fpJSON() []byte {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fpLoadLocked()
	if len(a.fp) == 0 {
		return nil
	}
	b, _ := json.Marshal(a.fpListLocked())
	return b
}

// fpBlockedLocked: o alerta está num falso positivo ligado (não entra).
func (a *App) fpBlockedLocked(e Event) bool {
	if e.Kind != kindAlert {
		return false
	}
	a.fpLoadLocked()
	k := fpKey(e)
	for _, f := range a.fp {
		if !f.On {
			continue
		}
		for _, r := range f.Alerts {
			if ev, ok := parseEventRow(r); ok && fpKey(ev) == k {
				return true
			}
		}
	}
	return false
}

// fpMinuteFixes são as linhas corrigidas, por arquivo e hora, das marcas
// ligadas (a mescla dos minutos usa no lugar das que chegam).
func (a *App) fpMinuteFixes() map[string]string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fpLoadLocked()
	out := map[string]string{}
	for _, f := range a.fp {
		if f.On {
			for _, m := range f.Minutes {
				out[m.File+"|"+m.Key] = m.Fix
			}
		}
	}
	return out
}

// GetFalsePositives lista os alertas marcados (mais novos primeiro).
func (a *App) GetFalsePositives() []FalsePos {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.fpLoadLocked()
	out := []FalsePos{}
	for _, f := range a.fpListLocked() {
		if f.On {
			c := *f
			c.Alerts, c.Minutes = nil, nil
			c.PeakUSv = c.Peak
			if c.Device != devRC && c.Peak > 0 {
				c.PeakUSv = a.calTLLocked().USvAt(time.UnixMilli(c.Time), c.Peak)
			}
			out = append(out, c)
		}
	}
	return out
}

// fpEventID é o id (negativo, fixo) do alerta guardado na marca: não bate com
// os ids da lista de eventos, que são positivos.
func fpEventID(e Event) int64 {
	id := e.Time * 2
	if e.Device == devRC {
		id++
	}
	return -id
}

// fpEventsLocked são os alertas das marcas ligadas, prontos para a tela.
func (a *App) fpEventsLocked() []Event {
	a.fpLoadLocked()
	var out []Event
	for _, f := range a.fpListLocked() {
		if !f.On {
			continue
		}
		for _, r := range f.Alerts {
			e, ok := parseEventRow(r)
			if !ok || e.Kind != kindAlert {
				continue
			}
			e.ID, e.FP, e.FPAt = fpEventID(e), f.ID, f.T
			out = append(out, e)
		}
	}
	return out
}

// fpEventLocked acha o alerta guardado numa marca pelo id negativo.
func (a *App) fpEventLocked(id int64) *Event {
	for _, e := range a.fpEventsLocked() {
		if e.ID == id {
			return &e
		}
	}
	return nil
}

// GetFalsePosAlerts são os alertas marcados como falso positivo, para a lista
// de alertas mostrar vazados (3.6.2). Não entram em conta nenhuma.
func (a *App) GetFalsePosAlerts() []Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []Event{}
	for _, e := range a.fpEventsLocked() {
		a.evUSvLocked(&e)
		out = append(out, e)
	}
	return out
}

// MarkFalsePositive marca o alerta (e o episódio dele) como falso positivo.
func (a *App) MarkFalsePositive(id int64) (FalsePos, error) {
	a.mu.Lock()
	ep := a.eventLocked(id)
	if ep == nil || ep.Kind != kindAlert || ep.Demo {
		a.mu.Unlock()
		return FalsePos{}, errors.New("alerta não encontrado")
	}
	if a.isActiveLocked(id) || (ep.End == 0 && !ep.Retro) {
		a.mu.Unlock()
		return FalsePos{}, errors.New("o alerta ainda está acontecendo: dá para marcar quando ele acabar")
	}
	// o episódio inteiro (atenção → alarme → perigo do mesmo aparelho)
	var same []Event
	for _, e := range a.events {
		if e.Kind == kindAlert && !e.Demo && e.Device == ep.Device && e.Retro == ep.Retro {
			same = append(same, e)
		}
	}
	var ids []int64
	for _, x := range alertEpisodes(same, time.Now()) {
		for _, i := range x.IDs {
			if i == id {
				ids = x.IDs
			}
		}
	}
	if len(ids) == 0 {
		ids = []int64{id}
	}
	in := map[int64]bool{}
	for _, i := range ids {
		in[i] = true
	}
	var evs []Event
	for _, e := range a.events {
		if in[e.ID] {
			if a.isActiveLocked(e.ID) {
				a.mu.Unlock()
				return FalsePos{}, errors.New("o alerta ainda está acontecendo: dá para marcar quando ele acabar")
			}
			evs = append(evs, e)
		}
	}
	a.mu.Unlock()
	sort.Slice(evs, func(i, j int) bool { return evs[i].Time < evs[j].Time })

	f := &FalsePos{ID: fpKey(evs[0]), On: true, T: time.Now().UnixMilli(), Device: evs[0].Device, Level: "atencao", Time: evs[0].Time}
	for _, e := range evs {
		f.Alerts = append(f.Alerts, eventRow(e))
		if levelRank[e.Level] > levelRank[f.Level] {
			f.Level = e.Level
		}
		f.End = max(f.End, e.End, e.PeakAt)
		f.Peak = max(f.Peak, e.Peak)
	}
	if f.Device == devRC {
		f.Minutes = a.fpComputeMinutes(evs)
	}

	a.mu.Lock()
	a.fpLoadLocked()
	if old, ok := a.fp[f.ID]; ok && old.On {
		a.mu.Unlock()
		return *old, nil
	}
	a.fp[f.ID] = f
	a.fpSaveLocked()
	a.mu.Unlock()
	a.fpApply(f, true)
	a.logf("alerta marcado como falso positivo: %s (%d alerta(s), %d minuto(s) refeito(s))", f.ID, len(f.Alerts), len(f.Minutes))
	c := *f
	c.Alerts, c.Minutes = nil, nil
	return c, nil
}

// UnmarkFalsePositive desfaz a marca: o alerta e os minutos voltam.
func (a *App) UnmarkFalsePositive(id string) error {
	a.mu.Lock()
	a.fpLoadLocked()
	f, ok := a.fp[id]
	if !ok || !f.On {
		a.mu.Unlock()
		return errors.New("falso positivo não encontrado")
	}
	f.On, f.T = false, time.Now().UnixMilli()
	a.fpSaveLocked()
	c := *f
	a.mu.Unlock()
	a.fpApply(&c, false)
	a.logf("falso positivo desfeito: %s", id)
	return nil
}

// fpApply tira (on) ou devolve (!on) os alertas e os minutos da marca.
func (a *App) fpApply(f *FalsePos, on bool) {
	keys := map[string]bool{}
	var evs []Event
	for _, r := range f.Alerts {
		if ev, ok := parseEventRow(r); ok {
			keys[fpKey(ev)] = true
			evs = append(evs, ev)
		}
	}
	changed := false
	a.mu.Lock()
	if on {
		out := a.events[:0]
		for _, e := range a.events {
			if e.Kind == kindAlert && keys[fpKey(e)] && !a.isActiveLocked(e.ID) {
				changed = true
				continue
			}
			out = append(out, e)
		}
		a.events = out
	} else {
		have := map[string]bool{}
		for _, e := range a.events {
			if e.Kind == kindAlert {
				have[fpKey(e)] = true
			}
		}
		for _, e := range evs {
			if have[fpKey(e)] {
				continue
			}
			a.evSeq++
			e.ID = a.evSeq
			a.events = append(a.events, e)
			changed = true
		}
		sort.SliceStable(a.events, func(i, j int) bool { return a.events[i].Time < a.events[j].Time })
	}
	a.mu.Unlock()
	if changed {
		a.saveEvents()
	}
	if len(f.Minutes) > 0 {
		a.fpWriteMinutes(f.Minutes, on)
	}
	a.emit("event", Event{Kind: kindAlert})
	a.emit("stored", time.Now().UnixMilli())
}

// fpComputeMinutes refaz os minutos do RC102 tocados pelas leituras erradas
// do alerta: as que passaram de 90% do limite dentro do alerta, pelos
// segundos guardados dele. Sem os segundos, nenhum minuto muda.
func (a *App) fpComputeMinutes(evs []Event) []fpMinute {
	l := a.rcLimits()
	bad := map[int64][]float64{} // minuto (ms) → valores errados
	seen := map[int64]bool{}
	for _, e := range evs {
		lim := rcAlertLimit(e, l)
		end := max(e.End, e.PeakAt, e.Time)
		for _, p := range a.readRcAlertSeconds(e) {
			if p.T < e.Time-1000 || p.T > end+1000 || p.CPM < lim*0.9 {
				continue
			}
			k := p.T*10 + int64(p.CPM) // o mesmo ponto em dois arquivos conta uma vez
			if seen[k] {
				continue
			}
			seen[k] = true
			m := time.UnixMilli(p.T).Truncate(time.Minute).UnixMilli()
			bad[m] = append(bad[m], p.CPM)
		}
	}
	if len(bad) == 0 {
		return nil
	}
	a.rc.fileM.Lock()
	defer a.rc.fileM.Unlock()
	var out []fpMinute
	for m, vals := range bad {
		t := time.UnixMilli(m).Local()
		file := t.Format("2006-01") + ".csv"
		b, err := os.ReadFile(filepath.Join(a.rcDir(), file))
		if err != nil {
			continue
		}
		var orig []string
		key := ""
		var sumC, sumU float64
		n := 0
		prevC, nextC := -1.0, -1.0
		sc := rcScanner(bytes.NewReader(b))
		for sc.Scan() {
			line := sc.Text()
			p := strings.Split(line, ",")
			if len(p) < 4 {
				continue
			}
			lt, err := time.Parse(time.RFC3339, p[0])
			if err != nil {
				continue
			}
			c, _ := strconv.ParseFloat(p[1], 64)
			u, _ := strconv.ParseFloat(p[2], 64)
			k, _ := strconv.Atoi(p[3])
			switch {
			case lt.Equal(t):
				orig = append(orig, line)
				key = p[0]
				k = max(k, 1)
				sumC += c * float64(k)
				sumU += u * float64(k)
				n += k
			case lt.Equal(t.Add(-time.Minute)):
				prevC = c
			case lt.Equal(t.Add(time.Minute)):
				nextC = c
			}
		}
		nb := len(vals)
		if len(orig) == 0 || n <= nb {
			continue
		}
		bs := 0.0
		for _, v := range vals {
			bs += v
		}
		usv := (sumU - bs) / float64(n-nb)
		// o CPS das leituras erradas não fica guardado: vale o dos minutos
		// vizinhos (ou o de antes, se não houver vizinho)
		cps := sumC / float64(n)
		switch {
		case prevC >= 0 && nextC >= 0:
			cps = (prevC + nextC) / 2
		case prevC >= 0:
			cps = prevC
		case nextC >= 0:
			cps = nextC
		}
		if usv < 0 {
			usv = 0
		}
		out = append(out, fpMinute{File: file, Key: key, Orig: orig, Fix: fmt.Sprintf("%s,%.3f,%.5f,%d", key, cps, usv, n-nb), Bad: nb})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// fpWriteMinutes troca as linhas dos minutos no arquivo do mês: a corrigida
// (on) ou as de antes (!on).
func (a *App) fpWriteMinutes(ms []fpMinute, on bool) {
	byFile := map[string][]fpMinute{}
	for _, m := range ms {
		if m.File == "" || strings.ContainsAny(m.File, `/\`) || strings.Contains(m.File, "..") {
			continue
		}
		byFile[m.File] = append(byFile[m.File], m)
	}
	a.rc.fileM.Lock()
	for file, list := range byFile {
		path := filepath.Join(a.rcDir(), file)
		b, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		repl := map[string][]string{}
		for _, m := range list {
			if on {
				repl[m.Key] = []string{m.Fix}
			} else {
				repl[m.Key] = m.Orig
			}
		}
		var out bytes.Buffer
		done := map[string]bool{}
		sc := rcScanner(bytes.NewReader(b))
		for sc.Scan() {
			line := sc.Text()
			k, _, _ := strings.Cut(line, ",")
			if lines, ok := repl[k]; ok {
				if !done[k] {
					for _, l := range lines {
						out.WriteString(l + "\n")
					}
					done[k] = true
				}
				continue
			}
			out.WriteString(line + "\n")
		}
		_ = writeFileAtomic(path, out.Bytes(), 0o644)
	}
	a.rc.fileM.Unlock()
	a.rc.mu.Lock()
	a.rc.today.loaded = false // recalcula a dose de hoje e o último minuto
	a.rc.mu.Unlock()
	a.rc.statsM.Lock()
	a.rc.stats = nil
	a.rc.statsM.Unlock()
}

// fpMerge junta as marcas de outro aparelho (a mudança mais nova vale) e
// aplica as que mudaram aqui. Devolve quantas mudaram.
func (a *App) fpMerge(list []*FalsePos) int {
	var apply []*FalsePos
	a.mu.Lock()
	a.fpLoadLocked()
	for _, in := range list {
		if in == nil || in.ID == "" || len(in.Alerts) == 0 {
			continue
		}
		have, ok := a.fp[in.ID]
		if ok && have.T >= in.T {
			continue
		}
		wasOn := ok && have.On
		a.fp[in.ID] = in
		if in.On != wasOn {
			apply = append(apply, in)
		}
	}
	if len(apply) > 0 {
		a.fpSaveLocked()
	}
	a.mu.Unlock()
	for _, f := range apply {
		a.fpApply(f, f.On)
	}
	return len(apply)
}
