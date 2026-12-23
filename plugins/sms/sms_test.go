package sms_test

import (
	"context"
	"crypto/hmac"
	"crypto/sha1"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
	"go.laravel.com/notification"

	"plugins/sms"
)

func aliyunConfig(cfg *sms.Config) {
	cfg.Driver = sms.Aliyun
	cfg.SignName = "Acme"
	cfg.CodeTemplate = "SMS_1000"
	cfg.AlertTemplate = "SMS_2000"
	cfg.AliyunAccessKeyID = "LTAI-demo"
	cfg.AliyunAccessKeySecret = "aliyun-secret"
}

func tencentConfig(cfg *sms.Config) {
	cfg.Driver = sms.Tencent
	cfg.SignName = "Acme"
	cfg.CodeTemplate = "3000"
	cfg.AlertTemplate = "4000"
	cfg.TencentSecretID = "AKID-demo"
	cfg.TencentSecretKey = "tencent-secret"
	cfg.TencentAppID = "1400000001"
}

func app(t *testing.T, configure ...func(*sms.Config)) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t,
		laravel.Options{Packages: []laravel.Package{sms.New(configure...)}},
		laraveltest.Env(map[string]string{"CACHE_STORE": "memory"}),
	)
	return client, httpclienttest.New(client).PreventStrayRequests()
}

var aliyunOK = httpclienttest.JSON(map[string]any{"Code": "OK", "Message": "OK", "BizId": "1"})

var tencentOK = httpclienttest.JSON(map[string]any{"Response": map[string]any{
	"SendStatusSet": []map[string]any{{"Code": "Ok", "Message": "send success"}},
}})

func TestAliyunPostsASignedTemplateMessage(t *testing.T) {
	client, fake := app(t, aliyunConfig)
	fake.Respond("dysmsapi.aliyuncs.com/*", aliyunOK)

	if err := sms.From(client.Context()).SendCode(client.Context(), "138 0013 8000", "123456"); err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if len(sent) != 1 || sent[0].URL != "https://dysmsapi.aliyuncs.com/" || sent[0].Method != "POST" {
		t.Fatalf("sent %v", sent)
	}
	form, err := url.ParseQuery(string(sent[0].Body))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"Action": "SendSms", "AccessKeyId": "LTAI-demo", "PhoneNumbers": "13800138000",
		"SignName": "Acme", "TemplateCode": "SMS_1000", "TemplateParam": `{"code":"123456"}`,
	}
	for key, value := range want {
		if form.Get(key) != value {
			t.Errorf("%s = %q, want %q", key, form.Get(key), value)
		}
	}
	if form.Get("Signature") != aliyunSignature("aliyun-secret", form) {
		t.Errorf("the signature does not match the parameters")
	}
}

// aliyunSignature signs form by the documented steps, apart from the package's code.
func aliyunSignature(secret string, form url.Values) string {
	signed := url.Values{}
	for key, values := range form {
		if key != "Signature" {
			signed[key] = values
		}
	}
	canonical := strings.NewReplacer("+", "%20", "*", "%2A", "%7E", "~").Replace(signed.Encode())
	escaped := strings.NewReplacer("+", "%20", "*", "%2A", "%7E", "~").Replace(url.QueryEscape(canonical))
	mac := hmac.New(sha1.New, []byte(secret+"&"))
	mac.Write([]byte("POST&%2F&" + escaped))
	return base64.StdEncoding.EncodeToString(mac.Sum(nil))
}

func TestAliyunSendsInternationalNumbersWithTheirCountryCode(t *testing.T) {
	client, fake := app(t, aliyunConfig)
	fake.Respond("dysmsapi.aliyuncs.com/*", aliyunOK)

	if err := sms.From(client.Context()).SendCode(client.Context(), "+852 6123 4567", "123456"); err != nil {
		t.Fatal(err)
	}

	form, _ := url.ParseQuery(string(fake.Sent()[0].Body))
	if form.Get("PhoneNumbers") != "85261234567" {
		t.Fatalf("PhoneNumbers = %q", form.Get("PhoneNumbers"))
	}
}

func TestAliyunRefusalsAreTypedAndPermanentUnlessTheGatewayCanRecover(t *testing.T) {
	for code, permanent := range map[string]bool{
		"isv.TEMPLATE_MISSING_PARAMETERS": true,
		"isv.SMS_SIGNATURE_ILLEGAL":       true,
		"isv.BUSINESS_LIMIT_CONTROL":      false,
		"isp.SYSTEM_ERROR":                false,
	} {
		t.Run(code, func(t *testing.T) {
			client, fake := app(t, aliyunConfig)
			fake.Respond("dysmsapi.aliyuncs.com/*", httpclienttest.JSON(map[string]any{"Code": code, "Message": "refused"}))

			err := sms.From(client.Context()).SendCode(client.Context(), "13800138000", "123456")

			var refused *sms.Error
			if !errors.As(err, &refused) || refused.Code != code || refused.Permanent() != permanent {
				t.Fatalf("err = %#v", err)
			}
		})
	}
}

func TestTencentPostsASignedJSONRequest(t *testing.T) {
	client, fake := app(t, tencentConfig)
	fake.Respond("sms.tencentcloudapi.com/*", tencentOK)

	err := sms.From(client.Context()).Send(client.Context(), "13800138000", sms.Message{
		Template: "3000", Params: []sms.Param{{Name: "code", Value: "123456"}, {Name: "minutes", Value: "5"}},
	})
	if err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if len(sent) != 1 || sent[0].URL != "https://sms.tencentcloudapi.com/" {
		t.Fatalf("sent %v", sent)
	}
	req := sent[0]
	body, _ := req.JSON[map[string]any]()
	if body["SmsSdkAppId"] != "1400000001" || body["SignName"] != "Acme" || body["TemplateId"] != "3000" ||
		strings.Join(toStrings(body["PhoneNumberSet"]), ",") != "+8613800138000" ||
		strings.Join(toStrings(body["TemplateParamSet"]), ",") != "123456,5" {
		t.Fatalf("body = %v", body)
	}
	for name, value := range map[string]string{"X-TC-Action": "SendSms", "X-TC-Version": "2021-01-11", "X-TC-Region": "ap-guangzhou"} {
		if !req.HasHeader(name, value) {
			t.Errorf("header %s is not %q", name, value)
		}
	}

	unix, _ := strconv.ParseInt(req.Header.Get("X-TC-Timestamp"), 10, 64)
	if want := tencentAuthorization("AKID-demo", "tencent-secret", "sms.tencentcloudapi.com", req.Body, unix); req.Header.Get("Authorization") != want {
		t.Errorf("Authorization = %q\nwant          %q", req.Header.Get("Authorization"), want)
	}
}

func toStrings(v any) []string {
	var out []string
	for _, item := range v.([]any) {
		out = append(out, item.(string))
	}
	return out
}

// tencentAuthorization is TC3-HMAC-SHA256 as the API reference lays it out.
func tencentAuthorization(id, key, host string, body []byte, unix int64) string {
	date := time.Unix(unix, 0).UTC().Format("2006-01-02")
	hash := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }
	sign := func(k []byte, msg string) []byte {
		m := hmac.New(sha256.New, k)
		m.Write([]byte(msg))
		return m.Sum(nil)
	}

	canonical := strings.Join([]string{
		"POST", "/", "",
		"content-type:application/json; charset=utf-8\nhost:" + host + "\nx-tc-action:sendsms\n",
		"content-type;host;x-tc-action",
		hash(body),
	}, "\n")
	scope := date + "/sms/tc3_request"
	toSign := strings.Join([]string{"TC3-HMAC-SHA256", strconv.FormatInt(unix, 10), scope, hash([]byte(canonical))}, "\n")
	signing := sign(sign(sign([]byte("TC3"+key), date), "sms"), "tc3_request")

	return "TC3-HMAC-SHA256 Credential=" + id + "/" + scope + ", SignedHeaders=content-type;host;x-tc-action, Signature=" + hex.EncodeToString(sign(signing, toSign))
}

func TestTencentRefusalsAreTyped(t *testing.T) {
	cases := map[string]struct {
		answer    httpclienttest.Response
		code      string
		permanent bool
	}{
		"request error": {
			httpclienttest.JSON(map[string]any{"Response": map[string]any{"Error": map[string]any{"Code": "AuthFailure.SignatureFailure", "Message": "bad signature"}}}),
			"AuthFailure.SignatureFailure", true,
		},
		"throttled": {
			httpclienttest.JSON(map[string]any{"Response": map[string]any{"Error": map[string]any{"Code": "RequestLimitExceeded", "Message": "slow down"}}}),
			"RequestLimitExceeded", false,
		},
		"a number refused": {
			httpclienttest.JSON(map[string]any{"Response": map[string]any{"SendStatusSet": []map[string]any{{"Code": "InvalidParameterValue.IncorrectPhoneNumber", "Message": "bad number"}}}}),
			"InvalidParameterValue.IncorrectPhoneNumber", true,
		},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client, fake := app(t, tencentConfig)
			fake.Respond("sms.tencentcloudapi.com/*", c.answer)

			err := sms.From(client.Context()).SendCode(client.Context(), "13800138000", "123456")

			var refused *sms.Error
			if !errors.As(err, &refused) || refused.Code != c.code || refused.Permanent() != c.permanent {
				t.Fatalf("err = %#v", err)
			}
		})
	}
}

func twilioConfig(cfg *sms.Config) {
	cfg.Driver = sms.Twilio
	cfg.TwilioAccountSID = "ACdemo"
	cfg.TwilioAuthToken = "twilio-token"
	cfg.TwilioFrom = "+15005550006"
}

var twilioOK = httpclienttest.JSON(map[string]any{"sid": "SM1", "status": "queued"}).WithStatus(201)

func TestTwilioPostsAFreeTextMessageWithBasicAuth(t *testing.T) {
	client, fake := app(t, twilioConfig)
	fake.Respond("api.twilio.com/*", twilioOK)

	if err := sms.From(client.Context()).SendCode(client.Context(), "+1 555 555 0123", "123456"); err != nil {
		t.Fatal(err)
	}

	sent := fake.Sent()
	if len(sent) != 1 || sent[0].URL != "https://api.twilio.com/2010-04-01/Accounts/ACdemo/Messages.json" || sent[0].Method != "POST" {
		t.Fatalf("sent %v", sent)
	}
	form, err := url.ParseQuery(string(sent[0].Body))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"To": "+15555550123", "From": "+15005550006", "Body": "Your verification code is 123456"}
	for key, value := range want {
		if form.Get(key) != value {
			t.Errorf("%s = %q, want %q", key, form.Get(key), value)
		}
	}
	if auth := "Basic " + base64.StdEncoding.EncodeToString([]byte("ACdemo:twilio-token")); sent[0].Header.Get("Authorization") != auth {
		t.Errorf("Authorization = %q", sent[0].Header.Get("Authorization"))
	}
}

func TestTwilioMapsParamsIntoTheBodyByNameAndPosition(t *testing.T) {
	client, fake := app(t, twilioConfig, func(cfg *sms.Config) {
		cfg.SignName = "Acme"
		cfg.CodeTemplate = "{1} is your code, good for {minutes} min ({code})"
	})
	fake.Respond("api.twilio.com/*", twilioOK)
	phones := sms.From(client.Context())

	if err := phones.Send(client.Context(), "+15555550123", sms.Message{
		Template: phones.Config().CodeTemplate, Params: []sms.Param{{Name: "code", Value: "123456"}, {Name: "minutes", Value: "5"}},
	}); err != nil {
		t.Fatal(err)
	}

	form, _ := url.ParseQuery(string(fake.Sent()[0].Body))
	if form.Get("Body") != "[Acme] 123456 is your code, good for 5 min (123456)" {
		t.Fatalf("Body = %q", form.Get("Body"))
	}
}

func TestTwilioAlertsSendTheFullTitleAndBody(t *testing.T) {
	client, fake := app(t, twilioConfig)
	fake.Respond("api.twilio.com/*", twilioOK)

	err := notification.Send(client.Context(), alert{"Tenant operation failed", "backup on acme failed:\ndisk full"},
		notification.Routes{sms.ChannelName: sms.Route{Phone: "+15555550123"}})
	if err != nil {
		t.Fatal(err)
	}

	form, _ := url.ParseQuery(string(fake.Sent()[0].Body))
	if form.Get("Body") != "Tenant operation failed: backup on acme failed:\ndisk full" {
		t.Fatalf("Body = %q", form.Get("Body"))
	}
}

func TestTwilioRefusalsAreTypedAndPermanentUnlessTheGatewayCanRecover(t *testing.T) {
	cases := map[string]struct {
		status    int
		answer    map[string]any
		code      string
		permanent bool
	}{
		"bad number":   {400, map[string]any{"code": 21211, "message": "Invalid 'To' Phone Number", "status": 400}, "21211", true},
		"bad auth":     {401, map[string]any{"code": 20003, "message": "Authenticate", "status": 401}, "20003", true},
		"rate limited": {429, map[string]any{"code": 20429, "message": "Too many requests", "status": 429}, "20429", false},
		"server fault": {503, map[string]any{"message": "unavailable"}, "", false},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			client, fake := app(t, twilioConfig)
			fake.Respond("api.twilio.com/*", httpclienttest.JSON(c.answer).WithStatus(c.status))

			err := sms.From(client.Context()).SendCode(client.Context(), "+15555550123", "123456")

			var refused *sms.Error
			if !errors.As(err, &refused) || refused.Code != c.code || refused.Permanent() != c.permanent {
				t.Fatalf("err = %#v", err)
			}
		})
	}
}

func TestTwilioIsEnabledOnlyWithItsCredentials(t *testing.T) {
	for name, drop := range map[string]func(*sms.Config){
		"sid":   func(cfg *sms.Config) { cfg.TwilioAccountSID = "" },
		"token": func(cfg *sms.Config) { cfg.TwilioAuthToken = "" },
		"from":  func(cfg *sms.Config) { cfg.TwilioFrom = "" },
	} {
		t.Run(name, func(t *testing.T) {
			client, _ := app(t, twilioConfig, drop)
			if sms.From(client.Context()).Enabled() {
				t.Fatal("enabled without a credential")
			}
		})
	}

	cfg, err := (sms.Config{Driver: sms.Twilio, TwilioAccountSID: "AC", TwilioAuthToken: "t", TwilioFrom: "+1500"}).Complete()
	if err != nil || !cfg.Enabled() || cfg.CodeTemplate == "" || cfg.AlertTemplate == "" {
		t.Fatalf("cfg = %+v, %v", cfg, err)
	}
}

func TestAnUnreachableGatewayIsRetried(t *testing.T) {
	client, fake := app(t, aliyunConfig)
	fake.Respond("dysmsapi.aliyuncs.com/*", httpclienttest.FailedConnection())

	err := sms.From(client.Context()).SendCode(client.Context(), "13800138000", "123456")

	var failed *sms.Error
	if !errors.As(err, &failed) || failed.Permanent() {
		t.Fatalf("err = %#v", err)
	}
}

func TestNothingIsSentWithoutADriverOrWithABadNumber(t *testing.T) {
	client, fake := app(t)
	if err := sms.From(client.Context()).SendCode(client.Context(), "13800138000", "123456"); !errors.Is(err, sms.ErrDisabled) {
		t.Fatalf("err = %v", err)
	}

	client, fake = app(t, aliyunConfig)
	for _, phone := range []string{"abc", "12345", "+861380013800"} {
		if err := sms.From(client.Context()).SendCode(client.Context(), phone, "123456"); err == nil {
			t.Errorf("%q was accepted", phone)
		}
	}
	fake.AssertNothingSent()
}

func TestAMissingCredentialLeavesThePackageOff(t *testing.T) {
	client, _ := app(t, func(cfg *sms.Config) { cfg.Driver = sms.Tencent; cfg.SignName = "Acme" })

	if sms.From(client.Context()).Enabled() {
		t.Fatal("enabled without credentials")
	}
}

func TestAnUnknownDriverOrEndpointIsRefusedAtStartup(t *testing.T) {
	if _, err := (sms.Config{Driver: "nexmo"}).Complete(); err == nil {
		t.Error("want an error for an unknown driver")
	}
	if _, err := (sms.Config{Driver: sms.Aliyun, AliyunEndpoint: "dysmsapi.aliyuncs.com"}).Complete(); err == nil {
		t.Error("want an error for an endpoint without a scheme")
	}
}

func TestNormalizesPhoneNumbers(t *testing.T) {
	client, _ := app(t, aliyunConfig)
	phones := sms.From(client.Context())

	for in, want := range map[string]string{
		"13800138000":       "+8613800138000",
		"138-0013-8000":     "+8613800138000",
		"+86 138 0013 8000": "+8613800138000",
		"008613800138000":   "+8613800138000",
		"+1 (555) 555-0123": "+15555550123",
	} {
		if got, err := phones.NormalizePhone(in); err != nil || got != want {
			t.Errorf("NormalizePhone(%q) = %q, %v; want %q", in, got, err, want)
		}
	}
}

type oncall struct{ phone string }

func (o oncall) SMSRoute() sms.Route { return sms.Route{Phone: o.phone} }

type alert struct{ title, body string }

func (a alert) Messages(context.Context, notification.Routes) (notification.Messages, error) {
	return notification.Messages{Channels: []any{sms.Alert(a.title, a.body)}}, nil
}

func TestAlertsGoThroughTheNotificationChannelWithTheAlertTemplate(t *testing.T) {
	client, fake := app(t, aliyunConfig)
	fake.Respond("dysmsapi.aliyuncs.com/*", aliyunOK)

	err := notification.Send(client.Context(), alert{"Tenant operation failed", "backup on acme failed:\ndisk full"},
		notification.Routes{sms.ChannelName: sms.Route{Phone: "13800138000"}})
	if err != nil {
		t.Fatal(err)
	}

	form, _ := url.ParseQuery(string(fake.Sent()[0].Body))
	var params map[string]string
	if err := json.Unmarshal([]byte(form.Get("TemplateParam")), &params); err != nil {
		t.Fatal(err)
	}
	if form.Get("TemplateCode") != "SMS_2000" || params["title"] != "Tenant operation fai" || params["body"] != "backup on acme faile" {
		t.Fatalf("form = %v", form)
	}
}

type oncallAlert struct{}

func (oncallAlert) Messages(context.Context, oncall) (notification.Messages, error) {
	return notification.Messages{Channels: []any{sms.Alert("Hi", "there")}}, nil
}

func TestANotifiableWithoutANumberIsSkipped(t *testing.T) {
	client, fake := app(t, aliyunConfig)

	if err := notification.Send(client.Context(), oncallAlert{}, oncall{}); err != nil {
		t.Fatal(err)
	}
	fake.AssertNothingSent()
}

// memory is a cache.Store stand-in that ignores expiry.
type memory struct {
	mu     sync.Mutex
	values map[string]string
	counts map[string]int64
}

func (m *memory) Get(_ context.Context, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.values[key]
	return v, ok, nil
}

func (m *memory) Put(_ context.Context, key, value string, _ time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.values[key] = value
	return nil
}

func (m *memory) Pull(_ context.Context, key string) (string, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	v, ok := m.values[key]
	delete(m.values, key)
	return v, ok, nil
}

func (m *memory) Forget(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.values, key)
	delete(m.counts, key)
	return nil
}

func (m *memory) Increment(_ context.Context, key string, _ time.Duration) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counts[key]++
	return m.counts[key], nil
}

func newCodes() (sms.Codes, *memory) {
	store := &memory{values: map[string]string{}, counts: map[string]int64{}}
	return sms.Codes{
		Store: store, Key: "tenant:1:sms:login:+8613800138000", AttemptsKey: "tenant:1:sms:login:+8613800138000:attempts",
		TTL: 5 * time.Minute, MaxAttempts: 3,
	}, store
}

func TestACodeWorksOnceAndIsNotKeptInTheCache(t *testing.T) {
	codes, store := newCodes()
	ctx := context.Background()

	code, err := codes.Issue(ctx)
	if err != nil || len(code) != 6 {
		t.Fatalf("code = %q, %v", code, err)
	}
	if stored, _, _ := store.Get(ctx, codes.Key); strings.Contains(stored, code) || len(stored) != 64 {
		t.Fatalf("the cache holds %q", stored)
	}

	if ok, err := codes.Verify(ctx, code); err != nil || !ok {
		t.Fatalf("Verify = %v, %v", ok, err)
	}
	if ok, _ := codes.Verify(ctx, code); ok {
		t.Fatal("a code worked twice")
	}
}

func TestACodeIsLostAfterTooManyWrongGuesses(t *testing.T) {
	codes, _ := newCodes()
	ctx := context.Background()
	code, _ := codes.Issue(ctx)

	for range 3 {
		if ok, _ := codes.Verify(ctx, "000000"); ok && code != "000000" {
			t.Fatal("a wrong code worked")
		}
	}

	if ok, _ := codes.Verify(ctx, code); ok {
		t.Fatal("the right code worked after the guesses ran out")
	}
}

func TestIssuingANewCodeReplacesTheOldOneAndResetsAttempts(t *testing.T) {
	codes, _ := newCodes()
	ctx := context.Background()
	first, _ := codes.Issue(ctx)
	_, _ = codes.Verify(ctx, "wrong")

	second, _ := codes.Issue(ctx)

	if first != second {
		if ok, _ := codes.Verify(ctx, first); ok {
			t.Fatal("the old code still works")
		}
		second, _ = codes.Issue(ctx)
	}
	if ok, err := codes.Verify(ctx, second); err != nil || !ok {
		t.Fatalf("Verify = %v, %v", ok, err)
	}
}
