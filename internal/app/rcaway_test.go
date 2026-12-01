package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// rcWriteTest grava minutos do Radiacode (src "" = ao vivo, "memoria" = da memória).
func rcWriteTest(t *testing.T, a *App, from time.Time, mins int, usv float64, src string) {
	t.Helper()
	os.MkdirAll(a.rcDir(), 0o755)
	// cada minuto no arquivo do seu mês: um trecho que passa da virada do
	// mês ia todo pro arquivo do começo, e o app não achava o resto (os testes
	// da programada falhavam nos primeiros dias do mês)
	files := map[string]*os.File{}
	defer func() {
		for _, f := range files {
			f.Close()
		}
	}()
	for i := 0; i < mins; i++ {
		m := from.Add(time.Duration(i) * time.Minute)
		k := m.Format("2006-01")
		f := files[k]
		if f == nil {
			var err error
			f, err = os.OpenFile(filepath.Join(a.rcDir(), k+".csv"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
			if err != nil {
				t.Fatal(err)
			}
			files[k] = f
			if st, _ := f.Stat(); st.Size() == 0 {
				fmt.Fprintln(f, rcHeader)
			}
		}
		line := fmt.Sprintf("%s,%.3f,%.5f,%d", m.Format(time.RFC3339), usv*60, usv, 60)
		if src != "" {
			line += "," + src
		}
		fmt.Fprintln(f, line)
	}
}

func TestRcAwayAskFlow(t *testing.T) {
	a := newTestApp(t)
	t0 := time.Now().Add(-6 * time.Hour).Truncate(time.Minute)
	rcWriteTest(t, a, t0, 60, 0.10, "")
	gapFrom := t0.Add(time.Hour)
	back := gapFrom.Add(2 * time.Hour)
	rcWriteTest(t, a, gapFrom, 120, 0.14, rcMemSrc)

	if got := a.rcLastMinuteBefore(gapFrom); !got.Equal(gapFrom) {
		t.Fatalf("último minuto: %v, quer %v", got, gapFrom)
	}
	if n := a.rcLiveMinutes(t0, back); n != 60 {
		t.Fatalf("minutos ao vivo: %d", n)
	}

	// curto demais: não pergunta
	a.rcAwayDetect(gapFrom, gapFrom.Add(10*time.Minute))
	if l := a.GetRcAwayAsks(); len(l) != 0 {
		t.Fatalf("perguntou um sumiço de 10 min: %+v", l)
	}
	a.rcAwayDetect(gapFrom, back)
	a.rcAwayDetect(gapFrom, back) // a mesma de novo não duplica
	l := a.GetRcAwayAsks()
	if len(l) != 1 || l[0].MemMinutes != 120 || l[0].AvgUSv < 0.139 || l[0].AvgUSv > 0.141 || l[0].MaxUSv < 0.139 {
		t.Fatalf("pergunta: %+v", l)
	}
	if d := l[0].DoseUSv; d < 0.27 || d > 0.29 {
		t.Fatalf("dose do trecho: %v", d)
	}
	// a pergunta sobrevive a reabrir o app
	b := NewApp()
	b.dataDir, b.settings = a.dataDir, defaultSettings()
	if l2 := b.GetRcAwayAsks(); len(l2) != 1 || l2[0].ID != l[0].ID {
		t.Fatalf("depois de reabrir: %+v", l2)
	}

	// "comigo, fora de casa": trecho GMC em casa, Radiacode comigo, eu fora
	away := a.rcAwayChecker()
	if away(gapFrom.Add(time.Hour)) {
		t.Fatal("fora antes de responder")
	}
	p, err := a.AnswerRcAway(l[0].ID, "fora", 0, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.GMC != WhereHome || p.RC != WhereMe || !p.NotHome || p.Name != periodNameOut || p.From != gapFrom.UnixMilli() || p.To != back.UnixMilli() {
		t.Fatalf("trecho: %+v", p)
	}
	if !a.rcAwayChecker()(gapFrom.Add(time.Hour)) {
		t.Fatal("RC102 não saiu do fundo da casa")
	}
	if a.awayChecker()(gapFrom.Add(time.Hour)) {
		t.Fatal("o GMC ficou em casa")
	}
	pers, _, home, _ := a.rolesChecker()(gapFrom.Add(time.Hour))
	if pers != devRC || home != "gmc" {
		t.Fatalf("papéis: %s %s", pers, home)
	}
	if len(a.GetRcAwayAsks()) != 0 {
		t.Fatal("a pergunta continuou")
	}
	if _, err := a.AnswerRcAway(l[0].ID, "casa", 0, 0, ""); err == nil {
		t.Fatal("respondeu duas vezes")
	}

	// desfazer: o trecho some e a pergunta volta
	if err := a.UndoRcAway(l[0].RcAwayAsk, p.ID); err != nil {
		t.Fatal(err)
	}
	if len(a.GetPeriods()) != 0 || len(a.GetRcAwayAsks()) != 1 {
		t.Fatalf("desfazer: %+v %+v", a.GetPeriods(), a.GetRcAwayAsks())
	}
	// "em casa": só tira a pergunta
	if p, err := a.AnswerRcAway(l[0].ID, "casa", 0, 0, ""); err != nil || p.ID != 0 || len(a.GetPeriods()) != 0 || len(a.GetRcAwayAsks()) != 0 {
		t.Fatalf("em casa: %+v %v", p, err)
	}

	// trecho já marcado: não pergunta
	if _, err := a.SavePeriod(Period{From: gapFrom.UnixMilli(), To: back.UnixMilli(), GMC: WhereMe, RC: WhereMe}); err != nil {
		t.Fatal(err)
	}
	a.rcAwayDetect(gapFrom, back)
	if len(a.GetRcAwayAsks()) != 0 {
		t.Fatal("perguntou um trecho já marcado")
	}
}

func TestRcAwayPeriodRules(t *testing.T) {
	a := newTestApp(t)
	t0 := time.Date(2026, 11, 9, 10, 0, 0, 0, time.Local).UnixMilli()
	// sem "eu não estava em casa", GMC em casa e Radiacode comigo continua sendo o normal
	if _, err := a.SavePeriod(Period{From: t0, To: t0 + 3600_000, GMC: WhereHome, RC: WhereMe}); err == nil || !strings.Contains(err.Error(), "normal") {
		t.Fatalf("aceitou o normal: %v", err)
	}
	p, err := a.SavePeriod(Period{From: t0, To: t0 + 3600_000, GMC: WhereHome, RC: WhereMe, NotHome: true, Name: " Feira "})
	if err != nil || p.Name != "Feira" || !p.NotHome {
		t.Fatalf("saí com o RC102: %+v %v", p, err)
	}
	// "eu não estava em casa" não vale com o GMC com você
	q, err := a.SavePeriod(Period{From: t0 + 7200_000, To: t0 + 10800_000, GMC: WhereMe, RC: WhereMe, NotHome: true})
	if err != nil || q.NotHome {
		t.Fatalf("NotHome com os dois comigo: %+v %v", q, err)
	}
}

func TestRcAwayHint(t *testing.T) {
	for _, c := range []struct {
		r, n float64
		want string
	}{{28, 28, "casa"}, {29.5, 28, "casa"}, {41, 28, "fora"}, {20, 28, "fora"}, {31.5, 28, ""}, {0, 28, ""}, {28, 0, ""}} {
		if got := rcAwayHint(c.r, c.n); got != c.want {
			t.Errorf("rcAwayHint(%v, %v) = %q, quer %q", c.r, c.n, got, c.want)
		}
	}
	if rcAwayGap(time.Time{}, time.Now(), time.Minute) {
		t.Error("sem último minuto não pergunta")
	}
	now := time.Now()
	if !rcAwayGap(now.Add(-21*24*time.Hour), now, time.Minute) {
		t.Error("viagem de 3 semanas deveria perguntar")
	}
	if rcAwayGap(now.Add(-41*24*time.Hour), now, time.Minute) {
		t.Error("mais que a memória do aparelho (≈ 40 dias) não pergunta")
	}
	if !rcAwayGap(now.Add(-20*time.Minute), now, 15*time.Minute) {
		t.Error("20 min com mínimo de 15 deveria perguntar")
	}
}

// "Saí de casa" aberto e o RC102 reconecta: pergunta se você voltou (2.66.0)
func TestRcAwayBackHome(t *testing.T) {
	a := newTestApp(t)
	t0 := time.Now().Add(-6 * time.Hour).Truncate(time.Minute)
	rcWriteTest(t, a, t0, 60, 0.10, "")
	gapFrom := t0.Add(time.Hour)
	back := gapFrom.Add(2 * time.Hour)
	if _, err := a.setWhereOut(gapFrom.Add(5*time.Minute), WhereHome, WhereMe, "", true); err != nil {
		t.Fatal(err)
	}
	a.rcAwayDetect(gapFrom, back)
	a.rcAwayDetect(gapFrom, back) // não duplica
	l := a.GetRcAwayAsks()
	if len(l) != 1 || l[0].Kind != rcAskBack || l[0].Period == 0 || l[0].Since != gapFrom.Add(5*time.Minute).UnixMilli() {
		t.Fatalf("pergunta de volta: %+v", l)
	}
	if _, err := a.AnswerRcAway(l[0].ID, "fora", 0, 0, ""); err == nil {
		t.Fatal("aceitou \"fora\" na pergunta de volta")
	}
	// "Voltei": fecha o trecho na reconexão
	p, err := a.AnswerRcAway(l[0].ID, "voltei", 0, 0, "")
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != l[0].Period || p.To != back.UnixMilli() {
		t.Fatalf("trecho fechado: %+v", p)
	}
	if w := a.GetWhereabouts(); !w.Normal {
		t.Fatalf("depois de voltar: %+v", w)
	}
	if len(a.GetRcAwayAsks()) != 0 {
		t.Fatal("a pergunta ficou")
	}
	// desfazer: o trecho volta a ficar aberto e a pergunta volta
	if err := a.UndoRcAway(l[0].RcAwayAsk, p.ID); err != nil {
		t.Fatal(err)
	}
	if w := a.GetWhereabouts(); w.Normal || len(a.GetRcAwayAsks()) != 1 {
		t.Fatalf("desfazer: %+v %+v", w, a.GetRcAwayAsks())
	}
	// "Ainda estou fora": só tira a pergunta
	if _, err := a.AnswerRcAway(l[0].ID, "aindafora", 0, 0, ""); err != nil {
		t.Fatal(err)
	}
	if w := a.GetWhereabouts(); w.Normal || len(a.GetRcAwayAsks()) != 0 {
		t.Fatalf("ainda fora: %+v", w)
	}
	// fechado pelo botão "Voltei": a pergunta de volta some sozinha
	a.rcAwayDetect(gapFrom, back.Add(time.Minute))
	if len(a.GetRcAwayAsks()) != 1 {
		t.Fatal("não perguntou de novo")
	}
	if _, err := a.SetWhere(WhereHome, WhereMe, ""); err != nil {
		t.Fatal(err)
	}
	if l := a.GetRcAwayAsks(); len(l) != 0 {
		t.Fatalf("pergunta depois do Voltei: %+v", l)
	}
}
