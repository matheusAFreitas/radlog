package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// zoom de 5 s com um buraco no meio da memória por segundo (o RC102 foi com
// o celular e os minutos chegaram pela nuvem): o buraco usa o valor do minuto
// em vez de sumir (bug do ACE, 01/12)
func TestZoomRcGapUsesMinutes(t *testing.T) {
	a := newTestApp(t)
	now := time.Now().Truncate(time.Minute)
	t0 := now.Add(-40 * time.Minute)
	files := map[string]*strings.Builder{}
	for m := t0; m.Before(now); m = m.Add(time.Minute) {
		v := 0.1
		if !m.Before(t0.Add(10*time.Minute)) && m.Before(t0.Add(30*time.Minute)) {
			v = 7.5 // trecho do celular
		}
		k := m.Format("2006-01")
		if files[k] == nil {
			files[k] = &strings.Builder{}
		}
		fmt.Fprintf(files[k], "%s,%.3f,%.5f,%d\n", m.Format(time.RFC3339), v*80/60, v, 60)
	}
	_ = os.MkdirAll(a.rcDir(), 0o755)
	for k, b := range files {
		if err := os.WriteFile(filepath.Join(a.rcDir(), k+".csv"), []byte(b.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// memória por segundo: antes e depois do celular, nada no meio
	a.rc.mu.Lock()
	for s := t0; s.Before(now); s = s.Add(time.Second) {
		if s.Before(t0.Add(10*time.Minute)) || !s.Before(t0.Add(30*time.Minute)) {
			a.rc.ring = append(a.rc.ring, rcSample{s, 0.12, 0.12 * 80})
		}
	}
	a.rc.mu.Unlock()
	c, err := a.GetChartRange(t0.UnixMilli(), now.UnixMilli())
	if err != nil {
		t.Fatal(err)
	}
	if c.StepMs >= 60000 {
		t.Fatalf("passo %d", c.StepMs)
	}
	var nilN, hi, lo int
	for i, tm := range c.Times {
		at := time.UnixMilli(tm)
		if at.Before(t0) || !at.Before(now) {
			continue
		}
		v := c.RC[i]
		switch {
		case v == nil:
			nilN++
		case !at.Before(t0.Add(10*time.Minute)) && at.Before(t0.Add(30*time.Minute)):
			if *v != 7.5 {
				t.Fatalf("%s no buraco: %v", at.Format("15:04:05"), *v)
			}
			hi++
		default:
			if *v != 0.12 {
				t.Fatalf("%s fora do buraco: %v", at.Format("15:04:05"), *v)
			}
			lo++
		}
	}
	if nilN != 0 || hi != 20*12 || lo == 0 {
		t.Fatalf("vazios %d, buraco %d, memória %d", nilN, hi, lo)
	}
}
