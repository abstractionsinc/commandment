package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A provider is demanded by a viable command-selection frontier, not merely
// by an open command path. A pending flag value owns the cursor exclusively.
func TestCompleteProviderDemandAtCursorFrontier(t *testing.T) {
	t.Parallel()
	type config struct {
		Needle bool
		Value  string
	}
	for _, tc := range []struct {
		name      string
		args      []string
		wantCalls int
	}{
		{
			name:      "open-flag",
			args:      []string{"--needle"},
			wantCalls: 1,
		},
		{
			name: "pending-value",
			args: []string{"--value", ""},
		},
		{
			name:      "selected-child",
			args:      []string{"child", "--needle"},
			wantCalls: 1,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			calls := 0
			cause := errors.New("provider failure")
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Flags.Bool(&b.Config.Needle).Long("needle")
					b.Flags.String(&b.Config.Value).Long("value")
					b.Subcommands.Command(cli.Command[struct{}]{
						Name: "child",
					})
					b.Subcommands.CommandsFrom(func(_ context.Context, _ *cli.CommandBatch[config]) error {
						calls++
						return cause
					})
				},
			}
			app := clitest.Compile(t, definition)
			cursor := len(tc.args) - 1
			request := cli.CompletionRequest{
				Args: tc.args,
				Cursor: cli.CompletionCursor{
					Argument: cursor,
					Byte:     len(tc.args[cursor]),
				},
				Client: cli.CompletionClient{
					Match: cli.CompletionMatchOptions{
						Mode:   cli.CompletionMatchModeExact,
						Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldDescription},
					},
					Capabilities: cli.CompletionClientCapabilities{
						Descriptions: true,
					},
				},
			}
			result, err := app.Complete(t.Context(), request)
			if calls != tc.wantCalls {
				t.Fatalf("provider calls = %d, want %d", calls, tc.wantCalls)
			}
			wantFailure := tc.wantCalls != 0
			if errors.Is(err, cause) != wantFailure || result.Partial != wantFailure {
				t.Fatalf("partial = %t, error = %v, want provider failure = %t", result.Partial, err, wantFailure)
			}
			if !wantFailure && err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}
