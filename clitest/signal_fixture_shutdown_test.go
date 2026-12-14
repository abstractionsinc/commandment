package clitest_test

import (
	"testing"
	"testing/synctest"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestSignalFixtureProducersTerminateAfterOwnerClose(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		options := clitest.SignalWatchSourceOptions[int]{}
		source, control := clitest.SignalWatchSource(options)
		ctx := t.Context()
		subscription, err := source.Subscribe(ctx, 1, []int{1})
		if err != nil {
			t.Fatal(err)
		}
		notification := cli.SignalNotification[int]{
			Signal: 1,
		}
		if err := control.Notify(notification); err != nil {
			t.Fatal(err)
		}
		// Let the live producer reach the unread event. Close must let every
		// bubble goroutine exit without a reader draining Events.
		synctest.Wait()
		if err := subscription.Close(); err != nil {
			t.Fatal(err)
		}
	})
}
