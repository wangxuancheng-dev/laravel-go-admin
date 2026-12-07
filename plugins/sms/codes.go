package sms

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"math/big"
	"strings"
	"time"
)

// Store is the cache a Codes lives in. The app provides it, since this
// package can't import the app's tenancy helpers and the framework's cache is
// shared by every tenant.
type Store interface {
	Get(ctx context.Context, key string) (string, bool, error)
	Put(ctx context.Context, key, value string, ttl time.Duration) error
	// Pull reads and deletes in one step.
	Pull(ctx context.Context, key string) (string, bool, error)
	Forget(ctx context.Context, key string) error
	// Increment adds one to a counter that lasts ttl from its first count.
	Increment(ctx context.Context, key string, ttl time.Duration) (int64, error)
}

// Codes is one pending one-time verification code. The caller names the
// keys, so it decides what scopes them: keys shared by every tenant would let
// one workspace's code open another's.
//
// Store holds a hash of the code, bound to its key, never the code.
type Codes struct {
	Store Store
	// Key holds the pending code; AttemptsKey counts wrong guesses against it.
	Key, AttemptsKey string
	// TTL is how long a code lasts, and the window of the attempts count.
	TTL time.Duration
	// MaxAttempts is how many guesses a code survives, 5 unless set.
	MaxAttempts int
	// Length is the number of digits, 6 unless set.
	Length int
}

// Issue replaces any pending code with a new one and returns it.
func (c Codes) Issue(ctx context.Context) (string, error) {
	length := c.length()
	limit := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(length)), nil)
	n, err := rand.Int(rand.Reader, limit)
	if err != nil {
		return "", fmt.Errorf("sms: issue a code: %w", err)
	}
	code := fmt.Sprintf("%0*d", length, n)

	if err := c.Store.Forget(ctx, c.AttemptsKey); err != nil {
		return "", err
	}
	if err := c.Store.Put(ctx, c.Key, c.hash(code), c.TTL); err != nil {
		return "", err
	}

	return code, nil
}

// Verify reports whether code is the pending one, and spends it: a right
// code works once. A wrong guess counts, and after MaxAttempts the code is
// gone.
func (c Codes) Verify(ctx context.Context, code string) (bool, error) {
	code = strings.TrimSpace(code)
	stored, ok, err := c.Store.Get(ctx, c.Key)
	if err != nil || !ok || stored == "" {
		return false, err
	}

	attempts, err := c.Store.Increment(ctx, c.AttemptsKey, c.TTL)
	if err != nil {
		return false, err
	}
	if attempts > int64(c.maxAttempts()) {
		return false, c.Discard(ctx)
	}
	if subtle.ConstantTimeCompare([]byte(stored), []byte(c.hash(code))) != 1 {
		return false, nil
	}

	// Of two requests holding the same code, only the one that spends it goes on.
	_, spent, err := c.Store.Pull(ctx, c.Key)
	if err != nil || !spent {
		return false, err
	}

	return true, c.Store.Forget(ctx, c.AttemptsKey)
}

// Discard forgets the pending code.
func (c Codes) Discard(ctx context.Context) error {
	if err := c.Store.Forget(ctx, c.AttemptsKey); err != nil {
		return err
	}

	return c.Store.Forget(ctx, c.Key)
}

func (c Codes) hash(code string) string {
	sum := sha256.Sum256([]byte(c.Key + "\n" + code))
	return hex.EncodeToString(sum[:])
}

func (c Codes) length() int {
	if c.Length > 0 {
		return c.Length
	}
	return 6
}

func (c Codes) maxAttempts() int {
	if c.MaxAttempts > 0 {
		return c.MaxAttempts
	}
	return 5
}
