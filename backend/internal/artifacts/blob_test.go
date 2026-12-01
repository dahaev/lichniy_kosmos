package artifacts

import (
	"bytes"
	"errors"
	"testing"
)

func TestBlobStorePutGet(t *testing.T) {
	store, err := NewBlobStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data := []byte("illustration bytes")
	sha, err := store.Put(data)
	if err != nil {
		t.Fatal(err)
	}
	again, err := store.Put(data)
	if err != nil || again != sha {
		t.Fatalf("second put = %q, %v; want %q", again, err, sha)
	}
	got, err := store.Get(sha)
	if err != nil || !bytes.Equal(got, data) {
		t.Fatalf("get = %q, %v", got, err)
	}
	for _, bad := range []string{"", "../etc/passwd", sha[:10], "Z" + sha[1:]} {
		if _, err := store.Get(bad); !errors.Is(err, ErrBlobNotFound) {
			t.Errorf("get(%q) err = %v, want not found", bad, err)
		}
	}
}
