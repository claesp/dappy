// Package pki creates certificate requests and coordinates certificate issuance.
package pki

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/url"
	"slices"
	"strings"
	"time"
)

type Purpose string

const (
	PurposeServer Purpose = "server"
	PurposeClient Purpose = "client"
	PurposeDevice Purpose = "device"
)

type KeyAlgorithm string

const (
	KeyECDSAP256 KeyAlgorithm = "ecdsa-p256"
	KeyRSA3072   KeyAlgorithm = "rsa-3072"
)

type Request struct {
	Name         string
	CommonName   string
	DNSNames     []string
	IPAddresses  []net.IP
	URIs         []*url.URL
	Purpose      Purpose
	KeyAlgorithm KeyAlgorithm
	ValidFor     time.Duration
}

type SignRequest struct {
	CSRPEM   []byte
	Purpose  Purpose
	ValidFor time.Duration
}

type SignedCertificate struct {
	CertificatePEM []byte
	ChainPEM       []byte
}

type Record struct {
	ID               string
	Name             string
	Purpose          Purpose
	CertificatePEM   []byte
	CertificateChain []byte
	PrivateKeyPEM    []byte
	SerialNumber     string
	NotBefore        time.Time
	NotAfter         time.Time
	CreatedAt        time.Time
	RevokedAt        *time.Time
	RenewalOf        string
}

type Issuer interface {
	Sign(context.Context, SignRequest) (SignedCertificate, error)
}

type Repository interface {
	Save(context.Context, Record) error
	Get(context.Context, string) (Record, error)
	List(context.Context) ([]Record, error)
	Revoke(context.Context, string, time.Time) error
}

type Manager struct {
	issuer     Issuer
	repository Repository
	now        func() time.Time
}

func NewManager(issuer Issuer, repository Repository) (*Manager, error) {
	if issuer == nil || repository == nil {
		return nil, errors.New("certificate issuer and repository are required")
	}
	return &Manager{issuer: issuer, repository: repository, now: time.Now}, nil
}

func (m *Manager) Issue(ctx context.Context, request Request) (Record, error) {
	if err := validateRequest(request); err != nil {
		return Record{}, err
	}
	csrPEM, keyPEM, err := createCSR(request)
	if err != nil {
		return Record{}, fmt.Errorf("create certificate request: %w", err)
	}
	signed, err := m.issuer.Sign(ctx, SignRequest{CSRPEM: csrPEM, Purpose: request.Purpose, ValidFor: request.ValidFor})
	if err != nil {
		return Record{}, fmt.Errorf("sign certificate request: %w", err)
	}
	certificate, err := validateSignedCertificate(csrPEM, signed.CertificatePEM)
	if err != nil {
		return Record{}, fmt.Errorf("verify signed certificate: %w", err)
	}
	id, err := randomID()
	if err != nil {
		return Record{}, fmt.Errorf("create certificate identifier: %w", err)
	}
	record := Record{
		ID: id, Name: request.Name, Purpose: request.Purpose,
		CertificatePEM: signed.CertificatePEM, CertificateChain: signed.ChainPEM,
		PrivateKeyPEM: keyPEM, SerialNumber: certificate.SerialNumber.Text(16),
		NotBefore: certificate.NotBefore, NotAfter: certificate.NotAfter, CreatedAt: m.now().UTC(),
	}
	if err := m.repository.Save(ctx, record); err != nil {
		return Record{}, fmt.Errorf("store certificate: %w", err)
	}
	return record, nil
}

func validateSignedCertificate(csrPEM, certificatePEM []byte) (*x509.Certificate, error) {
	csrBlock, _ := pem.Decode(csrPEM)
	certificateBlock, _ := pem.Decode(certificatePEM)
	if csrBlock == nil || certificateBlock == nil || certificateBlock.Type != "CERTIFICATE" {
		return nil, errors.New("issuer returned invalid certificate PEM")
	}
	csr, err := x509.ParseCertificateRequest(csrBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse original certificate request: %w", err)
	}
	certificate, err := x509.ParseCertificate(certificateBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse returned certificate: %w", err)
	}
	publicKey, ok := certificate.PublicKey.(interface{ Equal(crypto.PublicKey) bool })
	if !ok || !publicKey.Equal(csr.PublicKey) {
		return nil, errors.New("returned certificate does not match the private key")
	}
	if !slices.Equal(certificate.RawSubject, csr.RawSubject) ||
		!slices.Equal(certificate.DNSNames, csr.DNSNames) ||
		!equalIPs(certificate.IPAddresses, csr.IPAddresses) ||
		!equalURIs(certificate.URIs, csr.URIs) {
		return nil, errors.New("returned certificate identity does not match the request")
	}
	return certificate, nil
}

func equalIPs(a, b []net.IP) bool {
	return slices.EqualFunc(a, b, func(a, b net.IP) bool { return a.Equal(b) })
}

func equalURIs(a, b []*url.URL) bool {
	return slices.EqualFunc(a, b, func(a, b *url.URL) bool {
		return a != nil && b != nil && a.String() == b.String()
	})
}

func validateRequest(request Request) error {
	if strings.TrimSpace(request.Name) == "" || strings.TrimSpace(request.CommonName) == "" {
		return errors.New("certificate name and common name are required")
	}
	if request.ValidFor <= 0 {
		return errors.New("certificate validity must be positive")
	}
	switch request.Purpose {
	case PurposeServer, PurposeClient, PurposeDevice:
	default:
		return errors.New("certificate purpose is not supported")
	}
	switch request.KeyAlgorithm {
	case KeyECDSAP256, KeyRSA3072:
	default:
		return errors.New("key algorithm is not supported")
	}
	for _, uri := range request.URIs {
		if uri == nil {
			return errors.New("certificate URI cannot be empty")
		}
	}
	return nil
}

func createCSR(request Request) ([]byte, []byte, error) {
	var privateKey crypto.Signer
	var err error
	switch request.KeyAlgorithm {
	case KeyECDSAP256:
		privateKey, err = ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	case KeyRSA3072:
		privateKey, err = rsa.GenerateKey(rand.Reader, 3072)
	}
	if err != nil {
		return nil, nil, fmt.Errorf("generate private key: %w", err)
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{
		Subject: pkix.Name{CommonName: request.CommonName}, DNSNames: request.DNSNames,
		IPAddresses: request.IPAddresses, URIs: request.URIs,
	}, privateKey)
	if err != nil {
		return nil, nil, fmt.Errorf("encode certificate request: %w", err)
	}
	keyDER, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return nil, nil, fmt.Errorf("encode private key: %w", err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), nil
}

func randomID() (string, error) {
	value := make([]byte, 16)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return hex.EncodeToString(value), nil
}
