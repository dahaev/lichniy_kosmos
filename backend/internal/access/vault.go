package access

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
)

// Keys are the code secrets kept outside the database and Git (ARCH §10.2):
// LookupKey for the search HMAC, VaultKey (32 bytes, AES-256-GCM) for the
// ciphertext that the owner can export again.
type Keys struct {
	LookupKey []byte
	VaultKey  []byte
}

// minKeyBytes is the smallest accepted secret.
const minKeyBytes = 32

// ParseKeys decodes hex-encoded keys and checks their length.
func ParseKeys(lookupHex, vaultHex string) (Keys, error) {
	lookup, err := hex.DecodeString(lookupHex)
	if err != nil || len(lookup) < minKeyBytes {
		return Keys{}, errors.New("code lookup key: want at least 32 bytes in hex")
	}
	vault, err := hex.DecodeString(vaultHex)
	if err != nil || len(vault) != 32 {
		return Keys{}, errors.New("code vault key: want exactly 32 bytes in hex")
	}
	return Keys{LookupKey: lookup, VaultKey: vault}, nil
}

// version is a fingerprint of the key pair stored with every code, so a
// mismatched key is detected instead of silently failing lookups.
func (k Keys) version() string {
	h := sha256.New()
	h.Write([]byte("lk-code-keys/1"))
	h.Write(k.LookupKey)
	h.Write(k.VaultKey)
	return hex.EncodeToString(h.Sum(nil))[:16]
}

func (k Keys) lookup(body string) []byte {
	m := hmac.New(sha256.New, k.LookupKey)
	m.Write([]byte(body))
	return m.Sum(nil)
}

func aad(codeID, batchID, product string) []byte {
	return []byte(codeID + "|" + batchID + "|" + product)
}

func (k Keys) seal(body, codeID, batchID, product string) (ciphertext, nonce []byte, err error) {
	gcm, err := k.gcm()
	if err != nil {
		return nil, nil, err
	}
	nonce = make([]byte, gcm.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, nil, err
	}
	return gcm.Seal(nil, nonce, []byte(body), aad(codeID, batchID, product)), nonce, nil
}

func (k Keys) open(ciphertext, nonce []byte, codeID, batchID, product string) (string, error) {
	gcm, err := k.gcm()
	if err != nil {
		return "", err
	}
	plain, err := gcm.Open(nil, nonce, ciphertext, aad(codeID, batchID, product))
	if err != nil {
		return "", fmt.Errorf("access: decrypt code %s: %w", codeID, err)
	}
	return string(plain), nil
}

func (k Keys) gcm() (cipher.AEAD, error) {
	block, err := aes.NewCipher(k.VaultKey)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
