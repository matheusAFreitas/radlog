package app

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"radlog/internal/core/levels"
	"radlog/internal/core/stats"
	"radlog/internal/radiacode"
	"radlog/internal/store"
)

// ---------- Radiacode 10x: conexão, leitura ao vivo e gravação ----------
//
// O app procura o Radiacode sozinho: primeiro no USB e, se tiver endereço
// Bluetooth configurado (Linux), no Bluetooth. Se o celular estiver com o
// aparelho, a conexão Bluetooth falha e o app tenta de novo depois: quando o
// celular solta, o PC assume.
//
// Grava um ponto por minuto em <dados>/radiacode/AAAA-MM.csv (média do cps e
// do µSv/h que o aparelho calcula), separado das leituras do GMC.

const (
	rcPollEvery = time.Second
	rcRetryUSB  = 10 * time.Second
	rcRetryBLE  = 30 * time.Second
	// rcRetryBLEMobile: o primeiro intervalo no celular (15 s, 30 s, 1 min)
	rcRetryBLEMobile = 15 * time.Second
	// rcAfterDrop: no celular, a primeira tentativa depois de uma queda
	rcAfterDrop = 6 * time.Second
	// rcSameErrLog: no celular, quantas tentativas seguidas com o mesmo
	// motivo vão para o registro
	rcSameErrLog = 3
	rcDirName    = "radiacode"
	rcHeader     = "hora,cps,usvh,n"
	rcCompareMax = 24 * 60
)

// RcState é o que a tela mostra do Radiacode.
type RcState struct {
	State    string                 `json:"state"` // off, procurando, conectando, conectado, erro
	Via      string                 `json:"via"`   // usb, bluetooth
	Model    string                 `json:"model"`
	Serial   string                 `json:"serial"`
	Firmware string                 `json:"firmware"`
	Err      string                 `json:"err"`
	BLE      string                 `json:"ble"` // endereço configurado
	BLEOK    bool                   `json:"bleOK"`
	Off      bool                   `json:"off"`
	Time     int64                  `json:"time"` // ms da última leitura ao vivo
	CPS      float64                `json:"cps"`
	CPSErr   float64                `json:"cpsErr"` // %
	USvh     float64                `json:"usvh"`
	USvhErr  float64                `json:"usvhErr"` // %
	Dose     float64                `json:"dose"`    // µSv desde o último zerar do aparelho
	DoseSec  int64                  `json:"doseSec"` // s acumulando a dose
	Battery  float64                `json:"battery"` // %
	TempC    float64                `json:"tempC"`
	HasRare  bool                   `json:"hasRare"`
	Alarms   *radiacode.AlarmLimits `json:"alarms"`
	Since    int64                  `json:"since"` // ms em que conectou
	// para a tela principal, conectado ou não
	Today float64 `json:"today"` // µSv de hoje pelo que o app gravou
	// TodayDev é a dose de hoje que o próprio aparelho somou (inclui o tempo
	// longe do PC); TodayDevOK = o registro dos totais cobre o dia todo
	TodayDev   float64 `json:"todayDev"`
	TodayDevOK bool    `json:"todayDevOK"`
	LastT      int64   `json:"lastT"`   // ms do último minuto gravado
	LastUSv    float64 `json:"lastUSv"` // µSv/h desse minuto
	LastCPS    float64 `json:"lastCPS"`
	// para o quadro igual ao do GMC
	Stats *RcStats `json:"stats"`
	// faixas do app em µSv/h (as do GMC convertidas pela calibração dele)
	AttnUSv   float64 `json:"attnUSv"`
	AlarmUSv  float64 `json:"alarmUSv"`
	DangerUSv float64 `json:"dangerUSv"`
	// alertas do Radiacode: o nível aberto agora e os limites usados
	AlertLevel string   `json:"alertLevel"`
	Limits     RcLimits `json:"limits"`
	// dose acumulada do aparelho (desde que foi zerado), ao vivo quando
	// conectado; senão, a última recebida (DoseLiveAt diz de quando)
	DoseLive    float64 `json:"doseLive"`
	DoseLiveSec float64 `json:"doseLiveSec"`
	DoseLiveAt  int64   `json:"doseLiveAt"`
	// Offscale: o próprio aparelho avisou "fora da escala" (taxa ou
	// contagem) e a leitura ainda não caiu; vale junto com levels.rcSatUSv
	Offscale   bool `json:"offscale"`
	DoseLiveOn bool `json:"doseLiveOn"`
}

// RcStats são as medidas do Radiacode como as do GMC: fundo de casa, média
// da última hora e mínimo/máximo de 24 h (minutos gravados).
type RcStats struct {
	BgUSv     float64 `json:"bgUSv"` // mediana em casa (7 dias)
	BgLo      float64 `json:"bgLo"`  // faixa típica (10%–90%)
	BgHi      float64 `json:"bgHi"`
	BgMinutes int     `json:"bgMinutes"`
	Avg1h     float64 `json:"avg1h"`
	N1h       int     `json:"n1h"`
	Min24h    float64 `json:"min24h"`
	Max24h    float64 `json:"max24h"`
	Max24hAt  int64   `json:"max24hAt"`
	N24h      int     `json:"n24h"`
	Today     int     `json:"todayMinutes"`
}

type rcState struct {
	statsM       sync.Mutex
	stats        *RcStats
	statsAt      time.Time
	mu           sync.Mutex
	st           RcState
	dev          *radiacode.Device
	min          rcMinute
	wake         chan struct{}
	fileM        sync.Mutex
	ring         []rcSample // última hora ao vivo (para o gráfico nos períodos curtos)
	today        rcToday
	spec         rcSpecLog // espectro de minuto em minuto (espectrograma)
	sgFast       rcSgFast  // espectro de 2 em 2 s com a aba Busca aberta (só na memória)
	specSum      rcSpecCache
	act          actState                             // medição de atividade (Bq)
	pend         []rcMinute                           // minutos que não deu para gravar (arquivo travado; com fileM)
	specTest     func(accum bool) *radiacode.Spectrum // só nos testes: aparelho de mentira
	macc         rcMeasAcc                            // só a goroutine do rcRun mexe
	dose         rcDoseLive
	cfgLogAt     time.Time
	offRef       float64      // µSv/h no aviso de "fora da escala"
	offAt        time.Time    // quando chegou o aviso
	logCfgAt     time.Time    // última "configuração alterada" no log do aparelho
	search       []rcSearchPt // modo busca: amostras curtas dos últimos minutos
	searchRef    [2]float64
	searchRefAt  time.Time
	bleNow       atomic.Bool // endereço Bluetooth novo: tentar já
	doseLast     rcDosePt    // último total gravado (protegido por fileM)
	texts        rcTexts     // mensagens do aparelho já passadas para o log
	mem          rcMemTally  // o que veio da memória do aparelho nesta conexão
	cfgReadSince time.Time   // conexão em que os ajustes já foram copiados
}

// rcMeasAcc junta as amostras cruas (~0,5 s) em segundos inteiros para a
// medição de objeto.
type rcMeasAcc struct {
	counts, secs, dose float64
	carry              float64 // fração de contagem que sobrou do arredondamento
}

type rcSample struct {
	t        time.Time
	usv, cps float64
}

// rcToday guarda a dose de hoje e o último minuto, sem reler o arquivo a cada
// segundo.
type rcToday struct {
	day     string
	loaded  bool
	sum     float64 // µSv
	last    RcPoint
	hasLast bool
}

type rcMinute struct {
	t        time.Time // início do minuto
	cps, usv float64
	n        int
}

// GetRadiacode devolve o estado do Radiacode.
func (a *App) GetRadiacode() RcState {
	stats := a.rcStats()
	lim := a.rcLimits()
	a.mu.Lock()
	alertLvl := a.rcAlertLevelLocked()
	off, ble := a.settings.RcOff, a.settings.RcBLE
	cal := a.convCalLocked()
	eff := a.effLocked()
	lv := eff.Levels.Norm()
	alarmCPM := eff.AlarmCPM
	a.mu.Unlock()
	if alarmCPM <= 0 {
		alarmCPM = levels.WarningCPM
	}
	// no celular o motivo de não conectar vai pronto para a tela e para a
	// notificação (lá não há o tradutor da tela do PC)
	tr := func(s string) string { return s }
	if a.mobile {
		tr = a.T
	}
	devToday, devOK := a.rcTodayDevice(time.Now())
	a.rc.mu.Lock()
	defer a.rc.mu.Unlock()
	st := a.rc.st
	st.TodayDev, st.TodayDevOK = devToday, devOK
	if st.State == "" {
		st.State = "procurando"
	}
	if off {
		st.State = "off"
	}
	st.Off, st.BLE, st.BLEOK = off, ble, radiacode.BLESupported
	st.Stats = stats
	st.AttnUSv, st.AlarmUSv, st.DangerUSv = cal.USv(lv.AttnEnter()), cal.USv(float64(alarmCPM)), cal.USv(lv.DangerEnter())
	st.AlertLevel, st.Limits = alertLvl, lim
	a.rcDoseFillLocked(&st, st.State == "conectado")
	if st.State != "conectado" {
		st.AlertLevel = ""
	}
	a.rcTodayLocked()
	st.Today = a.rc.today.sum
	if a.rc.min.n > 0 { // minuto em andamento: conta o que já passou dele
		st.Today += a.rc.min.usv / float64(a.rc.min.n) * float64(time.Since(a.rc.min.t)) / float64(time.Hour)
	}
	if a.rc.today.hasLast {
		l := a.rc.today.last
		st.LastT, st.LastUSv, st.LastCPS = l.T.UnixMilli(), l.USvh, l.CPS
	}
	st.Err = tr(st.Err)
	return st
}

// rcStats recalcula as medidas a cada 2 min (lendo os minutos gravados).
func (a *App) rcStats() *RcStats {
	a.rc.statsM.Lock()
	defer a.rc.statsM.Unlock()
	if a.rc.stats != nil && time.Since(a.rc.statsAt) < 2*time.Minute {
		return a.rc.stats
	}
	a.rc.statsAt = time.Now()
	now := time.Now()
	pts := a.rcRange(now.AddDate(0, 0, -7), now.Add(time.Minute))
	if len(pts) == 0 {
		a.rc.stats = nil
		return nil
	}
	st := &RcStats{}
	// fundo: só em casa (fora dos períodos "fora de casa" e das medições) e
	// fora de alertas
	inAlert := a.alertChecker()
	sp := make([]store.Point, 0, len(pts))
	for _, p := range pts {
		if !inAlert(p.T) {
			sp = append(sp, store.Point{T: p.T, CPM: p.USvh})
		}
	}
	sp = a.rcHomeOnly(sp)
	if len(sp) >= 60 {
		v := make([]float64, len(sp))
		for i, p := range sp {
			v[i] = p.CPM
		}
		sort.Float64s(v)
		q := func(f float64) float64 { return v[int(f*float64(len(v)-1)+0.5)] }
		st.BgUSv, st.BgLo, st.BgHi, st.BgMinutes = q(0.5), q(0.1), q(0.9), len(v)
	} else {
		st.BgMinutes = len(sp)
	}
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	var s1 float64
	for _, p := range pts {
		if p.T.After(now.Add(-time.Hour)) {
			s1 += p.USvh
			st.N1h++
		}
		if p.T.After(now.Add(-24 * time.Hour)) {
			if st.N24h == 0 || p.USvh < st.Min24h {
				st.Min24h = p.USvh
			}
			if st.N24h == 0 || p.USvh > st.Max24h {
				st.Max24h, st.Max24hAt = p.USvh, p.T.UnixMilli()
			}
			st.N24h++
		}
		if !p.T.Before(day) {
			st.Today++
		}
	}
	if st.N1h > 0 {
		st.Avg1h = s1 / float64(st.N1h)
	}
	a.rc.stats = st
	return st
}

// rcTodayLocked carrega (uma vez por dia) a dose de hoje e o último minuto.
// Precisa de a.rc.mu.
func (a *App) rcTodayLocked() {
	day := time.Now().Format("2006-01-02")
	if a.rc.today.loaded && a.rc.today.day == day {
		return
	}
	last, hasLast := a.rc.today.last, a.rc.today.hasLast
	a.rc.today = rcToday{day: day, loaded: true, last: last, hasLast: hasLast}
	if a.dataDir == "" {
		return
	}
	now := time.Now()
	start := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	for _, p := range a.rcRange(start, now.Add(time.Minute)) {
		a.rc.today.sum += p.USvh / 60
	}
	if !hasLast {
		// último minuto gravado: procura neste mês e no anterior
		if pts := a.rcRange(start.AddDate(0, -1, 0), now.Add(time.Minute)); len(pts) > 0 {
			a.rc.today.last, a.rc.today.hasLast = pts[len(pts)-1], true
		}
	}
}

func (a *App) emitRc() {
	a.emit("radiacode", a.GetRadiacode())
	a.trayRefresh()
}

// SetRadiacode liga/desliga a procura e grava o endereço Bluetooth.
func (a *App) SetRadiacode(on bool, ble string) RcState {
	ble = strings.ToUpper(strings.TrimSpace(ble))
	a.mu.Lock()
	if ble != "" && (ble != a.settings.RcBLE || a.mobile) {
		// endereço novo (ou, no celular, a pessoa escolheu o aparelho de
		// novo): tenta o Bluetooth já, sem esperar a vez
		a.rc.bleNow.Store(true)
	}
	was := !a.settings.RcOff
	a.settings.RcOff, a.settings.RcBLE = !on, ble
	a.saveSettingsLocked()
	a.mu.Unlock()
	// no registro, para explicar um trecho sem nenhuma tentativa de conectar
	if was && !on {
		a.logEvent("RC102 solto: o app não tenta conectar até você pegar de volta")
	} else if !was && on {
		a.logEvent("RC102 pego de volta: o app volta a conectar")
	}
	a.rcWake()
	a.emitRc()
	if a.mobile && was != on {
		// o outro aparelho vai precisar do que este gravou (rcsyncsoon.go)
		a.rcSyncSoon()
	}
	return a.GetRadiacode()
}

// ScanRadiacodeBLE procura Radiacodes no Bluetooth (uns 6 s).
func (a *App) ScanRadiacodeBLE() ([]radiacode.BLEDevice, error) {
	list, err := radiacode.ScanBLE(6 * time.Second)
	if err != nil {
		return nil, errors.New(err.Error())
	}
	sort.Slice(list, func(i, j int) bool { return list[i].RSSI > list[j].RSSI })
	return list, nil
}

// ReconnectRadiacode solta e procura de novo agora.
func (a *App) ReconnectRadiacode() RcState {
	a.rc.mu.Lock()
	if d := a.rc.dev; d != nil {
		d.Close()
	}
	a.rc.mu.Unlock()
	a.rc.bleNow.Store(true) // pedido da pessoa: o Bluetooth tenta já
	a.rcWake()
	return a.GetRadiacode()
}

func (a *App) rcWake() {
	a.rc.mu.Lock()
	w := a.rc.wake
	a.rc.mu.Unlock()
	if w != nil {
		select {
		case w <- struct{}{}:
		default:
		}
	}
}

func (a *App) rcSet(f func(*RcState)) {
	a.rc.mu.Lock()
	f(&a.rc.st)
	a.rc.mu.Unlock()
	a.emitRc()
}

func (a *App) rcLoop() {
	a.rc.mu.Lock()
	a.rc.wake = make(chan struct{}, 1)
	wake := a.rc.wake
	a.rc.mu.Unlock()
	lastBLE := time.Time{}
	// tentativas pelo Bluetooth que não seguram a conexão (o aparelho está no
	// USB de outro PC, ou o celular está com ele): espera cada vez mais entre
	// uma e outra (30 s, 1, 2, 4, 8 até 16 min). Cada tentativa conecta no
	// aparelho e pode levar dados que iriam para quem está com ele no USB.
	bleFails := 0
	//
	// No celular é 15 s, 30 s e no máximo 1 min: ele é quem fica com o RC102
	// (16 min sem tentar fazia a conexão parecer quebrada; ACE, 15/11). O
	// "status 133" do Android costuma passar em segundos e os 2 min de antes
	// deixavam o RC102 de fora 4 a 6 min por queda (registros de 23 a 25/11).
	bleGap := func() time.Duration {
		if a.mobile {
			// a 1ª falha logo depois de uma queda não aumenta o intervalo
			return rcRetryBLEMobile << min(max(bleFails-1, 0), 2)
		}
		return rcRetryBLE << min(bleFails, 5)
	}
	lastErr := ""
	sameErr := 0 // tentativas seguidas com o mesmo motivo
	wait := func(d time.Duration) {
		select {
		case <-wake:
		case <-time.After(d):
		}
	}
	for {
		a.mu.Lock()
		off, ble := a.settings.RcOff, a.settings.RcBLE
		a.mu.Unlock()
		if off {
			wait(time.Minute)
			continue
		}
		tr, err := radiacode.OpenUSB()
		if errors.Is(err, radiacode.ErrNotFound) && ble != "" && radiacode.BLESupported {
			if left := bleGap() - time.Since(lastBLE); left > 0 && !a.rc.bleNow.Swap(false) {
				wait(min(rcRetryUSB, left))
				continue
			}
			lastBLE = time.Now()
			a.rcSet(func(s *RcState) { s.State, s.Err = "conectando", "" })
			tr, err = radiacode.OpenBLE(ble)
		}
		viaBLE := err == nil && tr.Kind() == "bluetooth"
		if err != nil && !errors.Is(err, radiacode.ErrNotFound) && !lastBLE.IsZero() && time.Since(lastBLE) < time.Minute {
			bleFails++ // a tentativa pelo Bluetooth falhou
		}
		if err != nil {
			if errors.Is(err, radiacode.ErrNotFound) {
				a.rcSet(func(s *RcState) { s.State, s.Err = "procurando", "" })
			} else {
				msg := err.Error()
				if msg != lastErr {
					sameErr = 0
				}
				sameErr++
				if sameErr == 1 || (a.mobile && sameErr <= rcSameErrLog) {
					// no registro: por que não conectou (no celular, as
					// primeiras tentativas com o mesmo motivo; depois fica
					// quieto até o motivo mudar: com o Bluetooth do celular
					// desligado eram ~60 linhas por hora, 02/12)
					a.logf("RC102: não conectou (%s); próxima tentativa pelo Bluetooth em %s", msg, bleGap())
				}
				lastErr = msg
				a.rcSet(func(s *RcState) { s.State, s.Err, s.Offscale = "erro", msg, false })
			}
			wait(rcRetryUSB)
			continue
		}
		a.rcSet(func(s *RcState) { s.State, s.Via, s.Err = "conectando", tr.Kind(), "" })
		dev, err := radiacode.Open(tr)
		if err != nil {
			msg := err.Error()
			a.logf("RC102: conectou mas não abriu (%s)", msg)
			a.rcSet(func(s *RcState) { s.State, s.Err, s.Offscale = "erro", msg, false })
			if viaBLE {
				bleFails++
			}
			wait(rcRetryUSB)
			continue
		}
		lastErr, sameErr = "", 0
		began := time.Now()
		a.rcRun(dev)
		if viaBLE && a.mobile {
			// no celular ninguém mais disputa o RC102: a conexão caiu (o
			// Bluetooth travou). 01/12: reconectar na hora nunca deu certo
			// (o RC102 travado não aceita; a tentativa esperava 15 s e a
			// próxima vinha só 30 s depois da queda). Agora tenta em
			// rcAfterDrop e, se falhar, de novo 15 s depois.
			lastBLE = time.Now().Add(rcAfterDrop - rcRetryBLEMobile)
			bleFails = 0
		} else if viaBLE {
			if time.Since(began) < 2*time.Minute {
				bleFails++
				a.logf("RC102: a conexão pelo Bluetooth caiu em %s; próxima tentativa em %s", time.Since(began).Round(time.Second), bleGap())
			} else {
				bleFails = 0
			}
		}
		wait(2 * time.Second)
	}
}

// rcRun lê o aparelho até a conexão cair.
func (a *App) rcRun(dev *radiacode.Device) {
	al, alErr := dev.Alarms()
	a.rc.mu.Lock()
	a.rc.dev = dev
	// o total ao vivo recomeça no primeiro RareData desta conexão (até lá vale
	// o último gravado)
	a.rcDoseResumeLocked(time.Now())
	prev := a.rc.st
	a.rc.st = RcState{State: "conectado", Via: dev.Kind(), Model: dev.Model, Serial: dev.Serial, Firmware: dev.Firmware,
		Since: time.Now().UnixMilli()}
	// reconectou (o Bluetooth cai e volta): bateria e temperatura continuam
	// as últimas até o aparelho mandar de novo (~3–4 min)
	if prev.HasRare && prev.Serial == dev.Serial {
		a.rc.st.HasRare, a.rc.st.Battery, a.rc.st.TempC, a.rc.st.Dose, a.rc.st.DoseSec = true, prev.Battery, prev.TempC, prev.Dose, prev.DoseSec
	}
	if alErr == nil {
		a.rc.st.Alarms = &al
	}
	since := time.UnixMilli(a.rc.st.Since)
	a.rc.mu.Unlock()
	// "estava fora de casa?": o último minuto gravado antes desta conexão
	// (a memória do aparelho ainda não chegou); pergunta depois que ela chegar
	gapFrom := a.rcLastMinuteBefore(since)
	asked := false
	askAway := func() {
		if !asked {
			asked = true
			a.rcAwayDetect(gapFrom, since)
		}
	}
	// fecha e limpa também se algo der panic no meio (goLoop reinicia o laço
	// e o USB/Bluetooth precisa estar livre para a próxima conexão)
	defer func() {
		dev.Close()
		a.rcMemFlush()
		askAway()
		a.rcAlertsOff()
		a.rcFlushMinute()
		if !a.mobile { // no celular fica aberto (ver rcSpecRotate)
			a.rcSpecClose()
		}
		a.mu.Lock()
		off := a.settings.RcOff
		a.mu.Unlock()
		if a.mobile && off {
			// soltou o RC102: a última linha pode ter entrado depois do
			// rcSyncSoon do SetRadiacode
			defer a.rcSyncSoon()
		}
		a.rc.mu.Lock()
		a.rc.dev = nil
		a.rcDoseSaveLiveLocked(time.Now())
		wasOn := a.rc.st.State == "conectado"
		if wasOn {
			a.rc.st.State = "procurando"
		}
		a.rc.mu.Unlock()
		if wasOn {
			a.plannedDisconnected(devRC, time.Now())
			if !a.mobile {
				a.rcSyncSoon() // o celular pode estar pegando o RC102 (rcsyncsoon.go)
			}
		}
		a.emitRc()
	}()
	via := map[string]string{"usb": "USB", "bluetooth": "Bluetooth"}[dev.Kind()]
	a.logEvent(fmt.Sprintf("RC102 conectado (%s) · %s %s · firmware %s", via, dev.Model, dev.Serial, dev.Firmware))
	a.emitRc()
	a.rcTextLog(dev)
	fails := 0
	tick := time.NewTicker(rcPollEvery)
	defer tick.Stop()
	for range tick.C {
		a.mu.Lock()
		off := a.settings.RcOff
		a.mu.Unlock()
		if off {
			break
		}
		_, recs, err := dev.DataBufRaw()
		if err != nil {
			fails++
			if fails < 3 {
				continue
			}
			msg := err.Error()
			a.logEvent("RC102 desconectado: " + msg)
			a.rcSet(func(s *RcState) { s.State, s.Err, s.Offscale = "erro", msg, false })
			break
		}
		fails = 0
		a.rcRecords(recs)
		if !asked && time.Since(since) >= rcAwayWait {
			a.rcMemFlush()
			askAway()
		}
		a.rcSpecTick(dev)
		a.rcSgFastTick(dev, dev.Kind() == "bluetooth")
		a.rcActTick(dev)
		for _, r := range recs {
			if e, ok := r.(radiacode.Event); ok && e.ID == 17 { // mensagem de texto nova
				a.rcTextLog(dev)
				break
			}
		}
		for _, r := range recs {
			// configuração mudou no aparelho: relê os alarmes (limites dos alertas)
			if e, ok := r.(radiacode.Event); ok && e.ID == 3 {
				if al, err := dev.Alarms(); err == nil {
					a.rcSet(func(s *RcState) { s.Alarms = &al })
				}
				break
			}
		}
	}
}

func (a *App) rcRecords(recs []radiacode.Record) {
	// o que o aparelho guardou sem o app vai para a hora certa, não para agora
	a.rc.mu.Lock()
	since := time.UnixMilli(a.rc.st.Since)
	a.rc.mu.Unlock()
	recs, old := splitOldRecords(recs, since)
	if len(old) > 0 {
		a.rcRecoverOld(old, time.Now())
	} else {
		a.rcMemFlush()
	}
	a.rcLogRecords(recs)
	changed := false
	for _, r := range recs {
		switch v := r.(type) {
		case radiacode.RealTime:
			// valor impossível (NaN, infinito, negativo) não entra: quebrava o
			// envio do estado para a tela e as médias (B4)
			if !store.SaneUSvh(v.DoseRate) || !store.SaneUSvh(v.CPS) {
				continue
			}
			// a hora do registro vem do relógio do aparelho; para gravar, usa a do PC
			now := time.Now()
			a.rc.mu.Lock()
			a.rc.st.Time, a.rc.st.CPS, a.rc.st.CPSErr = now.UnixMilli(), v.CPS, v.CPSErr
			a.rc.st.USvh, a.rc.st.USvhErr = v.DoseRate, v.DoseErr
			a.rcOffscaleStepLocked(v.DoseRate, now)
			a.rcDoseRTLocked(v.DoseRate, now)
			a.rc.mu.Unlock()
			a.rcAddMinute(now, v.CPS, v.DoseRate)
			// os primeiros segundos podem trazer leituras paradas no buffer do
			// aparelho: os alertas só começam a olhar depois
			a.rc.mu.Lock()
			fresh := time.Since(time.UnixMilli(a.rc.st.Since)) < 5*time.Second
			a.rc.mu.Unlock()
			if !fresh {
				a.rcAlertStep(now, v.DoseRate)
			}
			a.rc.mu.Lock()
			a.rc.ring = append(a.rc.ring, rcSample{now, v.DoseRate, v.CPS})
			if cut := now.Add(-liveWindow); a.rc.ring[0].t.Before(cut) {
				i := 0
				for i < len(a.rc.ring) && a.rc.ring[i].t.Before(cut) {
					i++
				}
				a.rc.ring = append([]rcSample(nil), a.rc.ring[i:]...)
			}
			a.rc.mu.Unlock()
			changed = true
		case radiacode.RawSamples:
			a.rcMeasureSamples(v)
			a.rcSearchAdd(v, time.Now())
		case radiacode.Rare:
			a.rc.mu.Lock()
			a.rc.st.Dose, a.rc.st.DoseSec, a.rc.st.Battery, a.rc.st.TempC, a.rc.st.HasRare = v.Dose, int64(v.Duration), v.Battery, v.TempC, true
			a.rcDoseRareLocked(v.Dose, float64(v.Duration), time.Now())
			a.rc.mu.Unlock()
			a.rcDoseLogAppend(time.Now(), v.Dose, float64(v.Duration))
			changed = true
		case radiacode.Event:
			if v.Offscale() {
				a.rc.mu.Lock()
				a.rcOffscaleSetLocked(v, time.Now())
				a.rc.mu.Unlock()
				changed = true
			}
			a.rc.mu.Lock()
			justConnected := time.Since(time.UnixMilli(a.rc.st.Since)) < 20*time.Second
			a.rc.mu.Unlock()
			// 17 = mensagem interna (vai para o log.txt); 3 logo ao conectar
			// é o próprio app acertando o relógio do aparelho
			if v.ID == 17 || (v.ID == 3 && justConnected) {
				continue
			}
			// "configuração alterada" vem a cada toque no menu do aparelho: anota
			// uma vez por minuto
			if v.ID == 3 {
				a.rc.mu.Lock()
				recent := time.Since(a.rc.cfgLogAt) < time.Minute
				if !recent {
					a.rc.cfgLogAt = time.Now()
				}
				a.rc.mu.Unlock()
				if recent {
					continue
				}
			}
			a.logEvent("RC102: " + radiacode.EventName(v.ID))
		}
	}
	if changed {
		a.emitRc()
	}
}

// ---------- fora da escala ----------

// rcOffscaleSetLocked marca o "fora da escala" que o aparelho avisou. A
// referência é a leitura daquele momento: o aviso vale até a leitura cair
// para menos da metade dela.
func (a *App) rcOffscaleSetLocked(e radiacode.Event, now time.Time) {
	ref := a.rc.st.USvh
	if e.ID == radiacode.EvRateOffscale && e.Rate > ref {
		ref = e.Rate
	}
	if !a.rc.st.Offscale || ref > a.rc.offRef {
		a.rc.offRef = ref
	}
	a.rc.st.Offscale, a.rc.offAt = true, now
}

// rcOffscaleStepLocked desfaz o aviso quando a leitura cai para menos da
// metade da referência (ou, sem referência, 2 min depois do aviso).
func (a *App) rcOffscaleStepLocked(usv float64, now time.Time) {
	if !a.rc.st.Offscale {
		return
	}
	if (a.rc.offRef > 0 && usv < a.rc.offRef/2) || (a.rc.offRef <= 0 && now.Sub(a.rc.offAt) > 2*time.Minute) {
		a.rc.st.Offscale, a.rc.offRef = false, 0
	}
}

// ---------- gravação por minuto ----------

func (a *App) rcAddMinute(t time.Time, cps, usv float64) {
	m := t.Truncate(time.Minute)
	a.rc.mu.Lock()
	cur := a.rc.min
	if !cur.t.IsZero() && !cur.t.Equal(m) {
		a.rc.min = rcMinute{}
		a.rc.mu.Unlock()
		a.rcWriteMinute(cur)
		a.rc.mu.Lock()
	}
	if a.rc.min.t.IsZero() {
		a.rc.min.t = m
	}
	a.rc.min.cps += cps
	a.rc.min.usv += usv
	a.rc.min.n++
	a.rc.mu.Unlock()
}

func (a *App) rcFlushMinute() {
	a.rc.mu.Lock()
	cur := a.rc.min
	a.rc.min = rcMinute{}
	a.rc.mu.Unlock()
	if cur.n > 0 {
		a.rcWriteMinute(cur)
	}
}

func (a *App) rcDir() string { return filepath.Join(a.dataDir, rcDirName) }

func (a *App) rcWriteMinute(m rcMinute) {
	if m.n == 0 || a.dataDir == "" {
		return
	}
	n := float64(m.n)
	// 2.101.5: arquivo travado (Excel, antivírus, OneDrive): o minuto fica na
	// memória e vai junto no próximo que der certo, com um evento
	a.rc.fileM.Lock()
	queue := append(a.rc.pend, m)
	a.rc.fileM.Unlock()
	for i, q := range queue {
		if !a.rcAppend(q) {
			a.rc.fileM.Lock()
			if len(a.rc.pend) == 0 {
				a.rc.fileM.Unlock()
				a.logEvent("Não consegui gravar os minutos do RC102: o arquivo do mês está aberto em outro programa. Eles ficam na memória e são gravados assim que der.")
				a.rc.fileM.Lock()
			}
			a.rc.pend = append([]rcMinute(nil), queue[i:]...)
			if len(a.rc.pend) > rcPendMax {
				a.rc.pend = a.rc.pend[len(a.rc.pend)-rcPendMax:]
			}
			a.rc.fileM.Unlock()
			return
		}
	}
	a.rc.fileM.Lock()
	had := len(a.rc.pend) > 0
	a.rc.pend = nil
	a.rc.fileM.Unlock()
	if had {
		a.logEvent(fmt.Sprintf("Minutos do RC102 que estavam na memória gravados (%d)", len(queue)-1))
	}
	// dose de hoje e último minuto, sem reler o arquivo (fora do fileM: o
	// GetRadiacode tranca rc.mu e depois fileM)
	a.rc.mu.Lock()
	pt := RcPoint{T: m.t, CPS: m.cps / n, USvh: m.usv / n, N: m.n}
	prev := 0.0
	if l := a.rc.today.last; a.rc.today.hasLast && l.T.Equal(m.t) {
		// mesmo minuto de novo (reconectou no meio dele): vale a média dos dois
		pt = mergeRcMinutes([]RcPoint{l, pt})[0]
		prev = l.USvh / 60
	}
	if a.rc.today.loaded && a.rc.today.day == m.t.Format("2006-01-02") {
		a.rc.today.sum += pt.USvh/60 - prev
	}
	a.rc.today.last, a.rc.today.hasLast = pt, true
	a.rc.mu.Unlock()
}

func (a *App) rcAppend(m rcMinute) bool {
	a.rc.fileM.Lock()
	defer a.rc.fileM.Unlock()
	dir := a.rcDir()
	os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, m.t.Format("2006-01")+".csv")
	_, statErr := os.Stat(path)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return false
	}
	defer f.Close()
	if statErr != nil {
		fmt.Fprintln(f, rcHeader)
	} else {
		endLine(f, path)
	}
	n := float64(m.n)
	_, err = fmt.Fprintf(f, "%s,%.3f,%.5f,%d\n", m.t.Format(time.RFC3339), m.cps/n, m.usv/n, m.n)
	return err == nil
}

// rcPendMax: até 3 dias de minutos esperando o arquivo destravar.
const rcPendMax = 3 * 24 * 60

// endLine fecha uma linha cortada no fim do arquivo (queda de energia no meio
// da gravação) antes de anexar: sem isso, a linha nova gruda nela (2.101.5).
func endLine(f *os.File, path string) {
	r, err := os.Open(path)
	if err != nil {
		return
	}
	defer r.Close()
	st, err := r.Stat()
	if err != nil || st.Size() == 0 {
		return
	}
	b := make([]byte, 1)
	if _, err := r.ReadAt(b, st.Size()-1); err == nil && b[0] != '\n' {
		_, _ = f.WriteString("\n")
	}
}

// RcPoint é um minuto gravado do Radiacode.
type RcPoint struct {
	T    time.Time
	CPS  float64
	USvh float64
	N    int
}

// rcRangeDisk lê os minutos gravados entre from e to (readmemo.go).
func (a *App) rcRangeDisk(from, to time.Time) []RcPoint {
	a.rc.fileM.Lock()
	defer a.rc.fileM.Unlock()
	var out []RcPoint
	for m := time.Date(from.Year(), from.Month(), 1, 0, 0, 0, 0, from.Location()); !m.After(to); m = m.AddDate(0, 1, 0) {
		f, err := os.Open(filepath.Join(a.rcDir(), m.Format("2006-01")+".csv"))
		if err != nil {
			continue
		}
		sc := rcScanner(f)
		for sc.Scan() {
			p := strings.Split(sc.Text(), ",")
			if len(p) < 4 {
				continue
			}
			t, err := time.Parse(time.RFC3339, p[0])
			if err != nil || t.Before(from) || !t.Before(to) {
				continue
			}
			cps, _ := strconv.ParseFloat(p[1], 64)
			usv, _ := strconv.ParseFloat(p[2], 64)
			n, _ := strconv.Atoi(p[3])
			if !store.SaneUSvh(cps) || !store.SaneUSvh(usv) {
				continue
			}
			out = append(out, RcPoint{T: t.Local(), CPS: cps, USvh: usv, N: n})
		}
		f.Close()
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].T.Before(out[j].T) })
	return mergeRcMinutes(out)
}

// mergeRcMinutes junta linhas do mesmo minuto (a conexão caiu e voltou no
// meio do minuto: o pedaço de antes e o de depois foram gravados separados),
// com a média pesada pelo número de leituras. Sem isso, o minuto contava duas
// vezes na dose.
func mergeRcMinutes(in []RcPoint) []RcPoint {
	out := in[:0]
	for _, p := range in {
		if n := len(out); n > 0 && out[n-1].T.Equal(p.T) {
			q := &out[n-1]
			w1, w2 := float64(max(q.N, 1)), float64(max(p.N, 1))
			q.CPS = (q.CPS*w1 + p.CPS*w2) / (w1 + w2)
			q.USvh = (q.USvh*w1 + p.USvh*w2) / (w1 + w2)
			q.N = int(w1 + w2)
			continue
		}
		out = append(out, p)
	}
	return out
}

// RcCompare são os minutos em que os dois aparelhos mediram, lado a lado.
type RcCompare struct {
	T       []int64   `json:"t"`   // ms
	GMC     []float64 `json:"gmc"` // µSv/h (calibração do GMC)
	GMCCPM  []float64 `json:"gmcCPM"`
	RC      []float64 `json:"rc"` // µSv/h do RC102
	RCCPS   []float64 `json:"rcCPS"`
	Ratio   float64   `json:"ratio"` // média RC ÷ média GMC (µSv/h)
	RatioE  float64   `json:"ratioErr"`
	Corr    float64   `json:"corr"`    // correlação minuto a minuto
	Minutes int       `json:"minutes"` // minutos com os dois
	RCOnly  int       `json:"rcOnly"`  // minutos só do RC102
	Away    int       `json:"away"`    // 2.101.5: minutos juntos deixados de fora (fora de casa ou medindo)
	// SuggestK é o µSv/h por CPM que faria o GMC bater com o Radiacode na
	// média desses minutos (taxas baixas, sem a curva); CurK é o em uso.
	SuggestK float64 `json:"suggestK"`
	CurK     float64 `json:"curK"`
}

// GetRcCompare junta os últimos minutos do GMC e do Radiacode (intercalibração).
func (a *App) GetRcCompare(minutes int) (RcCompare, error) {
	if minutes <= 0 || minutes > rcCompareMax*7 {
		minutes = 6 * 60
	}
	to := time.Now()
	from := to.Add(-time.Duration(minutes) * time.Minute)
	rcs := a.rcRange(from, to)
	var out RcCompare
	if len(rcs) == 0 || a.store == nil {
		return out, nil
	}
	pts, err := a.store.Range(from, to.Add(time.Minute))
	if err != nil {
		return out, err
	}
	a.mu.Lock()
	tl := a.calTLLocked()
	out.CurK = a.convCalLocked().USv(100) / 100
	a.mu.Unlock()
	gm := map[int64]store.Point{}
	for _, p := range pts {
		gm[p.T.Truncate(time.Minute).Unix()] = p
	}
	// 2.101.5: só os minutos normais em casa (fora de qualquer trecho fora de
	// casa e de medição), como a intercalibração
	a.mu.Lock()
	periods := append([]Period{}, a.periods...)
	a.mu.Unlock()
	measuring := a.measuringChecker()
	away := func(t time.Time) bool {
		ms := t.UnixMilli()
		for _, p := range periods {
			if ms >= p.From && ms < periodEnd(p) {
				return true
			}
		}
		return measuring(t)
	}
	var scpm float64
	var sg, sr, sgg, srr, sgr float64
	for _, r := range rcs {
		gp, ok := gm[r.T.Truncate(time.Minute).Unix()]
		if !ok {
			out.RCOnly++
			continue
		}
		if away(r.T) {
			out.Away++
			continue
		}
		cpm := gp.CPM
		g := tl.USv(gp)
		scpm += cpm
		out.T = append(out.T, r.T.UnixMilli())
		out.GMC = append(out.GMC, g)
		out.GMCCPM = append(out.GMCCPM, cpm)
		out.RC = append(out.RC, r.USvh)
		out.RCCPS = append(out.RCCPS, r.CPS)
		sg += g
		sr += r.USvh
		sgg += g * g
		srr += r.USvh * r.USvh
		sgr += g * r.USvh
	}
	n := float64(len(out.T))
	out.Minutes = len(out.T)
	if n >= 2 && sg > 0 {
		out.Ratio = sr / sg
		if scpm > 0 {
			out.SuggestK = sr / scpm
		}
		// incerteza da razão pelo espalhamento das razões por bloco de 10 min
		out.RatioE = blockRatioErr(out.RC, out.GMC, 10)
		cov := sgr/n - (sg/n)*(sr/n)
		vg, vr := sgg/n-(sg/n)*(sg/n), srr/n-(sr/n)*(sr/n)
		if vg > 0 && vr > 0 {
			out.Corr = cov / math.Sqrt(vg*vr)
		}
	}
	return out, nil
}

func blockRatioErr(rc, gmc []float64, size int) float64 {
	var rs []float64
	for i := 0; i+size <= len(rc); i += size {
		var a, b float64
		for j := i; j < i+size; j++ {
			a += rc[j]
			b += gmc[j]
		}
		if b > 0 {
			rs = append(rs, a/b)
		}
	}
	if len(rs) < 3 {
		return 0
	}
	var m, v float64
	for _, r := range rs {
		m += r
	}
	m /= float64(len(rs))
	for _, r := range rs {
		v += (r - m) * (r - m)
	}
	return math.Sqrt(v/float64(len(rs)-1)) / math.Sqrt(float64(len(rs)))
}

// withRc põe a curva do Radiacode (µSv/h) no gráfico, alinhada aos pontos do
// GMC: nos passos de menos de 1 min usa as leituras ao vivo da última hora,
// e nos outros a média dos minutos gravados.
func (a *App) withRc(c Chart) Chart {
	n := len(c.Times)
	if n == 0 || c.StepMs <= 0 {
		return c
	}
	step := time.Duration(c.StepMs) * time.Millisecond
	from := time.UnixMilli(c.Times[0])
	to := from.Add(time.Duration(n) * step)
	sum, sumC := make([]float64, n), make([]float64, n)
	cnt := make([]int, n)
	// v em µSv/h, cpm em contagens por minuto (o gráfico analítico, 2.29)
	add := func(t time.Time, v, cpm float64) {
		i := int(t.Sub(from) / step)
		if i >= 0 && i < n {
			sum[i] += v
			sumC[i] += cpm
			cnt[i]++
		}
	}
	if step < time.Minute {
		a.rc.mu.Lock()
		ring := append([]rcSample(nil), a.rc.ring...)
		a.rc.mu.Unlock()
		for _, s := range ring {
			add(s.t, s.usv, s.cps*60)
		}
		// onde a memória por segundo não tem leitura (mais antigo que ela, ou
		// um buraco no meio: o RC102 foi com o celular e os minutos chegaram
		// pela nuvem), o valor do minuto em cada ponto. Antes só entrava o
		// que era mais antigo que a memória e o buraco do meio sumia no zoom.
		fine := append([]int(nil), cnt...)
		for _, p := range a.rcRange(from.Truncate(time.Minute), to) {
			for t := p.T; t.Before(p.T.Add(time.Minute)) && t.Before(to); t = t.Add(step) {
				if i := int(t.Sub(from) / step); t.Before(from) || i >= n || fine[i] > 0 {
					continue
				}
				add(t, p.USvh, p.CPS*60)
			}
		}
	} else {
		for _, p := range a.rcRange(from, to) {
			add(p.T, p.USvh, p.CPS*60)
		}
	}
	var tot, totC float64
	k := 0
	rc, rcC := make([]*float64, n), make([]*float64, n)
	for i := range sum {
		if cnt[i] > 0 {
			v, vc := sum[i]/float64(cnt[i]), sumC[i]/float64(cnt[i])
			rc[i], rcC[i] = &v, &vc
			tot += v
			totC += vc
			k++
		}
	}
	if k == 0 {
		return c
	}
	avg, avgC := tot/float64(k), totC/float64(k)
	c.RC, c.RCAvg = rc, &avg
	c.RCCPM, c.RCAvgCPM = rcC, &avgC
	return c
}

// RcSpectrum é o espectro do aparelho para a tela.
type RcSpectrum struct {
	Seconds float64    `json:"seconds"`
	A       [3]float64 `json:"a"`
	Counts  []uint32   `json:"counts"`
	Accum   bool       `json:"accum"`
}

// GetRcSpectrum lê o espectro atual (ou o acumulado) do aparelho.
func (a *App) GetRcSpectrum(accum bool) (RcSpectrum, error) {
	a.rc.mu.Lock()
	dev := a.rc.dev
	a.rc.mu.Unlock()
	if dev == nil {
		return RcSpectrum{}, errors.New("RC102 não conectado")
	}
	var s radiacode.Spectrum
	var err error
	if accum {
		s, err = dev.SpectrumAccum()
	} else {
		s, err = dev.Spectrum()
	}
	if err != nil {
		return RcSpectrum{}, err
	}
	return RcSpectrum{Seconds: s.Duration.Seconds(), A: [3]float64{s.A0, s.A1, s.A2}, Counts: s.Counts, Accum: accum}, nil
}

// ---------- medição de objeto com o Radiacode ----------

// rcMeasureSamples manda as contagens de cada segundo para a medição de
// objeto (quando ela está usando o Radiacode).
func (a *App) rcMeasureSamples(v radiacode.RawSamples) {
	a.mu.Lock()
	active := (a.measure.Phase == "fundo" || a.measure.Phase == "objeto") &&
		(a.measure.Device == "radiacode" || (a.measure.Other != nil && a.measure.Other.Device == "radiacode"))
	a.mu.Unlock()
	acc := &a.rc.macc
	if !active {
		*acc = rcMeasAcc{}
		return
	}
	p := v.Period.Seconds()
	for i, c := range v.CPS {
		acc.counts += c * p
		acc.dose += v.DoseRate[i] * p
		acc.secs += p
		for acc.secs >= 1-1e-6 {
			// um segundo inteiro (se a janela passar de 1 s, divide igual)
			share := 1 / math.Max(acc.secs, 1)
			c1, d1 := acc.counts*share, acc.dose*share
			n := math.Round(c1 + acc.carry)
			acc.carry += c1 - n
			acc.counts -= c1
			acc.dose -= d1
			acc.secs -= 1
			a.rc.mu.Lock()
			cpm := a.rc.st.CPS * 60
			a.rc.mu.Unlock()
			a.feedMeasureDev(measFeed{dev: "radiacode", cpm: cpm, counts: int(n), usv: d1})
		}
	}
}

// rcConnected diz se o Radiacode está conectado.
func (a *App) rcConnected() bool {
	a.rc.mu.Lock()
	defer a.rc.mu.Unlock()
	return a.rc.dev != nil || a.rc.specTest != nil
}

// rcSpectrumNow lê o espectro do aparelho (nil se não deu).
func (a *App) rcSpectrumNow(accum bool) *radiacode.Spectrum {
	a.rc.mu.Lock()
	dev, fake := a.rc.dev, a.rc.specTest
	a.rc.mu.Unlock()
	if fake != nil {
		return fake(accum)
	}
	if dev == nil {
		return nil
	}
	var s radiacode.Spectrum
	var err error
	if accum {
		s, err = dev.SpectrumAccum()
	} else {
		s, err = dev.Spectrum()
	}
	if err != nil {
		a.logf("RC102: espectro para a medição: %v", err)
		return nil
	}
	return &s
}

// rcHomeBackground é o fundo da casa da última hora pelo Radiacode: minutos
// gravados em casa, fora de alertas e de medições (CPM = cps × 60; o µSv/h é
// a média do que o aparelho calculou).
func (a *App) rcHomeBackground() HomeBg {
	now := time.Now()
	pts := a.rcRange(now.Add(-homeBgWindow), now.Add(time.Minute))
	byT := map[int64]RcPoint{}
	sp := make([]store.Point, 0, len(pts))
	inAlert := a.alertChecker()
	for _, p := range pts {
		if p.N < 20 || inAlert(p.T) { // minuto incompleto (conectou/caiu no meio)
			continue
		}
		byT[p.T.Unix()] = p
		sp = append(sp, store.Point{T: p.T, CPM: p.CPS * 60})
	}
	sp = a.rcHomeOnly(sp)
	if len(sp) < homeBgMinMins {
		return HomeBg{Minutes: len(sp), Device: "radiacode",
			Why: fmt.Sprintf("só %d min do RC102 em casa na última hora (precisa de %d)", len(sp), homeBgMinMins)}
	}
	mins := make([]float64, len(sp))
	for i, p := range sp {
		mins[i] = p.CPM
	}
	hb := homeBgFrom(mins, sp[0].T, sp[len(sp)-1].T.Add(time.Minute))
	// µSv/h: média dos mesmos minutos que ficaram (sem os picos)
	lim := stats.Median(mins) + 5*math.Sqrt(math.Max(stats.Median(mins), 1))
	var su, sq float64
	k := 0
	for _, p := range sp {
		if p.CPM <= lim {
			u := byT[p.T.Unix()].USvh
			su += u
			sq += u * u
			k++
		}
	}
	if k > 0 {
		hb.USv = su / float64(k)
		hb.ErrUSv = meanErr(su, sq, k)
	}
	hb.Device = "radiacode"
	return hb
}
