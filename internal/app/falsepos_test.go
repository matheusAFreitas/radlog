package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

// o caso de 19/12: um ponto de 143 µSv/h no meio de leituras de ~0,1 deu um
// Perigo de 1 min e puxou a média do minuto para ~2,6
func fpSetup(t *testing.T, a *App, m time.Time) (Event, string) {
	t.Helper()
	os.MkdirAll(a.rcDir(), 0o755)
	var b strings.Builder
	b.WriteString(rcHeader + "\n")
	for i := -3; i <= 3; i++ {
		mi := m.Add(time.Duration(i) * time.Minute)
		usv, n := 0.098, 55
		if i == 0 {
			usv = (143.1 + 54*0.098) / 55
		}
		fmt.Fprintf(&b, "%s,%.3f,%.5f,%d\n", mi.Format(time.RFC3339), 12.0+float64(i), usv, n)
	}
	file := m.Format("2006-01") + ".csv"
	os.WriteFile(filepath.Join(a.rcDir(), file), []byte(b.String()), 0o644)
	at := m.Add(39 * time.Second)
	ev := Event{Time: at.UnixMilli(), Kind: kindAlert, Level: "perigo", Device: devRC, CPM: 143.1, Peak: 143.1,
		PeakAt: at.UnixMilli(), End: at.Add(time.Second).UnixMilli(), Text: "Perigo no RC102: 143 µSv/h (a partir de 10,2)"}
	ev.ID = a.addEvent(ev, true)
	var pts []AlertPoint
	for s := -60; s < 120; s++ {
		pts = append(pts, AlertPoint{T: m.Add(time.Duration(s) * time.Second).UnixMilli(), CPM: 0.098})
		if s == 39 {
			pts = append(pts, AlertPoint{T: at.UnixMilli(), CPM: 143.1})
		}
	}
	bs, _ := json.Marshal(pts)
	os.MkdirAll(a.alertDir(), 0o755)
	os.WriteFile(filepath.Join(a.alertDir(), rcAlertKey(ev)), bs, 0o644)
	return ev, file
}

func fpMinuteUSv(t *testing.T, a *App, m time.Time) (float64, int) {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(a.rcDir(), m.Format("2006-01")+".csv"))
	n, v := 0, 0.0
	for _, l := range strings.Split(string(b), "\n") {
		p := strings.Split(l, ",")
		if len(p) == 4 && p[0] == m.Format(time.RFC3339) {
			n++
			v, _ = strconv.ParseFloat(p[2], 64)
		}
	}
	return v, n
}

func fpAlerts(a *App) int {
	n := 0
	for _, e := range a.GetEvents(kindAlert) {
		if e.Device == devRC {
			n++
		}
	}
	return n
}

func TestFalsePositive(t *testing.T) {
	a, _ := testApp(t)
	b, _ := testApp(t)
	c, _ := testApp(t)
	m := time.Now().Add(-5 * time.Hour).Truncate(time.Minute)
	ev, _ := fpSetup(t, a, m)
	// b já tinha tudo; o pacote antigo de a fica guardado para o c
	syncPull(t, b, a)
	recSync(t, a, b)
	days, _ := rcWant(a.rcInventory(), c.rcInventory())
	old, err := a.buildDelta(pullReq{Rc: true, cloud: true, RcDays: days})
	if err != nil {
		t.Fatal(err)
	}
	if fpAlerts(b) != 1 {
		t.Fatalf("b sem o alerta: %d", fpAlerts(b))
	}
	if v, _ := fpMinuteUSv(t, b, m); v < 2 {
		t.Fatalf("b sem o minuto contaminado: %v", v)
	}

	// alerta ainda valendo não marca
	if _, err := a.MarkFalsePositive(ev.ID + 99); err == nil {
		t.Fatal("marcou alerta que não existe")
	}
	fp, err := a.MarkFalsePositive(ev.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fp.Level != "perigo" || fp.Peak != 143.1 || fpAlerts(a) != 0 {
		t.Fatalf("marca: %+v, alertas %d", fp, fpAlerts(a))
	}
	if v, n := fpMinuteUSv(t, a, m); n != 1 || v < 0.097 || v > 0.099 {
		t.Fatalf("minuto refeito em a: %v (%d linhas)", v, n)
	}
	if v, _ := fpMinuteUSv(t, a, m.Add(time.Minute)); v != 0.098 {
		t.Fatalf("mexeu no minuto vizinho: %v", v)
	}
	if l := a.GetFalsePositives(); len(l) != 1 || l[0].ID != fp.ID {
		t.Fatalf("lista: %+v", l)
	}
	// marcar de novo não duplica
	a2 := fpAlerts(a)
	if _, err := a.MarkFalsePositive(ev.ID); err == nil && fpAlerts(a) != a2 {
		t.Fatal("marcou duas vezes")
	}

	// chega no b pela nuvem: o alerta sai e o minuto é trocado
	recSync(t, a, b)
	if fpAlerts(b) != 0 {
		t.Fatalf("b ainda com o alerta: %d", fpAlerts(b))
	}
	if v, n := fpMinuteUSv(t, b, m); n != 1 || v > 0.099 {
		t.Fatalf("minuto em b: %v (%d)", v, n)
	}

	// c: primeiro a marca, depois um pacote antigo (alerta e minuto de antes)
	recSync(t, a, c)
	if _, err := c.mergeDelta(old, "antigo"); err != nil {
		t.Fatal(err)
	}
	if fpAlerts(c) != 0 || len(days) == 0 {
		t.Fatalf("o alerta voltou no c pelo pacote antigo: %d", fpAlerts(c))
	}
	if v, _ := fpMinuteUSv(t, c, m); v > 0.099 {
		t.Fatalf("minuto em c: %v", v)
	}

	// desfazer em a: volta tudo, e chega no b
	time.Sleep(2 * time.Millisecond)
	if err := a.UnmarkFalsePositive(fp.ID); err != nil {
		t.Fatal(err)
	}
	if fpAlerts(a) != 1 || len(a.GetFalsePositives()) != 0 {
		t.Fatalf("desfazer: alertas %d, lista %d", fpAlerts(a), len(a.GetFalsePositives()))
	}
	if v, _ := fpMinuteUSv(t, a, m); v < 2 {
		t.Fatalf("minuto não voltou: %v", v)
	}
	recSync(t, a, b)
	if fpAlerts(b) != 1 {
		t.Fatalf("b não recebeu o desfazer: %d", fpAlerts(b))
	}
	if v, _ := fpMinuteUSv(t, b, m); v < 2 {
		t.Fatalf("minuto em b não voltou: %v", v)
	}
}

// alerta do GMC-800: só sai da lista (os minutos dele não mudam)
func TestFalsePositiveGMC(t *testing.T) {
	a, _ := testApp(t)
	t0 := time.Now().Add(-2 * time.Hour)
	ev := Event{Time: t0.UnixMilli(), Kind: kindAlert, Level: "alarme", CPM: 300, Peak: 320, End: t0.Add(2 * time.Minute).UnixMilli(), Text: "Alarme: 300 CPM"}
	ev.ID = a.addEvent(ev, true)
	ev2 := Event{Time: t0.Add(time.Minute).UnixMilli(), Kind: kindAlert, Level: "atencao", CPM: 90, Peak: 95, End: t0.Add(90 * time.Second).UnixMilli(), Text: "Atenção: 90 CPM"}
	ev2.ID = a.addEvent(ev2, true)
	fp, err := a.MarkFalsePositive(ev2.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(a.GetEvents(kindAlert)) != 0 || fp.Level != "alarme" || fp.ID != fpKey(ev) {
		t.Fatalf("episódio inteiro: %+v, sobrou %d", fp, len(a.GetEvents(kindAlert)))
	}
	// relido do disco: continua fora
	a.events, a.fp = a.loadEvents(), nil
	if len(a.GetEvents(kindAlert)) != 0 || len(a.GetFalsePositives()) != 1 {
		t.Fatal("voltou depois de reabrir")
	}
}

// 3.6.2: o alerta marcado continua aparecendo (GetFalsePosAlerts, com id
// negativo e a marca) e abre o detalhe, mas segue fora da lista de eventos
func TestFalsePositiveStaysListed(t *testing.T) {
	a, _ := testApp(t)
	m := time.Now().Add(-5 * time.Hour).Truncate(time.Minute)
	ev, _ := fpSetup(t, a, m)
	if l := a.GetFalsePosAlerts(); len(l) != 0 {
		t.Fatalf("falso positivo antes de marcar: %+v", l)
	}
	fp, err := a.MarkFalsePositive(ev.ID)
	if err != nil {
		t.Fatal(err)
	}
	if fpAlerts(a) != 0 {
		t.Fatal("o alerta continua nas contas")
	}
	l := a.GetFalsePosAlerts()
	if len(l) != 1 || l[0].ID >= 0 || l[0].FP != fp.ID || l[0].FPAt == 0 || l[0].Peak != 143.1 || l[0].Level != "perigo" || l[0].Time != ev.Time {
		t.Fatalf("lista: %+v", l)
	}
	if l2 := a.GetFalsePosAlerts(); l2[0].ID != l[0].ID {
		t.Fatal("id mudou entre chamadas")
	}
	d, err := a.GetAlertDetail(l[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if d.Event.FP != fp.ID || len(d.Seconds) == 0 {
		t.Fatalf("detalhe: fp %q, %d segundos", d.Event.FP, len(d.Seconds))
	}
	if _, err := a.GetAlertDetail(l[0].ID - 2); err == nil {
		t.Fatal("detalhe de id que não existe")
	}
	if err := a.UnmarkFalsePositive(fp.ID); err != nil {
		t.Fatal(err)
	}
	if l := a.GetFalsePosAlerts(); len(l) != 0 || fpAlerts(a) != 1 {
		t.Fatalf("desfazer: %d na lista de falsos, %d alertas", len(l), fpAlerts(a))
	}
}
