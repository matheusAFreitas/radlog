package app

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	wruntime "github.com/wailsapp/wails/v2/pkg/runtime"

	"radlog/internal/core/levels"
	"radlog/internal/gmc"
	"radlog/internal/radiacode"
	"radlog/internal/store"
)

// Settings são as preferências salvas em config.json.
type Settings struct {
	Port string `json:"port"`
	// PortUSB é o USBID do contador na última conexão (B5): a reconexão
	// procura por ele, não pelo número da porta. Só deste PC.
	PortUSB      string `json:"portUsb,omitempty"`
	AutoConnect  bool   `json:"autoConnect"`
	AlarmEnabled bool   `json:"alarmEnabled"`
	AlarmCPM     int    `json:"alarmCPM"` // derivado de AlarmUSv (thresholds.go)
	// limite do alarme em µSv/h (2.29): é o que a pessoa escolhe
	AlarmUSv   float64 `json:"alarmUSv"`
	AlarmSound string  `json:"alarmSound"` // sirene, bipes, mudo
	AlarmRaise bool    `json:"alarmRaise"` // trazer a janela para a frente
	// Aviso de atenção a partir de 50 CPM (faixa do manual), mais leve que o alarme.
	AttentionEnabled bool `json:"attentionEnabled"`
	// Chuva no gráfico (Open-Meteo), pelo local escolhido.
	RainEnabled bool    `json:"rainEnabled"`
	RainLat     float64 `json:"rainLat"`
	RainLon     float64 `json:"rainLon"`
	RainPlace   string  `json:"rainPlace"`
	RainHide    bool    `json:"rainHidePlace"` // não mostrar a cidade na tela
	// níveis do app (levels.go)
	Levels Levels `json:"levels"`
	// ao baixar o histórico, pergunta se trechos novos a partir disto (min)
	// foram fora de casa (periods.go)
	AwayAskMin int `json:"awayAskMin"`
	// fechar a janela deixa o app rodando na bandeja (tray.go)
	TrayOnClose bool `json:"trayOnClose"`
	// ícone da bandeja: false = a leitura em µSv/h (trayicon.go); true = o
	// logo com a bolinha. TrayDevice: "" automático, "gmc" ou "radiacode".
	TrayPlain  bool   `json:"trayPlain"`
	TrayDevice string `json:"trayDevice"`
	// tamanho de tudo (0,9 a 1,5; 0 = 100%) e espaço entre as coisas
	// ("" normal, "compacto", "confortavel"), por PC (uiscale.go)
	UIScale   float64 `json:"uiScale"`
	UIDensity string  `json:"uiDensity"`
	// unidades da tela (unidades.go): taxa "usv" ou "mrh", contagem "cpm"
	// ou "cps" (2.84.0)
	RateUnit  string `json:"rateUnit"`
	CountUnit string `json:"countUnit"`
	// formato da data (datefmt.go): "" dia/mês/ano ou "iso" ano-mês-dia,
	// nos dois idiomas (2.97.0)
	DateFormat string `json:"dateFormat"`
	// pulso da contagem (pulso.js): o anel do mostrador pisca a cada
	// contagem (ligado, a não ser que PulseOff) e a fita dos últimos 10 s
	PulseOff   bool `json:"pulseOff"`
	PulseStrip bool `json:"pulseStrip"`
	// aparelho do "O" do logo: "" igual ao ícone da bandeja, "gmc",
	// "radiacode" ou "nenhum"
	PulseLogo string `json:"pulseLogo"`
	// subida lenta do fundo (bgslow.go): dia em que o GMC-800 mudou de lugar
	BgMoved int64 `json:"bgMoved"`
	// iniciar com o Windows, direto na bandeja
	StartWithWindows bool `json:"startWithWindows"`
	// atualização pelo GitHub (update.go): procura ao abrir e uma vez por dia
	NoUpdateCheck   bool   `json:"noUpdateCheck"`
	SkipVersion     string `json:"skipVersion"`     // "Pular esta versão"
	KeepOldVersions bool   `json:"keepOldVersions"` // não apagar as versões antigas depois de atualizar
	// idioma da interface: "auto" (do sistema), "pt" ou "en"
	Lang string `json:"lang"`
	// Radiacode (radiacode.go): não procurar o aparelho; endereço Bluetooth
	// (Linux) para quando não estiver no USB. Só mudam por SetRadiacode.
	RcOff bool   `json:"rcOff"`
	RcBLE string `json:"rcBLE"`
	// medição de objeto: gerar o PDF sozinho no fim (ligado se false)
	NoMeasureReport bool `json:"noMeasureReport"`
	// celular: nuvem pela rede móvel (dados pagos): "" a cada 15 min, como no
	// Wi-Fi; "hora" de hora em hora; "wifi" só no Wi-Fi (ACE, 19/11)
	CloudCell string `json:"cloudCell"`
	// baixar a memória do GMC-800 sozinho ao conectar (ligado se false; 2.83.0)
	NoAutoHistory bool `json:"noAutoHistory"`
	// pasta dos relatórios em PDF; vazio = Documentos/RadLog/Relatórios
	// (report.go; só muda por ChooseReportDir)
	ReportDir string `json:"reportDir"`
	// relatório em PDF (2.68): "completo" ("") ou "resumo", anotações e o
	// anexo das configurações vigentes (só mudam por ExportReportWith)
	ReportMode  string `json:"reportMode"`
	ReportNotes bool   `json:"reportNotes"`
	ReportNoCfg bool   `json:"reportNoCfg"`
	// uso do app (usage.go, 2.72): contar páginas, abas e botões abertos;
	// desligado por padrão, só muda por SetUsageOn
	UsageOn bool `json:"usageOn"`
	// GQ RadonScan (radonscan.go, 2.105.0): última porta dele e o cômodo
	// onde a pessoa disse que ele está ("sala", "quarto", "outro" ou "")
	RadonPort  string `json:"radonPort,omitempty"`
	RadonPlace string `json:"radonPlace,omitempty"`
	// 2.107.0 (radonrooms.go): cômodos criados ou renomeados pela pessoa e
	// até quando ela já respondeu o "Voltou depois de X sem leitura"
	RadonRooms   []RadonRoom `json:"radonRooms,omitempty"`
	RadonBackAck int64       `json:"radonBackAck,omitempty"`
}

func defaultSettings() Settings {
	return Settings{AutoConnect: true, AlarmEnabled: true, AlarmCPM: levels.WarningCPM, AlarmSound: "sirene", AlarmRaise: true, AttentionEnabled: true, Levels: DefaultLevels(), AwayAskMin: awayAskDefault, TrayOnClose: true}
}

// Reading é a leitura ao vivo mandada para a tela a cada segundo.
type Reading struct {
	Time int64  `json:"time"` // ms desde 1970
	CPM  uint32 `json:"cpm"`  // já com a compensação de tempo morto, se ligada
	CPS  uint32 `json:"cps"`
	// Compensação de tempo morto: o CPM que o contador mandou e quanto a
	// correção somou (%). Zeros quando desligada ou sem efeito.
	RawCPM uint32  `json:"rawCPM,omitempty"`
	DTPct  float64 `json:"dtPct,omitempty"`
	USv    float64 `json:"usv"`
	MRh    float64 `json:"mrh"`   // mrem/h (1 mrem = 10 µSv, exato)
	Level  string  `json:"level"` // seguro, atencao, alarme, perigo
	Alarm  bool    `json:"alarm"`
	// Perigo: passou de 1000 CPM. Vale mesmo com o alarme desligado.
	Danger bool `json:"danger"`
	// Geiger saturado (saturation.go): "limite" ou "queda".
	Saturated bool `json:"saturated"`
	// Sem contagens: CPM em 0 há 2 min ou mais (nocount.go).
	NoCount      bool      `json:"noCount"`
	NoCountSince int64     `json:"noCountSince,omitempty"`
	SatReason    string    `json:"satReason,omitempty"`
	Rise         *RiseInfo `json:"rise,omitempty"` // como subiu até o perigo
	Demo         bool      `json:"demo"`           // valor simulado (modo demo)
	// Atenção: passou de 50 CPM (mesmo que ainda abaixo do alarme).
	Attention bool `json:"attention"`
	// Fundo (mediana dos últimos 30 dias) e quantos desvios de Poisson a
	// leitura está acima dele. Sigma vem nulo enquanto não houver fundo.
	BgCPM float64  `json:"bgCPM"`
	Sigma *float64 `json:"sigma"`
	// 2.101.13 (item 66): o mesmo desvio pela média dos últimos 10 min (não
	// pisca com o acaso de um minuto); nulo com menos de 5 min de leitura
	Sigma10 *float64 `json:"sigma10,omitempty"`
}

// DeviceInfo descreve o contador conectado.
type DeviceInfo struct {
	Port        string          `json:"port"`
	Version     string          `json:"version"`
	Serial      string          `json:"serial"`
	ClockDrift  float64         `json:"clockDrift"` // segundos (contador - PC)
	Calibration gmc.Calibration `json:"calibration"`
	USvPerCPM   float64         `json:"usvPerCPM"`
}

// Status é o estado da conexão.
type Status struct {
	State       string     `json:"state"` // desconectado, conectando, conectado, erro
	Message     string     `json:"message"`
	Device      DeviceInfo `json:"device"`
	Downloading bool       `json:"downloading"`
	DataDir     string     `json:"dataDir"`
	// fator do fundo (µSv/h por CPM) em uso agora, mesmo desconectado
	USvPerCPM float64 `json:"usvPerCPM"`
	CalSource string  `json:"calSource"`
	// minutos na memória esperando para gravar (arquivo do mês preso por
	// outro programa, B2) e o arquivo
	SavePending int    `json:"savePending,omitempty"`
	SaveFile    string `json:"saveFile,omitempty"`
	// DataWarn: a pasta de leituras não abriu nesta sessão (D3)
	DataWarn string `json:"dataWarn,omitempty"`
}

// Event é uma linha do registro de eventos.
type Event struct {
	ID   int64  `json:"id"`
	Time int64  `json:"time"`
	Text string `json:"text"`
	Kind string `json:"kind"` // "evento" (conexão, histórico...) ou "alerta" (radiação)

	// só nos alertas (alerts.go)
	Level  string  `json:"level,omitempty"`  // "atencao" ou "alarme"
	CPM    float64 `json:"cpm,omitempty"`    // valor que disparou
	Peak   float64 `json:"peak,omitempty"`   // maior valor no episódio
	PeakAt int64   `json:"peakAt,omitempty"` // quando foi o pico (ms)
	End    int64   `json:"end,omitempty"`    // fim (ms); 0 = ainda ativo ou não se sabe
	Retro  bool    `json:"retro,omitempty"`  // achado depois, no histórico do contador
	Active bool    `json:"active,omitempty"` // acontecendo agora
	Demo   bool    `json:"demo,omitempty"`
	// aparelho do alerta: "" = GMC (CPM); "radiacode" (CPM e Peak em µSv/h)
	Device string `json:"device,omitempty"`
	// por que terminou sem a leitura voltar ao normal (2.5): "contador
	// desconectado", "Radiacode desconectado", "app fechado"; "" = voltou
	EndReason string `json:"endReason,omitempty"`
	// GMC (2.29): o valor que disparou e o pico em µSv/h, pela calibração
	// que valia na hora (preenchido ao mandar para a tela; não vai pro CSV)
	USv     float64 `json:"usv,omitempty"`
	PeakUSv float64 `json:"peakUSv,omitempty"`
	// µSv/h por CPM na hora do alerta (converte os textos antigos em CPM)
	USvPerCPM float64 `json:"usvPerCPM,omitempty"`
	// alerta marcado como falso positivo (3.6.2): a marca e quando foi feita.
	// Só nos que GetFalsePosAlerts manda para a lista; não vai pro CSV.
	FP   string `json:"fp,omitempty"`
	FPAt int64  `json:"fpAt,omitempty"`
}

const (
	kindEvent = "evento"
	kindAlert = "alerta"
	maxEvents = 5000
)

// Chart são os pontos do gráfico. Valores nulos são buracos sem dados.
type Chart struct {
	From   int64      `json:"from"`
	To     int64      `json:"to"`
	StepMs int64      `json:"stepMs"`
	Times  []int64    `json:"times"`
	Values []*float64 `json:"values"`
	Avg    *float64   `json:"avg"`
	Min    *float64   `json:"min"`
	Max    *float64   `json:"max"`

	// Os mesmos valores em µSv/h, pela calibração atual.
	USv          []*float64 `json:"usv"`
	AvgUSv       *float64   `json:"avgUSv"`
	MinUSv       *float64   `json:"minUSv"`
	MaxUSv       *float64   `json:"maxUSv"`
	AttentionCPM int        `json:"attentionCPM"`
	AttentionUSv float64    `json:"attentionUSv"` // nível de atenção em µSv/h
	// limites dos alarmes, para as linhas do gráfico durante o alarme
	AlarmCPM  int     `json:"alarmCPM"`
	AlarmUSv  float64 `json:"alarmUSv"`
	DangerCPM int     `json:"dangerCPM"`
	DangerUSv float64 `json:"dangerUSv"`
	// picos dos alertas no período (leitura por segundo), para o ponto no
	// gráfico; o "máx" do período já os inclui
	Peaks []ChartPeak `json:"peaks"`
	// trecho antigo com passo menor que 1 min: o detalhe por segundo só
	// existe perto dos alertas (o resto é o valor do minuto)
	FineAlertsOnly bool `json:"fineAlertsOnly"`
	// Radiacode no mesmo período, em µSv/h (nil se não tem dado)
	RC    []*float64 `json:"rc"`
	RCAvg *float64   `json:"rcAvg"`
	// o mesmo Radiacode em CPM (contagens do aparelho), para o gráfico
	// analítico de CPM; tem bem mais contagens que o GMC por µSv/h
	RCCPM    []*float64 `json:"rcCPM"`
	RCAvgCPM *float64   `json:"rcAvgCPM"`
}

// withUSv preenche as séries em µSv/h. Cada valor sai da versão da
// calibração que valia naquele momento (2.2); buildChart já converte minuto
// a minuto e deixa c.USv pronto.
func (a *App) withUSv(c Chart) Chart {
	a.mu.Lock()
	cal := a.convCalLocked()
	tl := a.calTLLocked()
	eff := a.effLocked()
	alarmCPM := eff.AlarmCPM
	lv := eff.Levels.Norm()
	a.mu.Unlock()
	if alarmCPM <= 0 {
		alarmCPM = levels.WarningCPM
	}
	// os limites em µSv/h são os escolhidos (não os do CPM arredondado)
	usvOr := func(v float64, cpm float64) float64 {
		if v > 0 {
			return v
		}
		return cal.USv(cpm)
	}
	c.AlarmCPM, c.AlarmUSv = alarmCPM, usvOr(eff.AlarmUSv, float64(alarmCPM))
	c.DangerCPM, c.DangerUSv = lv.DangerCPM, usvOr(lv.DangerUSv, lv.DangerEnter())
	c.AttentionCPM, c.AttentionUSv = lv.AttentionCPM, usvOr(lv.AttentionUSv, lv.AttnEnter())
	if c.USv == nil {
		c.USv = make([]*float64, len(c.Values))
		var mn, mx *float64
		for i, v := range c.Values {
			if v == nil {
				continue
			}
			u := tl.USvAt(time.UnixMilli(c.Times[i]), *v)
			c.USv[i] = &u
			if mn == nil || u < *mn {
				mn = &u
			}
			if mx == nil || u > *mx {
				mx = &u
			}
		}
		c.MinUSv, c.MaxUSv = mn, mx
	}
	if c.Values != nil {
		var sum float64
		var n int
		for _, u := range c.USv {
			if u != nil {
				sum += *u
				n++
			}
		}
		if n > 0 {
			avg := sum / float64(n)
			c.AvgUSv = &avg
		}
	}
	c.Peaks = a.alertPeaks(time.UnixMilli(c.From), time.UnixMilli(c.To))
	for _, p := range c.Peaks {
		if c.Max != nil && p.CPM > *c.Max {
			v := p.CPM
			c.Max = &v
		}
		if u := tl.USvAt(time.UnixMilli(p.T), p.CPM); c.MaxUSv == nil || u > *c.MaxUSv {
			c.MaxUSv = &u
		}
	}
	return c
}

// Stats são os números dos cartões.
type Stats struct {
	Avg1h        *float64 `json:"avg1h"`
	Min24h       *float64 `json:"min24h"`
	Max24h       *float64 `json:"max24h"`
	Max24hAt     int64    `json:"max24hAt"`
	DoseToday    float64  `json:"doseToday"` // µSv
	MinutesToday int      `json:"minutesToday"`
	BgCPM        float64  `json:"bgCPM"` // fundo (mediana de 30 dias), 0 = ainda sem
}

// DayStat é uma linha da tabela de fundo diário.
type DayStat struct {
	Day     int64   `json:"day"`
	CPM     float64 `json:"cpm"`
	USv     float64 `json:"usv"`
	Minutes int     `json:"minutes"`
}

// ImportResult é o resumo de uma leitura de histórico.
type ImportResult struct {
	Bytes   int `json:"bytes"`
	Records int `json:"records"`
	Added   int `json:"added"`
	Alerts  int `json:"alerts"` // alertas achados nos minutos novos
	// trechos novos (que o app não tinha visto), para perguntar se foram
	// fora de casa
	NewRanges []NewRange `json:"newRanges"`
	File      string     `json:"file"`
	// 2.83.0: primeiro e último minuto novo (ms), se leu até o fim, se foi
	// cancelada, o erro que interrompeu a leitura e quantas perguntas "fora
	// de casa?" foram criadas
	NewFrom  int64  `json:"newFrom"`
	NewTo    int64  `json:"newTo"`
	Complete bool   `json:"complete"`
	Canceled bool   `json:"canceled"`
	Partial  string `json:"partial"`
	Asks     int    `json:"asks"`
}

// App é o que a interface enxerga (os métodos exportados viram funções
// em window.go.main.App).
type App struct {
	ctx     context.Context
	dataDir string
	store   *store.Store

	// reportBusy: um relatório de período por vez (cliques repetidos enquanto
	// gera viravam dezenas de PDFs no mesmo arquivo); reportFileMu escolhe o
	// nome livre e grava sem outro relatório pegar o mesmo nome no meio
	reportBusy   sync.Mutex
	reportFileMu sync.Mutex

	mu       sync.Mutex
	settings Settings
	// o config.json existia mas não deu para ler (startup avisa em Eventos)
	settingsBroken bool
	dev            *gmc.Device
	info           DeviceInfo
	cal            gmc.Calibration
	calHist        calHistData // versões da calibração (2.2)
	rcDevT         rcDevToday  // dose de hoje do RC102 pelo aparelho
	firsts         firstCache  // primeiro dado de cada aparelho
	state          string
	message        string
	stopPoll       chan struct{}
	events         []Event
	evSeq          int64    // último ID de evento
	alerts         alertIDs // alertas reais abertos agora
	rcAlert        rcAlertState

	connMu sync.Mutex // uma conexão por vez
	// 2.101.5: alertas.csv/eventos.csv: a regravação inteira (saveEvents) e o
	// anexo no fim (addEvent) não se cruzam, senão o anexo some na troca
	evFileMu sync.Mutex

	downloading    atomic.Bool
	savePending    int         // minutos esperando para gravar (B2); com a.mu
	saveFile       string      // arquivo deles
	dataWarn       string      // pasta de leituras que não abriu (D3); só muda no startup
	cfgBusy        atomic.Bool // gravando/lendo a configuração do contador
	rcCfgBusy      atomic.Bool // gravando os ajustes do RC102
	cfgBackedUp    bool        // já salvou a cópia da config nesta conexão
	cfgSnapshot    []byte      // "foto" da config para comparar
	cancelDownload chan struct{}
	autoHistAt     time.Time                    // fim do último download automático (autohist.go); com a.mu
	histAskFrom    int64                        // sem pasta de dados: o mesmo que perguntarDesde (autohist.go)
	histDownload   func() (ImportResult, error) // testes: no lugar do downloadHistory
	emitHook       func(name string, data any)  // testes: os eventos para a tela
	mobile         bool                         // app de Android (mobile.go)
	trk            trackState                   // trilha com GPS (track.go, só no celular)
	// celular: a rede de agora é paga (dados móveis), e a nuvem deixou de
	// sincronizar por isso (sincroniza quando o Wi-Fi voltar)
	netMetered   atomic.Bool
	cloudWaitNet atomic.Bool

	// pausa a reconexão automática quando o usuário desconecta na mão
	manualOff bool
	retryStop chan struct{}
	later     laterWrites // gravações fora da trava (P2)
	memo      readMemo    // leitura uma vez só por consulta (P1)
	closing   atomic.Bool // janela fechando (watchdog.go)
	// bandeja (tray.go)
	inTray    atomic.Bool
	quitting  atomic.Bool
	trayReady atomic.Bool
	trayMu    sync.Mutex
	//lint:ignore U1000 usado só no Windows (tray_windows.go)
	tray       trayState // menu, dica e ícone da bandeja
	lang       string    // idioma da interface já resolvido ("pt" ou "en"); a tela informa
	trayGmc    trayDev   // última leitura do GMC-800 para o ícone
	trayDemo   bool
	trayRcDemo *trayDev // RC102 da demonstração (nil fora dela)
	notes      []Note   // anotações no gráfico (notes.go)
	// editar e apagar entre aparelhos (records.go): resumo de cada item na
	// última gravação, mescla em andamento e marcas de apagado
	recHash  map[string]map[string]string
	recMerge bool
	tombs    map[string]int64
	// alertas marcados como falso positivo (falsepos.go), por chave
	fp map[string]*FalsePos
	// uso do app (usage.go): carregado na primeira vez que precisa
	usage       usageData
	usageLoaded bool
	// configurações do último backup importado, esperando a pessoa
	// escolher se quer usar (backupcfg.go)
	bkSettings *Settings

	alarmOn  bool
	attnOn   bool
	dangerOn bool
	sat      satState
	noCount  noCountState
	interf   interferenceDetector
	upd      updater
	inv      invCache   // resumo dos dias gravados, para a nuvem (delta.go)
	cloud    cloudState // nuvem no Google Drive (cloud.go)
	rc       rcState    // RC102 (radiacode.go)
	radon    radonState // GQ RadonScan (radonscan.go)

	live *ring     // última hora de leituras reais por segundo
	demo DemoState // modo demonstração (só na memória)

	sigObjUntil time.Time // item 66: até quando o CPM ainda tem o objeto

	bgCPM float64 // fundo em cache (stats.go)
	bgOK  bool
	bgAt  time.Time

	measure        MeasureState         // medição de objeto (measure.go)
	objTest        map[string]time.Time // "Estou testando um objeto": até quando (objtest.go)
	objSpans       []objSpan            // 2.101.5: os testes de objeto gravados (fora da dose e do fundo)
	objSpansLoaded bool
	rain           *rainCache     // chuva (weather.go)
	rainDays       *rainDaysStore // chuva por dia, para sempre (raindays.go)
	yearMu         sync.Mutex
	yearCache      map[string]yearMonth // resumo por dia de cada mês (yearcal.go)
	tubeMu         sync.Mutex
	tubeCache      *TubeHealth // saúde do tubo, recalculada às 06:00 (tubehealth.go)
	bgSlowCache    *BgSlow     // subida lenta do fundo, junto da saúde do tubo (bgslow.go)
	rainSt         rainState
	radar          *radarStore   // chuva pelo radar (radar.go)
	radarKick      chan struct{} // busca o radar já (lugar novo)
	periods        []Period      // fora de casa (periods.go)
	rcAsks         []RcAwayAsk   // "o RC102 estava fora de casa?" sem resposta (rcaway.go)
	rcAsksLoaded   bool
	measurements   []SavedMeasure   // medições de objeto salvas (measure.go)
	measSamples    []MeasureSample  // segundos da medição em andamento
	measSamples2   []MeasureSample  // os do segundo aparelho (µSv/h)
	minuteObs      map[int64]string // marcas do minuto (saturação, interferência) até ele ser gravado
	cfgMu          sync.Mutex       // histórico de configurações
	devSaveMode    string           // modo de gravação da memória do GMC (lido ao conectar)
	alertWatch     map[int64]bool   // alertas do GMC com segundos sendo gravados
	// saídas programadas (planned.go)
	planned       []PlannedTrip
	plannedLoaded bool
	// Radiacode: espectro no começo da fase atual e o do fundo já medido
	measSpec0  *radiacode.Spectrum
	measSpecBg *MeasureSpectrum
}

// NewApp cria o App.
func NewApp() *App {
	return &App{state: "desconectado", cal: gmc.DefaultCalibration(), live: newRing(), radarKick: make(chan struct{}, 1)}
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	base, err := os.UserConfigDir()
	if err != nil || base == "" {
		base, _ = os.Getwd()
	}
	a.dataDir = filepath.Join(base, appDirName)
	_ = os.MkdirAll(a.dataDir, 0o755)
	a.logStart()

	a.settings = a.loadSettings()
	defer a.cfgRecord("app") // estado inicial (ou o que mudou com o app fechado)
	a.loadLastCal()
	a.loadCalHist()
	a.mu.Lock()
	if a.migrateThrLocked() { // limites antigos em CPM: passam a µSv/h
		a.saveSettingsLocked()
	}
	a.mu.Unlock()
	a.loadRain()
	a.loadPeriods()
	a.loadNotes()
	a.loadMeasurements()
	a.loadRadar()
	a.goLoop("radarLoop", func() { a.radarLoop(nil) })
	a.startTray()
	a.inTray.Store(startedInTray())
	if a.settings.StartWithWindows {
		a.syncAutostart(true) // atualiza o caminho se o .exe mudou (versão nova)
	}
	if startedUpdating() {
		a.logf("aberta pela versão anterior (troca de versão)")
	}
	a.logAutostart()
	a.events = a.loadEvents()
	if _, err := os.Stat(a.alertsPath()); err != nil && len(a.events) > 0 {
		a.saveEvents() // primeira vez na 2.76.2: separa os alertas do eventos.csv
	}
	if a.settingsBroken {
		a.logEvent("Não consegui ler as configurações (arquivo estragado): voltaram ao padrão. Confira os alarmes e a calibração")
	}

	a.store = a.openStore()
	// tarefas de fundo protegidas contra panic (panics.go)
	a.goSafe("scanRetroOnce", a.scanRetroOnce)
	a.goLoop("updateLoop", a.updateLoop)
	a.goSafe("cleanOldVersionsLater", a.cleanOldVersionsLater)
	a.goLoop("alertSecondsLoop", a.alertSecondsLoop)
	a.goLoop("memoryWatch", a.memoryWatch)
	a.goLoop("pendingRetry", a.pendingRetry)
	a.goLoop("cloudLoop", a.cloudLoop)
	a.goLoop("rcLoop", a.rcLoop)
	a.goLoop("radonLoop", a.radonLoop)
	a.goSafe("rcBackfill", func() { a.rcDoseBackfill(); a.rcLogBackfill(); a.rcMemRawBackfill() })

	if a.settings.AutoConnect && a.settings.Port != "" {
		a.goSafe("autoReconnect", func() { a.autoReconnect(0) })
	}
	if runtime.GOOS == "windows" {
		// espera a versão anterior fechar de vez (troca de versão)
		time.AfterFunc(30*time.Second, a.cleanOldWebviews)
	}
}

func (a *App) shutdown(ctx context.Context) {
	a.logf("==== fechando o app")
	a.beforeClose()
	// o total estimado do Radiacode, para a próxima abertura (ex.: atualização)
	// continuar dele em vez de esperar o próximo envio do aparelho
	a.rc.mu.Lock()
	a.rcDoseSaveLiveLocked(time.Now())
	a.rc.mu.Unlock()
	a.stopTray()
	a.mu.Lock()
	if a.retryStop != nil {
		close(a.retryStop)
		a.retryStop = nil
	}
	a.mu.Unlock()
	a.StopDemo()
	a.disconnect("")
	a.radonClose()
	if a.store != nil {
		n, f := a.store.Pending()
		if err := a.store.FlushOrKeep(); err != nil {
			a.logf("fechando com %d minuto(s) sem gravar em %s: %v", n, f, err)
		} else if n > 0 {
			a.logf("fechando: %d minuto(s) sem gravar em %s ficaram guardados para a próxima abertura", n, f)
		}
	}
	a.flushWrites() // config.json e uso.json pendentes (P2)
}

// ---------- configurações e eventos em disco ----------

func (a *App) settingsPath() string { return filepath.Join(a.dataDir, "config.json") }

func (a *App) loadSettings() Settings {
	s := defaultSettings()
	b, err := os.ReadFile(a.settingsPath())
	if err == nil {
		if jerr := json.Unmarshal(b, &s); jerr != nil {
			// arquivo cortado ou estragado: não dá para confiar em campos
			// lidos pela metade. Volta ao padrão, guarda uma cópia do
			// arquivo ruim e avisa (startup), em vez de zerar em silêncio.
			s = defaultSettings()
			bad := a.settingsPath() + ".ilegivel"
			_ = writeFileAtomic(bad, b, 0o644)
			a.logf("configurações: não consegui ler o config.json (%v); voltei ao padrão e guardei o arquivo em %s", jerr, bad)
			a.settingsBroken = true
		}
	}
	if s.AlarmCPM <= 0 {
		s.AlarmCPM = levels.WarningCPM
	}
	if s.AlarmSound == "" {
		s.AlarmSound = "sirene"
	}
	s.Levels = s.Levels.Norm()
	s.AwayAskMin = normAwayAsk(s.AwayAskMin)
	s.UIScale, s.UIDensity = normUIScale(s.UIScale), normUIDensity(s.UIDensity)
	s.RateUnit, s.CountUnit = normRateUnit(s.RateUnit), normCountUnit(s.CountUnit)
	s.DateFormat = normDateFormat(s.DateFormat)
	return s
}

func (a *App) saveSettingsLocked() {
	b, err := json.MarshalIndent(a.settings, "", "  ")
	if err != nil {
		return
	}
	a.writeLater(a.settingsPath(), b, 0o644, "configurações")
}

// openStore abre a pasta de leituras. Se ela não abrir, as leituras desta
// sessão vão para a pasta temporária; se nem essa abrir, ficam só na
// memória (e o aviso de gravação aparece). Nos dois casos fica um aviso
// fixo na tela até fechar o app, em vez de uma linha só em Eventos
// (auditoria 2.76.0, D3).
func (a *App) openStore() *store.Store {
	st, err := store.Open(a.dataDir)
	if err == nil {
		a.recoverTempReadings(st, filepath.Join(os.TempDir(), appDirName))
		return st
	}
	a.logEvent("Erro ao abrir os dados: " + err.Error())
	tmp := filepath.Join(os.TempDir(), appDirName)
	if st, terr := store.Open(tmp); terr == nil {
		a.dataWarn = tmp
		return st
	}
	a.dataWarn = "-"
	return store.Unopened(a.dataDir)
}

// recoverTempReadings traz para a pasta de leituras os minutos que uma
// sessão anterior gravou na pasta temporária (a pasta de leituras não tinha
// aberto), antes que o Windows limpe o temporário (QA 13/11).
func (a *App) recoverTempReadings(st *store.Store, tmp string) {
	if filepath.Clean(tmp) == filepath.Clean(a.dataDir) {
		return
	}
	files, _ := filepath.Glob(filepath.Join(tmp, "leituras", "*.csv"))
	if len(files) == 0 {
		return
	}
	var pts []store.Point
	for _, f := range files {
		p, err := store.ReadFileTolerant(f)
		if err != nil {
			a.logf("pasta temporária: não li %s: %v", f, err)
			return // deixa tudo lá para a próxima tentativa
		}
		pts = append(pts, p...)
	}
	added, err := st.ImportNew(pts)
	if err != nil {
		a.logf("pasta temporária: não consegui juntar as leituras: %v", err)
		return
	}
	for _, f := range files {
		os.Remove(f)
	}
	if len(added) > 0 {
		a.logEvent(fmt.Sprintf("%d minuto(s) gravados na pasta temporária numa sessão anterior voltaram para a pasta de leituras", len(added)))
	}
}

func (a *App) eventsPath() string { return filepath.Join(a.dataDir, "eventos.csv") }

// alertsPath guarda só os alertas, sem limite: eles não somem quando os
// eventos comuns passam de maxEvents (auditoria 2.76.0, B7).
func (a *App) alertsPath() string { return filepath.Join(a.dataDir, "alertas.csv") }

// loadEvents lê alertas.csv e eventos.csv. Até a 2.76.1 os alertas ficavam
// no eventos.csv: se o alertas.csv ainda não existe, eles vêm de lá e a
// próxima gravação separa os dois.
func (a *App) loadEvents() []Event {
	alerts := readEventsFile(a.alertsPath())
	have := make(map[string]bool, len(alerts))
	for _, e := range alerts {
		have[eventKey(e)] = true
	}
	out := alerts
	for _, e := range readEventsFile(a.eventsPath()) {
		if !have[eventKey(e)] {
			out = append(out, e)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	out = trimEvents(out)
	for i := range out {
		a.evSeq++
		out[i].ID = a.evSeq
	}
	return out
}

// trimEvents corta os eventos comuns mais antigos quando passam de
// maxEvents. Alertas ficam todos. list já está em ordem de data.
func trimEvents(list []Event) []Event {
	n := 0
	for _, e := range list {
		if e.Kind != kindAlert {
			n++
		}
	}
	drop := n - maxEvents
	if drop <= 0 {
		return list
	}
	out := list[:0]
	for _, e := range list {
		if e.Kind != kindAlert && drop > 0 {
			drop--
			continue
		}
		out = append(out, e)
	}
	return out
}

func readEventsFile(path string) []Event {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	r := csv.NewReader(f)
	r.FieldsPerRecord = -1
	var out []Event
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			if _, ok := err.(*csv.ParseError); ok {
				continue
			}
			break
		}
		if ev, ok := parseEventRow(rec); ok {
			out = append(out, ev)
		}
	}
	return out
}

// logEvent registra um evento (conexão, histórico, configuração...).
func (a *App) logEvent(text string) { a.logEntry(text, kindEvent, true) }

// logAlert registra um alerta de radiação (atenção ou alarme).
func (a *App) logAlert(text string) {
	level := "atencao"
	if strings.HasPrefix(text, "Alarme") {
		level = "alarme"
	}
	a.addEvent(Event{Time: time.Now().UnixMilli(), Text: text, Kind: kindAlert, Level: level}, true)
}

func (a *App) logEntry(text, kind string, persist bool) {
	if persist {
		a.logf("evento: %s", text)
	}
	a.addEvent(Event{Time: time.Now().UnixMilli(), Text: text, Kind: kind}, persist)
}

func (a *App) emit(name string, data any) {
	if a.emitHook != nil {
		a.emitHook(name, data)
	}
	if a.ctx != nil {
		wruntime.EventsEmit(a.ctx, name, data)
	}
}

// ---------- métodos chamados pela interface ----------

// GetSettings devolve as preferências.
// Os limites em CPM saem já derivados dos µSv/h, pela calibração de agora.
func (a *App) GetSettings() Settings {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.effLocked()
}

// SaveSettings grava as preferências.
func (a *App) SaveSettings(s Settings) Settings { return a.saveSettingsFrom(s, "você") }

// saveSettingsFrom grava e anota no histórico de configurações quem mudou.
func (a *App) saveSettingsFrom(s Settings, source string) Settings {
	if s.AlarmCPM <= 0 {
		s.AlarmCPM = levels.WarningCPM
	}
	switch s.AlarmSound {
	case "sirene", "bipes", "mudo":
	default:
		s.AlarmSound = "sirene"
	}
	s.Levels = s.Levels.Norm()
	s.AwayAskMin = normAwayAsk(s.AwayAskMin)
	s.RateUnit, s.CountUnit = normRateUnit(s.RateUnit), normCountUnit(s.CountUnit)
	s.DateFormat = normDateFormat(s.DateFormat)
	if s.AlarmUSv > 0 {
		s.AlarmUSv = clampThr(s.AlarmUSv, 0.01, 1e4)
	}
	a.mu.Lock()
	s.Port, s.PortUSB = a.settings.Port, a.settings.PortUSB // a porta (e a identificação USB, 2.101.5) é salva ao conectar
	s.ReportDir = a.settings.ReportDir
	s.ReportMode, s.ReportNotes, s.ReportNoCfg = a.settings.ReportMode, a.settings.ReportNotes, a.settings.ReportNoCfg
	s.BgMoved = a.settings.BgMoved                        // só por MarkBgMoved/ClearBgMoved
	s.SkipVersion = a.settings.SkipVersion                // muda só por SkipUpdate
	s.RcOff, s.RcBLE = a.settings.RcOff, a.settings.RcBLE // só por SetRadiacode
	s.UsageOn = a.settings.UsageOn                        // só por SetUsageOn
	old := a.settings
	autostartChanged := old.StartWithWindows != s.StartWithWindows
	if old.RainLat != s.RainLat || old.RainLon != s.RainLon || old.RainEnabled != s.RainEnabled {
		a.rainSt.err = "" // lugar novo (ou religou): tenta já
		a.kickRadarLocked()
	}
	a.settings = s
	a.migrateThrLocked() // limite em branco: sai do CPM pela calibração
	s = a.effLocked()
	a.saveSettingsLocked()
	a.mu.Unlock()
	a.cfgRecord(source)
	if autostartChanged {
		a.syncAutostart(s.StartWithWindows)
		if s.StartWithWindows && startupDisabled() {
			// ligou no app: tira a trava do Gerenciador de Tarefas também
			if err := enableStartup(); err != nil {
				a.logEvent("Não consegui reativar o início no Windows: " + err.Error())
			}
		}
		a.logAutostart()
	}
	a.emitRain()
	a.trayRefresh() // número ou logo, aparelho do ícone
	return s
}

// GetStatus devolve o estado atual.
func (a *App) GetStatus() Status {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.statusLocked()
}

func (a *App) statusLocked() Status {
	return Status{
		State: a.state, Message: a.message, Device: a.info,
		Downloading: a.downloading.Load(), DataDir: a.dataDir,
		USvPerCPM: a.convCalLocked().USv(100) / 100, CalSource: a.calSourceLocked(),
		SavePending: a.savePending, SaveFile: a.saveFile, DataWarn: a.dataWarn,
	}
}

// noteSaveResult acompanha os minutos que não gravaram: um evento quando
// começa e outro quando volta, e o aviso na tela pelo status (B2).
func (a *App) noteSaveResult(err error) {
	if a.store == nil {
		return
	}
	n, file := a.store.Pending()
	a.mu.Lock()
	was := a.savePending
	a.savePending, a.saveFile = n, file
	st := a.statusLocked()
	a.mu.Unlock()
	switch {
	case was == 0 && n > 0:
		a.logf("gravação: %v", err)
		a.logEvent(fmt.Sprintf("Não deu para gravar em %s (aberto em outro programa?). As leituras ficam na memória e são gravadas quando o arquivo liberar.", file))
	case was > 0 && n == 0:
		a.logEvent(fmt.Sprintf("Arquivo liberado: %d minuto(s) que estavam esperando foram gravados.", was))
	}
	if was != n {
		a.emit("status", st)
	}
}

// pendingRetry tenta gravar a cada minuto os minutos que esperam, mesmo sem
// leitura nova (contador desconectado depois de fechar o Excel), para o
// aviso não ficar na tela até reconectar (QA 13/11).
func (a *App) pendingRetry() {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for range t.C {
		if a.closing.Load() {
			return
		}
		if n, _ := a.store.Pending(); n > 0 {
			a.noteSaveResult(a.store.Flush())
		}
	}
}

func (a *App) setState(state, msg string) {
	a.mu.Lock()
	a.state, a.message = state, msg
	st := a.statusLocked()
	a.mu.Unlock()
	a.emit("status", st)
	a.trayGmcConn(state)
}

// GetEvents devolve os eventos mais recentes, do mais novo para o mais velho.
// kind: "evento", "alerta" ou "" para todos.
func (a *App) GetEvents(kind string) []Event {
	a.mu.Lock()
	defer a.mu.Unlock()
	out := []Event{}
	for i := len(a.events) - 1; i >= 0; i-- {
		if e := a.events[i]; kind == "" || e.Kind == kind {
			e.Active = a.isActiveLocked(e.ID)
			a.evUSvLocked(&e)
			out = append(out, e)
		}
	}
	return out
}

// ListPorts lista as portas seriais.
func (a *App) ListPorts() ([]gmc.PortInfo, error) {
	return gmc.ListPorts()
}

// DetectPort procura o contador nas portas USB e devolve a primeira que
// responde como um GMC.
func (a *App) DetectPort() (string, error) {
	ports, err := gmc.ListPorts()
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	connected := a.dev != nil
	current := a.info.Port
	a.mu.Unlock()
	if connected {
		return current, nil
	}
	a.mu.Lock()
	known := a.settings.PortUSB
	a.mu.Unlock()
	for _, p := range detectOrder(withoutPort(ports, a.radonPort()), known) {
		d, err := gmc.Open(p.Name)
		if err != nil {
			continue
		}
		v, err := d.Version()
		d.Close()
		if err == nil && strings.HasPrefix(v, "GMC") {
			return p.Name, nil
		}
	}
	return "", errors.New("nenhum contador GMC encontrado nas portas USB")
}

// detectOrder escolhe as portas que o Detectar testa (B5): a do contador da
// última conexão e as que têm o chip USB dos contadores GQ. Só se não houver
// nenhuma assim testa as outras portas USB (o botão foi apertado de
// propósito); a reconexão automática nunca faz isso.
func detectOrder(ports []gmc.PortInfo, known string) []gmc.PortInfo {
	var first, likely, rest []gmc.PortInfo
	for _, p := range ports {
		switch {
		case !p.IsUSB:
		case known != "" && p.USBID == known:
			first = append(first, p)
		case p.LikelyGMC():
			likely = append(likely, p)
		default:
			rest = append(rest, p)
		}
	}
	if out := append(first, likely...); len(out) > 0 {
		return out
	}
	return rest
}

// withoutPort tira a porta name da lista (name "" = nenhuma).
func withoutPort(ports []gmc.PortInfo, name string) []gmc.PortInfo {
	if name == "" {
		return ports
	}
	out := make([]gmc.PortInfo, 0, len(ports))
	for _, p := range ports {
		if p.Name != name {
			out = append(out, p)
		}
	}
	return out
}

// resolvePort acha a porta do contador para a reconexão (B5). Se o número
// da porta mudou, segue o contador; se outro aparelho está naquele número,
// não abre (ok = false). Sem USBID guardado (versão antiga) fica a porta
// salva.
func resolvePort(ports []gmc.PortInfo, name, usb string) (string, bool) {
	if usb == "" {
		return name, true
	}
	for _, p := range ports {
		if p.USBID == usb && p.Name == name {
			return name, true
		}
	}
	// 2.105.0: o RadonScan tem o mesmo chip; no Linux os dois ficam com o
	// mesmo USBID (o CH340 não tem número de série). Com mais de uma porta
	// assim, não dá para saber qual é o contador: fica na porta salva.
	same := 0
	for _, p := range ports {
		if p.USBID == usb {
			same++
		}
	}
	for _, p := range ports {
		if p.USBID == usb && same == 1 {
			return p.Name, true
		}
	}
	for _, p := range ports {
		if p.Name == name && p.USBID != "" && same <= 1 {
			return "", false // outro aparelho USB pegou o número
		}
	}
	return name, true // não está conectado: o connect diz "não encontrada"
}

// Connect conecta ao contador na porta indicada.
func (a *App) Connect(port string) (DeviceInfo, error) {
	a.mu.Lock()
	a.manualOff = false
	if a.retryStop != nil {
		close(a.retryStop)
		a.retryStop = nil
	}
	a.mu.Unlock()
	info, err := a.connect(port)
	if err != nil {
		a.setState("erro", err.Error())
		return DeviceInfo{}, err
	}
	return info, nil
}

func (a *App) connect(port string) (DeviceInfo, error) {
	a.connMu.Lock()
	defer a.connMu.Unlock()
	a.disconnect("")
	a.setState("conectando", "Conectando em "+port+"…")
	a.logf("conexão: abrindo %s", port)

	// abrir e conversar com prazo: uma porta presa no driver travava a
	// reconexão para sempre
	d, err := withTimeout(8*time.Second, func() (*gmc.Device, error) { return gmc.Open(port) })
	if err != nil {
		a.logf("conexão: não abriu %s: %v", port, err)
		if errors.Is(err, errStuck) {
			a.logPorts("abrir travou")
			return DeviceInfo{}, fmt.Errorf("%s não abriu (a porta parece presa): tire e coloque o cabo USB", port)
		}
		return DeviceInfo{}, err
	}
	ver, err := withTimeout(6*time.Second, d.Version)
	if err != nil {
		a.logf("conexão: %s não respondeu ao GETVER: %v", port, err)
		d.Close()
		if errors.Is(err, errStuck) {
			return DeviceInfo{}, fmt.Errorf("%s abriu mas não respondeu (porta presa): tire e coloque o cabo USB", port)
		}
		return DeviceInfo{}, fmt.Errorf("%s não respondeu como um contador GMC (%v)", port, err)
	}
	if !strings.HasPrefix(ver, "GMC") {
		d.Close()
		return DeviceInfo{}, fmt.Errorf("%s respondeu %q, não parece um contador GMC", port, ver)
	}
	info := DeviceInfo{Port: port, Version: ver}
	info.Serial, _ = withTimeout(6*time.Second, d.Serial)

	cal := gmc.DefaultCalibration()
	saveMode := ""
	if cfg, err := withTimeout(10*time.Second, d.Config); err == nil {
		if c, err := gmc.ParseCalibration800(cfg); err == nil {
			cal = c
		}
		if dec, err := gmc.DecodeConfig800(cfg); err == nil {
			if v, ok := dec.Values["saveMode"]; ok {
				saveMode = gmc.SaveModeName(v)
			}
		}
	}
	info.Calibration = cal
	if len(cal.Points) > 0 {
		info.USvPerCPM = cal.Points[0].USv / cal.Points[0].CPM
	}
	if dt, err := withTimeout(6*time.Second, d.DateTime); err == nil {
		info.ClockDrift = math.Round(time.Until(dt).Seconds())
	}
	// U3: relógio fora por mais de clockFixLimit é acertado ao conectar, para
	// o histórico baixado entrar na hora certa (origem do B1)
	clockFixed := 0.0
	if math.Abs(info.ClockDrift) > clockFixLimit {
		if _, err := withTimeout(6*time.Second, func() (bool, error) { return true, d.SetDateTime(time.Now()) }); err == nil {
			clockFixed = info.ClockDrift
			info.ClockDrift = 0
			if dt, err := withTimeout(6*time.Second, d.DateTime); err == nil {
				info.ClockDrift = math.Round(time.Until(dt).Seconds())
			}
		} else {
			a.logf("conexão: não consegui acertar o relógio do contador: %v", err)
		}
	}

	usbID := ""
	if ports, err := gmc.ListPorts(); err == nil {
		for _, p := range ports {
			if p.Name == port {
				usbID = p.USBID
			}
		}
	}

	stop := make(chan struct{})
	a.mu.Lock()
	a.dev, a.info, a.cal, a.stopPoll = d, info, cal, stop
	if saveMode != "" {
		a.devSaveMode = saveMode
	}
	a.cfgBackedUp = false
	a.settings.Port = port
	a.settings.PortUSB = usbID
	a.saveSettingsLocked()
	a.mu.Unlock()
	a.saveLastCal(cal)
	a.cfgRecord("contador")

	a.setState("conectado", "")
	a.goSafe("plannedOnConnect", func() { a.plannedOnConnect("gmc", time.Now()) }) // voltou de uma saída programada?
	a.autoHistoryOnConnect(d)
	a.logf("conexão: ok, %s em %s, série %s", ver, port, info.Serial)
	a.logEvent(fmt.Sprintf("Contador conectado (%s em %s)", ver, port))
	if clockFixed > 0 {
		a.logEvent(fmt.Sprintf("Relógio do GMC-800 estava %.0f s adiantado: acertei pelo do PC", clockFixed))
	} else if clockFixed < 0 {
		a.logEvent(fmt.Sprintf("Relógio do GMC-800 estava %.0f s atrasado: acertei pelo do PC", -clockFixed))
	}
	go a.poll(d, stop, port)
	return info, nil
}

// Disconnect desconecta e para a reconexão automática.
func (a *App) Disconnect() {
	a.mu.Lock()
	a.manualOff = true
	if a.retryStop != nil {
		close(a.retryStop)
		a.retryStop = nil
	}
	a.mu.Unlock()
	if a.disconnect("") {
		a.logEvent("Contador desconectado")
	}
}

// disconnect fecha a porta. Devolve true se havia algo conectado.
func (a *App) disconnect(errMsg string) bool {
	a.mu.Lock()
	d, stop := a.dev, a.stopPoll
	a.dev, a.stopPoll = nil, nil
	a.alarmOn = false
	a.attnOn = false
	a.dangerOn = false
	a.sat = satState{}
	a.noCount = noCountState{}
	a.mu.Unlock()
	reason := endDisconnected
	if a.closing.Load() {
		reason = endAppClosed
	}
	a.closeAlerts(&a.alerts, time.Now(), false, reason)
	a.trayGmcConn("desconectado")
	if d == nil {
		return false
	}
	a.plannedDisconnected("gmc", time.Now())
	if stop != nil {
		close(stop)
	}
	if err := d.Close(); err != nil {
		a.logf("desconexão: fechar a porta falhou/travou: %v", err)
	} else {
		a.logf("desconexão: porta fechada (%s)", map[bool]string{true: errMsg, false: "normal"}[errMsg != ""])
	}
	if errMsg != "" {
		a.setState("erro", errMsg)
	} else {
		a.setState("desconectado", "")
	}
	return true
}

// autoReconnect tenta conectar na porta salva a cada 10 s até conseguir.
func (a *App) autoReconnect(wait time.Duration) {
	a.mu.Lock()
	if a.retryStop != nil || a.manualOff || a.settings.Port == "" {
		a.mu.Unlock()
		return
	}
	stop := make(chan struct{})
	a.retryStop = stop
	port, usb := a.settings.Port, a.settings.PortUSB
	a.mu.Unlock()

	// logo depois de fechar, o Windows ainda segura a porta por um instante
	// (dava "em uso por outro programa" na primeira tentativa)
	select {
	case <-stop:
		return
	case <-time.After(wait):
	}
	for {
		select {
		case <-stop:
			return
		default:
		}
		if ports, err := gmc.ListPorts(); err == nil {
			ports = withoutPort(ports, a.radonPort()) // a do RadonScan nunca é o contador
			p, ok := resolvePort(ports, port, usb)
			if !ok {
				a.logf("reconexão: %s agora é outro aparelho; esperando o contador", port)
				a.setState("desconectado", fmt.Sprintf("%s agora é outro aparelho: esperando o contador voltar", port))
				select {
				case <-stop:
					return
				case <-time.After(10 * time.Second):
				}
				continue
			}
			if p != port {
				a.logf("reconexão: o contador mudou de %s para %s", port, p)
				port = p
			}
		}
		if _, err := a.connect(port); err == nil {
			a.mu.Lock()
			if a.retryStop == stop {
				a.retryStop = nil
			}
			a.mu.Unlock()
			return
		} else if errors.Is(err, gmc.ErrNotFound) {
			// cabo fora ou contador desligado: é o normal, não é erro
			a.logf("reconexão: %s não encontrada", port)
			a.setState("desconectado", port+" não encontrada")
		} else {
			a.logf("reconexão: falhou: %v", err)
			a.setState("erro", err.Error())
		}
		select {
		case <-stop:
			return
		case <-time.After(10 * time.Second):
		}
	}
}

// ---------- leitura ao vivo ----------

func (a *App) poll(d *gmc.Device, stop chan struct{}, port string) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	fails := 0
	var minute gmcMinute // o minuto que está sendo lido
	lastTick := time.Now()
	began := time.Now()
	reads, errs := 0, 0
	why := ""
	{
		a.mu.Lock()
		l := a.settings.Levels.Norm()
		a.mu.Unlock()
		dt := "tempo morto desligado"
		if l.DeadTimeOn {
			dt = fmt.Sprintf("tempo morto ligado (τ = %.0f µs)", l.DeadTimeUs)
		}
		a.logf("leitura ao vivo: iniciada em %s (GETCPM + GETCPS a cada 1 s, prazo de %.0f s por comando, %s)", port, pollTimeout.Seconds(), dt)
	}
	defer func() {
		if why == "" {
			why = "desconectado pelo app (botão Desconectar ou troca de porta)"
			if a.closing.Load() {
				why = "o app está fechando"
			}
		}
		a.logf("leitura ao vivo: encerrada em %s após %s (%d leituras, %d erros) — motivo: %s",
			port, fmtMinutes(int(time.Since(began).Minutes())), reads, errs, why)
	}()
	// erro interno (panic) no laço: registra, solta a porta e reconecta como
	// numa conexão perdida, em vez de fechar o app (panics.go). Roda antes do
	// defer acima, que registra o motivo.
	defer func() {
		if r := recover(); r != nil {
			a.recovered("poll", r)
			why = fmt.Sprintf("erro interno: %v", r)
			a.goSafe("lostConnection", func() { a.lostConnection(fmt.Errorf("erro interno na leitura ao vivo")) })
		}
	}()

	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
		}
		// o laço roda a cada 1 s; um buraco grande quer dizer PC suspenso
		// (ou o Windows segurou o app)
		if gap := time.Since(lastTick); gap > 5*time.Second {
			a.logf("leitura ao vivo: laço parado por %.0f s (PC suspenso ou travado?)", gap.Seconds())
		}
		lastTick = time.Now()
		if a.downloading.Load() || a.cfgBusy.Load() {
			continue
		}
		t0 := time.Now()
		cpm, err := callTimeout(d.CPM, pollTimeout)
		cmd := "GETCPM"
		var cps uint32
		if err == nil {
			cmd = "GETCPS"
			cps, err = callTimeout(d.CPS, pollTimeout)
		}
		if took := time.Since(t0); took > time.Second && err == nil {
			a.logf("leitura ao vivo: lenta, %d ms", took.Milliseconds())
		}
		if errors.Is(err, errStuck) {
			// travou no driver: não adianta tentar de novo na mesma porta
			a.logf("leitura ao vivo: %s sem resposta em %.0f s (porta travada)", cmd, pollTimeout.Seconds())
			a.logPorts("na hora que travou")
			a.dumpDiag("leitura ao vivo sem resposta em 6 s (" + cmd + ")")
			a.logEvent("O contador parou de responder (a porta travou); reconectando")
			why = fmt.Sprintf("%s sem resposta em %.0f s: porta travada no driver", cmd, pollTimeout.Seconds())
			e := err
			a.goSafe("lostConnection", func() { a.lostConnection(e) })
			return
		}
		if err != nil {
			fails++
			errs++
			hint := ""
			if fails == 1 {
				hint = serialErrHint(err)
			}
			a.logf("leitura ao vivo: erro %d/3 em %s: %v%s", fails, cmd, err, hint)
			if fails >= 3 {
				a.logPorts("depois de 3 erros")
				if gone := !portListed(port); gone {
					a.logf("leitura ao vivo: %s sumiu da lista de portas do Windows: cabo desconectado ou USB caiu", port)
					why = port + " sumiu da lista de portas (cabo ou USB)"
				} else {
					why = fmt.Sprintf("3 erros seguidos em %s (%v), com a porta ainda na lista", cmd, err)
				}
				e := err
				a.goSafe("lostConnection", func() { a.lostConnection(e) })
				return
			}
			continue
		}
		reads++
		if fails > 0 {
			a.logf("leitura ao vivo: voltou a responder depois de %d erro(s)", fails)
		}
		fails = 0
		a.gmcReading(time.Now(), cpm, cps, &minute)
	}
}

// gmcReading trata uma leitura (CPM e CPS do segundo) do GMC-800: grava o
// minuto, passa pelos alertas e manda para a tela. Fica fora do laço para os
// testes darem leituras sem o aparelho.
func (a *App) gmcReading(now time.Time, cpm, cps uint32, minute *gmcMinute) {
	// tempo morto: o CPM e o CPS corrigidos valem para tudo (gravação,
	// alertas, tela); a saturação olha o que o contador mandou (o fim da
	// escala é dele)
	rawCPM, rawCPS := cpm, cps
	a.mu.Lock()
	lvDT := a.settings.Levels.Norm()
	a.mu.Unlock()
	cpm = uint32(math.Round(lvDT.DtCPM(float64(rawCPM))))
	cps = uint32(math.Round(lvDT.DtCPS(float64(rawCPS))))

	// virou o minuto: grava o anterior (média dos CPS, ver gmcMinute)
	if p, ok := minute.add(now, cpm, rawCPM, cps, rawCPS, lvDT); ok {
		a.storeMinute(p.T, p.CPM, p.Raw, p.Lv)
	}

	a.mu.Lock()
	cal := a.convCalLocked()
	rawCal := a.cal      // o que o contador mandou (sem correção): curva dele
	set := a.effLocked() // limites em CPM pela calibração de agora
	attnU, alarmU, dangerU := thrUSvLocked(a, set)
	// medindo um objeto com o GMC: os alertas dele ficam calados (2.81)
	acpm := cpm
	quiet := a.measureQuietLocked("gmc", now)
	if quiet {
		acpm = 0
	}
	// "Estou testando um objeto" (2.89.0) ou medindo com o outro aparelho
	// (2.100.2): só atenção e alarme ficam calados
	lcpm := acpm
	if a.objTestQuietLocked("gmc", now) || a.measureActiveLocked(now) {
		lcpm = 0
	}
	alarm := set.AlarmEnabled && int(lcpm) >= set.AlarmCPM
	was := a.alarmOn
	started := alarm && !a.alarmOn
	if alarm {
		a.alarmOn = true
	} else if float64(lcpm) < float64(set.AlarmCPM)*0.9 || !set.AlarmEnabled {
		a.alarmOn = false
	}
	ended := was && !a.alarmOn
	alarmOn := a.alarmOn && set.AlarmEnabled
	attnWas := a.attnOn
	lv := set.Levels.Norm()
	attnStarted := levels.AttentionStep(&a.attnOn, set.AttentionEnabled, float64(lcpm), lv)
	attnOn := a.attnOn
	satOn, satStarted := a.sat.step(now, rawCal.USv(float64(rawCPM)), rawCal.USv(float64(rawCPS)*60), lv)
	dCPM := float64(acpm)
	if satOn && !quiet {
		dCPM = math.Max(dCPM, lv.DangerEnter()) // saturado: o perigo continua valendo
	}
	dangerStarted, dangerEnded := levels.DangerStep(&a.dangerOn, dCPM, lv)
	dangerOn := a.dangerOn
	if dangerStarted {
		a.sat.rise = a.sat.riseFrom(now, cal.USv(lv.AttnEnter()))
	}
	if !dangerOn {
		a.sat.rise = nil
	}
	satReason, rise := a.sat.reason, a.sat.rise
	if satOn {
		a.markMinuteLocked(now, store.ObsSaturation)
	}
	zeroSince := a.noCount.since
	zeroStarted, zeroEnded := a.noCount.step(now, cpm, satOn)
	noCount, noCountSince := a.noCount.on, a.noCount.since
	a.mu.Unlock()
	if satStarted {
		a.logEvent(satText(satReason, lv))
	}
	if !satOn {
		a.checkInterference(now, float64(rawCPS))
	}
	if zeroStarted {
		a.logEvent("Sem contagens: 0 CPM há 2 min. O tubo pode estar com defeito; confira o contador")
	}
	if zeroEnded {
		a.logEvent(noCountText(zeroSince, now))
	}
	a.stepAlerts(&a.alerts, alertStep{
		Now: now, CPM: float64(acpm), AlarmCPM: set.AlarmCPM, Lv: lv,
		USv: cal.USv(float64(cpm)), AttnUSv: attnU, AlarmUSv: alarmU, DngrUSv: dangerU,
		AttnStarted: attnStarted, AttnEnded: attnWas && !attnOn, AttnOn: attnOn,
		AlarmStarted: started, AlarmEnded: ended, AlarmOn: alarmOn,
		DangerStarted: dangerStarted, DangerEnded: dangerEnded,
	})
	if dangerStarted || started {
		a.realAlarmStopsDemo() // alarme de verdade tira da demonstração
	}
	if dangerStarted {
		a.dangerStarted(float64(cpm), false)
	} else if started {
		a.alarmStarted(float64(cpm), false)
	}
	if dangerEnded && alarmOn {
		// saiu do perigo mas continua no alarme do usuário: só o título
		a.flagWindow("ALARME", float64(cpm), false, false)
	}
	if ended || dangerEnded {
		a.alarmEnded()
	}

	usv := cal.USv(float64(cpm))
	r := Reading{
		Time: now.UnixMilli(), CPM: cpm, CPS: cps,
		USv: usv, MRh: usv / 10, Level: levels.LevelWith(float64(cpm), float64(set.AlarmCPM), lv), Alarm: alarmOn,
		Attention: attnOn, Danger: dangerOn,
		Saturated: satOn, SatReason: satReason, Rise: rise,
		NoCount: noCount,
	}
	if cpm != rawCPM {
		r.RawCPM = rawCPM
		r.DTPct = (float64(cpm)/math.Max(1, float64(rawCPM)) - 1) * 100
	}
	if noCount {
		r.NoCountSince = noCountSince.UnixMilli()
	}
	a.fillSigma(&r)
	trayLvl := ""
	switch {
	case dangerOn:
		trayLvl = "perigo"
	case alarmOn:
		trayLvl = "alarme"
	case attnOn:
		trayLvl = "atencao"
	}
	if !a.isDemo() {
		a.trayTick(usv, trayLvl, noCount, satOn, false) // na demonstração, o ícone mostra a demonstração
	}
	a.mu.Lock()
	// 2.101.13 (item 66): segundos com o GMC-800 num objeto (Medir objeto ou
	// "Estou testando"), mais 60 s (o CPM soma o último minuto), ficam fora
	// do σ de 10 min do Agora
	if a.measureActiveLocked(now) || a.objTestQuietLocked("gmc", now) {
		a.sigObjUntil = now.Add(time.Minute)
	}
	a.live.addObj(now, float64(cpm), now.Before(a.sigObjUntil))
	a.mu.Unlock()
	a.feedMeasure(float64(cpm), cps)
	// na demonstração a tela troca este evento para a "leitura real"
	a.emit("reading", r)
}

func (a *App) lostConnection(err error) {
	a.disconnect("Conexão perdida: " + err.Error())
	a.logEvent("Conexão com o contador perdida")
	a.mu.Lock()
	auto := a.settings.AutoConnect && !a.manualOff
	a.mu.Unlock()
	if auto {
		a.goSafe("autoReconnect", func() { a.autoReconnect(3 * time.Second) })
	}
}

// storeMinute grava o minuto com o CPM bruto, o corrigido, o τ, o estado da
// correção de tempo morto e as marcas do minuto (saturação, interferência).
func (a *App) storeMinute(t time.Time, cpm, raw float64, lv Levels) {
	p := store.Point{T: t, CPM: cpm, Src: store.SrcLive, Has: true, Raw: raw, Corr: cpm, DTOn: lv.DeadTimeOn}
	if lv.DeadTimeOn {
		p.TauUs = lv.DeadTimeUs
	}
	p.Obs = a.takeMinuteObs(t)
	if !store.SaneCPM(cpm) || !store.SaneCPM(raw) {
		a.logf("leitura impossível descartada às %s: cpm=%v bruto=%v", t.Format("15:04"), cpm, raw)
		return
	}
	err := a.store.Add(p)
	a.noteSaveResult(err)
	if err != nil && !errors.Is(err, store.ErrNotSaved) {
		a.logEvent("Erro ao gravar leitura: " + err.Error())
		return
	}
	a.emit("stored", t.UnixMilli())

}

// ---------- relógio ----------

// clockFixLimit é a diferença (em segundos) a partir da qual o relógio do
// GMC-800 é acertado sozinho ao conectar (ACE, 13/11).
const clockFixLimit = 3

// SyncClock acerta o relógio do contador com o do computador.
func (a *App) SyncClock() (float64, error) {
	a.mu.Lock()
	d := a.dev
	a.mu.Unlock()
	if d == nil {
		return 0, errors.New("contador desconectado")
	}
	if err := d.SetDateTime(time.Now()); err != nil {
		return 0, err
	}
	drift := 0.0
	if dt, err := d.DateTime(); err == nil {
		drift = math.Round(time.Until(dt).Seconds())
	}
	a.mu.Lock()
	a.info.ClockDrift = drift
	st := a.statusLocked()
	a.mu.Unlock()
	a.emit("status", st)
	a.logEvent("Relógio do contador sincronizado com o PC")
	return drift, nil
}

// ---------- histórico ----------

// historyKeep é quantas cópias da memória do contador ficam guardadas: cada
// uma tem até 2 MB e o que importa delas já foi para as leituras (ACE 13/11,
// auditoria 2.76.0, D2).
const historyKeep = 5

// pruneHistoryCopies apaga as cópias mais antigas da memória do contador,
// deixando as keep mais novas. O nome tem a data, então a ordem do nome é a
// ordem de data.
func pruneHistoryCopies(dir string, keep int) int {
	files, _ := filepath.Glob(filepath.Join(dir, "historico-*.bin"))
	sort.Strings(files)
	n := 0
	for i := 0; i < len(files)-keep; i++ {
		if os.Remove(files[i]) == nil {
			n++
		}
	}
	return n
}

// DownloadHistory lê a memória do contador, salva uma cópia bruta (.bin) e
// junta as leituras aos dados do app.
func (a *App) DownloadHistory() (ImportResult, error) { return a.downloadHistory() }

func (a *App) downloadHistory() (ImportResult, error) {
	a.mu.Lock()
	d := a.dev
	a.mu.Unlock()
	if d == nil {
		return ImportResult{}, errors.New("contador desconectado")
	}
	if a.cfgBusy.Load() {
		return ImportResult{}, errCfgBusy
	}
	if !a.downloading.CompareAndSwap(false, true) {
		return ImportResult{}, errDownloading
	}
	a.logf("histórico: começou a baixar")
	defer a.logf("histórico: terminou")
	cancel := make(chan struct{})
	a.mu.Lock()
	a.cancelDownload = cancel
	a.mu.Unlock()
	defer func() {
		a.downloading.Store(false)
		a.mu.Lock()
		a.cancelDownload = nil
		st := a.statusLocked()
		a.mu.Unlock()
		a.emit("status", st)
	}()
	a.emit("status", a.GetStatus())

	time.Sleep(1200 * time.Millisecond) // deixa a leitura ao vivo em andamento terminar
	raw, err := d.ReadHistory(cancel, func(n int) {
		a.emit("history-progress", map[string]int{"bytes": n, "max": gmc.FlashSize})
	})
	canceled := false
	select {
	case <-cancel:
		canceled = err != nil
	default:
	}
	if err != nil && len(raw) == 0 {
		if canceled {
			return ImportResult{Canceled: true}, errHistCanceled
		}
		return ImportResult{}, err
	}

	res := ImportResult{Bytes: len(raw), Complete: err == nil, Canceled: canceled}
	if err != nil && !res.Canceled {
		res.Partial = err.Error()
	}
	if len(raw) > 0 {
		dir := filepath.Join(a.dataDir, "historico")
		_ = os.MkdirAll(dir, 0o755)
		res.File = filepath.Join(dir, "historico-"+time.Now().Format("2006-01-02_150405")+".bin")
		if writeFileAtomic(res.File, raw, 0o644) == nil {
			pruneHistoryCopies(dir, historyKeep)
		}
	}

	if err == nil {
		a.saveMemoryInfo(raw) // só quando leu até o fim
	}
	h := gmc.ParseHistory(raw)
	res.Records = len(h.Records)
	a.mu.Lock()
	lvDT := a.settings.Levels.Norm()
	a.mu.Unlock()
	pts := recordsToPoints(h.Records, lvDT)
	// relógio do contador errado: o que cairia no futuro ou antes de 2020 fica
	// fora (no futuro, travava a gravação ao vivo; B1)
	pts, future, old := store.SaneTimes(pts, time.Now())
	if future > 0 || old > 0 {
		a.logEvent(fmt.Sprintf("Histórico do contador: %d registro(s) com hora impossível ficaram de fora (%d no futuro, %d antes de %d). Confira o relógio do GMC-800.", future+old, future, old, store.FirstYear))
	}
	added, ierr := a.store.ImportNew(pts)
	res.Added = len(added)
	res.Alerts = a.retroAlerts(added)
	res.NewRanges = a.newRanges(added)
	for _, p := range added {
		if t := p.T.UnixMilli(); res.NewFrom == 0 || t < res.NewFrom {
			res.NewFrom = t
		}
		if t := p.T.Add(time.Minute).UnixMilli(); t > res.NewTo {
			res.NewTo = t
		}
	}
	if len(raw) > 0 {
		a.recordCounterSync(h, res, err == nil)
		defer func() { a.emit("countersync", a.GetCounterSync()) }()
	}
	res.Asks = a.gmcAwayAsks(added, err == nil)

	msg := fmt.Sprintf("Histórico baixado: %d registros, %d minutos novos", res.Records, res.Added)
	switch res.Alerts {
	case 0:
	case 1:
		msg += ", 1 alerta encontrado"
	default:
		msg += fmt.Sprintf(", %d alertas encontrados", res.Alerts)
	}
	if err != nil {
		msg += " (leitura interrompida: " + err.Error() + ")"
	}
	a.logEvent(msg)
	a.emit("stored", time.Now().UnixMilli())
	if res.Added > 0 {
		a.plannedRefine() // a saída programada pode achar o horário agora
	}
	if ierr != nil {
		return res, ierr
	}
	return res, nil
}

// CancelDownload interrompe a leitura do histórico.
func (a *App) CancelDownload() {
	a.mu.Lock()
	if a.cancelDownload != nil {
		close(a.cancelDownload)
		a.cancelDownload = nil
	}
	a.mu.Unlock()
}

// traced completa o ponto com o bruto, o corrigido, o τ e as marcas.
func traced(p store.Point, raw float64, lv Levels, obs string) store.Point {
	p.Has, p.Raw, p.Corr, p.DTOn, p.Obs = true, raw, p.CPM, lv.DeadTimeOn, obs
	if lv.DeadTimeOn {
		p.TauUs = lv.DeadTimeUs
	}
	return p
}

// recordsToPoints converte os registros do contador em pontos por minuto.
// Gravações por segundo (CPS) viram a soma de cada minuto. Com a
// compensação de tempo morto ligada, cada registro é corrigido antes.
func recordsToPoints(recs []gmc.Record, lv Levels) []store.Point {
	var pts []store.Point
	type acc struct {
		sum, raw float64
		n        int
	}
	perMin := map[int64]*acc{}
	for _, r := range recs {
		switch r.Unit {
		case "CPM":
			c := math.Round(lv.DtCPM(float64(r.Count)))
			pts = append(pts, traced(store.Point{T: r.Time, CPM: c, Src: store.SrcDevice}, float64(r.Count), lv, ""))
		case "CPS":
			m := r.Time.Add(-time.Second).Truncate(time.Minute).Unix()
			x := perMin[m]
			if x == nil {
				x = &acc{}
				perMin[m] = x
			}
			x.sum += lv.DtCPS(float64(r.Count))
			x.raw += float64(r.Count)
			x.n++
		}
	}
	for m, x := range perMin {
		if x.n < 30 { // minuto incompleto demais
			continue
		}
		c := math.Round(x.sum * 60 / float64(x.n))
		pts = append(pts, traced(store.Point{T: time.Unix(m, 0), CPM: c, Src: store.SrcDevice}, math.Round(x.raw*60/float64(x.n)), lv, store.ObsSeconds))
	}
	return pts
}

// ---------- dados para a tela ----------

// GetChart devolve o gráfico do período: "1h", "24h" ou "7d".
func (a *App) GetChart(period string) (Chart, error) {
	now := time.Now()
	var span, step time.Duration
	switch period {
	case "15m":
		span, step = 15*time.Minute, 5*time.Second
	case "30m":
		span, step = 30*time.Minute, 10*time.Second
	case "3h":
		span, step = 3*time.Hour, time.Minute
	case "6h":
		span, step = 6*time.Hour, time.Minute
	case "12h":
		span, step = 12*time.Hour, 2*time.Minute
	case "24h":
		span, step = 24*time.Hour, 5*time.Minute
	case "7d":
		span, step = 7*24*time.Hour, 30*time.Minute
	case "30d": // 2.12: o mesmo período da dose
		span, step = 30*24*time.Hour, 2*time.Hour
	case "1y":
		span, step = 365*24*time.Hour, 24*time.Hour
	default:
		span, step = time.Hour, time.Minute
	}
	to := truncLocal(now, step).Add(step)
	from := to.Add(-span)
	return a.buildChart(from, to, step)
}

// liveWindow é até onde vão as leituras por segundo guardadas na memória.
const liveWindow = time.Hour

// zoomSteps são os passos possíveis no zoom, do mais fino ao mais grosso.
var zoomSteps = []time.Duration{
	5 * time.Second, 10 * time.Second, 15 * time.Second, 30 * time.Second,
	time.Minute, 2 * time.Minute, 5 * time.Minute, 10 * time.Minute, 15 * time.Minute,
	30 * time.Minute, time.Hour, 2 * time.Hour, 6 * time.Hour, 24 * time.Hour,
}

// GetChartRange é o gráfico de um trecho escolhido arrastando no gráfico
// (zoom). Usa o passo mais fino que dá até ~720 pontos: leituras por segundo
// na última hora e por minuto antes disso.
func (a *App) GetChartRange(fromMs, toMs int64) (Chart, error) {
	now := time.Now()
	from, to := time.UnixMilli(fromMs), time.UnixMilli(toMs)
	if to.Before(from) {
		from, to = to, from
	}
	if max := now.Add(time.Minute); to.After(max) {
		to = max
	}
	if to.Sub(from) < 2*time.Minute { // muito estreito: abre 2 min em volta
		mid := from.Add(to.Sub(from) / 2)
		from, to = mid.Add(-time.Minute), mid.Add(time.Minute)
	}
	span := to.Sub(from)
	step := zoomSteps[len(zoomSteps)-1]
	for _, s := range zoomSteps {
		if span/s <= 720 {
			step = s
			break
		}
	}
	if step < time.Minute && from.Before(now.Add(-liveWindow)) && len(a.alertSamples(from, to)) == 0 {
		step = time.Minute // sem leituras por segundo tão antigas
		for span/step > 720 {
			step *= 2
		}
	}
	from = truncLocal(from, step)
	to = ceilTo(to, step)
	c, err := a.buildChart(from, to, step)
	c.FineAlertsOnly = step < time.Minute && from.Before(now.Add(-liveWindow))
	return c, err
}

// buildChart monta o gráfico de [from, to) com o passo dado.
func (a *App) buildChart(from, to time.Time, step time.Duration) (Chart, error) {
	span := to.Sub(from)
	// o minuto gravado às 16:38 vale de 16:38:00 a 16:39:00; se o gráfico
	// começa no meio dele (16:38:20), ele também precisa entrar
	pts, err := a.points(from.Truncate(time.Minute), to)
	if err != nil {
		return Chart{}, err
	}
	if step < time.Minute {
		return a.withRc(a.withUSv(a.shortChart(from, to, step, pts))), nil
	}
	n := int(span / step)
	sums := make([]float64, n)
	usums := make([]float64, n)
	cnt := make([]int, n)
	var all []float64
	a.mu.Lock()
	tl := a.calTLLocked()
	a.mu.Unlock()
	c := Chart{From: from.UnixMilli(), To: to.UnixMilli(), StepMs: step.Milliseconds()}
	for _, p := range pts {
		i := int(p.T.Sub(from) / step)
		if p.T.Before(from) || i >= n {
			continue
		}
		u := tl.USv(p) // pela calibração que valia nesse minuto
		sums[i] += p.CPM
		usums[i] += u
		cnt[i]++
		all = append(all, p.CPM)
		if c.MinUSv == nil || u < *c.MinUSv {
			v := u
			c.MinUSv = &v
		}
		if c.MaxUSv == nil || u > *c.MaxUSv {
			v := u
			c.MaxUSv = &v
		}
	}
	c.USv = make([]*float64, 0, n)
	for i := 0; i < n; i++ {
		c.Times = append(c.Times, from.Add(time.Duration(i)*step).UnixMilli())
		if cnt[i] == 0 {
			c.Values = append(c.Values, nil)
			c.USv = append(c.USv, nil)
			continue
		}
		v := sums[i] / float64(cnt[i])
		u := usums[i] / float64(cnt[i])
		c.Values = append(c.Values, &v)
		c.USv = append(c.USv, &u)
	}
	if len(all) > 0 {
		sum, mn, mx := 0.0, all[0], all[0]
		for _, v := range all {
			sum += v
			mn = math.Min(mn, v)
			mx = math.Max(mx, v)
		}
		avg := sum / float64(len(all))
		c.Avg, c.Min, c.Max = &avg, &mn, &mx
	}
	return a.withRc(a.withUSv(c)), nil
}

// shortChart monta os gráficos de 15 e 30 min com as leituras por segundo.
// Onde não houver leitura por segundo (app aberto há pouco), usa o valor do
// minuto gravado.
func (a *App) shortChart(from, to time.Time, step time.Duration, pts []store.Point) Chart {
	n := int(to.Sub(from) / step)
	sums := make([]float64, n)
	cnt := make([]int, n)
	for _, s := range a.fineSamples(from, to) {
		i := int(s.t.Sub(from) / step)
		if i >= 0 && i < n {
			sums[i] += s.cpm
			cnt[i]++
		}
	}
	byMin := map[int64]float64{}
	for _, p := range pts {
		byMin[p.T.Unix()] = p.CPM
	}
	c := Chart{From: from.UnixMilli(), To: to.UnixMilli(), StepMs: step.Milliseconds()}
	var all []float64
	for i := 0; i < n; i++ {
		t := from.Add(time.Duration(i) * step)
		c.Times = append(c.Times, t.UnixMilli())
		var v float64
		switch {
		case cnt[i] > 0:
			v = sums[i] / float64(cnt[i])
		default:
			m, ok := byMin[t.Truncate(time.Minute).Unix()]
			if !ok {
				c.Values = append(c.Values, nil)
				continue
			}
			v = m
		}
		c.Values = append(c.Values, &v)
		all = append(all, v)
	}
	if len(all) > 0 {
		sum, mn, mx := 0.0, all[0], all[0]
		for _, v := range all {
			sum += v
			mn = math.Min(mn, v)
			mx = math.Max(mx, v)
		}
		avg := sum / float64(len(all))
		c.Avg, c.Min, c.Max = &avg, &mn, &mx
	}
	return c
}

// GetStats devolve média da última hora, mínimo e máximo de 24 h e a dose do dia.
func (a *App) GetStats() (Stats, error) {
	now := time.Now()
	a.mu.Lock()
	tl := a.calTLLocked()
	a.mu.Unlock()
	var s Stats
	pts, err := a.points(now.Add(-24*time.Hour), now.Add(time.Minute))
	if err != nil {
		return s, err
	}
	sum, n := 0.0, 0
	for _, p := range pts {
		if !p.T.Before(now.Add(-time.Hour)) {
			sum += p.CPM
			n++
		}
		if s.Min24h == nil || p.CPM < *s.Min24h {
			v := p.CPM
			s.Min24h = &v
		}
		if s.Max24h == nil || p.CPM > *s.Max24h {
			v := p.CPM
			s.Max24h = &v
			s.Max24hAt = p.T.UnixMilli()
		}
	}
	// o pico de um alerta (leitura por segundo) pode passar do valor do minuto
	for _, p := range a.alertPeaks(now.Add(-24*time.Hour), now.Add(time.Minute)) {
		if s.Max24h == nil || p.CPM > *s.Max24h {
			v := p.CPM
			s.Max24h = &v
			s.Max24hAt = p.T
		}
	}
	if n > 0 {
		v := sum / float64(n)
		s.Avg1h = &v
	}
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	tp, _ := a.points(today, now.Add(time.Minute))
	for _, p := range tp {
		s.DoseToday += tl.USv(p) / 60
	}
	s.MinutesToday = len(tp)
	if bg, ok := a.backgroundCPM(); ok && bg > 0 {
		s.BgCPM = bg
	}
	return s, nil
}

// GetDaily devolve a média de cada um dos últimos dias que têm dados, em
// µSv/h pela calibração de agora (dá para comparar os dias entre si).
func (a *App) GetDaily(days int) ([]DayStat, error) {
	if days <= 0 || days > 60 {
		days = 7
	}
	now := time.Now()
	a.mu.Lock()
	tl := a.calTLLocked()
	a.mu.Unlock()
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	from := today.AddDate(0, 0, -(days - 1))
	pts, err := a.points(from, now.Add(time.Minute))
	if err != nil {
		return nil, err
	}
	pts = a.homeOnly(pts) // fundo diário: só em casa
	type acc struct {
		sum, usv float64
		n        int
	}
	byDay := map[int64]*acc{}
	for _, p := range pts {
		yy, mm, dd := p.T.Date()
		k := time.Date(yy, mm, dd, 0, 0, 0, 0, p.T.Location()).UnixMilli()
		x := byDay[k]
		if x == nil {
			x = &acc{}
			byDay[k] = x
		}
		x.sum += p.CPM
		// com a calibração de agora (2.65.1): com a de cada minuto, a troca de
		// calibração parecia uma queda do fundo na Tendência do fundo
		x.usv += tl.USvAt(now, p.CPM)
		x.n++
	}
	var out []DayStat
	for k, x := range byDay {
		out = append(out, DayStat{Day: k, CPM: x.sum / float64(x.n), USv: x.usv / float64(x.n), Minutes: x.n})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Day > out[j].Day })
	return out, nil
}

// ExportCSV pergunta onde salvar e exporta todas as leituras guardadas.
func (a *App) ExportCSV() (string, error) {
	if a.isDemo() {
		return "", errDemo
	}
	path, err := wruntime.SaveFileDialog(a.ctx, wruntime.SaveDialogOptions{
		Title:           a.T("Exportar leituras"),
		DefaultFilename: a.T("radlog-gmc-leituras-") + time.Now().Format("2006-01-02") + ".csv",
		Filters:         []wruntime.FileFilter{{DisplayName: "CSV", Pattern: "*.csv"}},
	})
	if err != nil || path == "" {
		return "", err
	}
	if !strings.HasSuffix(strings.ToLower(path), ".csv") {
		path += ".csv"
	}
	from, ok := a.store.FirstTime()
	if !ok {
		return "", errors.New("ainda não há leituras guardadas")
	}
	f, err := os.Create(path)
	if err != nil {
		return "", err
	}
	a.mu.Lock()
	tl := a.calTLLocked()
	a.mu.Unlock()
	conv := func(p store.Point) (float64, string) { return tl.USv(p), tl.Tag(p) }
	err = a.store.ExportCSV(f, from, time.Now().Add(time.Minute), conv)
	if err == nil {
		err = f.Sync() // disco cheio ou pendrive tirado aparecem aqui (QA 13/11)
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return "", err
	}
	return path, nil
}

// OpenDataFolder abre a pasta de dados no gerenciador de arquivos.
func (a *App) OpenDataFolder() error {
	return openFolder(a.dataDir)
}

func openFolder(dir string) error {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	return cmd.Start()
}

// ---------- marcas de cada minuto ----------

// markMinuteLocked anota uma marca (saturação, interferência) no minuto de t;
// ela vai para o arquivo quando o minuto for gravado. Chame com a.mu.
func (a *App) markMinuteLocked(t time.Time, obs string) {
	if a.minuteObs == nil {
		a.minuteObs = map[int64]string{}
	}
	k := t.Truncate(time.Minute).Unix()
	cur := a.minuteObs[k]
	for _, x := range strings.Split(cur, "+") {
		if x == obs {
			return
		}
	}
	if cur != "" {
		cur += "+"
	}
	a.minuteObs[k] = cur + obs
}

// takeMinuteObs devolve (e esquece) as marcas do minuto t.
func (a *App) takeMinuteObs(t time.Time) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	k := t.Truncate(time.Minute).Unix()
	v := a.minuteObs[k]
	for m := range a.minuteObs {
		if m <= k {
			delete(a.minuteObs, m)
		}
	}
	return v
}
