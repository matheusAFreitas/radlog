package app

import (
	"sync"
	"time"
)

// ---------- sincronizar logo quando os dados do RC102 importam ----------
//
// O espectrograma do celular fica num arquivo aberto até 3 h (rcSpecRotate),
// e só arquivo fechado vai para a nuvem; no 4G a nuvem roda de hora em hora.
// Nos momentos em que o outro aparelho vai precisar desses dados, o app
// fecha o arquivo e sincroniza na hora, sem esperar (01/12, pedido do ACE):
//   - no fim de um alarme do RC102 (1 min depois, para levar o minuto
//     seguinte);
//   - no celular, ao soltar ou pegar o RC102;
//   - no PC, quando o RC102 desconecta.

// rcAlarmSyncAfter: quanto esperar depois do fim do alarme (o minuto
// seguinte e a linha do espectro dele).
const rcAlarmSyncAfter = 70 * time.Second

// rcSyncSoon fecha o arquivo do espectrograma (o próximo minuto abre outro)
// e sincroniza já, também no 4G.
func (a *App) rcSyncSoon() {
	if a.dataDir == "" || a.isDemo() {
		return
	}
	a.rcSpecClose()
	a.cloud.mu.Lock()
	a.cloudLoadLocked()
	on := a.cloud.f.On
	a.cloud.mu.Unlock()
	if on {
		a.cloudKick()
	}
}

var rcAlarmSync struct {
	sync.Mutex
	t *time.Timer
}

// rcAlarmSyncLater sincroniza rcAlarmSyncAfter depois do fim do alarme. Se
// outro alarme começar nesse meio-tempo, o fim dele é que conta.
func (a *App) rcAlarmSyncLater() {
	rcAlarmSync.Lock()
	defer rcAlarmSync.Unlock()
	if rcAlarmSync.t != nil {
		rcAlarmSync.t.Stop()
	}
	rcAlarmSync.t = time.AfterFunc(rcAlarmSyncAfter, func() {
		a.mu.Lock()
		on := a.rcAlert.alarmOn || a.rcAlert.dangOn
		a.mu.Unlock()
		if !on && !a.closing.Load() {
			a.rcSyncSoon()
		}
	})
}
