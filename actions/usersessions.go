package actions

import (
	"cmp"
	"context"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/db"
	"go.laravel.com/model"
	"go.laravel.com/web"

	"app/internal/loginsec"
	"app/internal/tenancy"
	"app/internal/useragent"
	"app/models"
)

// deviceKey holds the user_sessions row of the browser this session is on.
const deviceKey = "auth.device"

// DeviceSession is one signed-in browser as the profile and user pages list it.
type DeviceSession struct {
	ID           int64     `json:"id"`
	Browser      string    `json:"browser"`
	OS           string    `json:"os"`
	IPAddress    string    `json:"ip_address"`
	SignedInAt   time.Time `json:"signed_in_at"`
	LastActiveAt time.Time `json:"last_active_at"`
	Current      bool      `json:"current"`
}

// CurrentDevice returns this session's user_sessions row, or 0 for none.
func CurrentDevice(r *web.Request) int64 {
	id, _ := r.Session().Value[int64](deviceKey)
	return id
}

// startDevice records the browser that just signed in as userID, in place of
// whatever row this session was on before. signIn is false for a session that
// signed in before rows were kept: it is no news to report.
func startDevice(r *web.Request, userID int64, signIn bool) error {
	if old := CurrentDevice(r); old != 0 {
		if _, err := model.Query[models.UserSession]().Where("id", "=", old).Delete(r); err != nil {
			return err
		}
	}
	known, isNew, err := recognizeDevice(r, userID)
	if err != nil {
		return err
	}
	if signIn && isNew {
		r.Session().Put(newDeviceKey, true)
	}
	row := models.UserSession{UserID: userID, KnownDeviceID: &known, LastActiveAt: date.Now(r)}
	if ip := r.IP(); ip != "" {
		row.IPAddress = &ip
	}
	if ua := r.Header.Get("User-Agent"); ua != "" {
		ua = ua[:min(len(ua), 500)]
		row.UserAgent = &ua
	}
	if err := model.Create(r, &row); err != nil {
		return err
	}
	r.Session().Put(deviceKey, row.ID)
	_, err = tenancy.Cache(r).Add(r, deviceActivityKey(row.ID), true, activityInterval)
	return err
}

// KeepDevice reports whether this browser was signed out on its own, by the
// user or an administrator deleting its row. A session restored by a
// remember-me cookie takes the row carried in the signed-in cookie; one with
// neither, from before rows were kept, starts a row.
func KeepDevice(r *web.Request, userID, carried int64) (signedOut bool, err error) {
	id := CurrentDevice(r)
	if id == 0 {
		if carried == 0 {
			return false, startDevice(r, userID, false)
		}
		id = carried
	}
	n, err := model.Query[models.UserSession]().Where("id", "=", id).Where("user_id", "=", userID).Count(r)
	if err != nil || n == 0 {
		return err == nil, err
	}
	r.Session().Put(deviceKey, id)
	return false, nil
}

// TouchDevice records this browser's latest request and address, at most
// once per activityInterval.
func TouchDevice(r *web.Request) error {
	id := CurrentDevice(r)
	if id == 0 {
		return nil
	}
	first, err := tenancy.Cache(r).Add(r, deviceActivityKey(id), true, activityInterval)
	if err != nil || !first {
		return err
	}
	values := db.Values{"last_active_at": date.Now(r)}
	if ip := r.IP(); ip != "" {
		values["ip_address"] = ip
	}
	_, err = db.Table("user_sessions").WhereEq("id", id).Update(r, values)
	return err
}

// EndCurrentDevice drops this browser from the list as it signs out.
func EndCurrentDevice(r *web.Request) {
	id := CurrentDevice(r)
	if id == 0 {
		return
	}
	if _, err := model.Query[models.UserSession]().Where("id", "=", id).Delete(r); err != nil {
		slog.ErrorContext(r, "Signed-in browser couldn't be removed.", "error", err)
	}
	r.Session().Forget(deviceKey)
}

// EndDevice signs one of userID's browsers out, and forgets it: signing in on
// it again is reported to the user.
func EndDevice(ctx context.Context, userID, id int64) (models.UserSession, error) {
	row, err := model.Query[models.UserSession]().Where("user_id", "=", userID).Find(ctx, id)
	if err != nil {
		return row, err
	}
	if err := model.Delete(ctx, &row); err != nil {
		return row, err
	}
	if row.KnownDeviceID != nil {
		_, err = model.Query[models.KnownDevice]().Where("id", "=", *row.KnownDeviceID).Delete(ctx)
	}
	return row, err
}

// EndOtherDevices drops every browser of userID but this request's, for when
// their other sessions are ended, and forgets them.
func EndOtherDevices(r *web.Request, userID int64) error {
	q := model.Query[models.UserSession]().Where("user_id", "=", userID)
	// API requests have no session, and no session user to keep.
	if r.HasSession() {
		if current := models.CurrentUser(r); current != nil && current.ID == userID && CurrentDevice(r) != 0 {
			q = q.Where("id", "!=", CurrentDevice(r))
		}
	}
	if _, err := q.Delete(r); err != nil {
		return err
	}
	return forgetOtherKnownDevices(r, userID)
}

// ListDevices returns userID's signed-in browsers, this one first, then the
// latest.
func ListDevices(r *web.Request, userID int64) ([]DeviceSession, error) {
	rows, err := model.Query[models.UserSession]().Where("user_id", "=", userID).
		OrderByDesc("last_active_at").OrderByDesc("id").Get(r)
	if err != nil {
		return nil, err
	}
	current := CurrentDevice(r)
	out := make([]DeviceSession, 0, len(rows))
	for _, row := range rows {
		d := DeviceSession{ID: row.ID, SignedInAt: row.CreatedAt, LastActiveAt: row.LastActiveAt, Current: row.ID == current}
		if row.UserAgent != nil {
			parsed := useragent.Parse(*row.UserAgent)
			d.Browser, d.OS = parsed.Browser, parsed.OS
		}
		if row.IPAddress != nil {
			d.IPAddress = *row.IPAddress
		}
		out = append(out, d)
	}
	slices.SortStableFunc(out, func(a, b DeviceSession) int {
		return cmp.Compare(btoi(b.Current), btoi(a.Current))
	})
	return out, nil
}

// PruneDevices deletes the rows of sign-ins older than the console's maximum
// session age and its grace, as those browsers are signed out by then, and
// forgets browsers unused for KnownDeviceKeep.
func PruneDevices(ctx context.Context) (int64, error) {
	now := date.Now(ctx)
	sessions, err := model.Query[models.UserSession]().
		Where("created_at", "<", now.Add(-loginsec.SessionMaxAge(ctx)-loginsec.SessionGrace)).Delete(ctx)
	if err != nil {
		return sessions, err
	}
	known, err := model.Query[models.KnownDevice]().Where("last_seen_at", "<", now.Add(-KnownDeviceKeep)).Delete(ctx)
	return sessions + known, err
}

func deviceActivityKey(id int64) string {
	return "device-activity:" + strconv.FormatInt(id, 10)
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}
