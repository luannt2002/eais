package keyvault

import "testing"

func TestKeyRingReEncryptRotatesMasterKeyZeroDowntime(t *testing.T) {
	keyV1 := "master-key-version-one-32-bytes!"
	keyV2 := "master-key-version-two-32-bytes!"
	aad := BuildAAD("tenant-a", "provider-a", "chat")

	ringV1, err := NewKeyRing(1, map[int]string{1: keyV1})
	if err != nil {
		t.Fatalf("new ring v1: %v", err)
	}
	ctV1, err := ringV1.Encrypt("sk-live-secret-value", aad)
	if err != nil {
		t.Fatalf("encrypt v1: %v", err)
	}
	if ver, ok := CiphertextVersion(ctV1); !ok || ver != 1 {
		t.Fatalf("expected version 1, got %d (%v)", ver, ok)
	}

	ringRotate, err := NewKeyRing(2, map[int]string{1: keyV1, 2: keyV2})
	if err != nil {
		t.Fatalf("new ring rotate: %v", err)
	}
	ctV2, rotated, err := ringRotate.ReEncrypt(ctV1, aad)
	if err != nil || !rotated {
		t.Fatalf("re-encrypt failed: rotated=%v err=%v", rotated, err)
	}
	if ver, ok := CiphertextVersion(ctV2); !ok || ver != 2 {
		t.Fatalf("expected version 2, got %d (%v)", ver, ok)
	}

	ringV2Only, err := NewKeyRing(2, map[int]string{2: keyV2})
	if err != nil {
		t.Fatalf("new ring v2 only: %v", err)
	}
	plain, err := ringV2Only.Decrypt(ctV2, aad)
	if err != nil || plain != "sk-live-secret-value" {
		t.Fatalf("decrypt after dropping v1 failed: plain=%q err=%v", plain, err)
	}

	unchanged, rotatedAgain, err := ringV2Only.ReEncrypt(ctV2, aad)
	if err != nil || rotatedAgain || unchanged != ctV2 {
		t.Fatalf("already-active ciphertext should not rotate: rotated=%v err=%v", rotatedAgain, err)
	}
	if _, _, err := ringV2Only.ReEncrypt(ctV2, BuildAAD("other", "p", "c")); err == nil {
		t.Fatal("ReEncrypt with wrong AAD on active version must fail")
	}
	if _, _, err := ringV2Only.ReEncrypt(ctV1, aad); err == nil {
		t.Fatal("ReEncrypt with retired unknown version must fail")
	}
	var nilRing *KeyRing
	if _, _, err := nilRing.ReEncrypt(ctV2, aad); err == nil {
		t.Fatal("nil KeyRing.ReEncrypt must fail")
	}
	for _, bad := range []string{"", "x1:abc", "v1", "v0:abc", "v-1:abc", "vabc:def"} {
		if _, ok := CiphertextVersion(bad); ok {
			t.Errorf("CiphertextVersion(%q) must return false", bad)
		}
	}
}
