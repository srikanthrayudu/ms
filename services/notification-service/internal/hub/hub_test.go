package hub

import (
	"testing"

	notificationv1 "ms/proto/gen/notification/v1"
)

func TestHubSubscribePublishUnsubscribe(t *testing.T) {
	h := New()

	ch1, unsub1 := h.Subscribe("u1")
	ch2, unsub2 := h.Subscribe("u1")
	chOther, unsubOther := h.Subscribe("u2")
	defer unsubOther()

	msg := &notificationv1.Notification{Id: "n1", UserId: "u1", Title: "Arrived"}
	h.Publish("u1", msg)

	if got := <-ch1; got.GetId() != "n1" {
		t.Errorf("ch1 got %q, want n1", got.GetId())
	}
	if got := <-ch2; got.GetId() != "n1" {
		t.Errorf("ch2 got %q, want n1", got.GetId())
	}
	select {
	case extra := <-chOther:
		t.Errorf("u2 received message intended for u1: %+v", extra)
	default:
	}

	unsub1()
	if _, ok := <-ch1; ok {
		t.Error("expected ch1 to be closed after unsub1")
	}

	unsub2()
	// Publishing after all subscribers unsubscribed should be a safe no-op.
	h.Publish("u1", msg)
}
