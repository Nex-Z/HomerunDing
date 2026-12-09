package main

import (
	"crypto/aes"
	"crypto/cipher"
	"testing"
)

func TestVerifySecrets(t *testing.T) {
	block, _ := aes.NewCipher(make([]byte, 32))
	box, _ := cipher.NewGCMWithRandomNonce(block)
	seal := func(v, tag string) []byte { return box.Seal(nil, nil, []byte(v), []byte(tag)) }
	s, b := seal("session", ""), seal("{}", "bark")
	for _, tc := range []struct {
		s, b []byte
		ok   bool
	}{
		{nil, nil, true}, {s, b, true}, {s, nil, true}, {nil, b, true}, {s, b[:3], false}, {b, s, false}, {s, seal("null", "bark"), false}, {seal("", ""), b, false},
	} {
		if (verifySecrets(box, tc.s, tc.b) == nil) != tc.ok {
			t.Error("unexpected verification result")
		}
	}
}
