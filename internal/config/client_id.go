package config

import (
	"crypto/hmac"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
)

// RoomIdentity pins the local seed and its path for one room session.
type RoomIdentity struct {
	path string
	seed uuid.UUID
}

// LoadRoomIdentity opens or creates the local room identity.
func LoadRoomIdentity() (RoomIdentity, error) {
	paths, err := ResolvePaths()
	if err != nil {
		return RoomIdentity{}, err
	}
	path := filepath.Join(filepath.Dir(paths.Config), "client-id")
	seed, err := loadClientID(path)
	if err != nil {
		return RoomIdentity{}, err
	}
	return RoomIdentity{path: path, seed: seed}, nil
}

// ForOrigin derives an identifier scoped to one lobby origin.
func (i RoomIdentity) ForOrigin(origin string) string {
	mac := hmac.New(sha256.New, i.seed[:])
	_, _ = io.WriteString(mac, strings.ToLower(origin))
	digest := mac.Sum(nil)
	var scoped uuid.UUID
	copy(scoped[:], digest)
	scoped[6] = (scoped[6] & 0x0f) | 0x80
	scoped[8] = (scoped[8] & 0x3f) | 0x80
	return scoped.String()
}

// Verify checks the existing seed without regenerating it.
func (i RoomIdentity) Verify() error {
	current, err := readClientID(i.path)
	if err != nil || current != i.seed {
		return fmt.Errorf("istemci kimliği değişti veya okunamıyor; oda oturumu kapatıldı")
	}
	return nil
}

func loadClientID(path string) (uuid.UUID, error) {
	id, err := readClientID(path)
	if !errors.Is(err, os.ErrNotExist) {
		return id, err
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return uuid.Nil, fmt.Errorf("istemci kimliği dizini: %w", err)
	}
	id, err = uuid.NewRandom()
	if err != nil {
		return uuid.Nil, fmt.Errorf("istemci kimliği üretilemedi: %w", err)
	}
	temp, err := os.CreateTemp(dir, ".client-id-*")
	if err != nil {
		return uuid.Nil, fmt.Errorf("istemci kimliği dosyası: %w", err)
	}
	defer func() { _ = os.Remove(temp.Name()) }()
	_, err = io.WriteString(temp, id.String()+"\n")
	if closeErr := temp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("istemci kimliği yazılamadı: %w", err)
	}
	if err := os.Link(temp.Name(), path); errors.Is(err, os.ErrExist) {
		return readClientID(path)
	} else if err != nil {
		return uuid.Nil, fmt.Errorf("istemci kimliği kaydedilemedi: %w", err)
	}
	return id, nil
}

func readClientID(path string) (uuid.UUID, error) {
	file, err := openClientID(path)
	if err != nil {
		return uuid.Nil, fmt.Errorf("istemci kimliği okunamadı: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Size() > 128 {
		return uuid.Nil, fmt.Errorf("kayıtlı istemci kimliği dosyası geçersiz")
	}
	data, err := io.ReadAll(io.LimitReader(file, 128))
	if err != nil {
		return uuid.Nil, fmt.Errorf("istemci kimliği okunamadı: %w", err)
	}
	id, err := uuid.Parse(strings.TrimSpace(string(data)))
	if err != nil || id == uuid.Nil {
		return uuid.Nil, fmt.Errorf("kayıtlı istemci kimliği geçersiz")
	}
	return id, nil
}
