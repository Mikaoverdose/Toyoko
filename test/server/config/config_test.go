package config_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"toyoko/internal/server/config"
)

// writeCertificate stands in for whatever renews the user's certificate.
func writeCertificate(t *testing.T, certFile, keyFile string, serial int64) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	template := &x509.Certificate{SerialNumber: big.NewInt(serial), NotAfter: time.Now().Add(time.Hour)}
	cert, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		t.Fatal(err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	for file, block := range map[string]*pem.Block{
		certFile: {Type: "CERTIFICATE", Bytes: cert},
		keyFile:  {Type: "PRIVATE KEY", Bytes: private},
	} {
		if err := os.WriteFile(file, pem.EncodeToMemory(block), 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

func setenv(t *testing.T, certFile, keyFile string) {
	t.Helper()
	t.Setenv("TOYOKO_DATA_DIR", t.TempDir())
	t.Setenv("TOYOKO_TLS_CERT", certFile)
	t.Setenv("TOYOKO_TLS_KEY", keyFile)
}

func TestNoCertificateMeansNoHTTPS(t *testing.T) {
	setenv(t, "", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := cfg.TLS(); got != nil || err != nil {
		t.Fatalf("TLS() = %v, %v; want nil, nil", got, err)
	}
}

// Someone who set up HTTPS halfway must not end up with a server that
// quietly runs without it.
func TestHalfAnHTTPSSetupIsRefused(t *testing.T) {
	for name, files := range map[string][2]string{"no key": {"cert.pem", ""}, "no certificate": {"", "key.pem"}} {
		t.Run(name, func(t *testing.T) {
			setenv(t, files[0], files[1])
			if _, err := config.Load(); err == nil {
				t.Fatal("Load() accepted it")
			}
		})
	}
	t.Run("missing files", func(t *testing.T) {
		dir := t.TempDir()
		setenv(t, filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem"))
		cfg, err := config.Load()
		if err != nil {
			t.Fatal(err)
		}
		if _, err := cfg.TLS(); err == nil {
			t.Fatal("TLS() accepted files that don't exist")
		}
	})
}

// Certificates are renewed every few weeks. If that needed a restart, the UI
// and every agent would be cut off the day the old one expires.
func TestRenewedCertificateNeedsNoRestart(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	writeCertificate(t, certFile, keyFile, 1)
	setenv(t, certFile, keyFile)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := cfg.TLS()
	if err != nil {
		t.Fatal(err)
	}
	for _, serial := range []int64{1, 2} {
		writeCertificate(t, certFile, keyFile, serial)
		cert, err := settings.GetCertificate(nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := cert.Leaf.SerialNumber.Int64(); got != serial {
			t.Errorf("serving certificate %d, want %d", got, serial)
		}
	}
}

// One server listens for both. Go sets HTTP/2 up when the first of them starts,
// and if that was plain HTTP, browsers were offered an HTTP/2 that didn't work.
func TestHTTPSWorksWhenPlainHTTPStartsFirst(t *testing.T) {
	dir := t.TempDir()
	certFile, keyFile := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	writeCertificate(t, certFile, keyFile, 1)
	setenv(t, certFile, keyFile)
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	settings, err := cfg.TLS()
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: http.NotFoundHandler(), TLSConfig: settings}
	defer srv.Close()
	client := &http.Client{Transport: &http.Transport{
		ForceAttemptHTTP2: true,
		TLSClientConfig:   &tls.Config{InsecureSkipVerify: true}, // The certificate is made up.
	}}
	defer client.CloseIdleConnections()
	get := func(url string) *http.Response {
		t.Helper()
		res, err := client.Get(url)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res
	}
	listen := func() net.Listener {
		t.Helper()
		ln, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		return ln
	}

	plain, secure := listen(), listen()
	go srv.Serve(plain)
	get("http://" + plain.Addr().String()) // Now it has certainly started.
	go srv.ServeTLS(secure, "", "")
	if res := get("https://" + secure.Addr().String()); res.ProtoMajor != 2 {
		t.Errorf("got %s, want HTTP/2", res.Proto)
	}
}
