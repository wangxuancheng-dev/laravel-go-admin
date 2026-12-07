package sms

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
)

type tencentRequest struct {
	PhoneNumberSet   []string `json:"PhoneNumberSet"`
	SmsSdkAppID      string   `json:"SmsSdkAppId"`
	SignName         string   `json:"SignName"`
	TemplateID       string   `json:"TemplateId"`
	TemplateParamSet []string `json:"TemplateParamSet"`
}

type tencentAnswer struct {
	Response struct {
		Error *struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"Error"`
		SendStatusSet []struct {
			Code    string `json:"Code"`
			Message string `json:"Message"`
		} `json:"SendStatusSet"`
	} `json:"Response"`
}

var tencentRetryable = []string{"RequestLimitExceeded", "InternalError", "ServiceUnavailable"}

func (c Config) sendTencent(ctx context.Context, phone string, message Message) error {
	values := make([]string, len(message.Params))
	for i, p := range message.Params {
		values[i] = p.Value
	}
	body, err := json.Marshal(tencentRequest{
		PhoneNumberSet:   []string{phone},
		SmsSdkAppID:      c.TencentAppID,
		SignName:         c.SignName,
		TemplateID:       message.Template,
		TemplateParamSet: values,
	})
	if err != nil {
		return &Error{Provider: Tencent, Description: err.Error(), permanent: true}
	}
	endpoint, err := url.Parse(c.TencentEndpoint)
	if err != nil {
		return &Error{Provider: Tencent, Description: err.Error(), permanent: true}
	}

	now := date.Now(ctx).UTC()
	timestamp := strconv.FormatInt(now.Unix(), 10)
	authorization := tencentAuthorization(c.TencentSecretID, c.TencentSecretKey, endpoint.Host, body, now.Unix())

	res, err := httpclient.
		Header("Authorization", authorization).
		Header("X-TC-Action", "SendSms").
		Header("X-TC-Version", "2021-01-11").
		Header("X-TC-Region", c.TencentRegion).
		Header("X-TC-Timestamp", timestamp).
		Body(body, "application/json; charset=utf-8").
		Post(ctx, c.TencentEndpoint+"/")
	if err != nil {
		return &Error{Provider: Tencent, Description: err.Error()}
	}
	got, err := res.JSON[tencentAnswer]()
	if err != nil {
		return &Error{Provider: Tencent, Description: err.Error()}
	}
	if failure := got.Response.Error; failure != nil {
		return &Error{Provider: Tencent, Code: failure.Code, Description: failure.Message, permanent: tencentPermanent(failure.Code)}
	}
	for _, status := range got.Response.SendStatusSet {
		if !strings.EqualFold(status.Code, "Ok") {
			return &Error{Provider: Tencent, Code: status.Code, Description: status.Message, permanent: tencentPermanent(status.Code)}
		}
	}
	if len(got.Response.SendStatusSet) == 0 {
		return &Error{Provider: Tencent, Description: "the answer holds no send status"}
	}

	return nil
}

func tencentPermanent(code string) bool {
	return !slices.ContainsFunc(tencentRetryable, func(retry string) bool { return strings.HasPrefix(code, retry) })
}

// tencentAuthorization signs a SendSms request with TC3-HMAC-SHA256, over the
// content type, host and action headers.
func tencentAuthorization(id, key, host string, body []byte, unix int64) string {
	const service, signed = "sms", "content-type;host;x-tc-action"

	day := tencentDay(unix)
	canonical := "POST\n/\n\n" +
		"content-type:application/json; charset=utf-8\n" +
		"host:" + host + "\n" +
		"x-tc-action:sendsms\n\n" +
		signed + "\n" +
		sha256Hex(body)
	scope := day + "/" + service + "/tc3_request"
	toSign := "TC3-HMAC-SHA256\n" + strconv.FormatInt(unix, 10) + "\n" + scope + "\n" + sha256Hex([]byte(canonical))

	secret := hmacSHA256([]byte("TC3"+key), day)
	secret = hmacSHA256(secret, service)
	secret = hmacSHA256(secret, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(secret, toSign))

	return "TC3-HMAC-SHA256 Credential=" + id + "/" + scope + ", SignedHeaders=" + signed + ", Signature=" + signature
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, data string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(data))

	return mac.Sum(nil)
}

func tencentDay(unix int64) string {
	return time.Unix(unix, 0).UTC().Format("2006-01-02")
}
