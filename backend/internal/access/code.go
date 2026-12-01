// Package access owns code batches, activation codes, entitlements, code
// login and (slice 7) claiming codes to accounts.
//
// Allowed dependencies are listed in docs/architecture/ARCHITECTURE_MVP_v2.md
// §5.1a and enforced by internal/archtest.
package access

import (
	"crypto/rand"
	"errors"
	"strings"
)

// Code format (ARCH §10.1): "LK-" + 24 Crockford base32 symbols (120 bits)
// + 1 check symbol, shown in five groups of five.
const (
	codePrefix  = "LK"
	randomChars = 24
	bodyChars   = randomChars + 1
	alphabet    = "0123456789ABCDEFGHJKMNPQRSTVWXYZ"
	// MaskChars is the length of the public mask: the last symbols of the body.
	MaskChars = 4
)

// ErrMalformed means the input does not parse as a 2.0 code: prefix,
// length, alphabet or check symbol. It is decided locally, before the
// registry is touched.
var ErrMalformed = errors.New("access: code is malformed")

var symbolValue = func() [256]int8 {
	var t [256]int8
	for i := range t {
		t[i] = -1
	}
	for i := 0; i < len(alphabet); i++ {
		t[alphabet[i]] = int8(i)
	}
	return t
}()

// Normalize returns the 25-symbol code body: upper case, spaces and hyphens
// removed, O read as 0, I and L as 1 (Crockford), the check symbol verified.
func Normalize(raw string) (string, error) {
	var b strings.Builder
	for _, r := range strings.ToUpper(raw) {
		switch {
		case r == ' ' || r == '-' || r == '\t' || r == ' ':
			continue
		case r > 127:
			return "", ErrMalformed
		}
		b.WriteRune(r)
	}
	compact := b.String()
	body, ok := strings.CutPrefix(compact, codePrefix)
	if !ok || len(body) != bodyChars {
		return "", ErrMalformed
	}
	out := []byte(body)
	for i, c := range out {
		switch c {
		case 'O':
			out[i] = '0'
		case 'I', 'L':
			out[i] = '1'
		}
		if symbolValue[out[i]] < 0 {
			return "", ErrMalformed
		}
	}
	if checkSymbol(out[:randomChars]) != out[randomChars] {
		return "", ErrMalformed
	}
	return string(out), nil
}

// Format renders a normalized body for people: LK-XXXXX-XXXXX-XXXXX-XXXXX-XXXXX.
func Format(body string) string {
	parts := []string{codePrefix}
	for i := 0; i < len(body); i += 5 {
		parts = append(parts, body[i:min(i+5, len(body))])
	}
	return strings.Join(parts, "-")
}

// Mask is the public tail of a normalized body (contract CodeMask).
func Mask(body string) string { return body[len(body)-MaskChars:] }

// generateBody returns a new random normalized body with its check symbol.
func generateBody() string {
	var raw [randomChars]byte
	if _, err := rand.Read(raw[:]); err != nil {
		panic(err) // crypto/rand never fails on supported platforms
	}
	out := make([]byte, bodyChars)
	for i, v := range raw {
		out[i] = alphabet[v&31]
	}
	out[randomChars] = checkSymbol(out[:randomChars])
	return string(out)
}

// checkSymbol is Luhn mod 32 over the symbol values: it catches every single
// substitution and most adjacent transpositions.
func checkSymbol(symbols []byte) byte {
	const n = len(alphabet)
	factor, sum := 2, 0
	for i := len(symbols) - 1; i >= 0; i-- {
		addend := factor * int(symbolValue[symbols[i]])
		addend = addend/n + addend%n
		sum += addend
		if factor == 2 {
			factor = 1
		} else {
			factor = 2
		}
	}
	return alphabet[(n-sum%n)%n]
}
