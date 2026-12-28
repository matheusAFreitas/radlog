package app

import (
	"os"
	"strings"
	"testing"
)

// O motivo do fim do alerta é gravado em português e a tela do celular só
// traduz o que está no i18n.js dela: motivo novo sem tradução ficava em
// português no celular em inglês (3.6.1).
func TestMobileTranslatesEndReasons(t *testing.T) {
	b, err := os.ReadFile("../../android/app/src/main/assets/www/i18n.js")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range []string{endDisconnected, endRcDisconnected, endAppClosed} {
		if !strings.Contains(string(b), `"`+r+`": "`) {
			t.Errorf("i18n.js do celular sem tradução para %q", r)
		}
	}
}
