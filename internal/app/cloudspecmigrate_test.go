package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	rs "radlog/internal/sync"
)

// Passo 3 rumo à 3.0.0: o PC ainda na 2.107 sobe os espectros num pacote por
// mês ("espectros|AAAA-MM"). Um aparelho na 3.0.0 junta esse pacote antigo; o
// PC, ao virar 3.0.0, sobe os dias uma vez, tira o pacote do mês da nuvem e
// depois não sobe mais nada sem mudança.
func TestCloudSpectraMonthToDay(t *testing.T) {
	srv := fakeCloud(t)
	a, _ := testApp(t)
	b, _ := testApp(t)
	dir := a.rcSpecPath("")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	names := []string{"2026-11-18-070000.jsonl.gz", "2026-11-19-070000.jsonl.gz"}
	for _, n := range names {
		var buf bytes.Buffer
		z := gzip.NewWriter(&buf)
		z.Write([]byte(`{"t":1763449200000,"s":60,"a":[0,3,0],"c":[1,2,3]}` + "\n"))
		z.Close()
		if err := os.WriteFile(filepath.Join(dir, n), buf.Bytes(), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	cloudLogin(t, a)
	code, _ := a.NewCloudCode()
	if _, err := a.CloudFinishSetup(code); err != nil {
		t.Fatal(err)
	}
	a.cloudSync()

	// volta A ao jeito da 2.107: tira os pacotes por dia e põe o do mês
	c := &a.cloud
	c.mu.Lock()
	keys, dev, folder := c.keys, c.f.DevID, c.f.Folder
	c.mu.Unlock()
	dayNames := map[string]bool{}
	for _, n := range []string{"espectros|2026-11-18", "espectros|2026-11-19"} {
		dayNames[keys.Name(dev, n)] = true
	}
	srv.Lock()
	gone := 0
	for id, f := range srv.Files {
		if dayNames[f.Name] {
			delete(srv.Files, id)
			gone++
		}
	}
	srv.Unlock()
	if gone != 2 {
		t.Fatalf("pacotes por dia no Drive: %d", gone)
	}
	month := keys.Name(dev, "espectros|2026-11")
	data, err := a.cloudPackData(cloudPack{key: "espectros|2026-11", kind: rs.KindSpectra,
		req: pullReq{Rc: true, cloud: true, noSmall: true, RcFiles: []string{"espectros/" + names[0], "espectros/" + names[1]}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.cloudPut(context.Background(), a.cloudDriveWith(a.cloudToken), folder, keys, map[string]rs.File{}, month, data); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	delete(c.f.Up, "espectros|2026-11-18")
	delete(c.f.Up, "espectros|2026-11-19")
	c.f.Up["espectros|2026-11"] = "antigo"
	c.mu.Unlock()

	// B (3.0.0) junta o pacote do mês do PC antigo
	cloudLogin(t, b)
	if _, err := b.CloudOpen(code); err != nil {
		t.Fatal(err)
	}
	b.cloudSync()
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(b.rcSpecPath(""), n)); err != nil {
			t.Fatalf("B não recebeu %s do pacote do mês: %v", n, err)
		}
	}

	// A vira 3.0.0: sobe os dias uma vez e tira o mês
	calls := len(srv.Calls)
	a.cloudSync()
	if len(srv.Named(month)) != 0 {
		t.Fatal("o pacote do mês ficou na nuvem")
	}
	for n := range dayNames {
		if len(srv.Named(n)) != 1 {
			t.Fatalf("pacote por dia %s: %d", n, len(srv.Named(n)))
		}
	}
	c.mu.Lock()
	_, old := c.f.Up["espectros|2026-11"]
	c.mu.Unlock()
	if old {
		t.Fatal("o mês ficou na lista do que subiu")
	}
	puts := 0
	for _, s := range srv.Calls[calls:] {
		if strings.HasPrefix(s, "PUT") || strings.HasPrefix(s, "POST /upload") {
			puts++
		}
	}
	if puts == 0 {
		t.Fatal("não subiu os dias")
	}
	// e só uma vez
	calls = len(srv.Calls)
	a.cloudSync()
	for _, s := range srv.Calls[calls:] {
		if strings.HasPrefix(s, "PUT") {
			t.Fatalf("subiu de novo sem mudança: %v", srv.Calls[calls:])
		}
	}
	// B continua com os espectros
	b.cloudSync()
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(b.rcSpecPath(""), n)); err != nil {
			t.Fatalf("B perdeu %s: %v", n, err)
		}
	}
}
