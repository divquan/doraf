package main

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"io"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
)

func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	return listener.Addr().(*net.TCPAddr).Port
}

// cachedCertificate stores a certificate where autocert looks for one it
// already obtained, so the test needs no certificate authority.
func cachedCertificate(t *testing.T, directory, domain string) *x509.CertPool {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		DNSNames:     []string{domain},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(90 * 24 * time.Hour),
	}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	encodedKey, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	var file bytes.Buffer
	_ = pem.Encode(&file, &pem.Block{Type: "EC PRIVATE KEY", Bytes: encodedKey})
	_ = pem.Encode(&file, &pem.Block{Type: "CERTIFICATE", Bytes: certificate})
	if err := os.WriteFile(filepath.Join(directory, domain), file.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	parsed, err := x509.ParseCertificate(certificate)
	if err != nil {
		t.Fatal(err)
	}
	pool := x509.NewCertPool()
	pool.AddCert(parsed)
	return pool
}

func TestServesHTTPSAndStopsCleanly(t *testing.T) {
	const domain = "api.example.com"
	directory := t.TempDir()
	roots := cachedCertificate(t, directory, domain)
	settings := config.Config{
		Port: freePort(t),
		TLS:  config.TLS{Domains: []string{domain}, Port: freePort(t), CacheDir: directory},
	}
	entered, release := make(chan struct{}), make(chan struct{})
	api := http.NewServeMux()
	api.HandleFunc("GET /health/live", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "alive")
	})
	api.HandleFunc("GET /slow", func(w http.ResponseWriter, _ *http.Request) {
		close(entered)
		<-release
		_, _ = io.WriteString(w, "finished")
	})

	ctx, stop := context.WithCancel(t.Context())
	defer stop()
	stopped := make(chan error, 1)
	go func() { stopped <- listen(ctx, settings, slog.New(slog.DiscardHandler), api) }()

	client := &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{RootCAs: roots, ServerName: domain},
		},
	}
	get := func(scheme string, port int, path string) (*http.Response, string, error) {
		request, err := http.NewRequest("GET", scheme+"://127.0.0.1:"+strconv.Itoa(port)+path, nil)
		if err != nil {
			return nil, "", err
		}
		request.Host = domain
		response, err := client.Do(request)
		if err != nil {
			return nil, "", err
		}
		defer response.Body.Close()
		body, err := io.ReadAll(response.Body)
		return response, string(body), err
	}

	var body string
	var err error
	for range 100 {
		if _, body, err = get("http", settings.Port, "/health/live"); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil || body != "alive" {
		t.Fatalf("health check over plain HTTP: %q, %v", body, err)
	}
	if _, body, err = get("https", settings.TLS.Port, "/health/live"); err != nil || body != "alive" {
		t.Errorf("HTTPS: %q, %v", body, err)
	}
	response, _, err := get("http", settings.Port, "/slow")
	if err != nil || response.StatusCode != http.StatusFound ||
		response.Header.Get("Location") != "https://"+domain+"/slow" {
		t.Errorf("plain HTTP did not redirect: %v, %v", response, err)
	}

	slow := make(chan string, 1)
	go func() {
		_, body, err := get("https", settings.TLS.Port, "/slow")
		if err != nil {
			body = err.Error()
		}
		slow <- body
	}()
	<-entered
	stop()
	time.Sleep(50 * time.Millisecond)
	close(release)
	if body := <-slow; body != "finished" {
		t.Errorf("a request in progress was cut off: %s", body)
	}
	if err := <-stopped; err != nil {
		t.Errorf("stop: %v", err)
	}
}
