package app

import (
	"os"
	"strings"
	"testing"
	"time"
)

// grava linhas ao vivo de hora em hora em radonscan.csv
func radonWriteHours(t *testing.T, a *App, from time.Time, n int, place string, pci float64) {
	t.Helper()
	for h := 0; h < n; h++ {
		if err := a.radonAppend(RadonRow{T: from.Add(time.Duration(h) * time.Hour).UnixMilli(), Place: place, Hour: pci, Day: pci, Week: pci, Long: pci}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRadonSpansAndFixes(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)
	ms := func(h float64) int64 { return t0.Add(time.Duration(h * float64(time.Hour))).UnixMilli() }
	rows := []RadonRow{
		{T: ms(0), Place: "sala", Hour: 0.5}, {T: ms(1), Place: "sala", Hour: 0.5}, {T: ms(2), Place: "sala", Hour: 0.5},
		// buraco: 3 horas da memória (cada uma vale a hora dela)
		{T: ms(6), Place: "sala", Hour: 0.3, Mem: true}, {T: ms(7), Place: "sala", Hour: 0.3, Mem: true},
		{T: ms(8), Place: "quarto", Hour: 0.2}, {T: ms(9), Place: "quarto", Hour: 0.2},
	}
	sp := radonSpans(rows, nil, t0.Add(10*time.Hour))
	str := radonPlaceStretches(sp)
	// sala 0–4 (a última ao vivo vale 2 h) e 5–7 (memória) num trecho só, quarto 8–10
	if len(str) != 2 || str[0].To != ms(7) || str[1].From != ms(8) || str[1].Place != "quarto" || str[1].To != ms(10) {
		t.Fatalf("%+v", str)
	}
	if len(sp) != 7 || sp[2].To != ms(4) || sp[3].From != ms(5) {
		t.Fatalf("pedaços %+v", sp)
	}
	// "Estava no quarto desde 1h30": a sala encolhe, o quarto cresce
	fixed := radonApplyFixes(sp, []radonFix{{ID: "e1", From: ms(1.5), To: ms(10), Place: "quarto"}})
	str = radonPlaceStretches(fixed)
	if len(str) != 2 || str[0].To != ms(1.5) || str[1].From != ms(1.5) || str[1].Place != "quarto" {
		t.Fatalf("%+v", str)
	}
	stats := radonSpanStats(fixed, nil)
	if len(stats) != 2 || stats[0].Hours != 1.5 || stats[1].Place != "quarto" || stats[1].Hours != 6.5 {
		t.Fatalf("%+v", stats)
	}
	// a mais nova ganha
	fixed = radonApplyFixes(sp, []radonFix{{From: ms(0), To: ms(10), Place: "quarto"}, {From: ms(8), To: ms(9), Place: "c1"}})
	if p := radonPlaceOf(fixed, ms(8.5)); p != "c1" {
		t.Fatal(p)
	}
	if p := radonPlaceOf(fixed, ms(4.5)); p != "" {
		t.Fatal("buraco sem leitura não tem cômodo:", p)
	}
	// linhas do gráfico: a da memória olha o meio da hora dela
	rs := append([]RadonRow(nil), rows...)
	radonFixRows(rs, []radonFix{{From: ms(5), To: ms(5.9), Place: "quarto"}})
	if rs[3].Place != "quarto" || rs[4].Place != "sala" {
		t.Fatalf("%+v", rs)
	}
}

func TestRadonFixRoundTrip(t *testing.T) {
	f := radonFix{ID: "e3", From: time.Date(2026, 11, 25, 21, 40, 0, 0, time.Local).UnixMilli(), To: time.Date(2026, 11, 26, 7, 0, 0, 0, time.Local).UnixMilli(), Place: "c2"}
	back, ok := parseRadonFix(formatRadonFix(f))
	if !ok || back != f {
		t.Fatalf("%+v %v", back, ok)
	}
	for _, bad := range []string{radonFixHeader, "", "e1,x,y,sala", "E1,2026-11-25T21:40:00-03:00,2026-11-26T07:00:00-03:00,sala",
		"e1,2026-11-26T07:00:00-03:00,2026-11-25T21:40:00-03:00,sala", "e1,2026-11-25T21:40:00-03:00,2026-11-26T07:00:00-03:00,sala,x"} {
		if _, ok := parseRadonFix(bad); ok {
			t.Errorf("%q devia ser ignorada", bad)
		}
	}
}

func TestRadonPlaceSinceAndUndo(t *testing.T) {
	a := newTestApp(t)
	now := time.Now()
	start := now.Add(-10 * time.Hour).Truncate(time.Hour)
	radonWriteHours(t, a, start, 10, "sala", 0.5)
	if _, err := a.SetRadonPlace("sala"); err != nil {
		t.Fatal(err)
	}
	since := now.Add(-3 * time.Hour).UnixMilli()
	st, err := a.SetRadonPlaceSince("quarto", since)
	if err != nil || st.UndoID == "" || st.Place != "quarto" {
		t.Fatalf("%+v %v", st.UndoID, err)
	}
	if n := len(st.Stretches); n < 2 || st.Stretches[n-1].Place != "quarto" || abs64(st.Stretches[n-1].From-since) > 1000 {
		t.Fatalf("%+v", st.Stretches)
	}
	var q float64
	for _, p := range st.Places {
		if p.Place == "quarto" {
			q = p.Hours
		}
	}
	if q < 2.9 {
		t.Fatalf("quarto com %v h", q)
	}
	// o arquivo das leituras não muda
	b, _ := os.ReadFile(a.radonPath())
	if strings.Contains(string(b), "quarto") {
		t.Fatal("radonscan.csv foi reescrito")
	}
	st, err = a.UndoRadonEdit(st.UndoID)
	if err != nil || st.Place != "sala" {
		t.Fatalf("%v %q", err, st.Place)
	}
	for _, s := range st.Stretches {
		if s.Place == "quarto" {
			t.Fatalf("desfazer deixou %+v", s)
		}
	}
	if _, err := a.SetRadonPlaceSince("cozinha", 0); err == nil {
		t.Fatal("cômodo desconhecido devia dar erro")
	}
	if _, err := a.SetRadonPlaceSince("quarto", now.Add(-9*24*time.Hour).UnixMilli()); err == nil {
		t.Fatal("mais de 8 dias devia dar erro")
	}
}

func TestRadonEditStretchNeighbors(t *testing.T) {
	a := newTestApp(t)
	now := time.Now()
	start := now.Add(-30 * 24 * time.Hour).Truncate(time.Hour) // longe de agora: nenhum trecho é o atual
	radonWriteHours(t, a, start, 10, "sala", 0.5)
	radonWriteHours(t, a, start.Add(10*time.Hour), 10, "quarto", 0.2)
	h := func(x float64) int64 { return start.Add(time.Duration(x * float64(time.Hour))).UnixMilli() }
	h80 := start.Add(8*time.Hour + 40*time.Minute).UnixMilli()
	_, _, sp, _ := a.radonView(now)
	str := radonPlaceStretches(sp)
	if len(str) != 2 || str[0].To != h(10) {
		t.Fatalf("%+v", str)
	}
	// o quarto começou 1h20 antes: a sala encolhe
	if _, err := a.EditRadonStretch(str[1].From, str[1].To, "quarto", h80, str[1].To); err != nil {
		t.Fatal(err)
	}
	_, _, sp, _ = a.radonView(now)
	str = radonPlaceStretches(sp)
	if len(str) != 2 || str[0].To != h80 {
		t.Fatalf("%+v", str)
	}
	// o quarto começa mais tarde: a sala (vizinha) cresce até lá
	if _, err := a.EditRadonStretch(str[1].From, str[1].To, "quarto", h(12), str[1].To); err != nil {
		t.Fatal(err)
	}
	_, _, sp, _ = a.radonView(now)
	str = radonPlaceStretches(sp)
	if len(str) != 2 || str[0].Place != "sala" || str[0].To != h(12) {
		t.Fatalf("%+v", str)
	}
	if _, err := a.EditRadonStretch(str[1].From, str[1].To, "quarto", h(15), h(14)); err == nil {
		t.Fatal("fim antes do começo devia dar erro")
	}
	if _, err := a.EditRadonStretch(h(3), h(4), "quarto", h(3), h(4)); err == nil {
		t.Fatal("trecho que não existe devia dar erro")
	}
}

func TestRadonRooms(t *testing.T) {
	a := newTestApp(t)
	st, err := a.AddRadonRoom("  Quarto   2 ")
	if err != nil || st.NewRoom != "c1" {
		t.Fatalf("%v %+v", err, st.NewRoom)
	}
	if len(st.Rooms) != 4 || st.Rooms[3].Name != "Quarto 2" || st.Rooms[3].Default || !st.Rooms[0].Default {
		t.Fatalf("%+v", st.Rooms)
	}
	if _, err := a.AddRadonRoom(" "); err == nil {
		t.Fatal("nome vazio devia dar erro")
	}
	if _, err := a.AddRadonRoom(strings.Repeat("x", 31)); err == nil {
		t.Fatal("nome comprido devia dar erro")
	}
	st, _ = a.AddRadonRoom("Cozinha")
	if st.NewRoom != "c2" {
		t.Fatal(st.NewRoom)
	}
	// renomear padrão e criado; vazio no padrão volta ao nome de fábrica
	if st, err = a.RenameRadonRoom("sala", "Sala de estar"); err != nil || st.Rooms[0].Name != "Sala de estar" {
		t.Fatalf("%v %+v", err, st.Rooms)
	}
	if st, err = a.RenameRadonRoom("sala", ""); err != nil || st.Rooms[0].Name != "" {
		t.Fatalf("%v %+v", err, st.Rooms)
	}
	if _, err = a.RenameRadonRoom("c1", ""); err == nil {
		t.Fatal("criado sem nome devia dar erro")
	}
	if _, err = a.RenameRadonRoom("c9", "x"); err == nil {
		t.Fatal("cômodo que não existe devia dar erro")
	}
	// o criado vira o atual e ganha horas: não apaga; o padrão nunca
	if _, err := a.SetRadonPlace("c1"); err != nil {
		t.Fatal(err)
	}
	if _, err := a.DeleteRadonRoom("c1"); err == nil {
		t.Fatal("cômodo atual não devia apagar")
	}
	if _, err := a.DeleteRadonRoom("outro"); err == nil {
		t.Fatal("padrão não devia apagar")
	}
	st, err = a.DeleteRadonRoom("c2")
	if err != nil || len(st.Rooms) != 4 {
		t.Fatalf("%v %+v", err, st.Rooms)
	}
	// o próximo criado não reaproveita um id que pode estar nas correções
	st, _ = a.AddRadonRoom("Escritório")
	if st.NewRoom != "c2" {
		t.Fatal(st.NewRoom)
	}
}

func TestRadonBackGap(t *testing.T) {
	now := time.Now()
	ms := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	live := []RadonRow{{T: ms(12 * time.Hour), Place: "sala"}, {T: ms(11 * time.Hour), Place: "sala"}, {T: ms(2 * time.Hour), Place: "sala"}, {T: ms(time.Hour), Place: "sala"}}
	sp := radonSpans(live, nil, now)
	b := radonBackGap(live, sp, 0, now)
	if b == nil || b.From != live[1].T || b.To != live[2].T || b.Place != "sala" {
		t.Fatalf("%+v", b)
	}
	if radonBackGap(live, sp, live[2].T, now) != nil {
		t.Fatal("já respondido")
	}
	if radonBackGap(live, sp, 0, now.Add(23*time.Hour)) != nil {
		t.Fatal("depois de 24 h some")
	}
	if radonBackGap(live[2:], radonSpans(live[2:], nil, now), 0, now) != nil {
		t.Fatal("sem buraco não pergunta")
	}
}

// a última linha ao vivo antes de desconectar cai até 15 min dentro da
// primeira hora da memória (radonFill) e não toma o resto dessa hora
func TestRadonSpansLiveInsideMem(t *testing.T) {
	t0 := time.Date(2026, 11, 20, 0, 0, 0, 0, time.Local)
	ms := func(h float64) int64 { return t0.Add(time.Duration(h * float64(time.Hour))).UnixMilli() }
	rows := []RadonRow{
		{T: ms(0), Place: "quarto", Hour: 0.1}, {T: ms(0.95), Place: "quarto", Hour: 0.1},
		{T: ms(1.05), Place: "quarto", Hour: 0.1}, // 3 min dentro da hora 1–2 da memória
		{T: ms(2), Place: "sala", Hour: 0.5, Mem: true}, {T: ms(3), Place: "sala", Hour: 0.5, Mem: true},
	}
	str := radonPlaceStretches(radonSpans(rows, nil, t0.Add(4*time.Hour)))
	if len(str) != 2 || str[0].Place != "quarto" || str[0].To != ms(1) || str[1].Place != "sala" || str[1].From != ms(1) || str[1].To != ms(3) {
		t.Fatalf("%+v", str)
	}
}

// "Trocar cômodo desde" com o aparelho fora do PC: a última linha ao vivo
// não volta a valer pro cômodo de antes depois da troca
func TestRadonSpansStopAtMove(t *testing.T) {
	a := newTestApp(t)
	now := time.Now()
	a.settings.RadonPlace = "quarto"
	for _, m := range []int{155, 135, 115, 95} { // a última 1h35 atrás, aí saiu do PC
		if err := a.radonAppend(RadonRow{T: now.Add(-time.Duration(m) * time.Minute).UnixMilli(), Place: "quarto", Hour: 0.1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.SetRadonPlaceSince("sala", now.Add(-90*time.Minute).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	_, _, sp, _ := a.radonView(now.Add(20 * time.Minute))
	str := radonPlaceStretches(sp)
	if n := len(str); n != 2 || str[1].Place != "sala" || str[1].To > now.UnixMilli()+radonTouch {
		t.Fatalf("%+v", str)
	}
}

// correção que começa segundos antes de uma linha ao vivo: o trecho novo
// começa na hora da correção, não na linha seguinte (o CI do Windows pegou
// isso com "desde" 10 s antes da hora cheia)
func TestRadonStretchShortHead(t *testing.T) {
	t0 := time.Date(2026, 11, 28, 10, 0, 0, 0, time.Local)
	ms := func(d time.Duration) int64 { return t0.Add(d).UnixMilli() }
	var rows []RadonRow
	for h := 0; h < 10; h++ {
		rows = append(rows, RadonRow{T: ms(time.Duration(h) * time.Hour), Place: "sala", Hour: 0.5})
	}
	now := t0.Add(10*time.Hour + 59*time.Minute + 50*time.Second)
	since := ms(7*time.Hour + 59*time.Minute + 50*time.Second)
	sp := radonApplyFixes(radonSpans(rows, nil, now), []radonFix{{From: since, To: now.UnixMilli(), Place: "quarto"}})
	str := radonPlaceStretches(sp)
	if len(str) != 2 || str[0].To != since || str[1].From != since || str[1].Place != "quarto" {
		t.Fatalf("%+v", str)
	}
	// a ponta curta no fim (entre a troca e a próxima leitura) continua indo pro trecho de antes
	sp = []radonSpan{{From: 0, To: 3600e3, Place: "sala"}, {From: 3600e3, To: 3600e3 + 20e3, Place: "quarto"}}
	if str := radonPlaceStretches(sp); len(str) != 1 || str[0].To != 3600e3+20e3 {
		t.Fatalf("%+v", str)
	}
}

// "Estava em outro cômodo…" (2.107.1): só o buraco muda; o cômodo atual e as
// horas depois dele ficam
func TestRadonFixGap(t *testing.T) {
	a := newTestApp(t)
	now := time.Now()
	if _, err := a.SetRadonPlace("sala"); err != nil {
		t.Fatal(err)
	}
	ms := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	for _, d := range []time.Duration{14 * time.Hour, 13 * time.Hour, 4 * time.Hour, 3 * time.Hour, 2 * time.Hour, time.Hour} {
		if err := a.radonAppend(RadonRow{T: ms(d), Place: "sala", Hour: 0.5}); err != nil {
			t.Fatal(err)
		}
	}
	// memória do buraco (13 h → 4 h atrás), marcada sala
	var mem []RadonMemRow
	for h := 12; h >= 4; h-- {
		mem = append(mem, RadonMemRow{Start: ms(time.Duration(h+1) * time.Hour), End: ms(time.Duration(h) * time.Hour), Place: "sala", Counts: 10, PCiL: 0.4})
	}
	if _, err := a.radonMemSave(mem); err != nil {
		t.Fatal(err)
	}
	st := a.GetRadonScan()
	if st.Back == nil {
		t.Fatal("devia perguntar")
	}
	st, err := a.FixRadonGap("quarto", st.Back.From, st.Back.To)
	if err != nil || st.UndoID == "" || st.Back != nil || st.Place != "sala" {
		t.Fatalf("%v %+v %q", err, st.Back, st.Place)
	}
	var q, s float64
	for _, p := range st.Places {
		switch p.Place {
		case "quarto":
			q = p.Hours
		case "sala":
			s = p.Hours
		}
	}
	if q < 8.9 || q > 9.1 || s < 4.9 {
		t.Fatalf("quarto %v h, sala %v h", q, s)
	}
	if n := len(st.Stretches); n < 3 || st.Stretches[n-1].Place != "sala" {
		t.Fatalf("%+v", st.Stretches)
	}
	st, _ = a.UndoRadonEdit(st.UndoID)
	for _, p := range st.Places {
		if p.Place == "quarto" {
			t.Fatal("desfazer deixou o quarto")
		}
	}
	if _, err := a.FixRadonGap("quarto", ms(time.Hour), ms(2*time.Hour)); err == nil {
		t.Fatal("fim antes do começo devia dar erro")
	}
}

// a primeira hora da memória começa até 15 min antes da última leitura ao
// vivo (radonFill): "Estava em outro cômodo…" leva ela inteira, sem sobrar
// uma ponta do cômodo da memória no começo do buraco
func TestRadonFixGapMemHead(t *testing.T) {
	a := newTestApp(t)
	now := time.Now()
	if _, err := a.SetRadonPlace("sala"); err != nil {
		t.Fatal(err)
	}
	ms := func(d time.Duration) int64 { return now.Add(-d).UnixMilli() }
	for _, d := range []time.Duration{14 * time.Hour, 13 * time.Hour, 4 * time.Hour, 3 * time.Hour} {
		if err := a.radonAppend(RadonRow{T: ms(d), Place: "sala", Hour: 0.5}); err != nil {
			t.Fatal(err)
		}
	}
	var mem []RadonMemRow
	for h := 12; h >= 5; h-- { // 13h10 → 4h10 atrás, marcada "outro"
		mem = append(mem, RadonMemRow{Start: ms(time.Duration(h+1)*time.Hour + 10*time.Minute), End: ms(time.Duration(h)*time.Hour + 10*time.Minute), Place: "outro", Counts: 10, PCiL: 0.4})
	}
	if _, err := a.radonMemSave(mem); err != nil {
		t.Fatal(err)
	}
	st := a.GetRadonScan()
	if st.Back == nil || abs64(st.Back.From-ms(13*time.Hour)) > 1000 {
		t.Fatalf("%+v", st.Back)
	}
	st, err := a.FixRadonGap("quarto", st.Back.From, st.Back.To)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, s := range st.Stretches {
		got = append(got, s.Place)
	}
	if strings.Join(got, ",") != "sala,quarto,sala" {
		t.Fatalf("%v %+v", got, st.Stretches)
	}
}
