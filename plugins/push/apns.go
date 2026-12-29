package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"errors"
	"regexp"
	"time"

	"go.laravel.com/httpclient"
)

// APNsConfig is an app's token-based APNs credential from the Apple developer
// account.
type APNsConfig struct {
	// Key is the .p8 file's text.
	Key    string
	KeyID  string
	TeamID string
	// BundleID is the app's bundle identifier.
	BundleID string
}

var apnsToken = regexp.MustCompile(`^[0-9A-Fa-f]{64,200}$`)

// Check reports whether the key can sign.
func (c APNsConfig) Check() error {
	key, err := parseKey[*ecdsa.PrivateKey](c.Key)
	if err == nil && key.Curve != elliptic.P256() {
		return errors.New("push: the APNs key is not a P-256 key")
	}
	return err
}

// SendAPNs sends m to an app from the App Store or TestFlight.
func SendAPNs(ctx context.Context, c APNsConfig, device string, m Message) error {
	// The device goes into the request path.
	if !apnsToken.MatchString(device) {
		return ErrGone
	}
	credential := APNs + c.TeamID + c.KeyID + c.Key
	// Apple takes a token for an hour, and wants it kept at least 20 minutes.
	bearer, err := cached(ctx, credential, 40*time.Minute, func(context.Context) (string, error) {
		if err := c.Check(); err != nil {
			return "", err
		}
		key, _ := parseKey[*ecdsa.PrivateKey](c.Key)
		return signJWT(key, map[string]any{"kid": c.KeyID}, map[string]any{"iss": c.TeamID, "iat": time.Now().Unix()})
	})
	if err != nil {
		return err
	}
	res, err := httpclient.JSON(map[string]any{
		"aps":  map[string]any{"alert": map[string]string{"title": m.Title, "body": m.Body}, "sound": "default"},
		"path": m.Path,
	}).
		Header("Authorization", "bearer "+bearer).
		Header("apns-topic", c.BundleID).
		Header("apns-push-type", "alert").
		Post(ctx, "https://api.push.apple.com/3/device/"+device)
	if err != nil {
		return err
	}
	if res.Successful() {
		return nil
	}
	answer, _ := res.JSON[struct {
		Reason string `json:"reason"`
	}]()
	switch answer.Reason {
	case "Unregistered", "BadDeviceToken", "DeviceTokenNotForTopic", "ExpiredToken":
		return ErrGone
	case "ExpiredProviderToken":
		forget(credential)
	}
	return &Error{Service: APNs, Status: res.Status, Reason: answer.Reason}
}
