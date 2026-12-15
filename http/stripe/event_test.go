package stripe

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"testing"
	"time"
)

func TestVerifyInvoiceEvent(t *testing.T) {
	c := &client{webhookSecret: "whsec_test"}
	now := time.Date(2026, 4, 1, 0, 0, 0, 0, time.UTC)
	payload := []byte(`{"id":"evt_1","type":"invoice.paid","account":"acct_1","data":{"object":{"id":"in_9","subscription":"sub_7","amount_paid":9000,"currency":"usd","payment_intent":"pi_3","billing_reason":"subscription_cycle","lines":{"data":[{"period":{"start":1775001600,"end":1777593600}}]}}}}`)

	ts := strconv.FormatInt(now.Unix(), 10)
	mac := hmac.New(sha256.New, []byte("whsec_test"))
	mac.Write([]byte(ts + "."))
	mac.Write(payload)

	ev, err := c.VerifyEvent(payload, "t="+ts+",v1="+hex.EncodeToString(mac.Sum(nil)), now)
	if err != nil {
		t.Fatal(err)
	}

	if ev.Type != EventInvoicePaid || ev.InvoiceID != "in_9" || ev.SubscriptionID != "sub_7" || ev.AmountPaidCents != 9000 || ev.PaymentIntentID != "pi_3" || ev.BillingReason != "subscription_cycle" {
		t.Errorf("event: %+v", ev)
	}

	if ev.PeriodStart.Unix() != 1775001600 || ev.PeriodEnd.Unix() != 1777593600 {
		t.Errorf("period: %v - %v", ev.PeriodStart, ev.PeriodEnd)
	}
}
