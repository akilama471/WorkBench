package ssl

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"time"

	"github.com/akilama471/WorkBench/internal/filesystem"
)

// CertPair holds paths to a certificate and its private key.
type CertPair struct {
	CertPath string
	KeyPath  string
}

// Manager generates an offline local Root CA and per-site leaf certificates
// using Go's standard crypto/x509 library.
type Manager struct {
	paths *filesystem.Paths
}

// NewManager creates an SSL certificate manager rooted at paths.
func NewManager(paths *filesystem.Paths) *Manager {
	return &Manager{paths: paths}
}

// CACertPath returns the path to the local Root CA certificate.
func (m *Manager) CACertPath() string {
	return filepath.Join(m.paths.SSLCADir(), "workbench-ca.crt")
}

// CAKeyPath returns the path to the local Root CA private key.
func (m *Manager) CAKeyPath() string {
	return filepath.Join(m.paths.SSLCADir(), "workbench-ca.key")
}

// EnsureCA loads the existing local Root CA or creates a new 10-year ECDSA P-256 CA.
func (m *Manager) EnsureCA() (*x509.Certificate, *ecdsa.PrivateKey, error) {
	caDir := m.paths.SSLCADir()
	if err := os.MkdirAll(caDir, 0o755); err != nil {
		return nil, nil, fmt.Errorf("create CA dir: %w", err)
	}

	certPath := m.CACertPath()
	keyPath := m.CAKeyPath()
	if certPEM, err := os.ReadFile(certPath); err == nil {
		if keyPEM, kErr := os.ReadFile(keyPath); kErr == nil {
			cert, key, parseErr := parseCertAndKey(certPEM, keyPEM)
			if parseErr == nil {
				return cert, key, nil
			}
		}
	}

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, nil, fmt.Errorf("generate CA key: %w", err)
	}

	serial, err := randomSerial()
	if err != nil {
		return nil, nil, err
	}

	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "WorkBench Local Development CA",
			Organization: []string{"WorkBench"},
		},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.AddDate(10, 0, 0),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLen:            0,
		MaxPathLenZero:        true,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		return nil, nil, fmt.Errorf("create CA certificate: %w", err)
	}
	cert, err := x509.ParseCertificate(der)
	if err != nil {
		return nil, nil, err
	}

	if err := writePEM(certPath, "CERTIFICATE", der, 0o644); err != nil {
		return nil, nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return nil, nil, err
	}
	if err := writePEM(keyPath, "EC PRIVATE KEY", keyDER, 0o600); err != nil {
		return nil, nil, err
	}

	return cert, key, nil
}

// EnsureSiteCert ensures a valid leaf certificate exists for domain + aliases,
// signed by the local Root CA.
func (m *Manager) EnsureSiteCert(domain string, aliases []string) (*CertPair, error) {
	caCert, caKey, err := m.EnsureCA()
	if err != nil {
		return nil, err
	}

	sitesDir := m.paths.SSLSitesDir()
	if err := os.MkdirAll(sitesDir, 0o755); err != nil {
		return nil, fmt.Errorf("create SSL sites dir: %w", err)
	}

	certPath := filepath.Join(sitesDir, domain+".crt")
	keyPath := filepath.Join(sitesDir, domain+".key")

	dnsNames := append([]string{domain}, aliases...)
	if existingPEM, err := os.ReadFile(certPath); err == nil {
		if _, kErr := os.Stat(keyPath); kErr == nil {
			if cert, _, parseErr := parseCertAndKey(existingPEM, nil); parseErr == nil {
				if time.Until(cert.NotAfter) > 30*24*time.Hour && sameStrings(cert.DNSNames, dnsNames) {
					return &CertPair{CertPath: certPath, KeyPath: keyPath}, nil
				}
			}
		}
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate site key: %w", err)
	}

	serial, err := randomSerial()
	if err != nil {
		return nil, err
	}

	now := time.Now()
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   domain,
			Organization: []string{"WorkBench"},
		},
		NotBefore:             now.Add(-1 * time.Hour),
		NotAfter:              now.AddDate(0, 0, 825),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
		DNSNames:              dnsNames,
	}

	der, err := x509.CreateCertificate(rand.Reader, tmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return nil, fmt.Errorf("create site certificate: %w", err)
	}

	if err := writePEM(certPath, "CERTIFICATE", der, 0o644); err != nil {
		return nil, err
	}
	keyDER, err := x509.MarshalECPrivateKey(leafKey)
	if err != nil {
		return nil, err
	}
	if err := writePEM(keyPath, "EC PRIVATE KEY", keyDER, 0o600); err != nil {
		return nil, err
	}

	return &CertPair{CertPath: certPath, KeyPath: keyPath}, nil
}

func randomSerial() (*big.Int, error) {
	limit := new(big.Int).Lsh(big.NewInt(1), 128)
	return rand.Int(rand.Reader, limit)
}

func writePEM(path, blockType string, der []byte, perm os.FileMode) error {
	data := pem.EncodeToMemory(&pem.Block{Type: blockType, Bytes: der})
	return os.WriteFile(path, data, perm)
}

func parseCertAndKey(certPEM, keyPEM []byte) (*x509.Certificate, *ecdsa.PrivateKey, error) {
	block, _ := pem.Decode(certPEM)
	if block == nil {
		return nil, nil, fmt.Errorf("invalid certificate PEM")
	}
	cert, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		return nil, nil, err
	}
	if len(keyPEM) == 0 {
		return cert, nil, nil
	}
	kBlock, _ := pem.Decode(keyPEM)
	if kBlock == nil {
		return nil, nil, fmt.Errorf("invalid key PEM")
	}
	key, err := x509.ParseECPrivateKey(kBlock.Bytes)
	if err != nil {
		return nil, nil, err
	}
	return cert, key, nil
}

func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	set := make(map[string]bool, len(a))
	for _, s := range a {
		set[s] = true
	}
	for _, s := range b {
		if !set[s] {
			return false
		}
	}
	return true
}
