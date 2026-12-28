package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

// ---------- trilha com GPS (celular, 3.4.0) ----------
//
// O celular grava por onde a pessoa passou, com a taxa do RC102 em cada
// ponto. O GPS vem do Android (AddTrackPoint, chamado pelo serviço); a taxa
// é a leitura ao vivo do RC102 naquele instante. Cada trilha fica num
// arquivo em trilhas/ e NUNCA sai do celular nesta versão: não vai para a
// nuvem, para o backup nem para o PDF. O "corte" esconde o começo e o fim
// (perto de casa) de tudo que um dia sair do celular (exportar GPX; nuvem
// depois). Começa sozinha no "Saí de casa" e para no "Voltei".

const (
	trackDirName   = "trilhas"
	trackMaxAcc    = 50.0             // m: ponto pior que isso não entra
	trackWeakAcc   = 20.0             // m: pior que isso é GPS fraco (3.9.0)
	trackMaxSpeed  = 200.0 / 3.6      // m/s: mais rápido que isso é salto do GPS
	trackRateFresh = 5 * time.Second  // leitura do RC102 mais velha que isso: ponto sem taxa
	trackFlushTTL  = 30 * time.Second // grava a trilha aberta no disco no máximo a cada 30 s
	trackCutDef    = 10               // min escondidos no começo e no fim (padrão)
	trackCutMax    = 60
)

// TrackPt é um ponto da trilha. USv = 0: sem leitura do RC102 nesse instante.
type TrackPt struct {
	T   int64   `json:"t"` // ms
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
	Acc float64 `json:"acc"` // m
	USv float64 `json:"usv"` // µSv/h
	CPS float64 `json:"cps"`
	// Weak: GPS fraco (3.9.0). Não é gravado: sai de trackWeak na hora de
	// mostrar. O ponto fica guardado, mas fica fora da linha, da distância
	// e dos arquivos (a não ser que a pessoa peça para levar).
	Weak bool `json:"weak,omitempty"`
}

// TrackMark é um ponto marcado na mão (numerado).
type TrackMark struct {
	N   int     `json:"n"`
	T   int64   `json:"t"`
	Lat float64 `json:"lat"`
	Lon float64 `json:"lon"`
}

// Track é uma trilha inteira (o arquivo).
type Track struct {
	ID      int64       `json:"id"` // ms do começo
	Start   int64       `json:"start"`
	End     int64       `json:"end"` // 0 = gravando
	Auto    bool        `json:"auto"`
	CutFrom int64       `json:"cutFrom"` // ms; 0 = o padrão (começo + N min)
	CutTo   int64       `json:"cutTo"`   // ms; 0 = o padrão (fim − N min)
	Pts     []TrackPt   `json:"pts"`
	Marks   []TrackMark `json:"marks"`
}

// TrackSum é o resumo que a lista e a tela mostram.
type TrackSum struct {
	ID      int64   `json:"id"`
	Start   int64   `json:"start"`
	End     int64   `json:"end"` // 0 = gravando
	Rec     bool    `json:"rec"`
	Auto    bool    `json:"auto"`
	N       int     `json:"n"`
	Dist    float64 `json:"dist"` // m
	Peak    float64 `json:"peak"` // µSv/h
	PeakAt  int64   `json:"peakAt"`
	Avg     float64 `json:"avg"`  // µSv/h (média dos pontos com leitura)
	Dose    float64 `json:"dose"` // µSv no tempo da trilha
	CutFrom int64   `json:"cutFrom"`
	CutTo   int64   `json:"cutTo"` // o trecho que pode sair do celular (efetivo)
	CutSet  bool    `json:"cutSet"`
	Marks   int     `json:"marks"`
}

// TrackView é uma trilha para a tela: o resumo e os pontos depois de since.
type TrackView struct {
	Sum   TrackSum    `json:"sum"`
	Pts   []TrackPt   `json:"pts"`
	Marks []TrackMark `json:"marks"`
}

// TrackPrefs são as escolhas da trilha (só deste celular).
type TrackPrefs struct {
	Auto   bool `json:"auto"`   // começa no "Saí de casa"
	CutMin int  `json:"cutMin"` // min escondidos no começo e no fim
}

// TrackFile é um arquivo exportado (a tela passa para o "compartilhar").
type TrackFile struct {
	Name string `json:"name"`
	Mime string `json:"mime"`
	Data string `json:"data"`
}

type trackState struct {
	once    sync.Once
	mu      sync.Mutex
	cur     *Track
	savedAt time.Time
	prefs   TrackPrefs
}

func (a *App) trackDir() string { return filepath.Join(a.dataDir, trackDirName) }

func (a *App) trackPath(id int64) string {
	return filepath.Join(a.trackDir(), strconv.FormatInt(id, 10)+".json")
}

// trackInit lê as escolhas e retoma a trilha que estava aberta (o app foi
// fechado no meio dela).
func (a *App) trackInit() {
	t := &a.trk
	t.once.Do(func() {
		t.prefs = TrackPrefs{Auto: true, CutMin: trackCutDef}
		if a.dataDir == "" {
			return
		}
		var p struct {
			NoAuto bool `json:"noAuto"`
			CutMin *int `json:"cutMin"`
		}
		if a.readStateJSON(filepath.Join(a.trackDir(), "escolhas.json"), "escolhas da trilha", &p) {
			t.prefs.Auto = !p.NoAuto
			if p.CutMin != nil {
				t.prefs.CutMin = clampCut(*p.CutMin)
			}
		}
		for _, id := range a.trackIDs() {
			var tr Track
			if a.readStateJSON(a.trackPath(id), "trilha", &tr) && tr.End == 0 {
				t.cur = &tr
			}
		}
	})
}

func clampCut(n int) int {
	if n < 0 {
		return 0
	}
	if n > trackCutMax {
		return trackCutMax
	}
	return n
}

func (a *App) trackIDs() []int64 {
	names, _ := filepath.Glob(filepath.Join(a.trackDir(), "*.json"))
	var ids []int64
	for _, n := range names {
		if id, err := strconv.ParseInt(strings.TrimSuffix(filepath.Base(n), ".json"), 10, 64); err == nil {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] > ids[j] })
	return ids
}

// GetTrackPrefs devolve as escolhas da trilha.
func (a *App) GetTrackPrefs() TrackPrefs {
	a.trackInit()
	a.trk.mu.Lock()
	defer a.trk.mu.Unlock()
	return a.trk.prefs
}

// SetTrackPrefs grava as escolhas da trilha.
func (a *App) SetTrackPrefs(p TrackPrefs) (TrackPrefs, error) {
	a.trackInit()
	p.CutMin = clampCut(p.CutMin)
	a.trk.mu.Lock()
	a.trk.prefs = p
	a.trk.mu.Unlock()
	b, _ := json.Marshal(map[string]any{"noAuto": !p.Auto, "cutMin": p.CutMin})
	if err := a.trackWrite(filepath.Join(a.trackDir(), "escolhas.json"), b); err != nil {
		return p, err
	}
	a.emitTrack()
	return p, nil
}

func (a *App) trackWrite(path string, b []byte) error {
	if a.dataDir == "" {
		return nil
	}
	if err := os.MkdirAll(a.trackDir(), 0o755); err != nil {
		return err
	}
	return writeFileAtomic(path, b, 0o644)
}

// trackSaveLocked grava a trilha (com a.trk.mu).
func (a *App) trackSaveLocked(tr *Track) error {
	b, err := json.Marshal(tr)
	if err != nil {
		return err
	}
	return a.trackWrite(a.trackPath(tr.ID), b)
}

// StartTrack começa uma trilha (se nenhuma está gravando).
func (a *App) StartTrack() (TrackSum, error) { return a.startTrack(false, time.Now()) }

func (a *App) startTrack(auto bool, now time.Time) (TrackSum, error) {
	a.trackInit()
	t := &a.trk
	t.mu.Lock()
	if t.cur != nil {
		s := a.trackSumLocked(t.cur, now)
		t.mu.Unlock()
		return s, nil
	}
	ms := now.UnixMilli()
	tr := &Track{ID: ms, Start: ms, Auto: auto, Pts: []TrackPt{}, Marks: []TrackMark{}}
	t.cur, t.savedAt = tr, now
	err := a.trackSaveLocked(tr)
	s := a.trackSumLocked(tr, now)
	t.mu.Unlock()
	if auto {
		a.logEvent("Trilha começou (saí de casa)")
	} else {
		a.logEvent("Trilha começou")
	}
	a.emitTrack()
	return s, err
}

// StopTrack para a trilha que está gravando.
func (a *App) StopTrack() (TrackSum, error) { return a.stopTrack(time.Now()) }

func (a *App) stopTrack(now time.Time) (TrackSum, error) {
	a.trackInit()
	t := &a.trk
	t.mu.Lock()
	tr := t.cur
	if tr == nil {
		t.mu.Unlock()
		return TrackSum{}, nil
	}
	t.cur = nil
	tr.End = now.UnixMilli()
	if n := len(tr.Pts); n > 0 && tr.Pts[n-1].T > tr.End {
		tr.End = tr.Pts[n-1].T
	}
	var err error
	if len(tr.Pts) == 0 {
		// nenhum ponto (sem GPS): não guarda trilha vazia
		if a.dataDir != "" {
			err = os.Remove(a.trackPath(tr.ID))
		}
	} else {
		err = a.trackSaveLocked(tr)
	}
	s := a.trackSumLocked(tr, now)
	t.mu.Unlock()
	if len(tr.Pts) == 0 {
		a.logEvent("Trilha parada sem nenhum ponto do GPS (não foi guardada)")
	} else {
		a.logEvent(fmt.Sprintf("Trilha parada: %d pontos, %.1f km", s.N, s.Dist/1000))
	}
	a.emitTrack()
	if errors.Is(err, os.ErrNotExist) {
		err = nil
	}
	return s, err
}

// trackOnWhere segue o "Saí de casa" / "Voltei" (só no celular).
func (a *App) trackOnWhere(w Whereabouts) {
	if !a.mobile {
		return
	}
	a.trackInit()
	a.trk.mu.Lock()
	cur, auto := a.trk.cur, a.trk.prefs.Auto
	a.trk.mu.Unlock()
	switch {
	case w.Open != nil && cur == nil && auto:
		_, _ = a.startTrack(true, time.Now())
	case w.Open == nil && cur != nil && cur.Auto:
		_, _ = a.stopTrack(time.Now())
	}
}

// AddTrackPoint recebe um ponto do GPS do celular (lat, lon em graus, acc em
// metros, tMs a hora do ponto). Sem trilha gravando, não faz nada.
func (a *App) AddTrackPoint(lat, lon, acc float64, tMs int64) error {
	a.trackInit()
	if math.IsNaN(lat) || math.IsNaN(lon) || lat < -90 || lat > 90 || lon < -180 || lon > 180 || (lat == 0 && lon == 0) {
		return errors.New("ponto inválido")
	}
	if acc > trackMaxAcc {
		return nil
	}
	now := time.Now()
	if tMs <= 0 || tMs > now.UnixMilli()+60_000 {
		tMs = now.UnixMilli()
	}
	p := TrackPt{T: tMs, Lat: lat, Lon: lon, Acc: math.Round(acc*10) / 10}
	// a taxa do RC102 agora (se a leitura é recente)
	a.rc.mu.Lock()
	if a.rc.dev != nil && a.rc.st.State == "conectado" && now.Sub(time.UnixMilli(a.rc.st.Time)) < trackRateFresh {
		p.USv, p.CPS = a.rc.st.USvh, a.rc.st.CPS
	}
	a.rc.mu.Unlock()
	t := &a.trk
	t.mu.Lock()
	tr := t.cur
	if tr == nil || tMs < tr.Start {
		t.mu.Unlock()
		return nil
	}
	if n := len(tr.Pts); n > 0 && tMs <= tr.Pts[n-1].T {
		t.mu.Unlock()
		return nil
	}
	tr.Pts = append(tr.Pts, p)
	var err error
	if now.Sub(t.savedAt) >= trackFlushTTL {
		t.savedAt = now
		err = a.trackSaveLocked(tr)
	}
	t.mu.Unlock()
	a.emitTrack()
	return err
}

// MarkTrackPoint marca o último ponto da trilha (número 1, 2, 3…).
func (a *App) MarkTrackPoint() (int, error) {
	a.trackInit()
	t := &a.trk
	t.mu.Lock()
	defer t.mu.Unlock()
	tr := t.cur
	if tr == nil {
		return 0, errors.New("nenhuma trilha gravando")
	}
	if len(tr.Pts) == 0 {
		return 0, errors.New("ainda sem posição do GPS")
	}
	p := tr.Pts[len(tr.Pts)-1]
	m := TrackMark{N: len(tr.Marks) + 1, T: p.T, Lat: p.Lat, Lon: p.Lon}
	tr.Marks = append(tr.Marks, m)
	t.savedAt = time.Now()
	return m.N, a.trackSaveLocked(tr)
}

func (a *App) emitTrack() {
	a.trk.mu.Lock()
	ev := map[string]any{"rec": a.trk.cur != nil}
	if a.trk.cur != nil {
		ev["id"], ev["n"] = a.trk.cur.ID, len(a.trk.cur.Pts)
	}
	a.trk.mu.Unlock()
	a.emit("track", ev)
}

// GetTrackNow diz se há trilha gravando (o serviço do Android liga o GPS).
func (a *App) GetTrackNow() TrackSum {
	a.trackInit()
	a.trk.mu.Lock()
	defer a.trk.mu.Unlock()
	if a.trk.cur == nil {
		return TrackSum{}
	}
	return a.trackSumLocked(a.trk.cur, time.Now())
}

// GetTracks lista as trilhas, a mais nova primeiro.
func (a *App) GetTracks() []TrackSum {
	a.trackInit()
	now := time.Now()
	out := []TrackSum{}
	a.trk.mu.Lock()
	cur := a.trk.cur
	if cur != nil {
		out = append(out, a.trackSumLocked(cur, now))
	}
	a.trk.mu.Unlock()
	for _, id := range a.trackIDs() {
		if cur != nil && id == cur.ID {
			continue
		}
		var tr Track
		if a.readStateJSON(a.trackPath(id), "trilha", &tr) {
			a.trk.mu.Lock()
			out = append(out, a.trackSumLocked(&tr, now))
			a.trk.mu.Unlock()
		}
	}
	return out
}

// loadTrack devolve uma cópia da trilha (a que está gravando ou do disco).
func (a *App) loadTrack(id int64) (Track, error) {
	a.trackInit()
	a.trk.mu.Lock()
	if c := a.trk.cur; c != nil && (id == 0 || id == c.ID) {
		tr := *c
		tr.Pts = append([]TrackPt(nil), c.Pts...)
		tr.Marks = append([]TrackMark(nil), c.Marks...)
		a.trk.mu.Unlock()
		return tr, nil
	}
	a.trk.mu.Unlock()
	if id == 0 {
		return Track{}, errors.New("nenhuma trilha gravando")
	}
	var tr Track
	if !a.readStateJSON(a.trackPath(id), "trilha", &tr) {
		return Track{}, errors.New("trilha não encontrada")
	}
	return tr, nil
}

// GetTrack devolve a trilha id (0 = a que está gravando) com os pontos
// depois de sinceMs (0 = todos).
func (a *App) GetTrack(id, sinceMs int64) (TrackView, error) {
	tr, err := a.loadTrack(id)
	if err != nil {
		return TrackView{Pts: []TrackPt{}, Marks: []TrackMark{}}, err
	}
	a.trk.mu.Lock()
	v := TrackView{Sum: a.trackSumLocked(&tr, time.Now()), Pts: []TrackPt{}, Marks: tr.Marks}
	a.trk.mu.Unlock()
	if v.Marks == nil {
		v.Marks = []TrackMark{}
	}
	weak := trackWeak(tr.Pts)
	for i, p := range tr.Pts {
		if p.T > sinceMs {
			p.Weak = weak[i]
			v.Pts = append(v.Pts, p)
		}
	}
	return v, nil
}

// SetTrackCut muda o trecho que pode sair do celular (0 = o padrão).
func (a *App) SetTrackCut(id, fromMs, toMs int64) (TrackSum, error) {
	a.trackInit()
	t := &a.trk
	t.mu.Lock()
	defer t.mu.Unlock()
	var tr *Track
	if t.cur != nil && t.cur.ID == id {
		tr = t.cur
	} else {
		var d Track
		if !a.readStateJSON(a.trackPath(id), "trilha", &d) {
			return TrackSum{}, errors.New("trilha não encontrada")
		}
		tr = &d
	}
	if fromMs != 0 && toMs != 0 && toMs <= fromMs {
		return a.trackSumLocked(tr, time.Now()), errors.New("o fim do trecho tem que vir depois do começo")
	}
	tr.CutFrom, tr.CutTo = fromMs, toMs
	err := a.trackSaveLocked(tr)
	return a.trackSumLocked(tr, time.Now()), err
}

// DeleteTrack apaga uma trilha (a que está gravando não).
func (a *App) DeleteTrack(id int64) error {
	a.trackInit()
	a.trk.mu.Lock()
	rec := a.trk.cur != nil && a.trk.cur.ID == id
	a.trk.mu.Unlock()
	if rec {
		return errors.New("pare a trilha antes de apagar")
	}
	if a.dataDir == "" {
		return nil
	}
	if err := os.Remove(a.trackPath(id)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	a.emitTrack()
	return nil
}

// trackCut é o trecho que pode sair do celular (com a.trk.mu).
func (a *App) trackCutLocked(tr *Track, now time.Time) (from, to int64) {
	start, end := tr.Start, tr.End
	if end == 0 {
		end = now.UnixMilli()
	}
	if n := len(tr.Pts); n > 0 {
		start, end = min(start, tr.Pts[0].T), max(end, tr.Pts[n-1].T)
	}
	cut := int64(a.trk.prefs.CutMin) * 60_000
	from, to = start+cut, end-cut
	if tr.CutFrom != 0 {
		from = max(tr.CutFrom, start)
	}
	if tr.CutTo != 0 {
		to = min(tr.CutTo, end)
	}
	if to < from {
		to = from
	}
	return from, to
}

func (a *App) trackSumLocked(tr *Track, now time.Time) TrackSum {
	s := TrackSum{ID: tr.ID, Start: tr.Start, End: tr.End, Rec: tr.End == 0, Auto: tr.Auto, N: len(tr.Pts), Marks: len(tr.Marks)}
	s.CutFrom, s.CutTo = a.trackCutLocked(tr, now)
	s.CutSet = tr.CutFrom != 0 || tr.CutTo != 0
	var sum float64
	var n int
	s.Dist = trackDist(tr.Pts, trackWeak(tr.Pts))
	for i, p := range tr.Pts {
		if i > 0 {
			q := tr.Pts[i-1]
			if q.USv > 0 {
				dt := math.Min(float64(p.T-q.T)/3.6e6, 60.0/3600) // horas; lacuna longa não conta
				s.Dose += q.USv * dt
			}
		}
		if p.USv > 0 {
			sum += p.USv
			n++
			if p.USv > s.Peak {
				s.Peak, s.PeakAt = p.USv, p.T
			}
		}
	}
	if n > 0 {
		s.Avg = sum / float64(n)
	}
	return s
}

// trackWeak marca os pontos de GPS fraco: precisão pior que trackWeakAcc,
// ou um salto (rápido demais desde o último ponto bom, ou sai da rua e volta:
// vai e volta mais de 25 m e termina perto de onde estava). O último ponto
// só é julgado pela precisão e pela velocidade (ainda não tem o seguinte).
func trackWeak(pts []TrackPt) []bool {
	w := make([]bool, len(pts))
	last := -1 // último ponto bom
	for i, p := range pts {
		if p.Acc > trackWeakAcc {
			w[i] = true
			continue
		}
		if last >= 0 {
			q := pts[last]
			out := haversine(q.Lat, q.Lon, p.Lat, p.Lon)
			if dt := float64(p.T-q.T) / 1000; dt > 0 && out/dt > trackMaxSpeed && out > 2*(p.Acc+q.Acc)+10 {
				w[i] = true
				continue
			}
			if i+1 < len(pts) {
				r := pts[i+1]
				back := haversine(p.Lat, p.Lon, r.Lat, r.Lon)
				direct := haversine(q.Lat, q.Lon, r.Lat, r.Lon)
				if out > 25 && back > 25 && direct < 0.5*math.Min(out, back) {
					w[i] = true
					continue
				}
			}
		}
		last = i
	}
	return w
}

// trackDist soma a distância só pelos pontos bons.
func trackDist(pts []TrackPt, weak []bool) float64 {
	d := 0.0
	last := -1
	for i, p := range pts {
		if weak[i] {
			continue
		}
		if last >= 0 {
			d += haversine(pts[last].Lat, pts[last].Lon, p.Lat, p.Lon)
		}
		last = i
	}
	return d
}

// haversine é a distância em metros entre dois pontos.
func haversine(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371000.0
	rad := math.Pi / 180
	dlat, dlon := (lat2-lat1)*rad, (lon2-lon1)*rad
	h := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Sin(dlon/2)*math.Sin(dlon/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(h)))
}

// ExportTrack monta o arquivo da trilha, só com o trecho que pode sair do
// celular. format: "gpx".
//
// weak (3.9.0): leva também os pontos de GPS fraco (padrão: não leva).
func (a *App) ExportTrack(id int64, format string, weak bool) (TrackFile, error) {
	tr, err := a.loadTrack(id)
	if err != nil {
		return TrackFile{}, err
	}
	a.trk.mu.Lock()
	from, to := a.trackCutLocked(&tr, time.Now())
	a.trk.mu.Unlock()
	var pts []TrackPt
	wk := trackWeak(tr.Pts)
	for i, p := range tr.Pts {
		if p.T >= from && p.T <= to && (weak || !wk[i]) {
			pts = append(pts, p)
		}
	}
	if len(pts) == 0 {
		return TrackFile{}, errors.New("o trecho que sai do celular ficou vazio: diminua o corte")
	}
	name := "RadLog-trilha-" + time.UnixMilli(tr.Start).Format("2006-01-02-1504")
	switch format {
	case "gpx":
		return TrackFile{Name: name + ".gpx", Mime: "application/gpx+xml", Data: trackGPX(tr, pts, from, to)}, nil
	case "rctrk":
		data, err := trackRctrk(tr, pts)
		if err != nil {
			return TrackFile{}, err
		}
		return TrackFile{Name: name + ".rctrk", Mime: "application/octet-stream", Data: data}, nil
	}
	return TrackFile{}, errors.New("formato desconhecido")
}

// trackRctrk monta o .rctrk (JSON) do app oficial da Radiacode, que o
// Radiaverse aceita (3.8.0). Conferido com um arquivo de teste: com
// "sv": false o doseRate vai em µR/h (µSv/h × 100); date em segundos Unix,
// countRate em CPS, acc em metros. Só vão os pontos que têm a taxa do RC102.
// O número de série do aparelho fica de fora ("RC-102").
func trackRctrk(tr Track, pts []TrackPt) (string, error) {
	type marker struct {
		Date      int64   `json:"date"`
		CountRate float64 `json:"countRate"`
		DoseRate  float64 `json:"doseRate"`
		Lat       float64 `json:"lat"`
		Lon       float64 `json:"lon"`
		Acc       float64 `json:"acc"`
	}
	type period struct {
		Start    int64 `json:"start"`
		End      int64 `json:"end"`
		Distance int64 `json:"distance"`
	}
	r2 := func(v float64, n float64) float64 { return math.Round(v*n) / n }
	var ms []marker
	dist := 0.0
	var prev *TrackPt
	for i := range pts {
		p := pts[i]
		if prev != nil {
			dist += haversine(prev.Lat, prev.Lon, p.Lat, p.Lon)
		}
		prev = &pts[i]
		if p.USv <= 0 {
			continue
		}
		acc := p.Acc
		if acc <= 0 {
			acc = 5
		}
		ms = append(ms, marker{Date: p.T / 1000, CountRate: r2(p.CPS, 100), DoseRate: r2(p.USv*100, 100),
			Lat: r2(p.Lat, 1e7), Lon: r2(p.Lon, 1e7), Acc: r2(acc, 10)})
	}
	if len(ms) == 0 {
		return "", errors.New("o trecho não tem a taxa do RC102: o .rctrk precisa dela")
	}
	start, end := pts[0].T/1000, pts[len(pts)-1].T/1000
	// id: UUID fixo por trilha (exportar de novo substitui no site em vez de duplicar)
	h := uint64(tr.ID)*0x9E3779B97F4A7C15 ^ 0xD1B54A32D192ED03
	h2 := h*0xBF58476D1CE4E5B9 ^ uint64(tr.Start)
	id := strings.ToUpper(fmt.Sprintf("%08x-%04x-4%03x-a%03x-%012x", uint32(h>>32), uint16(h>>16), uint16(h)&0xfff, uint16(h2>>48)&0xfff, h2&0xffffffffffff))
	out := struct {
		Title   string   `json:"title"`
		Sv      bool     `json:"sv"`
		EnComp  bool     `json:"energy_compensation"`
		Periods []period `json:"periods"`
		Devices []string `json:"devices"`
		Start   int64    `json:"start"`
		ID      string   `json:"id"`
		Markers []marker `json:"markers"`
	}{
		Title: "RadLog " + time.UnixMilli(tr.Start).Format("2006-01-02 15:04"), EnComp: true,
		Periods: []period{{Start: start, End: end, Distance: int64(math.Round(dist))}},
		Devices: []string{"RC-102"}, Start: start, ID: id, Markers: ms,
	}
	b, err := json.MarshalIndent(out, "", " ")
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func trackGPX(tr Track, pts []TrackPt, from, to int64) string {
	var b strings.Builder
	ts := func(ms int64) string { return time.UnixMilli(ms).UTC().Format("2006-01-02T15:04:05.000Z") }
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<gpx version="1.1" creator="RadLog" xmlns="http://www.topografix.com/GPX/1/1" xmlns:radlog="https://github.com/matheusAFreitas/radlog/gpx/1">` + "\n")
	fmt.Fprintf(&b, "<metadata><name>RadLog %s</name><time>%s</time></metadata>\n", time.UnixMilli(tr.Start).Format("2006-01-02 15:04"), ts(pts[0].T))
	for _, m := range tr.Marks {
		if m.T >= from && m.T <= to {
			fmt.Fprintf(&b, "<wpt lat=\"%.7f\" lon=\"%.7f\"><time>%s</time><name>%d</name></wpt>\n", m.Lat, m.Lon, ts(m.T), m.N)
		}
	}
	b.WriteString("<trk><name>RadLog</name><trkseg>\n")
	for _, p := range pts {
		fmt.Fprintf(&b, "<trkpt lat=\"%.7f\" lon=\"%.7f\"><time>%s</time>", p.Lat, p.Lon, ts(p.T))
		if p.USv > 0 {
			fmt.Fprintf(&b, "<extensions><radlog:usvh>%.4f</radlog:usvh><radlog:cps>%.2f</radlog:cps></extensions>", p.USv, p.CPS)
		}
		b.WriteString("</trkpt>\n")
	}
	b.WriteString("</trkseg></trk>\n</gpx>\n")
	return b.String()
}
