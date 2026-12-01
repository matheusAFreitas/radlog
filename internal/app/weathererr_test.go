package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
)

func TestWeatherCause(t *testing.T) {
	for _, c := range []struct {
		err  error
		want string
	}{
		{weatherHTTP{503}, "serviço fora do ar (erro 503)"},
		{weatherHTTP{429}, "muitas buscas (erro 429)"},
		{weatherHTTP{400}, "pedido recusado (erro 400)"},
		{&weatherErr{err: &net.DNSError{Err: "no such host", Name: "api.open-meteo.com", IsNotFound: true}}, "sem internet (DNS)"},
		{&weatherErr{err: context.DeadlineExceeded}, "sem resposta"},
		{&weatherErr{Short: "resposta vazia", Long: "x"}, "resposta vazia"},
		{&weatherErr{err: errors.New("qualquer")}, "erro de rede"},
		// como o Windows devolve (Winsock), QA 2.107.4
		{&weatherErr{err: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connectex", wsaECONNREFUSED)}}, "conexão recusada"},
		{&weatherErr{err: &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("wsarecv", wsaECONNRESET)}}, "conexão caiu"},
		{&weatherErr{err: &net.OpError{Op: "read", Net: "tcp", Err: os.NewSyscallError("wsarecv", wsaECONNABORTED)}}, "conexão caiu"},
		{&weatherErr{err: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connectex", wsaENETUNREACH)}}, "sem rede"},
		{&weatherErr{err: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connectex", wsaEHOSTUNREACH)}}, "sem rede"},
		{&weatherErr{err: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connectex", wsaETIMEDOUT)}}, "sem resposta"},
		{&weatherErr{err: &net.OpError{Op: "dial", Net: "tcp", Err: os.NewSyscallError("connect", syscall.ECONNREFUSED)}}, "conexão recusada"},
	} {
		if s, l := weatherCause(c.err); s != c.want || l == "" {
			t.Errorf("%v: %q %q", c.err, s, l)
		}
	}
}

// a falha vai pros Eventos com o motivo, uma vez por motivo, e a volta também
func TestWeatherFailEvents(t *testing.T) {
	code := 503
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if code != 200 {
			http.Error(w, "fora", code)
			return
		}
		fmt.Fprint(w, `{"hourly":{"time":["2026-12-01T10:00"],"precipitation":[0]}}`)
	}))
	defer srv.Close()
	old := forecastURL
	forecastURL = srv.URL + "/v1/forecast"
	defer func() { forecastURL = old }()
	a := newTestApp(t)
	evs := func() []string {
		a.mu.Lock()
		defer a.mu.Unlock()
		var out []string
		for _, e := range a.events {
			if strings.HasPrefix(e.Text, "Clima:") {
				out = append(out, e.Text)
			}
		}
		return out
	}
	_ = a.fetchRain(-15, -47)
	_ = a.fetchRain(-15, -47) // mesmo motivo: não repete
	if e := evs(); len(e) != 1 || !strings.Contains(e[0], "erro 503") || !strings.Contains(e[0], "Tenta de novo às") {
		t.Fatalf("eventos: %q", e)
	}
	if st := a.GetRainStatus(); st.Short != "serviço fora do ar (erro 503)" || !strings.Contains(st.Error, "Open-Meteo") {
		t.Fatalf("status: %+v", st)
	}
	code = 429
	_ = a.fetchRain(-15, -47)
	code = 200
	if err := a.fetchRain(-15, -47); err != nil {
		t.Fatal(err)
	}
	e := evs()
	if len(e) != 3 || !strings.Contains(e[1], "erro 429") || e[2] != "Clima: voltou a buscar a chuva." {
		t.Fatalf("eventos: %q", e)
	}
	if st := a.GetRainStatus(); st.Short != "" || st.Error != "" {
		t.Fatalf("status depois: %+v", st)
	}
}
