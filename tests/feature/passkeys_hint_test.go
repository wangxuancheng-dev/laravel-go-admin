package feature_test

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"testing"

	"go.laravel.com/model"

	"app/internal/passkeys"
	"app/models"
)

func TestPasskeyAccountHintResolvesEmail(t *testing.T) {
	t.Parallel()
	client, admin := seeded(t, "admin@example.com")
	ctx := client.Context()

	rawID := []byte{9, 8, 7, 6, 5, 4, 3, 2}
	handle := make([]byte, 8)
	binary.BigEndian.PutUint64(handle, uint64(admin.ID))
	sum := sha256.Sum256([]byte(passkeys.EncodeID(rawID)))
	if err := model.Create(ctx, &models.WebAuthnCredential{
		UserID:         admin.ID,
		Name:           "laptop",
		CredentialID:   passkeys.EncodeID(rawID),
		CredentialHash: hex.EncodeToString(sum[:]),
		CredentialJSON: "{}",
	}); err != nil {
		t.Fatal(err)
	}

	byHandle := passkeys.AccountHint(ctx, []byte{1}, handle)
	if byHandle == nil || byHandle.Email != admin.Email {
		t.Fatalf("handle hint = %+v, want %s", byHandle, admin.Email)
	}

	byCred := passkeys.AccountHint(ctx, rawID, []byte{1, 2, 3})
	if byCred == nil || byCred.Email != admin.Email {
		t.Fatalf("credential hint = %+v, want %s", byCred, admin.Email)
	}

	if passkeys.AccountHint(ctx, []byte{1}, []byte{1, 2, 3}) != nil {
		t.Fatal("expected no hint for unknown assertion")
	}
}
