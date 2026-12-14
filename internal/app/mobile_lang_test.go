package app

import "testing"

// A tela do celular não tem o tradutor da do PC: em inglês, o motivo de o
// RC102 não conectar e o erro da nuvem já vêm traduzidos do motor. No PC
// continuam em português (a tela traduz).
const (
	cloudFull   = "o Google Drive está cheio: libere espaço na conta Google para a nuvem voltar a subir"
	cloudFullEn = "Google Drive is full: free up space in the Google account so the cloud can upload again"
)

func TestMobileErrLang(t *testing.T) {
	for _, mobile := range []bool{true, false} {
		a := newTestApp(t)
		a.mobile = mobile
		a.settings.Lang = "en"
		a.rc.st.State, a.rc.st.Err = "erro", "Bluetooth: o Bluetooth do celular está desligado"
		a.cloud.mu.Lock()
		a.cloud.f.On, a.cloud.err = true, cloudFull
		a.cloud.mu.Unlock()
		rc, cl := a.GetRadiacode().Err, a.GetCloud().Err
		if mobile && (rc != "Bluetooth: the phone's Bluetooth is off" || cl != cloudFullEn) {
			t.Fatalf("celular: %q / %q", rc, cl)
		}
		if !mobile && (rc != "Bluetooth: o Bluetooth do celular está desligado" || cl != cloudFull) {
			t.Fatalf("PC: %q / %q", rc, cl)
		}
		a.settings.Lang = "pt"
		if mobile && a.GetRadiacode().Err != "Bluetooth: o Bluetooth do celular está desligado" {
			t.Fatal("celular em português")
		}
	}
}
