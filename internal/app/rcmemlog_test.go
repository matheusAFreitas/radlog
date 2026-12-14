package app

import (
	"strings"
	"testing"
	"time"
)

// 03/12: "registros recuperados" a cada 1,5 min sem preencher nada. Só vai ao
// registro quando preencheu rcMemLogMin minutos ou mais.
func TestRcMemFlushQuiet(t *testing.T) {
	a, _ := testApp(t)
	count := func() int {
		a.mu.Lock()
		defer a.mu.Unlock()
		n := 0
		for _, e := range a.events {
			if strings.Contains(e.Text, "registros recuperados") {
				n++
			}
		}
		return n
	}
	now := time.Now()
	for _, mins := range []int{0, 1} {
		a.rc.mu.Lock()
		a.rc.mem = rcMemTally{recs: 2, mins: mins, first: now, last: now}
		a.rc.mu.Unlock()
		a.rcMemFlush()
	}
	if n := count(); n != 0 {
		t.Fatalf("sem minutos preenchidos foi ao registro: %d", n)
	}
	a.rc.mu.Lock()
	a.rc.mem = rcMemTally{recs: 103, mins: 109, first: now.Add(-2 * time.Hour), last: now}
	a.rc.mu.Unlock()
	a.rcMemFlush()
	if n := count(); n != 1 {
		t.Fatalf("buraco preenchido não foi ao registro: %d", n)
	}
}
