package app

// Cômodos do GQ RadonScan (2.107.0).
//
// A pessoa troca o cômodo com "desde quando" (o cômodo das horas desde
// aquele horário muda junto), corrige trechos já gravados e cria ou renomeia
// cômodos. Nada disso reescreve radonscan.csv nem radonscan-memoria.csv: as
// correções ficam em radonscan-correcoes.csv (um intervalo e o cômodo dele,
// a mais nova por cima) e entram na hora de ler. Os trechos guardam o id do
// cômodo ("sala", "quarto", "outro", "c1", "c2"…), então renomear muda o
// nome em tudo.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	radonFixHeader  = "id,de,ate,comodo"
	radonBackMin    = time.Hour      // buraco maior que isso pergunta onde ele estava
	radonBackKeep   = 24 * time.Hour // a pergunta some depois disso
	radonFixMaxBack = 8 * 24 * time.Hour
	radonRoomMaxLen = 30
	radonTouch      = int64(time.Minute / time.Millisecond) // trechos a menos disso se tocam
)

// cômodos que vêm com o app (nome vazio = o nome padrão, traduzido na tela)
var radonDefaultRooms = []string{"sala", "quarto", "outro"}

// RadonRoom é um cômodo: os padrão só guardam o nome quando a pessoa
// renomeou; os criados por ela têm id "c1", "c2"…
type RadonRoom struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// RadonRoomInfo vai pra tela: o cômodo, se é dos padrão e quantas horas tem.
type RadonRoomInfo struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"` // "" = nome padrão
	Default bool    `json:"default"`
	Hours   float64 `json:"hours"`
}

// RadonStretch é um trecho em um cômodo (lista "Onde esteve" e faixas do
// gráfico).
type RadonStretch struct {
	From  int64  `json:"from"`
	To    int64  `json:"to"`
	Place string `json:"place"`
	Now   bool   `json:"now,omitempty"` // ainda está nele
}

// RadonBack é o "Voltou depois de X sem leitura": o buraco e o cômodo de
// quando ele voltou.
type RadonBack struct {
	From  int64  `json:"from"`
	To    int64  `json:"to"`
	Place string `json:"place"`
}

// radonSpan é um pedaço de tempo com leitura: as linhas ao vivo valem até a
// próxima (no máximo radonGapMax), as da memória valem a hora delas.
type radonSpan struct {
	From, To int64
	Place    string
	PCiL     float64
}

// radonFix é uma correção de cômodo (id agrupa as que vieram juntas, pro
// "Desfazer").
type radonFix struct {
	ID       string
	From, To int64
	Place    string
}

func radonIDOK(id string) bool {
	if id == "" || len(id) > 16 {
		return false
	}
	for _, c := range id {
		if (c < 'a' || c > 'z') && (c < '0' || c > '9') {
			return false
		}
	}
	return true
}

// radonRooms: os padrão (com o nome que a pessoa deu, se deu) e os dela.
func radonRooms(saved []RadonRoom) []RadonRoom {
	out := make([]RadonRoom, 0, len(radonDefaultRooms)+len(saved))
	for _, id := range radonDefaultRooms {
		out = append(out, RadonRoom{ID: id})
	}
	for _, r := range saved {
		found := false
		for i := range out {
			if out[i].ID == r.ID {
				out[i].Name, found = r.Name, true
			}
		}
		if !found && radonIDOK(r.ID) {
			out = append(out, r)
		}
	}
	return out
}

func radonIsDefault(id string) bool {
	for _, d := range radonDefaultRooms {
		if d == id {
			return true
		}
	}
	return false
}

// radonPlaceOK: o cômodo existe ("" = não disse).
func (a *App) radonPlaceOK(place string) bool {
	if place == "" {
		return true
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, r := range radonRooms(a.settings.RadonRooms) {
		if r.ID == place {
			return true
		}
	}
	return false
}

// radonSpans transforma as linhas (ao vivo e da memória, em ordem) em
// pedaços de tempo. A linha ao vivo vale até a seguinte (no máximo
// radonGapMax) ou até a troca para outro cômodo (moves, em ordem): sem
// bateria, o aparelho só sai do PC desligado, e o tempo depois da troca é
// de outro lugar. A da memória vale a hora dela, inteira: a última linha
// ao vivo antes de desconectar pode cair até 15 min dentro da primeira
// hora da memória (radonFill) e, se ficasse, tomaria o resto dessa hora.
func radonSpans(rows []RadonRow, moves []radonPlaceEvent, now time.Time) []radonSpan {
	gap := radonGapMax.Milliseconds()
	var mem []radonSpan
	for _, r := range rows {
		if r.Mem {
			mem = append(mem, radonSpan{From: r.T - time.Hour.Milliseconds(), To: r.T, Place: r.Place, PCiL: r.Hour})
		}
	}
	sort.SliceStable(mem, func(i, j int) bool { return mem[i].From < mem[j].From })
	inMem := func(t int64) bool {
		i := sort.Search(len(mem), func(i int) bool { return mem[i].To > t })
		return i < len(mem) && mem[i].From <= t
	}
	sp := append(make([]radonSpan, 0, len(rows)), mem...)
	for _, r := range rows {
		if r.Mem || inMem(r.T) {
			continue
		}
		to := min(r.T+gap, now.UnixMilli())
		for i := sort.Search(len(moves), func(i int) bool { return moves[i].T > r.T }); i < len(moves) && moves[i].T < to; i++ {
			if moves[i].Place != r.Place {
				to = moves[i].T
				break
			}
		}
		sp = append(sp, radonSpan{From: r.T, To: to, Place: r.Place, PCiL: r.Hour})
	}
	sort.SliceStable(sp, func(i, j int) bool { return sp[i].From < sp[j].From })
	out := sp[:0]
	for i := range sp {
		if i+1 < len(sp) && sp[i].To > sp[i+1].From {
			sp[i].To = sp[i+1].From
		}
		if sp[i].To > sp[i].From {
			out = append(out, sp[i])
		}
	}
	return out
}

// radonApplyFixes põe as correções por cima (a mais nova ganha), partindo
// os pedaços nas bordas delas.
func radonApplyFixes(sp []radonSpan, fixes []radonFix) []radonSpan {
	for _, f := range fixes {
		var out []radonSpan
		for _, s := range sp {
			if s.To <= f.From || s.From >= f.To {
				out = append(out, s)
				continue
			}
			if s.From < f.From {
				b := s
				b.To = f.From
				out = append(out, b)
			}
			m := s
			m.From, m.To, m.Place = max(s.From, f.From), min(s.To, f.To), f.Place
			out = append(out, m)
			if s.To > f.To {
				e := s
				e.From = f.To
				out = append(out, e)
			}
		}
		sp = out
	}
	return sp
}

// radonPlaceOf é o cômodo de um instante pelos pedaços ("" se não há).
func radonPlaceOf(sp []radonSpan, t int64) string {
	i := sort.Search(len(sp), func(i int) bool { return sp[i].To > t })
	if i < len(sp) && sp[i].From <= t {
		return sp[i].Place
	}
	return ""
}

// radonFixRows põe nas linhas o cômodo corrigido (gráfico e a tela).
func radonFixRows(rows []RadonRow, fixes []radonFix) {
	if len(fixes) == 0 {
		return
	}
	for i := range rows {
		t := rows[i].T
		if rows[i].Mem {
			t -= time.Hour.Milliseconds() / 2
		}
		for k := len(fixes) - 1; k >= 0; k-- {
			if f := fixes[k]; t >= f.From && t < f.To {
				rows[i].Place = f.Place
				break
			}
		}
	}
}

// radonSpanStats: tempo em cada cômodo, a média de 1 hora no tempo e o
// fundo do GMC-800 em casa no mesmo período.
func radonSpanStats(sp []radonSpan, gmcMean func(from, to time.Time) (float64, int)) []RadonPlaceStat {
	type acc struct {
		hours, sum float64
		spans      [][2]time.Time
	}
	by := map[string]*acc{}
	var order []string
	for _, s := range sp {
		if s.Place == "" {
			continue
		}
		from, end := time.UnixMilli(s.From), time.UnixMilli(s.To)
		h := end.Sub(from).Hours()
		x := by[s.Place]
		if x == nil {
			x = &acc{}
			by[s.Place] = x
			order = append(order, s.Place)
		}
		x.hours += h
		x.sum += h * s.PCiL
		if n := len(x.spans); n > 0 && !x.spans[n-1][1].Before(from) {
			x.spans[n-1][1] = end
		} else {
			x.spans = append(x.spans, [2]time.Time{from, end})
		}
	}
	var out []RadonPlaceStat
	for _, p := range order {
		x := by[p]
		st := RadonPlaceStat{Place: p, Hours: x.hours, PCiL: x.sum / x.hours}
		if gmcMean != nil {
			var tot float64
			for _, s := range x.spans {
				m, n := gmcMean(s[0], s[1])
				tot += m * float64(n)
				st.GmcMin += n
			}
			if st.GmcMin > 0 {
				st.GmcCPM = tot / float64(st.GmcMin)
			}
		}
		out = append(out, st)
	}
	return out
}

// radonPlaceStretches junta os pedaços seguidos do mesmo cômodo, mesmo com
// buraco sem leitura no meio (ele não saiu do lugar só porque o app não
// leu). Pedaço de menos de um minuto (a ponta entre uma troca e a próxima
// leitura) fica com o trecho de antes.
func radonPlaceStretches(sp []radonSpan) []RadonStretch {
	var out []RadonStretch
	for i, s := range sp {
		// o pedaço curto que começa uma correção (o pedaço seguinte é do
		// mesmo cômodo) não some: é o começo do trecho novo
		short := s.To-s.From < radonTouch && !(i+1 < len(sp) && sp[i+1].Place == s.Place)
		if n := len(out); n > 0 && (out[n-1].Place == s.Place || short) {
			out[n-1].To = max(out[n-1].To, s.To)
			continue
		}
		out = append(out, RadonStretch{From: s.From, To: s.To, Place: s.Place})
	}
	return out
}

// radonBackGap é o último buraco de mais de 1 h nas leituras ao vivo, se o
// aparelho voltou há menos de 24 h e a pessoa ainda não respondeu.
func radonBackGap(live []RadonRow, sp []radonSpan, ack int64, now time.Time) *RadonBack {
	for i := len(live) - 1; i > 0; i-- {
		p, n := live[i-1], live[i]
		if now.UnixMilli()-n.T > radonBackKeep.Milliseconds() {
			return nil
		}
		if n.T-p.T > radonBackMin.Milliseconds() {
			if n.T <= ack {
				return nil
			}
			pl := radonPlaceOf(sp, n.T)
			if pl == "" {
				pl = n.Place
			}
			return &RadonBack{From: p.T, To: n.T, Place: pl}
		}
	}
	return nil
}

// ---- arquivo das correções

func (a *App) radonFixPath() string { return filepath.Join(a.dataDir, "radonscan-correcoes.csv") }

func parseRadonFix(line string) (radonFix, bool) {
	f := strings.Split(strings.TrimSpace(line), ",")
	if len(f) != 4 || !radonIDOK(f[0]) || (f[3] != "" && !radonIDOK(f[3])) {
		return radonFix{}, false
	}
	a, err1 := time.Parse(time.RFC3339, f[1])
	b, err2 := time.Parse(time.RFC3339, f[2])
	if err1 != nil || err2 != nil || !b.After(a) {
		return radonFix{}, false
	}
	return radonFix{ID: f[0], From: a.UnixMilli(), To: b.UnixMilli(), Place: f[3]}, true
}

func formatRadonFix(f radonFix) string {
	return f.ID + "," + time.UnixMilli(f.From).Format(time.RFC3339) + "," + time.UnixMilli(f.To).Format(time.RFC3339) + "," + f.Place
}

// radonFixes lê as correções na ordem em que foram feitas.
func (a *App) radonFixes() []radonFix {
	b, err := os.ReadFile(a.radonFixPath())
	if err != nil {
		return nil
	}
	var out []radonFix
	for _, ln := range strings.Split(string(b), "\n") {
		if f, ok := parseRadonFix(ln); ok {
			out = append(out, f)
		}
	}
	return out
}

func (a *App) radonFixWrite(fixes []radonFix) error {
	var b strings.Builder
	b.WriteString(radonFixHeader + "\n")
	for _, x := range fixes {
		b.WriteString(formatRadonFix(x) + "\n")
	}
	return writeFileAtomic(a.radonFixPath(), []byte(b.String()), 0o644)
}

// radonFixAdd grava um grupo de correções e devolve o id dele.
func (a *App) radonFixAdd(batch []radonFix, prevPlace string, placeChanged bool) (string, error) {
	a.radon.fixMu.Lock()
	defer a.radon.fixMu.Unlock()
	fixes := a.radonFixes()
	n := 0
	for _, f := range fixes {
		if v, err := strconv.Atoi(strings.TrimPrefix(f.ID, "e")); err == nil && v > n {
			n = v
		}
	}
	id := "e" + strconv.Itoa(n+1)
	for i := range batch {
		batch[i].ID = id
	}
	if err := a.radonFixWrite(append(fixes, batch...)); err != nil {
		return "", err
	}
	if placeChanged {
		a.radon.mu.Lock()
		if a.radon.undoPlace == nil {
			a.radon.undoPlace = map[string]string{}
		}
		a.radon.undoPlace[id] = prevPlace
		a.radon.mu.Unlock()
	}
	return id, nil
}

// radonView monta os pedaços já corrigidos (de tudo que foi gravado).
func (a *App) radonView(now time.Time) (live []RadonRow, all []RadonRow, sp []radonSpan, fixes []radonFix) {
	live = a.radonRows()
	all = radonMergeMem(live, a.radonMemRows())
	fixes = a.radonFixes()
	sp = radonApplyFixes(radonSpans(all, a.radonPlaceEvents(), now), fixes)
	return
}

// radonSetPlace muda o cômodo atual (sem correção); devolve o anterior.
func (a *App) radonSetPlace(place string, at time.Time) string {
	a.mu.Lock()
	old := a.settings.RadonPlace
	a.settings.RadonPlace = place
	a.saveSettingsLocked()
	a.mu.Unlock()
	if old != place {
		a.logf("radonscan: cômodo %q → %q", old, place)
		a.radonPlaceLog(place, at)
		a.radonWake() // lê agora e grava a linha com o cômodo novo
	}
	return old
}

// ---- o que a tela chama

// SetRadonPlaceSince troca o cômodo desde um horário (0 ou agora = só
// daqui pra frente). Desde um horário no passado, as horas gravadas desde
// ele passam a contar no cômodo novo.
func (a *App) SetRadonPlaceSince(place string, since int64) (RadonState, error) {
	if !a.radonPlaceOK(place) {
		return a.GetRadonScan(), fmt.Errorf("cômodo desconhecido: %q", place)
	}
	now := time.Now()
	if since > 0 && now.UnixMilli()-since > radonFixMaxBack.Milliseconds() {
		return a.GetRadonScan(), fmt.Errorf("dá pra voltar no máximo 8 dias")
	}
	id := ""
	if since > 0 && since < now.UnixMilli()-radonTouch {
		a.mu.Lock()
		prev := a.settings.RadonPlace
		a.mu.Unlock()
		var err error
		id, err = a.radonFixAdd([]radonFix{{From: since, To: now.UnixMilli(), Place: place}}, prev, prev != place)
		if err != nil {
			a.logf("radonscan: não gravei a correção de cômodo: %v", err)
			return a.GetRadonScan(), fmt.Errorf("não consegui gravar a troca de cômodo")
		}
		a.logf("radonscan: cômodo %q desde %s (correção %s)", place, time.UnixMilli(since).Format("02/01 15:04"), id)
	}
	a.radonSetPlace(place, now)
	st := a.GetRadonScan()
	st.UndoID = id
	return st, nil
}

// FixRadonGap é o "Estava em outro cômodo…" (2.107.1, decisão do ACE):
// só as horas do buraco (from–to) passam pro cômodo escolhido; o cômodo de
// agora fica como está. Também guarda a resposta da pergunta.
func (a *App) FixRadonGap(place string, from, to int64) (RadonState, error) {
	if !a.radonPlaceOK(place) {
		return a.GetRadonScan(), fmt.Errorf("cômodo desconhecido: %q", place)
	}
	now := time.Now()
	if to <= from || to > now.UnixMilli()+radonTouch || now.UnixMilli()-from > radonFixMaxBack.Milliseconds() {
		return a.GetRadonScan(), fmt.Errorf("horário fora do período gravado")
	}
	// a primeira hora da memória pode começar até 15 min antes da última
	// leitura ao vivo (radonFill): ela é do buraco, senão sobra no começo
	// uma ponta do cômodo da memória
	for _, m := range a.radonMemRows() {
		if s := m.End - time.Hour.Milliseconds(); s < from && from < m.End {
			from = s
		}
	}
	id, err := a.radonFixAdd([]radonFix{{From: from, To: to, Place: place}}, "", false)
	if err != nil {
		a.logf("radonscan: não gravei a correção do buraco: %v", err)
		return a.GetRadonScan(), fmt.Errorf("não consegui gravar a correção")
	}
	a.logf("radonscan: buraco %s–%s no cômodo %q (correção %s)", time.UnixMilli(from).Format("02/01 15:04"), time.UnixMilli(to).Format("02/01 15:04"), place, id)
	st, _ := a.AnswerRadonBack(to)
	st.UndoID = id
	return st, nil
}

// EditRadonStretch corrige um trecho (from0–to0): o cômodo, o começo e o
// fim. O trecho vizinho cresce quando o corrigido encolhe; o trecho atual
// vai até agora e o cômodo atual muda junto.
func (a *App) EditRadonStretch(from0, to0 int64, place string, from, to int64) (RadonState, error) {
	if !a.radonPlaceOK(place) {
		return a.GetRadonScan(), fmt.Errorf("cômodo desconhecido: %q", place)
	}
	now := time.Now()
	_, _, sp, _ := a.radonView(now)
	st := a.GetRadonScan()
	var cur *RadonStretch
	var prev, next *RadonStretch
	str := radonPlaceStretches(sp)
	for i := range str {
		if abs64(str[i].From-from0) <= radonTouch && (abs64(str[i].To-to0) <= radonTouch || i == len(str)-1) {
			cur = &str[i]
			if i > 0 {
				prev = &str[i-1]
			}
			if i+1 < len(str) {
				next = &str[i+1]
			}
		}
	}
	if cur == nil {
		return st, fmt.Errorf("esse trecho mudou; abra a lista de novo")
	}
	ongoing := len(st.Stretches) > 0 && st.Stretches[len(st.Stretches)-1].Now && abs64(st.Stretches[len(st.Stretches)-1].From-from0) <= radonTouch
	if ongoing {
		to = now.UnixMilli()
	}
	if to <= from {
		return st, fmt.Errorf("o fim precisa ser depois do começo")
	}
	if from < from0-radonFixMaxBack.Milliseconds() || to > now.UnixMilli()+radonTouch {
		return st, fmt.Errorf("horário fora do período gravado")
	}
	// o que o trecho deixou de cobrir vai pro vizinho (sem vizinho: sem cômodo)
	batch := []radonFix{{From: from, To: to, Place: place}}
	if from > from0 {
		f := radonFix{From: from0, To: from}
		if prev != nil {
			f.Place = prev.Place
		}
		batch = append(batch, f)
	}
	if to < to0 {
		f := radonFix{From: to, To: to0}
		if next != nil {
			f.Place = next.Place
		}
		batch = append(batch, f)
	}
	a.mu.Lock()
	prevPlace := a.settings.RadonPlace
	a.mu.Unlock()
	change := ongoing && prevPlace != place
	id, err := a.radonFixAdd(batch, prevPlace, change)
	if err != nil {
		a.logf("radonscan: não gravei a correção de trecho: %v", err)
		return st, fmt.Errorf("não consegui gravar a correção")
	}
	a.logf("radonscan: trecho %s–%s corrigido para %q, %s–%s (correção %s)", time.UnixMilli(from0).Format("02/01 15:04"), time.UnixMilli(to0).Format("02/01 15:04"),
		place, time.UnixMilli(from).Format("02/01 15:04"), time.UnixMilli(to).Format("02/01 15:04"), id)
	if change {
		a.radonSetPlace(place, now)
	}
	st = a.GetRadonScan()
	st.UndoID = id
	return st, nil
}

// UndoRadonEdit desfaz uma troca ou correção ("Desfazer").
func (a *App) UndoRadonEdit(id string) (RadonState, error) {
	a.radon.fixMu.Lock()
	fixes := a.radonFixes()
	keep := fixes[:0:0]
	for _, f := range fixes {
		if f.ID != id {
			keep = append(keep, f)
		}
	}
	var err error
	if len(keep) != len(fixes) {
		err = a.radonFixWrite(keep)
	}
	a.radon.fixMu.Unlock()
	if err != nil {
		a.logf("radonscan: não desfiz a correção %s: %v", id, err)
		return a.GetRadonScan(), fmt.Errorf("não consegui desfazer")
	}
	a.radon.mu.Lock()
	prev, ok := a.radon.undoPlace[id]
	delete(a.radon.undoPlace, id)
	a.radon.mu.Unlock()
	if ok {
		a.radonSetPlace(prev, time.Now())
	}
	a.logf("radonscan: correção %s desfeita", id)
	return a.GetRadonScan(), nil
}

// AnswerRadonBack guarda que a pessoa respondeu o "Voltou depois de X sem
// leitura" (to = fim do buraco).
func (a *App) AnswerRadonBack(to int64) (RadonState, error) {
	a.mu.Lock()
	if to > a.settings.RadonBackAck {
		a.settings.RadonBackAck = to
		a.saveSettingsLocked()
	}
	a.mu.Unlock()
	return a.GetRadonScan(), nil
}

func radonRoomName(name string) (string, error) {
	name = strings.Join(strings.Fields(name), " ")
	if name == "" {
		return "", fmt.Errorf("escreva um nome para o cômodo")
	}
	if utf8.RuneCountInString(name) > radonRoomMaxLen {
		return "", fmt.Errorf("nome comprido demais (até %d letras)", radonRoomMaxLen)
	}
	return name, nil
}

// AddRadonRoom cria um cômodo e devolve o estado com ele (NewRoom).
func (a *App) AddRadonRoom(name string) (RadonState, error) {
	name, err := radonRoomName(name)
	if err != nil {
		return a.GetRadonScan(), err
	}
	// id novo: nunca o de um apagado que ainda esteja nas correções
	fixes := a.radonFixes()
	a.mu.Lock()
	n := 0
	ids := make([]string, 0, len(a.settings.RadonRooms)+len(fixes)+1)
	for _, r := range a.settings.RadonRooms {
		ids = append(ids, r.ID)
	}
	for _, f := range fixes {
		ids = append(ids, f.Place)
	}
	ids = append(ids, a.settings.RadonPlace)
	for _, id := range ids {
		if v, err := strconv.Atoi(strings.TrimPrefix(id, "c")); err == nil && strings.HasPrefix(id, "c") && v > n {
			n = v
		}
	}
	id := "c" + strconv.Itoa(n+1)
	a.settings.RadonRooms = append(a.settings.RadonRooms, RadonRoom{ID: id, Name: name})
	a.saveSettingsLocked()
	a.mu.Unlock()
	a.logf("radonscan: cômodo novo %s", id)
	st := a.GetRadonScan()
	st.NewRoom = id
	return st, nil
}

// RenameRadonRoom muda o nome de um cômodo (os padrão também; nome vazio
// volta ao padrão).
func (a *App) RenameRadonRoom(id, name string) (RadonState, error) {
	if !radonIsDefault(id) || strings.TrimSpace(name) != "" {
		var err error
		if name, err = radonRoomName(name); err != nil {
			return a.GetRadonScan(), err
		}
	}
	if id == "" || !a.radonPlaceOK(id) {
		return a.GetRadonScan(), fmt.Errorf("cômodo desconhecido: %q", id)
	}
	a.mu.Lock()
	found := false
	for i := range a.settings.RadonRooms {
		if a.settings.RadonRooms[i].ID == id {
			a.settings.RadonRooms[i].Name, found = name, true
		}
	}
	if !found {
		a.settings.RadonRooms = append(a.settings.RadonRooms, RadonRoom{ID: id, Name: name})
	}
	a.saveSettingsLocked()
	a.mu.Unlock()
	return a.GetRadonScan(), nil
}

// DeleteRadonRoom apaga um cômodo criado pela pessoa, só se ele não tem
// horas e não é o atual.
func (a *App) DeleteRadonRoom(id string) (RadonState, error) {
	if radonIsDefault(id) {
		return a.GetRadonScan(), fmt.Errorf("os cômodos padrão não se apagam")
	}
	st := a.GetRadonScan()
	for _, r := range st.Rooms {
		if r.ID == id && (r.Hours > 0 || st.Place == id) {
			return st, fmt.Errorf("esse cômodo tem horas gravadas; mude os trechos dele antes")
		}
	}
	a.mu.Lock()
	keep := a.settings.RadonRooms[:0:0]
	for _, r := range a.settings.RadonRooms {
		if r.ID != id {
			keep = append(keep, r)
		}
	}
	a.settings.RadonRooms = keep
	a.saveSettingsLocked()
	a.mu.Unlock()
	return a.GetRadonScan(), nil
}
