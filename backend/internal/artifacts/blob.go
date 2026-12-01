package artifacts

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// ErrBlobNotFound is returned for a missing blob.
var ErrBlobNotFound = errors.New("artifacts: blob not found")

var shaPattern = regexp.MustCompile(`^[0-9a-f]{64}$`)

// BlobStore is the local content-addressed blob volume (ARCH §14): a blob is
// written once through a temporary file, fsync and rename, and is named by
// its SHA-256. An S3-compatible store can replace it behind the same methods.
type BlobStore struct {
	dir string
}

// NewBlobStore opens (and creates) the blob directory, readable only by the
// application user.
func NewBlobStore(dir string) (*BlobStore, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("artifacts: blob dir: %w", err)
	}
	return &BlobStore{dir: dir}, nil
}

func (b *BlobStore) path(sha string) string {
	return filepath.Join(b.dir, sha[:2], sha)
}

// Put stores data and returns its SHA-256 (hex). Storing the same bytes
// again is a no-op.
func (b *BlobStore) Put(data []byte) (string, error) {
	sum := sha256.Sum256(data)
	sha := hex.EncodeToString(sum[:])
	target := b.path(sha)
	if _, err := os.Stat(target); err == nil {
		return sha, nil
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
		return "", fmt.Errorf("artifacts: blob put: %w", err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(target), ".tmp-*")
	if err != nil {
		return "", fmt.Errorf("artifacts: blob put: %w", err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("artifacts: blob write: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return "", fmt.Errorf("artifacts: blob sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", fmt.Errorf("artifacts: blob close: %w", err)
	}
	if err := os.Rename(tmp.Name(), target); err != nil {
		return "", fmt.Errorf("artifacts: blob rename: %w", err)
	}
	return sha, nil
}

// Get reads a blob by its SHA-256.
func (b *BlobStore) Get(sha string) ([]byte, error) {
	if !shaPattern.MatchString(sha) {
		return nil, ErrBlobNotFound
	}
	data, err := os.ReadFile(b.path(sha))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrBlobNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("artifacts: blob get: %w", err)
	}
	return data, nil
}
