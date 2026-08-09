package pki

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"os"
	"time"
)

type LocalIssuer struct {
	certificate *x509.Certificate
	privateKey  crypto.Signer
	chainPEM    []byte
	maxValidity time.Duration
	now         func() time.Time
}

func LoadLocalIssuer(certificateFile, privateKeyFile, chainFile string, maxValidity time.Duration) (*LocalIssuer, error) {
	certificatePEM, err := os.ReadFile(certificateFile)
	if err != nil {
		return nil, fmt.Errorf("read issuer certificate: %w", err)
	}
	privateKeyPEM, err := os.ReadFile(privateKeyFile)
	if err != nil {
		return nil, fmt.Errorf("read issuer private key: %w", err)
	}
	var chainPEM []byte
	if chainFile != "" {
		chainPEM, err = os.ReadFile(chainFile)
		if err != nil {
			return nil, fmt.Errorf("read issuer chain: %w", err)
		}
	}
	return NewLocalIssuer(certificatePEM, privateKeyPEM, chainPEM, maxValidity)
}

func NewLocalIssuer(certificatePEM, privateKeyPEM, chainPEM []byte, maxValidity time.Duration) (*LocalIssuer, error) {
	if maxValidity <= 0 {
		return nil, errors.New("maximum certificate validity must be positive")
	}
	certificateBlock, _ := pem.Decode(certificatePEM)
	if certificateBlock == nil || certificateBlock.Type != "CERTIFICATE" {
		return nil, errors.New("issuer certificate is not valid PEM")
	}
	certificate, err := x509.ParseCertificate(certificateBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse issuer certificate: %w", err)
	}
	if !certificate.IsCA || certificate.KeyUsage&x509.KeyUsageCertSign == 0 {
		return nil, errors.New("issuer certificate cannot sign certificates")
	}
	keyBlock, _ := pem.Decode(privateKeyPEM)
	if keyBlock == nil || keyBlock.Type != "PRIVATE KEY" {
		return nil, errors.New("issuer private key must use PKCS8 PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, fmt.Errorf("parse issuer private key: %w", err)
	}
	signer, ok := key.(crypto.Signer)
	publicKey, hasEqual := certificate.PublicKey.(interface{ Equal(crypto.PublicKey) bool })
	if !ok || !hasEqual || !publicKey.Equal(signer.Public()) {
		return nil, errors.New("issuer certificate and private key do not match")
	}
	return &LocalIssuer{certificate: certificate, privateKey: signer, chainPEM: append([]byte(nil), chainPEM...), maxValidity: maxValidity, now: time.Now}, nil
}

func (i *LocalIssuer) Sign(ctx context.Context, request SignRequest) (SignedCertificate, error) {
	if err := ctx.Err(); err != nil {
		return SignedCertificate{}, err
	}
	if request.ValidFor <= 0 || request.ValidFor > i.maxValidity {
		return SignedCertificate{}, errors.New("requested certificate validity is outside the permitted range")
	}
	block, _ := pem.Decode(request.CSRPEM)
	if block == nil || block.Type != "CERTIFICATE REQUEST" {
		return SignedCertificate{}, errors.New("certificate request is not valid PEM")
	}
	csr, err := x509.ParseCertificateRequest(block.Bytes)
	if err != nil {
		return SignedCertificate{}, fmt.Errorf("parse certificate request: %w", err)
	}
	if err := csr.CheckSignature(); err != nil {
		return SignedCertificate{}, fmt.Errorf("verify certificate request: %w", err)
	}
	serialLimit := new(big.Int).Lsh(big.NewInt(1), 128)
	serial, err := rand.Int(rand.Reader, serialLimit)
	if err != nil {
		return SignedCertificate{}, fmt.Errorf("create certificate serial number: %w", err)
	}
	now := i.now().UTC()
	notBefore := now.Add(-5 * time.Minute)
	notAfter := now.Add(request.ValidFor)
	if notAfter.After(i.certificate.NotAfter) {
		notAfter = i.certificate.NotAfter
	}
	if !notAfter.After(notBefore) {
		return SignedCertificate{}, errors.New("issuer certificate expires too soon")
	}
	template := &x509.Certificate{
		SerialNumber: serial, Subject: csr.Subject, DNSNames: csr.DNSNames,
		IPAddresses: csr.IPAddresses, URIs: csr.URIs, NotBefore: notBefore, NotAfter: notAfter,
		BasicConstraintsValid: true, KeyUsage: x509.KeyUsageDigitalSignature,
	}
	switch request.Purpose {
	case PurposeServer:
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
	case PurposeClient, PurposeDevice:
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth}
	default:
		return SignedCertificate{}, errors.New("certificate purpose is not supported")
	}
	if _, ok := csr.PublicKey.(*rsa.PublicKey); ok {
		template.KeyUsage |= x509.KeyUsageKeyEncipherment
	}
	der, err := x509.CreateCertificate(rand.Reader, template, i.certificate, csr.PublicKey, i.privateKey)
	if err != nil {
		return SignedCertificate{}, fmt.Errorf("create certificate: %w", err)
	}
	return SignedCertificate{
		CertificatePEM: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		ChainPEM:       append([]byte(nil), i.chainPEM...),
	}, nil
}
