package ssl

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"testing"

	"github.com/akilama471/WorkBench/internal/filesystem"
)

func TestEnsureCAAndSiteCert(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(filesystem.NewPaths(dir))

	pair, err := mgr.EnsureSiteCert("myapp.test", []string{"www.myapp.test"})
	if err != nil {
		t.Fatalf("EnsureSiteCert() failed: %v", err)
	}

	caPEM, err := os.ReadFile(mgr.CACertPath())
	if err != nil {
		t.Fatal(err)
	}
	leafPEM, err := os.ReadFile(pair.CertPath)
	if err != nil {
		t.Fatal(err)
	}

	caBlock, _ := pem.Decode(caPEM)
	caCert, err := x509.ParseCertificate(caBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	leafBlock, _ := pem.Decode(leafPEM)
	leafCert, err := x509.ParseCertificate(leafBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}

	roots := x509.NewCertPool()
	roots.AddCert(caCert)
	if _, err := leafCert.Verify(x509.VerifyOptions{
		DNSName: "myapp.test",
		Roots:   roots,
	}); err != nil {
		t.Fatalf("leaf cert failed CA chain verification: %v", err)
	}
}
