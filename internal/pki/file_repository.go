package pki

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

var ErrCertificateNotFound = errors.New("certificate record not found")
var certificateIDPattern = regexp.MustCompile(`^[0-9a-f]{32}$`)

type FileRepository struct {
	directory string
}

type fileMetadata struct {
	ID           string     `json:"id"`
	Name         string     `json:"name"`
	Purpose      Purpose    `json:"purpose"`
	SerialNumber string     `json:"serial_number"`
	NotBefore    time.Time  `json:"not_before"`
	NotAfter     time.Time  `json:"not_after"`
	CreatedAt    time.Time  `json:"created_at"`
	RevokedAt    *time.Time `json:"revoked_at,omitempty"`
	RenewalOf    string     `json:"renewal_of,omitempty"`
}

func NewFileRepository(directory string) (*FileRepository, error) {
	if directory == "" {
		return nil, errors.New("certificate repository directory is required")
	}
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("create certificate repository: %w", err)
	}
	if err := os.Chmod(directory, 0o700); err != nil {
		return nil, fmt.Errorf("protect certificate repository: %w", err)
	}
	return &FileRepository{directory: directory}, nil
}

func (r *FileRepository) Save(ctx context.Context, record Record) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !certificateIDPattern.MatchString(record.ID) {
		return errors.New("certificate identifier is not valid")
	}
	recordDirectory := filepath.Join(r.directory, record.ID)
	if err := os.Mkdir(recordDirectory, 0o700); err != nil {
		return fmt.Errorf("create certificate record: %w", err)
	}
	metadata, err := json.MarshalIndent(fileMetadata{
		ID: record.ID, Name: record.Name, Purpose: record.Purpose, SerialNumber: record.SerialNumber,
		NotBefore: record.NotBefore, NotAfter: record.NotAfter, CreatedAt: record.CreatedAt,
		RevokedAt: record.RevokedAt, RenewalOf: record.RenewalOf,
	}, "", "  ")
	if err != nil {
		return fmt.Errorf("encode certificate metadata: %w", err)
	}
	files := []struct {
		name string
		data []byte
		mode os.FileMode
	}{
		{"metadata.json", append(metadata, '\n'), 0o600},
		{"certificate.pem", record.CertificatePEM, 0o644},
		{"chain.pem", record.CertificateChain, 0o644},
		{"private-key.pem", record.PrivateKeyPEM, 0o600},
	}
	for _, file := range files {
		if err := writeExclusive(filepath.Join(recordDirectory, file.name), file.data, file.mode); err != nil {
			return err
		}
	}
	return nil
}

func (r *FileRepository) Get(ctx context.Context, id string) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	if !certificateIDPattern.MatchString(id) {
		return Record{}, ErrCertificateNotFound
	}
	metadataBytes, err := os.ReadFile(filepath.Join(r.directory, id, "metadata.json"))
	if errors.Is(err, os.ErrNotExist) {
		return Record{}, ErrCertificateNotFound
	}
	if err != nil {
		return Record{}, fmt.Errorf("read certificate metadata: %w", err)
	}
	var metadata fileMetadata
	if err := json.Unmarshal(metadataBytes, &metadata); err != nil {
		return Record{}, fmt.Errorf("decode certificate metadata: %w", err)
	}
	certificatePEM, err := os.ReadFile(filepath.Join(r.directory, id, "certificate.pem"))
	if err != nil {
		return Record{}, fmt.Errorf("read certificate: %w", err)
	}
	chainPEM, err := os.ReadFile(filepath.Join(r.directory, id, "chain.pem"))
	if err != nil {
		return Record{}, fmt.Errorf("read certificate chain: %w", err)
	}
	privateKeyPEM, err := os.ReadFile(filepath.Join(r.directory, id, "private-key.pem"))
	if err != nil {
		return Record{}, fmt.Errorf("read certificate private key: %w", err)
	}
	return Record{
		ID: metadata.ID, Name: metadata.Name, Purpose: metadata.Purpose,
		CertificatePEM: certificatePEM, CertificateChain: chainPEM, PrivateKeyPEM: privateKeyPEM,
		SerialNumber: metadata.SerialNumber, NotBefore: metadata.NotBefore,
		NotAfter: metadata.NotAfter, CreatedAt: metadata.CreatedAt,
		RevokedAt: metadata.RevokedAt, RenewalOf: metadata.RenewalOf,
	}, nil
}

func (r *FileRepository) Revoke(ctx context.Context, id string, revokedAt time.Time) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if !certificateIDPattern.MatchString(id) {
		return ErrCertificateNotFound
	}
	metadataName := filepath.Join(r.directory, id, "metadata.json")
	data, err := os.ReadFile(metadataName)
	if errors.Is(err, os.ErrNotExist) {
		return ErrCertificateNotFound
	}
	if err != nil {
		return fmt.Errorf("read certificate metadata: %w", err)
	}
	var metadata fileMetadata
	if err := json.Unmarshal(data, &metadata); err != nil {
		return fmt.Errorf("decode certificate metadata: %w", err)
	}
	if revokedAt.IsZero() {
		revokedAt = time.Now().UTC()
	}
	metadata.RevokedAt = &revokedAt
	data, err = json.MarshalIndent(metadata, "", "  ")
	if err != nil {
		return fmt.Errorf("encode certificate metadata: %w", err)
	}
	temporary, err := os.CreateTemp(filepath.Dir(metadataName), ".metadata-*")
	if err != nil {
		return fmt.Errorf("create temporary certificate metadata: %w", err)
	}
	temporaryName := temporary.Name()
	defer os.Remove(temporaryName)
	if err := temporary.Chmod(0o600); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("protect temporary certificate metadata: %w", err)
	}
	if _, err := temporary.Write(append(data, '\n')); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write certificate metadata: %w", err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close certificate metadata: %w", err)
	}
	if err := os.Rename(temporaryName, metadataName); err != nil {
		return fmt.Errorf("replace certificate metadata: %w", err)
	}
	return nil
}

func (r *FileRepository) List(ctx context.Context) ([]Record, error) {
	entries, err := os.ReadDir(r.directory)
	if err != nil {
		return nil, fmt.Errorf("list certificate repository: %w", err)
	}
	records := make([]Record, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		record, err := r.Get(ctx, entry.Name())
		if err != nil {
			return nil, err
		}
		record.PrivateKeyPEM = nil
		records = append(records, record)
	}
	slices.SortFunc(records, func(a, b Record) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return records, nil
}

func writeExclusive(name string, data []byte, mode os.FileMode) error {
	file, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
	if err != nil {
		return fmt.Errorf("create certificate file: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return fmt.Errorf("write certificate file: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("close certificate file: %w", err)
	}
	return nil
}
