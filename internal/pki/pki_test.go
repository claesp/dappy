package pki

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"math/big"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestManagerIssuesAndStoresCertificate(t *testing.T) {
	issuer := testIssuer(t, 48*time.Hour)
	repository, err := NewFileRepository(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	manager, err := NewManager(issuer, repository)
	if err != nil {
		t.Fatal(err)
	}
	record, err := manager.Issue(t.Context(), Request{
		Name: "Dappy test server", CommonName: "dappy.example.test",
		DNSNames: []string{"dappy.example.test"}, Purpose: PurposeServer,
		KeyAlgorithm: KeyECDSAP256, ValidFor: 24 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	block, _ := pem.Decode(record.CertificatePEM)
	certificate, err := x509.ParseCertificate(block.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if certificate.Subject.CommonName != "dappy.example.test" || certificate.ExtKeyUsage[0] != x509.ExtKeyUsageServerAuth {
		t.Fatalf("issued certificate = %#v", certificate)
	}
	stored, err := repository.Get(t.Context(), record.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.SerialNumber != record.SerialNumber || len(stored.PrivateKeyPEM) == 0 {
		t.Fatalf("stored certificate = %#v", stored)
	}
	keyInfo, err := os.Stat(filepath.Join(repository.directory, record.ID, "private-key.pem"))
	if err != nil {
		t.Fatal(err)
	}
	if keyInfo.Mode().Perm() != 0o600 {
		t.Fatalf("private key permissions = %o, want 600", keyInfo.Mode().Perm())
	}
	if err := repository.Revoke(t.Context(), record.ID, time.Now().UTC()); err != nil {
		t.Fatal(err)
	}
	revoked, err := repository.Get(t.Context(), record.ID)
	if err != nil || revoked.RevokedAt == nil {
		t.Fatalf("revoked certificate = %#v, %v", revoked, err)
	}
}

func TestLocalIssuerRejectsExcessiveValidity(t *testing.T) {
	issuer := testIssuer(t, time.Hour)
	csr, _, err := createCSR(Request{
		Name: "test", CommonName: "test.example", Purpose: PurposeClient,
		KeyAlgorithm: KeyECDSAP256, ValidFor: 2 * time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	_, err = issuer.Sign(t.Context(), SignRequest{CSRPEM: csr, Purpose: PurposeClient, ValidFor: 2 * time.Hour})
	if err == nil {
		t.Fatal("Sign() accepted excessive validity")
	}
}

func TestSignedCertificateMustMatchRequest(t *testing.T) {
	issuer := testIssuer(t, 24*time.Hour)
	firstCSR, _, err := createCSR(Request{
		Name: "first", CommonName: "first.example", Purpose: PurposeClient,
		KeyAlgorithm: KeyECDSAP256, ValidFor: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	secondCSR, _, err := createCSR(Request{
		Name: "second", CommonName: "second.example", Purpose: PurposeClient,
		KeyAlgorithm: KeyECDSAP256, ValidFor: time.Hour,
	})
	if err != nil {
		t.Fatal(err)
	}
	signed, err := issuer.Sign(t.Context(), SignRequest{CSRPEM: secondCSR, Purpose: PurposeClient, ValidFor: time.Hour})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := validateSignedCertificate(firstCSR, signed.CertificatePEM); err == nil {
		t.Fatal("validateSignedCertificate() accepted a certificate for another request")
	}
}

func TestFileRepositoryRejectsInvalidIdentifier(t *testing.T) {
	repository, err := NewFileRepository(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, err = repository.Get(context.Background(), "../private-key")
	if !errors.Is(err, ErrCertificateNotFound) {
		t.Fatalf("Get() error = %v", err)
	}
}

func testIssuer(t *testing.T, maxValidity time.Duration) *LocalIssuer {
	t.Helper()
	privateKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	template := &x509.Certificate{
		SerialNumber: big.NewInt(1), Subject: pkix.Name{CommonName: "Test CA"},
		NotBefore: now.Add(-time.Hour), NotAfter: now.Add(365 * 24 * time.Hour),
		IsCA: true, BasicConstraintsValid: true,
		KeyUsage: x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
	}
	certificateDER, err := x509.CreateCertificate(rand.Reader, template, template, &privateKey.PublicKey, privateKey)
	if err != nil {
		t.Fatal(err)
	}
	privateKeyDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		t.Fatal(err)
	}
	certificatePEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: certificateDER})
	privateKeyPEM := pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateKeyDER})
	issuer, err := NewLocalIssuer(certificatePEM, privateKeyPEM, certificatePEM, maxValidity)
	if err != nil {
		t.Fatal(err)
	}
	return issuer
}
