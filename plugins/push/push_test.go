package push

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"math/big"
	"strings"
	"testing"

	laravel "go.laravel.com"
	"go.laravel.com/httpclienttest"
	"go.laravel.com/laraveltest"
)

const iPhone = "00fc13adff785122b4ad28809a3420982341241421348097878e577c991de8f0"

var hello = Message{Title: "Paid", Body: "Order 7", Path: "/members/orders/7"}

func setUp(t *testing.T) (*laraveltest.Client, *httpclienttest.Fake) {
	t.Helper()
	client := laraveltest.New(t, laravel.Options{Packages: []laravel.Package{New()}})
	return client, httpclienttest.New(client)
}

func pemKey(t *testing.T, key any) string {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func TestAPNsSignsWithTheAppsKeyOnceAndReportsRemovedApps(t *testing.T) {
	client, fake := setUp(t)
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	cfg := APNsConfig{Key: pemKey(t, key), KeyID: "KEY1", TeamID: "TEAM1", BundleID: "com.acme.app"}
	fake.Respond("api.push.apple.com/*", httpclienttest.Status(200))
	for range 2 {
		if err := SendAPNs(client.Context(), cfg, iPhone, hello); err != nil {
			t.Fatal(err)
		}
	}
	sent := fake.Sent()
	if len(sent) != 2 || sent[0].Header.Get("Authorization") != sent[1].Header.Get("Authorization") {
		t.Fatal("want two sends under one token")
	}
	if sent[0].URL != "https://api.push.apple.com/3/device/"+iPhone || sent[0].Header.Get("apns-topic") != "com.acme.app" ||
		!strings.Contains(string(sent[0].Body), `"path":"/members/orders/7"`) {
		t.Fatalf("sent %s %s", sent[0].URL, sent[0].Body)
	}
	parts := strings.Split(strings.TrimPrefix(sent[0].Header.Get("Authorization"), "bearer "), ".")
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if err != nil || len(sig) != 64 || !ecdsa.Verify(&key.PublicKey, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("the token isn't signed by the app's key")
	}
	if err := SendAPNs(client.Context(), cfg, "../../other", hello); !errors.Is(err, ErrGone) {
		t.Fatalf("a malformed device = %v", err)
	}

	client, fake = setUp(t)
	fake.Respond("api.push.apple.com/*", httpclienttest.Text(`{"reason":"Unregistered"}`).WithStatus(410))
	if err := SendAPNs(client.Context(), cfg, iPhone, hello); !errors.Is(err, ErrGone) {
		t.Fatalf("a removed app = %v", err)
	}
}

func TestFCMSignsInWithTheServiceAccount(t *testing.T) {
	client, fake := setUp(t)
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := json.Marshal(map[string]string{
		"project_id": "acme", "client_email": "push@acme.test", "private_key": pemKey(t, key), "token_uri": "https://evil.test",
	})
	account, err := ParseFCMAccount(string(file))
	if err != nil {
		t.Fatal(err)
	}
	fake.Respond("oauth2.googleapis.com/token", httpclienttest.JSON(map[string]any{"access_token": "at"}))
	fake.Respond("fcm.googleapis.com/*", httpclienttest.Status(200))
	if err := SendFCM(client.Context(), account, "device", hello); err != nil {
		t.Fatal(err)
	}
	sent := fake.Sent()
	if len(sent) != 2 || sent[1].URL != "https://fcm.googleapis.com/v1/projects/acme/messages:send" || sent[1].Header.Get("Authorization") != "Bearer at" {
		t.Fatalf("sent %+v", sent)
	}

	client, fake = setUp(t)
	fake.Respond("fcm.googleapis.com/*", httpclienttest.Text(`{"error":{"status":"NOT_FOUND","details":[{"errorCode":"UNREGISTERED"}]}}`).WithStatus(404))
	if err := SendFCM(client.Context(), account, "device", hello); !errors.Is(err, ErrGone) {
		t.Fatalf("a removed app = %v", err)
	}
	if _, err := ParseFCMAccount(`{"project_id":"acme","client_email":"a@b","private_key":"no"}`); err == nil {
		t.Fatal("an account without a key passed")
	}
}

func TestJPushTellsAGoneDeviceFromARefusal(t *testing.T) {
	cfg := JPushConfig{AppKey: "key", MasterSecret: "secret"}
	for body, gone := range map[string]bool{
		`{"error":{"code":1011,"message":"cannot find user"}}`:  true,
		`{"error":{"code":1004,"message":"auth check failed"}}`: false,
	} {
		client, fake := setUp(t)
		fake.Respond("api.jpush.cn/v3/push", httpclienttest.Text(body).WithStatus(400))
		if err := SendJPush(client.Context(), cfg, "device", hello); err == nil || errors.Is(err, ErrGone) != gone {
			t.Errorf("%s = %v", body, err)
		}
		if want := "Basic " + base64.StdEncoding.EncodeToString([]byte("key:secret")); !fake.Sent()[0].HasHeader("Authorization", want) {
			t.Error("not signed in with the app's key")
		}
	}
}
