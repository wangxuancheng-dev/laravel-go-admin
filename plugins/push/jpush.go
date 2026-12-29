package push

import (
	"context"
	"strconv"

	"go.laravel.com/httpclient"
)

// JPushConfig is an app's credential from the JPush console.
type JPushConfig struct {
	AppKey       string
	MasterSecret string
}

// SendJPush sends m to an Android phone by its JPush registration ID.
func SendJPush(ctx context.Context, c JPushConfig, device string, m Message) error {
	res, err := httpclient.BasicAuth(c.AppKey, c.MasterSecret).JSON(map[string]any{
		"platform": []string{"android"},
		"audience": map[string]any{"registration_id": []string{device}},
		"notification": map[string]any{"android": map[string]any{
			"title": m.Title, "alert": m.Body, "extras": map[string]string{"path": m.Path},
		}},
	}).Post(ctx, "https://api.jpush.cn/v3/push")
	if err != nil {
		return err
	}
	if res.Successful() {
		return nil
	}
	answer, _ := res.JSON[struct {
		Error struct {
			Code    int    `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}]()
	// No such device, or none seen for months: the app registers again when opened.
	if answer.Error.Code == 1011 {
		return ErrGone
	}
	return &Error{Service: JPush, Status: res.Status, Reason: strconv.Itoa(answer.Error.Code) + " " + answer.Error.Message}
}
