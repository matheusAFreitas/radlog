package app

import "testing"

// PC com o RC102 até 60 min, ninguém de 60 a 80, celular de 80 a 120. Cada
// app grava a linha de buraco ao pegar o RC102 de volta: tudo junto não pode
// contar duas vezes o mesmo tempo (01/12).
func TestRcSpecDedup(t *testing.T) {
	min := int64(60 * 1000)
	row := func(endMin int64, sec float64, c0, c1 uint32) rcSpecRow {
		return rcSpecRow{T: endMin * min, S: sec, C: []uint32{c0, c1}}
	}
	var rows []rcSpecRow
	var fineC0 uint32
	for m := int64(1); m <= 60; m++ { // PC, por minuto
		rows = append(rows, row(m, 60, 10, 1))
		fineC0 += 10
	}
	for m := int64(81); m <= 120; m++ { // celular, por minuto
		rows = append(rows, row(m, 60, 10, 5))
		fineC0 += 10
	}
	// 60–80: ninguém conectado, 200 contagens no canal 0
	// celular ao conectar: a linha desde a última leitura dele (minuto 0)
	rows = append(rows, row(80, 80*60, 600+200, 60))
	// PC ao pegar de volta: desde o minuto 60 (o que o celular leu + o buraco)
	rows = append(rows, row(120, 60*60, 400+200, 200))
	out := rcSpecDedupRows(rows)
	var c0, secs float64
	var gaps int
	for _, r := range out {
		c0 += float64(r.C[0])
		secs += r.S
		if r.S > rcSpecGap {
			gaps++
			if r.T != 80*min || r.S != 20*60 || r.C[0] != 200 {
				t.Fatalf("sobra: %+v", r)
			}
		}
	}
	if gaps != 1 || c0 != float64(fineC0)+200 || secs != 120*60 {
		t.Fatalf("gaps %d, canal 0 %.0f (quer %d), %.0f s (quer 7200)", gaps, c0, fineC0+200, secs)
	}
	// sem linhas por minuto por cima, a linha de buraco fica como está
	solo := []rcSpecRow{row(10, 600, 5, 5)}
	if got := rcSpecDedupRows(solo); len(got) != 1 || got[0].S != 600 {
		t.Fatalf("sozinha: %+v", got)
	}
}

// O celular perdeu o RC102 por 5 min (75–80) enquanto o PC estava sem ele
// (60–120): a linha de buraco do celular está dentro da do PC e as duas
// contam 75–80. Ninguém com o RC102 de 100 a 120.
func TestRcSpecDedupNested(t *testing.T) {
	min := int64(60 * 1000)
	row := func(endMin int64, sec float64) rcSpecRow {
		return rcSpecRow{T: endMin * min, S: sec, C: []uint32{uint32(10 * sec)}}
	}
	var rows []rcSpecRow
	for m := int64(1); m <= 60; m++ { // PC
		rows = append(rows, row(m, 60))
	}
	for m := int64(61); m <= 100; m++ { // celular, menos 76–80
		if m <= 75 || m > 80 {
			rows = append(rows, row(m, 60))
		}
	}
	rows = append(rows, row(80, 5*60), row(120, 60*60))
	var secs, c0 float64
	for _, r := range rcSpecDedupRows(rows) {
		secs += r.S
		c0 += float64(r.C[0])
	}
	if secs != 120*60 || c0 != 10*120*60 {
		t.Fatalf("%.0f s e %.0f contagens (quer 7200 s e 72000)", secs, c0)
	}
}

// A ordem das linhas não muda nada (o relatório lê arquivo por arquivo:
// as de um aparelho e depois as do outro).
func TestRcSpecDedupOrder(t *testing.T) {
	min := int64(60 * 1000)
	row := func(endMin int64, sec float64) rcSpecRow {
		return rcSpecRow{T: endMin * min, S: sec, C: []uint32{uint32(10 * sec)}}
	}
	var rows []rcSpecRow
	for m := int64(120); m >= 81; m-- {
		rows = append(rows, row(m, 60))
	}
	for m := int64(60); m >= 1; m-- {
		rows = append(rows, row(m, 60))
	}
	rows = append(rows, row(120, 60*60), row(80, 80*60))
	var secs, c0 float64
	for _, r := range rcSpecDedupRows(rows) {
		secs += r.S
		c0 += float64(r.C[0])
	}
	if secs != 120*60 || c0 != 10*120*60 {
		t.Fatalf("%.0f s e %.0f contagens (quer 7200 s e 72000)", secs, c0)
	}
}
