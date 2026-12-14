package clitest_test

import (
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestAdvancedSignalEventTransferAndAbandonment(t *testing.T) {
	t.Parallel()
	source, control := clitest.SignalWatchSource(clitest.SignalWatchSourceOptions[int]{})
	ctx := t.Context()
	subscription, err := source.Subscribe(ctx, 1, []int{7})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := subscription.Close(); err != nil {
			t.Errorf("close signal subscription: %v", err)
		}
	})
	for range 256 {
		sender := new(cli.SignalSender)
		if err := control.Notify(cli.SignalNotification[int]{
			Signal: 7,
			Sender: sender,
		}); err != nil {
			t.Fatal(err)
		}
		select {
		case event := <-subscription.Events:
			if event.Revision != 1 || event.Notification.Signal != 7 || event.Notification.Sender == nil || event.Notification.Sender == sender {
				t.Fatalf("wrong event transfer: %#v", event)
			}
		case <-t.Context().Done():
			contextErr := t.Context().Err()
			t.Fatal(contextErr)
		}
	}
	if err := control.Notify(cli.SignalNotification[int]{
		Signal: 7,
		Sender: new(cli.SignalSender),
	}); err != nil {
		t.Fatal(err)
	}
	if err := subscription.Close(); err != nil {
		t.Fatal(err)
	}
	timer := time.NewTimer(3 * time.Second)
	defer timer.Stop()
	for {
		select {
		case _, ok := <-subscription.Events:
			if !ok {
				return
			}
		case <-timer.C:
			t.Fatal("live event stream failed to close")
		}
	}
}
