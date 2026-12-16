package stripe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestVerifyCheckoutEvent(t *testing.T) {
	c := &client{webhookSecret: "whsec_test"}
	now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed","account":"acct_1","data":{"object":{"id":"cs_9"}}}`)

	ts := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte("whsec_test"))
	mac.Write([]byte(ts + "."))
	mac.Write(payload)

	ev, err := c.VerifyEvent(payload, "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)), now)
	if err != nil {
		t.Fatal(err)
	}

	if ev.ID != "evt_1" || ev.Type != EventCheckoutCompleted || ev.Account != "acct_1" || ev.ObjectID != "cs_9" {
		t.Errorf("event: %+v", ev)
	}
}
