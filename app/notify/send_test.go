package notify

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"backend/http/awsses"
)

type fakeSender struct {
	mu    sync.Mutex
	calls []awsses.Message
	errs  []error
}

func (f *fakeSender) Send(_ context.Context, m awsses.Message) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.calls = append(f.calls, m)
	if len(f.errs) == 0 {
		return nil
	}

	err := f.errs[0]
	f.errs = f.errs[1:]

	return err
}

func fastRetry(t *testing.T) {
	t.Helper()

	old := retryBackoff
	retryBackoff = []time.Duration{time.Millisecond, time.Millisecond}
	t.Cleanup(func() { retryBackoff = old })
}

func TestSendRetriesTransientFailure(t *testing.T) {
	fastRetry(t)

	s := &fakeSender{errs: []error{errors.New("timeout"), errors.New("timeout")}}
	n := &Notifier{sender: s}

	if err := n.send(context.Background(), awsses.Message{To: "a@example.test"}); err != nil {
		t.Fatalf("expected success on third attempt, got %v", err)
	}

	if len(s.calls) != 3 {
		t.Fatalf("expected 3 attempts, got %d", len(s.calls))
	}
}

func TestSendGivesUpAfterRetries(t *testing.T) {
	fastRetry(t)

	boom := errors.New("down")
	s := &fakeSender{errs: []error{boom, boom, boom, boom}}
	n := &Notifier{sender: s}

	if err := n.send(context.Background(), awsses.Message{To: "a@example.test"}); err == nil {
		t.Fatal("expected an error")
	}

	if len(s.calls) != 3 {
		t.Fatalf("expected 3 attempts, got %d", len(s.calls))
	}
}

func TestSendDropsAttachmentOnRejectionWithoutRetrying(t *testing.T) {
	fastRetry(t)

	s := &fakeSender{errs: []error{awsses.ErrRejected}}
	n := &Notifier{sender: s}
	m := awsses.Message{To: "a@example.test", Attachments: []awsses.Attachment{{Filename: "invite.ics"}}}

	if err := n.send(context.Background(), m); err != nil {
		t.Fatalf("expected the attachment-less retry to succeed, got %v", err)
	}

	if len(s.calls) != 2 || len(s.calls[1].Attachments) != 0 {
		t.Fatalf("expected one rejected call then one without attachments, got %+v", s.calls)
	}
}

func TestDeliverSendsEveryMessage(t *testing.T) {
	s := &fakeSender{}
	n := &Notifier{sender: s}
	msgs := make([]awsses.Message, 10)

	for i := range msgs {
		msgs[i] = awsses.Message{To: "a@example.test"}
	}

	n.deliver(context.Background(), "test", msgs)

	if len(s.calls) != len(msgs) {
		t.Fatalf("expected %d sends, got %d", len(msgs), len(s.calls))
	}
}
