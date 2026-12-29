package members

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/schema"
	"go.laravel.com/str"
	"go.laravel.com/web"
)

// memberTokenLifetime is how long an app stays signed in without being
// used; each use pushes it back.
const memberTokenLifetime = 90 * 24 * time.Hour

// Token keeps a member signed in on one device: an app that sends it as
// "Authorization: Bearer <token>", or a browser that holds it in its remember
// cookie. Only its hash is stored.
type Token struct {
	ID       int64  `json:"id"`
	MemberID int64  `json:"member_id"`
	Name     string `json:"name"`
	Hash     string `json:"-"`
	// PushProvider and PushToken are where the device takes notifications; they
	// go with the token, so a device signed out of gets no more of them.
	PushProvider *string    `json:"-"`
	PushToken    *string    `json:"-"`
	LastUsedAt   *time.Time `json:"last_used_at"`
	ExpiresAt    time.Time  `json:"expires_at"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

func (Token) TableName() string { return "member_tokens" }

func createMemberTokensTable(ctx context.Context) error {
	return schema.Create(ctx, "member_tokens", func(table *schema.Blueprint) {
		table.ID()
		table.ForeignID("member_id").References("members").CascadeOnDelete()
		table.String("name").Length(100)
		table.String("hash").Length(64)
		table.Timestamp("last_used_at").Nullable()
		table.Timestamp("expires_at")
		table.Timestamps()

		table.Unique("hash")
		table.Index("member_id")
	})
}

func addPushToMemberTokens(ctx context.Context) error {
	return schema.Alter(ctx, "member_tokens", func(table *schema.Blueprint) {
		table.String("push_provider").Length(20).Nullable()
		table.String("push_token").Length(500).Nullable()
	})
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// issueToken signs the member in on an app and returns the plain token,
// shown this once.
func issueToken(ctx context.Context, m *Member, name string) (string, error) {
	plain := str.Random(48)
	if name = strings.TrimSpace(name); name == "" {
		name = "app"
	}
	now := date.Now(ctx)
	if _, err := model.Query[Token]().Where("member_id", "=", m.ID).Where("expires_at", "<", now).Delete(ctx); err != nil {
		return "", err
	}
	row := Token{MemberID: m.ID, Name: name, Hash: tokenHash(plain), ExpiresAt: now.Add(memberTokenLifetime)}
	return plain, model.Create(ctx, &row)
}

// revokeTokens signs the member out of every device, as a password change or
// an operator's edit should.
func revokeTokens(ctx context.Context, memberID int64) error {
	_, err := model.Query[Token]().Where("member_id", "=", memberID).Delete(ctx)
	return err
}

type tokenKey struct{}

// TokenAuth reads a member's bearer token and puts the member in the
// request, as LoadSession does for the web; anything else is a 401.
type TokenAuth struct{}

func (TokenAuth) Handle(r *web.Request, next web.Next) *web.Response {
	plain, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok || plain == "" {
		return unauthorized()
	}
	member, token, err := tokenMember(r, strings.TrimSpace(plain))
	if err != nil {
		return web.Fail(err)
	}
	if member == nil {
		return unauthorized()
	}
	ctx := context.WithValue(r.Context(), contextKey{}, member)
	ctx = context.WithValue(ctx, tokenKey{}, token)
	return next(r.WithContext(ctx))
}

// tokenMember is the member plain signs in and its token, whose end it pushes
// back; both are nil when it signs in nobody.
func tokenMember(ctx context.Context, plain string) (*Member, *Token, error) {
	token, err := model.Query[Token]().Where("hash", "=", tokenHash(plain)).First(ctx)
	if db.IsNotFound(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	now := date.Now(ctx)
	if now.After(token.ExpiresAt) {
		return nil, nil, model.Delete(ctx, &token)
	}
	member, err := model.Query[Member]().Find(ctx, token.MemberID)
	if err != nil && !db.IsNotFound(err) {
		return nil, nil, err
	}
	if err != nil || !member.maySignIn() {
		return nil, nil, nil
	}
	// Written at most once a minute, so a busy app doesn't write on every call.
	if token.LastUsedAt == nil || now.Sub(*token.LastUsedAt) > time.Minute {
		if err := model.Update(ctx, &token, db.Values{"last_used_at": now, "expires_at": now.Add(memberTokenLifetime)}); err != nil {
			return nil, nil, err
		}
	}
	return &member, &token, nil
}

// currentToken is the token the request signed in with.
func currentToken(ctx context.Context) *Token {
	t, _ := ctx.Value(tokenKey{}).(*Token)
	return t
}

func unauthorized() *web.Response {
	return web.JSON(map[string]string{"message": "Unauthenticated."}).WithStatus(http.StatusUnauthorized)
}
