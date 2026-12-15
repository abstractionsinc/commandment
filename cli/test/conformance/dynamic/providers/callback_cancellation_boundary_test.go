package conformance

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type callbackCancellationWrapperError struct{ child error }

func (w callbackCancellationWrapperError) Error() string { return "wrapped callback result" }
func (w callbackCancellationWrapperError) Unwrap() error { return w.child }

func TestProviderCancellationEvidenceBoundary(t *testing.T) {
	t.Parallel()
	ordinary := errors.New("ordinary callback failure")
	for _, tc := range []struct {
		cause    error
		wrappers int
		canceled bool
	}{
		{context.Canceled, 0, true}, {context.Canceled, 4095, true}, {context.Canceled, 4096, false}, {ordinary, 4095, false}, {ordinary, 4096, false}, {errors.Join(context.Canceled, ordinary), 0, false},
	} {
		t.Run(fmt.Sprintf("%v/%d", tc.cause, tc.wrappers), func(t *testing.T) {
			t.Parallel()
			returned := tc.cause
			for range tc.wrappers {
				returned = callbackCancellationWrapperError{child: returned}
			}
			definition := cli.Definition[struct{}]{Name: "tool", Declare: func(b *cli.CommandBuilder[struct{}]) {
				b.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[struct{}]) error { return returned })
			}}
			app := clitest.Compile(t, definition)
			got, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"missing"}})
			want := cli.CommandProviderOutcomeFailed
			if tc.canceled {
				want = cli.CommandProviderOutcomeCanceled
			}
			if err == nil || !errors.Is(err, tc.cause) || len(got.CommandProviders) != 1 {
				t.Fatalf("providers=%v err=%v", got.CommandProviders, err)
			}
			for _, p := range got.CommandProviders {
				if p.Outcome != want {
					t.Fatalf("outcome=%v want=%v", p.Outcome, want)
				}
			}
		})
	}
}
