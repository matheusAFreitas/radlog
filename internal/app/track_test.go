package app

import (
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
	f, err := a.ExportTrack(s.ID, "gpx")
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
	f, _ = a.ExportTrack(s.ID, "gpx")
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
