package keyvault

import (
	"fmt"
	"strconv"
	"strings"
)

func (r *KeyRing) ReEncrypt(ciphertext, aad string) (string, bool, error) {
	if r == nil {
		return "", false, fmt.Errorf("keyvault: keyring is nil")
	}
	prefix := fmt.Sprintf("v%d:", r.active)
	if strings.HasPrefix(ciphertext, prefix) {
		if _, err := r.Decrypt(ciphertext, aad); err != nil {
			return "", false, err
		}
		return ciphertext, false, nil
	}
	plain, err := r.Decrypt(ciphertext, aad)
	if err != nil {
		return "", false, err
	}
	next, err := r.Encrypt(plain, aad)
	if err != nil {
		return "", false, err
	}
	return next, true, nil
}

func CiphertextVersion(ciphertext string) (int, bool) {
	if !strings.HasPrefix(ciphertext, "v") {
		return 0, false
	}
	verStr, _, ok := strings.Cut(ciphertext[1:], ":")
	if !ok {
		return 0, false
	}
	v, err := strconv.Atoi(verStr)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}
