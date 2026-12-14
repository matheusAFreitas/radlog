package app

import (
	"math"
	"sort"
)

// ---------- espectros do mesmo RC102 gravados por dois aparelhos ----------
//
// Cada app (PC e celular) grava o que chegou no espectro do RC102 entre duas
// leituras dele. Quando o RC102 passa de um para o outro, a primeira linha
// de cada app depois da volta cobre todo o tempo longe dele ("linha de
// buraco", mais longa que rcSpecGap). Com os espectros do outro aparelho
// chegando pela nuvem, esse tempo aparecia duas vezes: as linhas por minuto
// do celular e, por cima, a linha de buraco do PC (01/12: faixa borrada no
// espectrograma; relatório com 13 h de espectro numa saída de 9 h 44).
//
// As contagens são as mesmas (o espectro é do próprio RC102), então dá para
// tirar da linha de buraco o que as linhas por minuto já contam. O que sobra
// é o tempo em que ninguém estava conectado; ele fica no maior trecho sem
// linha por minuto. Duas sobras no mesmo trecho (uma de cada app) são as
// mesmas contagens: fica uma só.

type rcSpecGapRow struct {
	r    rcSpecRow
	c    []float64
	wall float64    // o tempo de relógio que a linha cobria antes dos descontos
	cov  [][2]int64 // trechos já cobertos por linhas por minuto
}

type rcSpecDedup struct{ gaps []*rcSpecGapRow }

func rcSpecIsGap(r rcSpecRow) bool { return r.S > rcSpecGap }

// add guarda uma linha de buraco (devolve false para as outras).
func (d *rcSpecDedup) add(r rcSpecRow) bool {
	if !rcSpecIsGap(r) {
		return false
	}
	g := &rcSpecGapRow{r: r, c: make([]float64, len(r.C)), wall: r.S}
	for i, v := range r.C {
		g.c[i] = float64(v)
	}
	d.gaps = append(d.gaps, g)
	return true
}

// fine desconta uma linha por minuto das linhas de buraco que a cobrem.
func (d *rcSpecDedup) fine(r rcSpecRow) {
	t1 := r.T
	t0 := r.T - int64(r.S*1000)
	for _, g := range d.gaps {
		// o começo pela linha inteira (S já perdeu o que outras linhas
		// descontaram: com elas fora da ordem do tempo, ele andava para
		// depois do começo e as primeiras linhas ficavam de fora)
		g1 := g.r.T
		g0 := g.r.T - int64(g.wall*1000)
		// conta como dentro pelo meio da linha (os relógios dos dois
		// aparelhos não batem exatamente nas pontas)
		if mid := (t0 + t1) / 2; mid <= g0 || mid >= g1 || len(r.C) != len(g.c) {
			continue
		}
		for i, v := range r.C {
			g.c[i] -= float64(v)
		}
		g.r.S -= r.S
		g.cov = append(g.cov, [2]int64{t0, t1})
	}
}

// done devolve o que sobrou das linhas de buraco.
func (d *rcSpecDedup) done() []rcSpecRow {
	// uma linha de buraco dentro de outra mais longa (o celular perdeu o
	// RC102 por uns minutos enquanto o PC estava sem ele): a de dentro já
	// conta aquele pedaço, então sai da de fora. Da mais curta para a mais
	// longa, cada uma já sem o que as de dentro dela contam.
	sort.SliceStable(d.gaps, func(i, j int) bool { return d.gaps[i].wall < d.gaps[j].wall })
	for i, h := range d.gaps {
		h1 := h.r.T
		h0 := h1 - int64(h.wall*1000)
		mid := (h0 + h1) / 2
		for _, g := range d.gaps[i+1:] {
			g1 := g.r.T
			g0 := g1 - int64(g.wall*1000)
			if g.wall <= h.wall || mid <= g0 || mid >= g1 || len(g.c) != len(h.c) {
				continue
			}
			for k, v := range h.c {
				g.c[k] -= math.Max(0, v)
			}
			g.r.S -= math.Max(0, h.r.S)
			g.cov = append(g.cov, [2]int64{h0, h1})
		}
	}
	var out []rcSpecRow
	for _, g := range d.gaps {
		if len(g.cov) == 0 {
			out = append(out, g.r)
			continue
		}
		// a sobra vai para o maior trecho sem linha por minuto
		end := g.r.T
		start := end - int64(g.wall*1000)
		sort.Slice(g.cov, func(i, j int) bool { return g.cov[i][0] < g.cov[j][0] })
		var best [2]int64
		at := start
		for _, c := range g.cov {
			if c[0]-at > best[1]-best[0] {
				best = [2]int64{at, c[0]}
			}
			if c[1] > at {
				at = c[1]
			}
		}
		if end-at > best[1]-best[0] {
			best = [2]int64{at, end}
		}
		wall := float64(best[1]-best[0]) / 1000
		if wall < 60 || g.r.S < 1 {
			continue // sobra só das pontas: as linhas por minuto já contam tudo
		}
		r := rcSpecRow{T: best[1], S: math.Min(g.r.S, wall), A: g.r.A, C: make([]uint32, len(g.c))}
		for i, v := range g.c {
			r.C[i] = uint32(math.Max(0, math.Round(v)))
		}
		out = append(out, r)
	}
	// duas sobras no mesmo trecho (uma do PC, outra do celular): fica a maior
	sort.Slice(out, func(i, j int) bool { return out[i].S > out[j].S })
	var keep []rcSpecRow
	for _, r := range out {
		r0 := float64(r.T) - r.S*1000
		dup := false
		for _, k := range keep {
			k0 := float64(k.T) - k.S*1000
			ov := math.Min(float64(r.T), float64(k.T)) - math.Max(r0, k0)
			if ov > 0.5*r.S*1000 {
				dup = true
				break
			}
		}
		if !dup {
			keep = append(keep, r)
		}
	}
	return keep
}

// rcSpecDedupRows aplica tudo isso a uma lista de linhas.
func rcSpecDedupRows(rows []rcSpecRow) []rcSpecRow { return rcSpecDedupRowsBefore(rows, nil) }

// rcSpecDedupRowsBefore: before (pode ser nil) passa pelas linhas por minuto
// de antes da lista; elas só descontam, não entram na saída.
func rcSpecDedupRowsBefore(rows []rcSpecRow, before func(fine func(r rcSpecRow))) []rcSpecRow {
	var d rcSpecDedup
	out := make([]rcSpecRow, 0, len(rows))
	for _, r := range rows {
		if !d.add(r) {
			out = append(out, r)
		}
	}
	if len(d.gaps) == 0 {
		return rows
	}
	for _, r := range out {
		d.fine(r)
	}
	if before != nil {
		before(d.fine)
	}
	out = append(out, d.done()...)
	sort.Slice(out, func(i, j int) bool { return out[i].T < out[j].T })
	return out
}
