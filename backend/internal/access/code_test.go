package access

import (
	"errors"
	"strings"
	"testing"
)

func TestGeneratedCodesRoundTrip(t *testing.T) {
	seen := map[string]bool{}
	for range 200 {
		body := generateBody()
		if len(body) != bodyChars {
			t.Fatalf("body %q: length %d", body, len(body))
		}
		if seen[body] {
			t.Fatalf("duplicate body %q", body)
		}
		seen[body] = true
		formatted := Format(body)
		if !strings.HasPrefix(formatted, "LK-") || len(formatted) != 3+25+4 {
			t.Fatalf("Format(%q) = %q", body, formatted)
		}
		for _, input := range []string{formatted, strings.ToLower(formatted), " " + strings.ReplaceAll(formatted, "-", " ") + " ", "LK" + body} {
			got, err := Normalize(input)
			if err != nil || got != body {
				t.Fatalf("Normalize(%q) = %q, %v; want %q", input, got, err, body)
			}
		}
		if m := Mask(body); len(m) != MaskChars || !strings.HasSuffix(body, m) {
			t.Fatalf("Mask(%q) = %q", body, m)
		}
	}
}

func TestNormalizeReadsLookalikes(t *testing.T) {
	// Build a body with 0 and 1, then type them as O and I/L.
	body := strings.Repeat("0", 11) + strings.Repeat("1", 13)
	body += string(checkSymbol([]byte(body)))
	typed := "lk-" + strings.NewReplacer("0", "O", "1", "l").Replace(body[:24]) + body[24:]
	got, err := Normalize(typed)
	if err != nil || got != body {
		t.Fatalf("Normalize(%q) = %q, %v; want %q", typed, got, err, body)
	}
}

func TestCheckSymbolCatchesEverySingleSubstitution(t *testing.T) {
	body := generateBody()
	for i := range randomChars {
		for j := range len(alphabet) {
			if alphabet[j] == body[i] {
				continue
			}
			typo := body[:i] + string(alphabet[j]) + body[i+1:]
			if _, err := Normalize("LK" + typo); !errors.Is(err, ErrMalformed) {
				t.Fatalf("substitution at %d (%q) was accepted", i, typo)
			}
		}
	}
}

func TestNormalizeRejectsMalformed(t *testing.T) {
	body := generateBody()
	for _, input := range []string{
		"",
		body,                               // no prefix
		"XX" + body,                        // wrong prefix
		"LK" + body[:24],                   // short
		"LK" + body + "0",                  // long
		"LK" + body[:23] + "U" + body[24:], // U is not in the alphabet
		"LK" + body[:5] + "Ж" + body[6:],
		"ABCD-1234", // an old-format looking code
	} {
		if _, err := Normalize(input); !errors.Is(err, ErrMalformed) {
			t.Errorf("Normalize(%q): want ErrMalformed, got %v", input, err)
		}
	}
}

func TestVaultRoundTripAndAAD(t *testing.T) {
	keys := Keys{LookupKey: make([]byte, 32), VaultKey: make([]byte, 32)}
	keys.VaultKey[0] = 7
	body := generateBody()
	ct, nonce, err := keys.seal(body, "c1", "b1", Product)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := keys.open(ct, nonce, "c1", "b1", Product); err != nil || got != body {
		t.Fatalf("open = %q, %v", got, err)
	}
	if _, err := keys.open(ct, nonce, "c2", "b1", Product); err == nil {
		t.Fatal("ciphertext opened under another code id")
	}
}

func TestParseKeys(t *testing.T) {
	good := strings.Repeat("ab", 32)
	if _, err := ParseKeys(good, good); err != nil {
		t.Fatalf("ParseKeys: %v", err)
	}
	for _, bad := range [][2]string{{"", good}, {good, ""}, {"zz", good}, {good, strings.Repeat("ab", 16)}} {
		if _, err := ParseKeys(bad[0], bad[1]); err == nil {
			t.Errorf("ParseKeys(%q, %q): want error", bad[0], bad[1])
		}
	}
}
