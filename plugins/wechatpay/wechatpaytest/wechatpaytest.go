// Package wechatpaytest signs and encrypts WeChat Pay notifications, and
// checks request signatures, so tests can play WeChat without the network.
package wechatpaytest

import (
	"crypto"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"sync"
	"testing"
	"time"
)

const (
	// APIV3Key is a valid 32-byte APIv3 key.
	APIV3Key = "0123456789abcdef0123456789abcdef"
	// PlatformKeyID is the serial notifications carry.
	PlatformKeyID = "PUB_KEY_ID_0000000000000000000000TEST"
	// SerialNo is the merchant certificate serial.
	SerialNo = "5157F09EFDC096DE15EBE81A47057A72"
)

// Keys are a merchant key pair and a stand-in for WeChat's platform key pair.
type Keys struct {
	MerchantPrivatePEM string
	MerchantPublicPEM  string
	PlatformPublicPEM  string
	platform           *rsa.PrivateKey
}

var (
	once   sync.Once
	shared Keys
)

// NewKeys returns RSA key pairs, generated once per test binary.
func NewKeys(t testing.TB) Keys {
	t.Helper()
	once.Do(func() {
		merchant, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		platform, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		priv, _ := x509.MarshalPKCS8PrivateKey(merchant)
		mpub, _ := x509.MarshalPKIXPublicKey(&merchant.PublicKey)
		ppub, _ := x509.MarshalPKIXPublicKey(&platform.PublicKey)
		shared = Keys{
			MerchantPrivatePEM: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: priv})),
			MerchantPublicPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: mpub})),
			PlatformPublicPEM:  string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: ppub})),
			platform:           platform,
		}
	})
	return shared
}

// Notification builds a signed, encrypted payment notification for the
// transaction fields in tx, as WeChat would POST it.
func (k Keys) Notification(apiV3Key string, tx map[string]any) ([]byte, http.Header) {
	plain, _ := json.Marshal(tx)
	nonce := "0123456789ab"
	associated := "transaction"
	block, _ := aes.NewCipher([]byte(apiV3Key))
	gcm, _ := cipher.NewGCM(block)
	sealed := gcm.Seal(nil, []byte(nonce), plain, []byte(associated))
	body, _ := json.Marshal(map[string]any{
		"id":            "evt-1",
		"event_type":    "TRANSACTION.SUCCESS",
		"resource_type": "encrypt-resource",
		"resource": map[string]any{
			"algorithm":       "AEAD_AES_256_GCM",
			"ciphertext":      base64.StdEncoding.EncodeToString(sealed),
			"associated_data": associated,
			"nonce":           nonce,
		},
	})
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	reqNonce := "notify-nonce"
	sum := sha256.Sum256([]byte(ts + "\n" + reqNonce + "\n" + string(body) + "\n"))
	sig, _ := rsa.SignPKCS1v15(rand.Reader, k.platform, crypto.SHA256, sum[:])
	header := http.Header{}
	header.Set("Wechatpay-Timestamp", ts)
	header.Set("Wechatpay-Nonce", reqNonce)
	header.Set("Wechatpay-Signature", base64.StdEncoding.EncodeToString(sig))
	header.Set("Wechatpay-Serial", PlatformKeyID)
	header.Set("Content-Type", "application/json")
	return body, header
}

var authField = regexp.MustCompile(`(\w+)="([^"]*)"`)

// VerifyRequest checks the Authorization header of an API request the
// merchant signed. path includes the query string.
func (k Keys) VerifyRequest(authorization, method, path string, body []byte) error {
	fields := map[string]string{}
	for _, m := range authField.FindAllStringSubmatch(authorization, -1) {
		fields[m[1]] = m[2]
	}
	block, _ := pem.Decode([]byte(k.MerchantPublicPEM))
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return err
	}
	sig, err := base64.StdEncoding.DecodeString(fields["signature"])
	if err != nil {
		return err
	}
	message := method + "\n" + path + "\n" + fields["timestamp"] + "\n" + fields["nonce_str"] + "\n" + string(body) + "\n"
	sum := sha256.Sum256([]byte(message))
	if err := rsa.VerifyPKCS1v15(pub.(*rsa.PublicKey), crypto.SHA256, sum[:], sig); err != nil {
		return fmt.Errorf("bad request signature: %w", err)
	}
	return nil
}
