package sms

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"encoding/base64"
	"encoding/json/v2"
	"net/url"
	"slices"
	"strings"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"
	"go.laravel.com/str"
)

type aliyunAnswer struct {
	Code    string `json:"Code"`
	Message string `json:"Message"`
}

// retryable are the codes worth another attempt: a limit that lifts, and the
// gateway's own faults. Anything else is a request that will fail again.
var aliyunRetryable = []string{"isv.BUSINESS_LIMIT_CONTROL", "isp.SYSTEM_ERROR", "isp.SERVICE_UNAVAILABLE", "ServiceUnavailable", "Throttling.User"}

func (c Config) sendAliyun(ctx context.Context, phone string, message Message) error {
	params := map[string]string{}
	for _, p := range message.Params {
		params[p.Name] = p.Value
	}
	encoded, err := json.Marshal(params)
	if err != nil {
		return &Error{Provider: Aliyun, Description: err.Error(), permanent: true}
	}

	form := url.Values{
		"AccessKeyId":      {c.AliyunAccessKeyID},
		"Action":           {"SendSms"},
		"Format":           {"JSON"},
		"PhoneNumbers":     {aliyunNumber(phone)},
		"RegionId":         {"cn-hangzhou"},
		"SignName":         {c.SignName},
		"SignatureMethod":  {"HMAC-SHA1"},
		"SignatureNonce":   {str.Random(32)},
		"SignatureVersion": {"1.0"},
		"TemplateCode":     {message.Template},
		"TemplateParam":    {string(encoded)},
		"Timestamp":        {date.Now(ctx).UTC().Format("2006-01-02T15:04:05Z")},
		"Version":          {"2017-05-25"},
	}
	form.Set("Signature", aliyunSignature(c.AliyunAccessKeySecret, form))

	res, err := httpclient.Form(form).Post(ctx, c.AliyunEndpoint+"/")
	if err != nil {
		return &Error{Provider: Aliyun, Description: err.Error()}
	}
	got, err := res.JSON[aliyunAnswer]()
	if err != nil {
		return &Error{Provider: Aliyun, Description: err.Error()}
	}
	if got.Code != "OK" {
		return &Error{Provider: Aliyun, Code: got.Code, Description: got.Message, permanent: !slices.Contains(aliyunRetryable, got.Code)}
	}

	return nil
}

// aliyunNumber writes a number the way SendSms takes it: eleven digits for
// the mainland, and the country code then the number for anywhere else.
func aliyunNumber(e164 string) string {
	if rest, ok := strings.CutPrefix(e164, "+86"); ok {
		return rest
	}

	return strings.TrimPrefix(e164, "+")
}

// aliyunSignature signs form with the RPC signature v1: HMAC-SHA1 over the
// sorted, percent-encoded parameters, keyed by the secret and an ampersand.
func aliyunSignature(secret string, form url.Values) string {
	keys := make([]string, 0, len(form))
	for key := range form {
		keys = append(keys, key)
	}
	slices.Sort(keys)

	pairs := make([]string, len(keys))
	for i, key := range keys {
		pairs[i] = aliyunEscape(key) + "=" + aliyunEscape(form.Get(key))
	}
	toSign := "POST&" + aliyunEscape("/") + "&" + aliyunEscape(strings.Join(pairs, "&"))

	mac := hmac.New(sha1.New, []byte(secret+"&"))
	mac.Write([]byte(toSign))

	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func aliyunEscape(s string) string {
	return strings.NewReplacer("+", "%20", "*", "%2A", "%7E", "~").Replace(url.QueryEscape(s))
}
