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

// Token is a member's sign-in for an app (mobile, H5, mini program),
// sent as "Authorization: Bearer <token>". Only its hash is stored.
type Token struct {
	ID         int64      `json:"id"`
	MemberID   int64      `json:"member_id"`
	Name       string     `json:"name"`
	Hash       string     `json:"-"`
	LastUsedAt *time.Time `json:"last_used_at"`
	ExpiresAt  time.Time  `json:"expires_at"`
	CreatedAt  time.Time  `json:"created_at"`
	UpdatedAt  time.Time  `json:"updated_at"`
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
	row := Token{MemberID: m.ID, Name: name, Hash: tokenHash(plain), ExpiresAt: date.Now(ctx).Add(memberTokenLifetime)}
	return plain, model.Create(ctx, &row)
}

// revokeTokens signs the member out of every app, as a password change or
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
	token, err := model.Query[Token]().Where("hash", "=", tokenHash(strings.TrimSpace(plain))).First(r)
	if db.IsNotFound(err) {
		return unauthorized()
	}
	if err != nil {
		return web.Fail(err)
	}
	now := date.Now(r)
	if now.After(token.ExpiresAt) {
		_ = model.Delete(r, &token)
		return unauthorized()
	}
	member, err := model.Query[Member]().Find(r, token.MemberID)
	if err != nil && !db.IsNotFound(err) {
		return web.Fail(err)
	}
	if err != nil || !member.maySignIn() {
		return unauthorized()
	}
	// Written at most once a minute, so a busy app doesn't write on every call.
	if token.LastUsedAt == nil || now.Sub(*token.LastUsedAt) > time.Minute {
		if err := model.Update(r, &token, db.Values{"last_used_at": now, "expires_at": now.Add(memberTokenLifetime)}); err != nil {
			return web.Fail(err)
		}
	}
	ctx := context.WithValue(r.Context(), contextKey{}, &member)
	ctx = context.WithValue(ctx, tokenKey{}, &token)
	return next(r.WithContext(ctx))
}

// currentToken is the token the request signed in with.
func currentToken(ctx context.Context) *Token {
	t, _ := ctx.Value(tokenKey{}).(*Token)
	return t
}

func unauthorized() *web.Response {
	return web.JSON(map[string]string{"message": "Unauthenticated."}).WithStatus(http.StatusUnauthorized)
}
