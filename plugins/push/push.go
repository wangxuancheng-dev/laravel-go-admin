// Package push sends notifications to the phones an app runs on: through
// Apple (APNs) for iOS, Firebase (FCM) for Android with Google Play, and
// Aurora (JPush) for Android in mainland China, where FCM doesn't work.
// Credentials are passed on every call, since each app has its own; the app
// module (modules/push) keeps them. This package never imports app.
package push

import (
	"context"
	"crypto"
	"crypto/ecdsa"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"sync"
	"time"

	laravel "go.laravel.com"
)

// The services a phone may be registered with.
const (
	APNs  = "apns"
	FCM   = "fcm"
	JPush = "jpush"
)

// Package is the installable package.
type Package struct{}

func New() *Package { return &Package{} }

// Register installs nothing on the framework: the app's push hook drives it.
func (p *Package) Register(app *laravel.Registrar) error { return nil }

// Message is one notification. Path travels beside it, for the app to open
// when it is tapped.
type Message struct {
	Title string
	Body  string
	Path  string
}

// ErrGone reports a device that takes no more notifications, such as one the
// app was removed from.
var ErrGone = errors.New("push: the device is no longer registered")

// Error is a refusal from a push service.
type Error struct {
	Service string
	Status  int
	Reason  string
}

func (e *Error) Error() string {
	return fmt.Sprintf("push: %s refused the notification: %d %s", e.Service, e.Status, e.Reason)
}

// tokens caches the short-lived sign-in tokens of APNs and FCM by credential:
// Apple refuses a sender that makes a new one for every notification.
var tokens sync.Map

type cachedToken struct {
	value string
	until time.Time
}

func cached(ctx context.Context, credential string, lifetime time.Duration, issue func(ctx context.Context) (string, error)) (string, error) {
	key := sha256.Sum256([]byte(credential))
	if hit, ok := tokens.Load(key); ok && time.Now().Before(hit.(cachedToken).until) {
		return hit.(cachedToken).value, nil
	}
	value, err := issue(ctx)
	if err != nil {
		return "", err
	}
	tokens.Store(key, cachedToken{value: value, until: time.Now().Add(lifetime)})
	return value, nil
}

func forget(credential string) {
	tokens.Delete(sha256.Sum256([]byte(credential)))
}

// signJWT signs claims with an EC P-256 (ES256) or RSA (RS256) key.
func signJWT(key crypto.Signer, header, claims map[string]any) (string, error) {
	header["alg"] = "RS256"
	if _, ok := key.(*ecdsa.PrivateKey); ok {
		header["alg"] = "ES256"
	}
	h, err := json.Marshal(header)
	if err != nil {
		return "", err
	}
	c, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signing := enc.EncodeToString(h) + "." + enc.EncodeToString(c)
	digest := sha256.Sum256([]byte(signing))
	var sig []byte
	switch key := key.(type) {
	case *ecdsa.PrivateKey:
		r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
		if err != nil {
			return "", err
		}
		sig = make([]byte, 64)
		r.FillBytes(sig[:32])
		s.FillBytes(sig[32:])
	case *rsa.PrivateKey:
		if sig, err = rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:]); err != nil {
			return "", err
		}
	}
	return signing + "." + enc.EncodeToString(sig), nil
}

// parseKey reads the PKCS#8 PEM both Apple and Google hand out.
func parseKey[K crypto.Signer](text string) (K, error) {
	var none K
	block, _ := pem.Decode([]byte(text))
	if block == nil {
		return none, errors.New("push: the key is not a PEM private key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return none, errors.New("push: the key is not a PKCS#8 private key")
	}
	key, ok := parsed.(K)
	if !ok {
		return none, errors.New("push: the key is of the wrong kind")
	}
	return key, nil
}
