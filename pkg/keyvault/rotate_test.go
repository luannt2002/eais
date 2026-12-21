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
}
