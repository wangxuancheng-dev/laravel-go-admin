package push

import (
	"context"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"time"

	"go.laravel.com/httpclient"
)

// googleToken is where a service account signs in. The account's file names an
// address too, but whoever uploads it must not choose where the server calls.
const googleToken = "https://oauth2.googleapis.com/token"

// FCMAccount is what a Firebase service account's JSON file is read for.
type FCMAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
}

// ParseFCMAccount reads a service account's JSON file and checks it can sign.
func ParseFCMAccount(file string) (FCMAccount, error) {
	var a FCMAccount
	if err := json.Unmarshal([]byte(file), &a); err != nil {
		return a, errors.New("push: the service account is not a JSON file")
	}
	if a.ProjectID == "" || a.ClientEmail == "" {
		return a, errors.New("push: the service account names no project or email")
	}
	_, err := parseKey[*rsa.PrivateKey](a.PrivateKey)
	return a, err
}

// SendFCM sends m through Firebase's HTTP v1 API.
func SendFCM(ctx context.Context, a FCMAccount, device string, m Message) error {
	credential := FCM + a.ClientEmail + a.PrivateKey
	bearer, err := cached(ctx, credential, 50*time.Minute, a.signIn)
	if err != nil {
		return err
	}
	res, err := httpclient.Token(bearer).JSON(map[string]any{"message": map[string]any{
		"token":        device,
		"notification": map[string]string{"title": m.Title, "body": m.Body},
		"data":         map[string]string{"path": m.Path},
		"android":      map[string]string{"priority": "HIGH"},
	}}).Post(ctx, "https://fcm.googleapis.com/v1/projects/"+url.PathEscape(a.ProjectID)+"/messages:send")
	if err != nil {
		return err
	}
	if res.Successful() {
		return nil
	}
	answer, _ := res.JSON[struct {
		Error struct {
			Status  string `json:"status"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}]()
	for _, d := range answer.Error.Details {
		if d.ErrorCode == "UNREGISTERED" || d.ErrorCode == "SENDER_ID_MISMATCH" {
			return ErrGone
		}
	}
	if res.Status == http.StatusUnauthorized {
		forget(credential)
	}
	return &Error{Service: FCM, Status: res.Status, Reason: answer.Error.Status}
}

func (a FCMAccount) signIn(ctx context.Context) (string, error) {
	key, err := parseKey[*rsa.PrivateKey](a.PrivateKey)
	if err != nil {
		return "", err
	}
	now := time.Now()
	assertion, err := signJWT(key, map[string]any{"typ": "JWT"}, map[string]any{
		"iss": a.ClientEmail, "aud": googleToken, "iat": now.Unix(), "exp": now.Add(time.Hour).Unix(),
		"scope": "https://www.googleapis.com/auth/firebase.messaging",
	})
	if err != nil {
		return "", err
	}
	res, err := httpclient.Form(url.Values{
		"grant_type": {"urn:ietf:params:oauth:grant-type:jwt-bearer"}, "assertion": {assertion},
	}).Post(ctx, googleToken)
	if err != nil {
		return "", err
	}
	answer, _ := res.JSON[struct {
		AccessToken string `json:"access_token"`
		Error       string `json:"error"`
	}]()
	if !res.Successful() || answer.AccessToken == "" {
		return "", &Error{Service: FCM, Status: res.Status, Reason: answer.Error}
	}
	return answer.AccessToken, nil
}
