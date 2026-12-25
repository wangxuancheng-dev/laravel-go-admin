package support

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"go.laravel.com/date"
	"go.laravel.com/httpclient"

	"app/internal/i18n"
)

// Machine translation services, which translate text alone: faster and
// cheaper than a model, though looser with slang and context.
const (
	ProviderDeepL   = "deepl"
	ProviderTencent = "tencent"
)

// deeplLanguages are the target codes DeepL takes, by lower-case BCP 47 tag.
var deeplLanguages = map[string]string{
	"en": "EN-US", "zh": "ZH-HANS", "zh-cn": "ZH-HANS", "zh-hans": "ZH-HANS", "zh-tw": "ZH-HANT", "zh-hk": "ZH-HANT", "zh-hant": "ZH-HANT",
	"ja": "JA", "ko": "KO", "es": "ES", "fr": "FR", "de": "DE", "it": "IT", "pt": "PT-BR", "ru": "RU", "ar": "AR", "id": "ID", "tr": "TR",
}

// tencentLanguages are the target codes Tencent Machine Translation takes.
var tencentLanguages = map[string]string{
	"en": "en", "zh": "zh", "zh-cn": "zh", "zh-hans": "zh", "zh-tw": "zh-TW", "zh-hk": "zh-TW", "zh-hant": "zh-TW",
	"ja": "ja", "ko": "ko", "es": "es", "fr": "fr", "de": "de", "it": "it", "pt": "pt", "ru": "ru", "ar": "ar", "id": "id", "tr": "tr",
	"vi": "vi", "th": "th", "ms": "ms", "hi": "hi",
}

// languageIn is tag's code in codes, trying the whole tag and then its
// language; ok false when the service doesn't translate into it.
func languageIn(codes map[string]string, tag string) (code string, ok bool) {
	tag = strings.ToLower(strings.ReplaceAll(tag, "_", "-"))
	if code, ok = codes[tag]; ok {
		return code, true
	}
	base, _, _ := strings.Cut(tag, "-")
	code, ok = codes[base]
	return code, ok
}

// deepl translates text into language with DeepL; a key ending in ":fx"
// belongs to its free API, which has its own host.
func deepl(ctx context.Context, key, text, language string) (string, error) {
	target, ok := languageIn(deeplLanguages, language)
	if !ok {
		return "", nil
	}
	host := "https://api.deepl.com"
	if strings.HasSuffix(key, ":fx") {
		host = "https://api-free.deepl.com"
	}
	type reply struct {
		Translations []struct {
			Text string `json:"text"`
		} `json:"translations"`
	}
	res, err := httpclient.Header("Authorization", "DeepL-Auth-Key "+key).Timeout(time.Minute).
		JSON(map[string]any{"text": []string{text}, "target_lang": target}).
		PostJSON[reply](ctx, host+"/v2/translate")
	if err != nil || len(res.Translations) == 0 {
		return "", err
	}
	return res.Translations[0].Text, nil
}

const (
	tencentHost    = "tmt.tencentcloudapi.com"
	tencentService = "tmt"
)

// tencent translates text into language with Tencent Machine Translation,
// signing the request with TC3-HMAC-SHA256 as its API v3 asks.
func tencent(ctx context.Context, secretID, secretKey, text, language string) (string, error) {
	target, ok := languageIn(tencentLanguages, language)
	if !ok {
		return "", nil
	}
	payload, err := json.Marshal(map[string]any{"SourceText": text, "Source": "auto", "Target": target, "ProjectId": 0})
	if err != nil {
		return "", err
	}
	now := date.Now(ctx).UTC()
	type reply struct {
		Response struct {
			TargetText string
			Error      *struct{ Code, Message string }
		}
	}
	res, err := httpclient.Headers(map[string]string{
		"Authorization":  tencentAuthorization(secretID, secretKey, payload, now),
		"X-TC-Action":    "TextTranslate",
		"X-TC-Version":   "2018-03-21",
		"X-TC-Region":    "ap-guangzhou",
		"X-TC-Timestamp": strconv.FormatInt(now.Unix(), 10),
	}).Timeout(time.Minute).Body(payload, "application/json; charset=utf-8").
		PostJSON[reply](ctx, "https://"+tencentHost)
	if err != nil {
		return "", err
	}
	// Tencent answers 200 with an Error, such as for a wrong key.
	if e := res.Response.Error; e != nil {
		return "", i18n.NewError("Tencent translation failed: :message", "message", e.Code+" "+e.Message)
	}
	return res.Response.TargetText, nil
}

// tencentAuthorization is the TC3-HMAC-SHA256 Authorization header for a
// TextTranslate request with payload sent at now.
func tencentAuthorization(secretID, secretKey string, payload []byte, now time.Time) string {
	const signed = "content-type;host;x-tc-action"
	canonical := "POST\n/\n\ncontent-type:application/json; charset=utf-8\nhost:" + tencentHost +
		"\nx-tc-action:texttranslate\n\n" + signed + "\n" + sha256Hex(payload)
	day := now.Format("2006-01-02")
	scope := day + "/" + tencentService + "/tc3_request"
	toSign := "TC3-HMAC-SHA256\n" + strconv.FormatInt(now.Unix(), 10) + "\n" + scope + "\n" + sha256Hex([]byte(canonical))
	key := hmacSHA256([]byte("TC3"+secretKey), day)
	key = hmacSHA256(key, tencentService)
	key = hmacSHA256(key, "tc3_request")
	signature := hex.EncodeToString(hmacSHA256(key, toSign))
	return "TC3-HMAC-SHA256 Credential=" + secretID + "/" + scope + ", SignedHeaders=" + signed + ", Signature=" + signature
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

func hmacSHA256(key []byte, message string) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(message))
	return mac.Sum(nil)
}
