package stripebilling

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestVerifyAndParseAcceptsAnyMatchingV1Signature(t *testing.T) {
	secret := "whsec_test"
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{}}}`)
	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "." + string(payload)))
	good := hex.EncodeToString(mac.Sum(nil))

	header := "t=" + ts + ",v1=deadbeef,v1=" + good
	ev, err := VerifyAndParse(secret, payload, header)
	if err != nil {
		t.Fatalf("expected match on second v1: %v", err)
	}
	if ev.ID != "evt_1" {
		t.Fatalf("event=%+v", ev)
	}

	if _, err := VerifyAndParse(secret, payload, "t="+ts+",v1=deadbeef,v1=cafebabe"); err == nil {
		t.Fatal("expected mismatch when no v1 matches")
	}
}
