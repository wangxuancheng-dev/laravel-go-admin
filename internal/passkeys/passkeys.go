package passkeys

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"

	"github.com/go-webauthn/webauthn/webauthn"
	"go.laravel.com/config"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/softdelete"
	"app/internal/tenancy"
	"app/models"
)

const (
	sessionRegister = "webauthn:register"
	sessionLogin    = "webauthn:login"
)

func New(r *web.Request) (*webauthn.WebAuthn, error) {
	cfg := config.From(r)
	name := cfg.App.Name
	if name == "" {
		name = "Laravel Go Admin"
	}
	origin := strings.TrimRight(cfg.App.URL, "/")
	if origin == "" {
		origin = "http://localhost:8000"
	}
	rpID := os.Getenv("WEBAUTHN_RP_ID")
	if rpID == "" && (tenancy.Enabled(r) || len(tenancy.ConfigFrom(r).ConsoleHosts) > 0) {
		// Users belong to one tenant, so each host is its own relying party, as
		// is each of CONSOLE_HOSTS. Hosts that serve no console don't get here.
		scheme := "https"
		if u, err := url.Parse(origin); err == nil && u.Scheme != "" {
			scheme = u.Scheme
		}
		origin = scheme + "://" + r.Host
	}
	if rpID == "" {
		u, err := url.Parse(origin)
		if err != nil {
			return nil, err
		}
		rpID = u.Hostname()
	}
	origins := []string{origin}
	if extra := strings.TrimSpace(os.Getenv("WEBAUTHN_ORIGINS")); extra != "" {
		for _, o := range strings.Split(extra, ",") {
			if o = strings.TrimSpace(o); o != "" {
				origins = append(origins, o)
			}
		}
	}
	return webauthn.New(&webauthn.Config{
		RPDisplayName: name,
		RPID:          rpID,
		RPOrigins:     origins,
	})
}

type User struct {
	models.User
	creds []webauthn.Credential
}

func (u *User) WebAuthnID() []byte {
	buf := make([]byte, 8)
	binary.BigEndian.PutUint64(buf, uint64(u.ID))
	return buf
}

func (u *User) WebAuthnName() string        { return u.Email }
func (u *User) WebAuthnDisplayName() string { return u.Name }
func (u *User) WebAuthnCredentials() []webauthn.Credential {
	return u.creds
}

func LoadUser(r *web.Request, user models.User) (*User, error) {
	rows, err := model.Query[models.WebAuthnCredential]().Where("user_id", "=", user.ID).Get(r)
	if err != nil {
		return nil, err
	}
	out := &User{User: user}
	for _, row := range rows {
		var c webauthn.Credential
		if err := json.Unmarshal([]byte(row.CredentialJSON), &c); err != nil {
			continue
		}
		out.creds = append(out.creds, c)
	}
	return out, nil
}

func EncodeID(id []byte) string {
	return base64.RawURLEncoding.EncodeToString(id)
}

func SaveCredential(r *web.Request, userID int64, name string, cred *webauthn.Credential) error {
	raw, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		name = "Passkey"
	}
	if runes := []rune(name); len(runes) > 100 {
		name = string(runes[:100])
	}
	return model.Create(r, &models.WebAuthnCredential{
		UserID:         userID,
		Name:           name,
		CredentialID:   EncodeID(cred.ID),
		CredentialHash: credentialHash(cred.ID),
		CredentialJSON: string(raw),
	})
}

// DiscoverUser resolves the account behind a discoverable assertion from its
// user handle (the WebAuthnID bytes) and checks it owns the credential.
func DiscoverUser(r *web.Request, rawID, userHandle []byte) (*User, error) {
	if len(userHandle) != 8 {
		return nil, errors.New("invalid user handle")
	}
	id := int64(binary.BigEndian.Uint64(userHandle))
	row, err := model.Query[models.WebAuthnCredential]().
		Where("credential_hash", "=", credentialHash(rawID)).
		Where("user_id", "=", id).
		First(r)
	if err != nil {
		return nil, err
	}
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(r, row.UserID)
	if err != nil {
		return nil, err
	}
	return LoadUser(r, user)
}

// AccountHint is a best-effort user for security logs when DiscoverUser rejects
// the assertion but the handle or credential still names an account.
func AccountHint(ctx context.Context, rawID, userHandle []byte) *models.User {
	if len(userHandle) == 8 {
		id := int64(binary.BigEndian.Uint64(userHandle))
		if user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(ctx, id); err == nil {
			return &user
		}
	}
	if len(rawID) == 0 {
		return nil
	}
	row, err := model.Query[models.WebAuthnCredential]().
		Where("credential_hash", "=", credentialHash(rawID)).
		First(ctx)
	if err != nil {
		return nil
	}
	user, err := model.Query[models.User]().Scope(softdelete.Alive[models.User]).Find(ctx, row.UserID)
	if err != nil {
		return nil
	}
	return &user
}

// credentialHash is the indexed key of a credential ID.
func credentialHash(id []byte) string {
	sum := sha256.Sum256([]byte(EncodeID(id)))
	return hex.EncodeToString(sum[:])
}

func UpdateCredential(r *web.Request, cred *webauthn.Credential) error {
	row, err := model.Query[models.WebAuthnCredential]().Where("credential_hash", "=", credentialHash(cred.ID)).First(r)
	if err != nil {
		return err
	}
	raw, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	return model.Update(r, &row, db.Values{"credential_json": string(raw)})
}

func PutSession(r *web.Request, key string, session *webauthn.SessionData) error {
	raw, err := json.Marshal(session)
	if err != nil {
		return err
	}
	r.Session().Put(key, string(raw))
	return nil
}

func TakeSession(r *web.Request, key string) (*webauthn.SessionData, error) {
	raw, ok := r.Session().Pull[string](key)
	if !ok || raw == "" {
		return nil, fmt.Errorf("webauthn session expired")
	}
	var session webauthn.SessionData
	if err := json.Unmarshal([]byte(raw), &session); err != nil {
		return nil, err
	}
	return &session, nil
}

func SessionRegisterKey() string { return sessionRegister }
func SessionLoginKey() string    { return sessionLogin }
