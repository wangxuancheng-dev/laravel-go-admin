package actions

import (
	"crypto/sha256"
	"encoding/hex"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/str"
	"go.laravel.com/web"

	"app/models"
)

// KnownDeviceCookie names the browser across sign-ins and accounts; its hash
// is kept per user in known_devices.
const KnownDeviceCookie = "known_device"

// KnownDeviceKeep is how long a browser that hasn't signed in stays known.
const KnownDeviceKeep = 365 * 24 * time.Hour

const (
	// deviceCookieKey holds a new browser token until the response sets it.
	deviceCookieKey = "auth.device_cookie"
	// newDeviceKey marks a sign-in from a browser the user hasn't used, for
	// the response to report.
	newDeviceKey   = "auth.new_device"
	deviceTokenLen = 40
)

// recognizeDevice returns the known device of the browser signing in as
// userID, recording it when the user hasn't used it. isNew is false for the
// first browser a user is ever seen on: there is nothing to compare it with.
func recognizeDevice(r *web.Request, userID int64) (id int64, isNew bool, err error) {
	token := browserToken(r)
	if token == "" {
		token = str.Random(deviceTokenLen)
		r.Session().Put(deviceCookieKey, token)
	}
	hash := tokenHash(token)
	now := date.Now(r)
	known, err := model.Query[models.KnownDevice]().Where("user_id", "=", userID).Where("token_hash", "=", hash).First(r)
	if err == nil {
		_, err = db.Table("known_devices").WhereEq("id", known.ID).Update(r, db.Values{"last_seen_at": now})
		return known.ID, false, err
	}
	if !db.IsNotFound(err) {
		return 0, false, err
	}
	seen, err := model.Query[models.KnownDevice]().Where("user_id", "=", userID).Count(r)
	if err != nil {
		return 0, false, err
	}
	row := models.KnownDevice{UserID: userID, TokenHash: hash, LastSeenAt: now}
	if err := model.Create(r, &row); err != nil {
		return 0, false, err
	}
	return row.ID, seen > 0, nil
}

// PullDeviceCookie returns the browser token a sign-in made, once, for the
// response to set.
func PullDeviceCookie(r *web.Request) (string, bool) {
	token, ok := r.Session().Value[string](deviceCookieKey)
	if ok {
		r.Session().Forget(deviceCookieKey)
	}
	return token, ok
}

// PullNewDevice reports, once, whether this request signed in on a browser
// the user hadn't used.
func PullNewDevice(r *web.Request) bool {
	_, ok := r.Session().Value[bool](newDeviceKey)
	if ok {
		r.Session().Forget(newDeviceKey)
	}
	return ok
}

// forgetOtherKnownDevices makes every browser of userID but this request's
// unknown again, so signing in on them is reported: their sessions were ended
// for a reason, such as a leaked password.
func forgetOtherKnownDevices(r *web.Request, userID int64) error {
	q := model.Query[models.KnownDevice]().Where("user_id", "=", userID)
	if token := browserToken(r); token != "" {
		q = q.Where("token_hash", "!=", tokenHash(token))
	}
	_, err := q.Delete(r)
	return err
}

func browserToken(r *web.Request) string {
	c, err := r.Cookie(KnownDeviceCookie)
	if err != nil || len(c.Value) != deviceTokenLen {
		return ""
	}
	return c.Value
}

func tokenHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}
