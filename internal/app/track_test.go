package app

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestTrackRecordCutExport(t *testing.T) {
	a := newTestApp(t)
	t0 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)
	if _, err := a.startTrack(false, t0); err != nil {
		t.Fatal(err)
	}
	// 30 min andando para o norte, um ponto a cada minuto; um ponto ruim
	for i := 0; i <= 30; i++ {
		if err := a.AddTrackPoint(-23.5+float64(i)*0.001, -46.6, 5, t0.Add(time.Duration(i)*time.Minute).UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	_ = a.AddTrackPoint(-23.0, -46.0, 120, t0.Add(31*time.Minute).UnixMilli()) // precisão ruim: fora
	_ = a.AddTrackPoint(-23.0, -46.0, 5, t0.Add(10*time.Minute).UnixMilli())   // voltou no tempo: fora
	if n, err := a.MarkTrackPoint(); err != nil || n != 1 {
		t.Fatalf("marcar: %d %v", n, err)
	}
	s, err := a.stopTrack(t0.Add(30 * time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	if s.N != 31 || s.Rec {
		t.Fatalf("resumo: %+v", s)
	}
	if s.Dist < 3200 || s.Dist > 3500 { // 30 × 0,001° ≈ 3,3 km
		t.Fatalf("distância %f", s.Dist)
	}
	// corte padrão: 10 min no começo e no fim
	if s.CutFrom != t0.Add(10*time.Minute).UnixMilli() || s.CutTo != t0.Add(20*time.Minute).UnixMilli() {
		t.Fatalf("corte padrão: %+v", s)
	}
	f, err := a.ExportTrack(s.ID, "gpx", false)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(f.Data, "<trkpt"); got != 11 {
		t.Fatalf("GPX com %d pontos, esperado 11 (min 10 a 20)", got)
	}
	if strings.Contains(f.Data, `lat="-23.5000000"`) {
		t.Fatal("o começo (perto de casa) saiu no GPX")
	}
	if strings.Contains(f.Data, "<wpt") {
		t.Fatal("o ponto marcado (min 30) está fora do trecho e não pode sair")
	}
	// corte na mão
	s, err = a.SetTrackCut(s.ID, t0.Add(25*time.Minute).UnixMilli(), 0)
	if err != nil || s.CutFrom != t0.Add(25*time.Minute).UnixMilli() || !s.CutSet {
		t.Fatalf("corte: %+v %v", s, err)
	}
	if _, err := a.SetTrackCut(s.ID, t0.Add(25*time.Minute).UnixMilli(), t0.Add(5*time.Minute).UnixMilli()); err == nil {
		t.Fatal("fim antes do começo devia dar erro")
	}
	// N min muda o padrão
	if _, err := a.SetTrackPrefs(TrackPrefs{Auto: true, CutMin: 0}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.SetTrackCut(s.ID, 0, 0); err != nil {
		t.Fatal(err)
	}
	f, _ = a.ExportTrack(s.ID, "gpx", false)
	if got := strings.Count(f.Data, "<trkpt"); got != 31 {
		t.Fatalf("sem corte: %d pontos", got)
	}
	if l := a.GetTracks(); len(l) != 1 || l[0].ID != s.ID {
		t.Fatalf("lista: %+v", l)
	}
	if err := a.DeleteTrack(s.ID); err != nil || len(a.GetTracks()) != 0 {
		t.Fatalf("apagar: %v %+v", err, a.GetTracks())
	}
}

func TestTrackPrefsAndResume(t *testing.T) {
	a := newTestApp(t)
	if p := a.GetTrackPrefs(); !p.Auto || p.CutMin != trackCutDef {
		t.Fatalf("padrão: %+v", p)
	}
	if _, err := a.SetTrackPrefs(TrackPrefs{Auto: false, CutMin: 99}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.StartTrack(); err != nil {
		t.Fatal(err)
	}
	_ = a.AddTrackPoint(-23.5, -46.6, 5, 0)
	a.trk.mu.Lock()
	_ = a.trackSaveLocked(a.trk.cur)
	a.trk.mu.Unlock()
	// o app fecha e abre de novo no meio da trilha
	b := NewApp()
	b.dataDir = a.dataDir
	if p := b.GetTrackPrefs(); p.Auto || p.CutMin != trackCutMax {
		t.Fatalf("escolhas relidas: %+v", p)
	}
	if s := b.GetTrackNow(); !s.Rec || s.N != 1 {
		t.Fatalf("retomar: %+v", s)
	}
}

func TestTrackStopWithoutPoints(t *testing.T) {
	a := newTestApp(t)
	_, _ = a.StartTrack()
	_, _ = a.StopTrack()
	if l := a.GetTracks(); len(l) != 0 {
		t.Fatalf("trilha vazia guardada: %+v", l)
	}
}

func TestTrackFollowsLeaveHome(t *testing.T) {
	a := newTestApp(t)
	a.mobile = true
	if _, err := a.LeaveHome(false, true); err != nil {
		t.Fatal(err)
	}
	if s := a.GetTrackNow(); !s.Rec || !s.Auto {
		t.Fatalf("Saí de casa não começou a trilha: %+v", s)
	}
	_ = a.AddTrackPoint(-23.5, -46.6, 5, 0)
	time.Sleep(2 * time.Millisecond)
	if _, err := a.SetWhere(WhereHome, WhereMe, ""); err != nil { // Voltei
		t.Fatal(err)
	}
	if s := a.GetTrackNow(); s.Rec {
		t.Fatalf("Voltei não parou a trilha: %+v", s)
	}
	// desligado nas escolhas: não começa
	_, _ = a.SetTrackPrefs(TrackPrefs{Auto: false, CutMin: 10})
	_, _ = a.LeaveHome(false, true)
	if s := a.GetTrackNow(); s.Rec {
		t.Fatalf("começou com o automático desligado: %+v", s)
	}
}

func TestTrackRctrk(t *testing.T) {
	t0 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC).UnixMilli()
	tr := Track{ID: t0, Start: t0}
	pts := []TrackPt{
		{T: t0, Lat: -23.5, Lon: -46.6, Acc: 4, USv: 0.12, CPS: 7.5},
		{T: t0 + 2000, Lat: -23.501, Lon: -46.6, Acc: 0}, // sem taxa: fora dos markers, conta na distância
		{T: t0 + 4000, Lat: -23.502, Lon: -46.6, Acc: 3.25, USv: 0.0915, CPS: 7.72},
	}
	data, err := trackRctrk(tr, pts)
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Sv      bool `json:"sv"`
		Periods []struct{ Start, End, Distance int64 }
		Devices []string
		ID      string
		Markers []struct {
			Date                     int64
			CountRate, DoseRate, Acc float64
		}
	}
	if err := json.Unmarshal([]byte(data), &f); err != nil {
		t.Fatal(err)
	}
	if f.Sv || len(f.Markers) != 2 || f.Markers[1].DoseRate != 9.15 || f.Markers[1].CountRate != 7.72 || f.Markers[1].Date != t0/1000+4 {
		t.Fatalf("markers: %+v", f)
	}
	if f.Markers[0].DoseRate != 12 || f.Markers[0].Acc != 4 {
		t.Fatalf("1º marker: %+v", f.Markers[0])
	}
	if len(f.Periods) != 1 || f.Periods[0].Distance < 210 || f.Periods[0].Distance > 235 || f.Periods[0].End != t0/1000+4 {
		t.Fatalf("período: %+v", f.Periods)
	}
	if len(f.Devices) != 1 || f.Devices[0] != "RC-102" || len(f.ID) != 36 {
		t.Fatalf("devices/id: %+v %q", f.Devices, f.ID)
	}
	if d2, _ := trackRctrk(tr, pts); d2 != data {
		t.Fatal("o mesmo trecho devia dar o mesmo arquivo (id fixo)")
	}
	if _, err := trackRctrk(tr, pts[1:2]); err == nil {
		t.Fatal("sem taxa devia dar erro")
	}
}

func TestTrackWeak(t *testing.T) {
	t0 := time.Date(2026, 12, 21, 10, 0, 0, 0, time.UTC).UnixMilli()
	// carro a ~50 km/h para o norte, um ponto a cada 2 s (≈ 0,00025° ≈ 28 m)
	var pts []TrackPt
	for i := 0; i < 20; i++ {
		pts = append(pts, TrackPt{T: t0 + int64(i)*2000, Lat: -23.5 + float64(i)*0.00025, Lon: -46.6, Acc: 4})
	}
	pts[5].Acc = 35                       // precisão ruim
	pts[9].Lon += 0.003                   // sai ~300 m da rua e volta
	pts[14].Lat, pts[14].Lon = -23.0, -46 // salto de ~60 km em 2 s
	w := trackWeak(pts)
	for i, x := range w {
		if want := i == 5 || i == 9 || i == 14; x != want {
			t.Fatalf("ponto %d: fraco=%v, esperado %v", i, x, want)
		}
	}
	// a distância ignora os fracos: 19 trechos de ~28 m
	if d := trackDist(pts, w); d < 500 || d > 560 {
		t.Fatalf("distância %f", d)
	}
	// curva normal de 90° não é salto
	c := []TrackPt{{T: t0, Lat: 0, Lon: 0, Acc: 4}, {T: t0 + 2000, Lat: 0.00025, Lon: 0, Acc: 4}, {T: t0 + 4000, Lat: 0.00025, Lon: 0.00025, Acc: 4}}
	if w := trackWeak(c); w[1] {
		t.Fatal("curva marcada como fraca")
	}
}

func TestTrackExportWeak(t *testing.T) {
	a := newTestApp(t)
	t0 := time.Now().Add(-time.Hour).Truncate(time.Second)
	if _, err := a.startTrack(false, t0); err != nil {
		t.Fatal(err)
	}
	for i := 0; i <= 30; i++ {
		acc := 5.0
		if i == 15 {
			acc = 40 // GPS fraco no meio
		}
		if err := a.AddTrackPoint(-23.5+float64(i)*0.001, -46.6, acc, t0.Add(time.Duration(i)*time.Minute).UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	s, err := a.stopTrack(t0.Add(30 * time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	f, _ := a.ExportTrack(s.ID, "gpx", false)
	if got := strings.Count(f.Data, "<trkpt"); got != 10 {
		t.Fatalf("sem os fracos: %d pontos, esperado 10", got)
	}
	f, _ = a.ExportTrack(s.ID, "gpx", true)
	if got := strings.Count(f.Data, "<trkpt"); got != 11 {
		t.Fatalf("com os fracos: %d pontos, esperado 11", got)
	}
	v, _ := a.GetTrack(s.ID, 0)
	n := 0
	for _, p := range v.Pts {
		if p.Weak {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("GetTrack marcou %d fracos", n)
	}
}
