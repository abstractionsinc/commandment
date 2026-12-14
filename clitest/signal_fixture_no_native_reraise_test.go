package clitest_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Without a native callback capability there is no producer that could ever
// supply retained Reraise history. Observation must not retain a waiting runner.
func TestSignalFixtureWithoutNativeReraiseReturnsDefiniteAbsence(t *testing.T) {
	t.Parallel()
	for _, advanced := range []bool{false, true} {
		for _, descriptors := range []struct {
			name    string
			signals []cli.SignalDescriptor[int]
		}{
			{
				name: "nil descriptors",
			},
			{
				name:    "empty descriptors",
				signals: []cli.SignalDescriptor[int]{},
			},
			{
				name: "non-reraisable descriptors",
				signals: []cli.SignalDescriptor[int]{
					{
						Signal: 5,
					},
					{
						Signal: 7,
					},
				},
			},
		} {
			t.Run(fmt.Sprintf("advanced=%t/%s", advanced, descriptors.name), func(t *testing.T) {
				t.Parallel()
				var observe func(context.Context, int) (int, bool, error)
				if advanced {
					options := clitest.SignalWatchSourceOptions[int]{
						Signals: descriptors.signals,
					}
					source, control := clitest.SignalWatchSource(options)
					if source.Reraise != nil {
						t.Fatal("advanced fixture exposed unsupported native Reraise")
					}
					observe = control.Reraises
				} else {
					options := clitest.SignalSourceOptions[int]{
						Signals: descriptors.signals,
					}
					source, control := clitest.SignalSource(options)
					if source.Reraise != nil {
						t.Fatal("ordinary fixture exposed unsupported native Reraise")
					}
					observe = control.Reraises
				}
				// A fixture without native capability must establish absence
				// synchronously, without a waiting observation worker.
				for _, index := range []int{0, 7} {
					ctx := t.Context()
					got, ok, err := observe(ctx, index)
					if got != 0 {
						t.Fatal("unsupported Reraises( (check 1): got != 0 = true, want false")
					}
					if ok {
						t.Fatal("unsupported Reraises( (check 2): ok = true, want false")
					}
					if err != nil {
						t.Fatal("unsupported Reraises( (check 3): err is non-nil, want nil")
					}
				}
			})
		}
	}
}
