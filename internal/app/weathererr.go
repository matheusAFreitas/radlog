package app

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"net"
	"syscall"
	"time"
)

// weatherErr é a falha do serviço de clima com o motivo em palavras: Short
// vai na barra ("chuva: sem internet (DNS)"), Long na dica e nos Eventos.
// Error() mantém o texto de antes, que a busca de cidade mostra.
type weatherErr struct {
	Short, Long string
	err         error
}

func (e *weatherErr) Error() string {
	if e.err == nil {
		return e.Long
	}
	return fmt.Sprintf("sem acesso ao serviço de clima: %v", e.err)
}

func (e *weatherErr) Unwrap() error { return e.err }

// weatherHTTP é a resposta com código diferente de 200.
type weatherHTTP struct{ code int }

func (e weatherHTTP) Error() string { return fmt.Sprintf("serviço de clima respondeu %d", e.code) }

// códigos do Winsock: no Windows o net devolve estes, e não o
// syscall.ECONNREFUSED & cia., que lá são valores inventados (o próprio
// net/error_windows.go compara com syscall.WSAECONNRESET). No Linux nenhum
// erro tem esses números.
const (
	wsaENETUNREACH  syscall.Errno = 10051
	wsaECONNABORTED syscall.Errno = 10053
	wsaECONNRESET   syscall.Errno = 10054
	wsaETIMEDOUT    syscall.Errno = 10060
	wsaECONNREFUSED syscall.Errno = 10061
	wsaEHOSTUNREACH syscall.Errno = 10065
)

// sockIs diz se o erro do sistema dentro de err é um desses códigos.
func sockIs(err error, codes ...syscall.Errno) bool {
	var e syscall.Errno
	if !errors.As(err, &e) {
		return false
	}
	for _, c := range codes {
		if e == c {
			return true
		}
	}
	return false
}

// weatherWait é quanto a busca espera: o menor entre o prazo do pedido e o
// do cliente (o httpClient desiste em 15 s, antes dos 20 s do pedido)
func weatherWait() time.Duration {
	if c := httpClient.Timeout; c > 0 && c < weatherTimeout {
		return c
	}
	return weatherTimeout
}

// weatherCause põe em palavras por que a busca falhou (2.107.4: o ACE via só
// "sem acesso ao serviço de clima" e não sabia o que era)
func weatherCause(err error) (short, long string) {
	var we *weatherErr
	if errors.As(err, &we) && we.Short != "" {
		return we.Short, we.Long
	}
	var h weatherHTTP
	var dns *net.DNSError
	var cv *tls.CertificateVerificationError
	var ua x509.UnknownAuthorityError
	var ne net.Error
	switch {
	case errors.As(err, &h) && h.code == 429:
		return "muitas buscas (erro 429)", "o serviço de clima pediu pra esperar: muitas buscas em pouco tempo (erro 429)"
	case errors.As(err, &h) && h.code >= 500:
		return fmt.Sprintf("serviço fora do ar (erro %d)", h.code), fmt.Sprintf("o serviço de clima (Open-Meteo) está com problema do lado dele (erro %d)", h.code)
	case errors.As(err, &h):
		return fmt.Sprintf("pedido recusado (erro %d)", h.code), fmt.Sprintf("o serviço de clima recusou o pedido (erro %d)", h.code)
	case errors.As(err, &dns):
		return "sem internet (DNS)", "não achei o endereço do serviço de clima (DNS): o PC está sem internet ou o DNS da rede não respondeu"
	case errors.As(err, &cv), errors.As(err, &ua):
		return "certificado não confere", "o certificado do serviço de clima não confere: um antivírus, proxy ou a data do PC errada podem estar no meio"
	case errors.Is(err, context.DeadlineExceeded), errors.As(err, &ne) && ne.Timeout(), sockIs(err, wsaETIMEDOUT):
		return "sem resposta", fmt.Sprintf("o serviço de clima não respondeu em %d s", int(weatherWait()/time.Second))
	case sockIs(err, syscall.ECONNREFUSED, wsaECONNREFUSED):
		return "conexão recusada", "a conexão com o serviço de clima foi recusada (firewall ou rede bloqueando?)"
	case sockIs(err, syscall.ECONNRESET, syscall.ECONNABORTED, wsaECONNRESET, wsaECONNABORTED):
		return "conexão caiu", "a conexão com o serviço de clima caiu no meio"
	case sockIs(err, syscall.ENETUNREACH, syscall.EHOSTUNREACH, wsaENETUNREACH, wsaEHOSTUNREACH):
		return "sem rede", "o PC não tem caminho até o serviço de clima (rede desligada?)"
	}
	return "erro de rede", "não consegui falar com o serviço de clima"
}

// weatherDetail é o texto técnico do erro (vai junto nos Eventos)
func weatherDetail(err error) string {
	var we *weatherErr
	if !errors.As(err, &we) || we.err == nil {
		return "" // código HTTP ou motivo do app: o texto longo já diz tudo
	}
	return noURL(we.err).Error()
}
