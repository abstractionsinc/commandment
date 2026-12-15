package conformance

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestProviderLeaves(t *testing.T) {
	t.Parallel()
	for _, supply := range []bool{false, true} {
		t.Run(fmt.Sprint(supply), func(t *testing.T) {
			t.Parallel()
			type config struct{ Seed, Leaf, Intermediate, Unrelated string }
			cause := errors.New("domain failure")
			var seedCalls, computeCalls, unrelatedCalls, blockedCalls, peerCalls int
			definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(r *cli.CommandBuilder[config]) {
				leaf := r.Values.String(&r.Config.Leaf)
				r.Flags.ValueFor(leaf).Long("leaf")
				language := r.Values.Domain(func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					seedCalls++
					return cause
				})
				seed := r.Values.Value(&r.Config.Seed, language)
				r.Flags.ValueFor(seed).Long("seed")
				inter := r.Values.String(&r.Config.Intermediate)
				r.Values.ComputedDefault(inter, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
					computeCalls++
					return "present", nil
				}).From(leaf))
				unrelated := r.Values.String(&r.Config.Unrelated)
				r.Values.ComputedDefault(unrelated, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
					unrelatedCalls++
					return "unrelated", nil
				}))
				r.Subcommands.CommandsFrom(func(context.Context, *cli.CommandBatch[config]) error { blockedCalls++; return nil }, seed, inter)
				r.Subcommands.CommandsFrom(func(_ context.Context, b *cli.CommandBatch[config]) error {
					peerCalls++
					b.Command(cli.Command[config]{Name: "remote"})
					return nil
				})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("compile: %v %+v", err, cli.Diagnostics(err))
			}
			args := []string{"--seed=bad"}
			if supply {
				args = append(args, "--leaf=present")
			}
			args = append(args, "rem")
			request := cli.CompletionRequest{Args: args, Cursor: cli.CompletionCursor{Argument: len(args) - 1, Byte: 3}, Client: cli.CompletionClient{Match: cli.CompletionMatchOptions{Mode: cli.CompletionMatchModePrefix}}}
			result, err := app.Complete(t.Context(), request)
			if !result.Partial || causeOccurrences(err, cause) != 1 || seedCalls != 1 || computeCalls != boolCount(supply) || unrelatedCalls != 0 || blockedCalls != 0 || peerCalls != 1 || len(result.Items) != 1 || result.Items[0].Value != "remote" {
				t.Errorf("result=%+v err=%v calls seed=%d compute=%d unrelated=%d blocked=%d peer=%d", result, err, seedCalls, computeCalls, unrelatedCalls, blockedCalls, peerCalls)
			}
			for _, ds := range [][]cli.Diagnostic{result.Diagnostics, cli.Diagnostics(err).Diagnostics} {
				got := map[cli.DiagnosticCode]int{}
				for _, d := range ds {
					got[d.Code]++
				}
				if len(ds) != 1+boolCount(!supply) || got[cli.DiagnosticValueDomainProvisionFailure] != 1 || got[cli.DiagnosticMissingValue] != boolCount(!supply) {
					t.Errorf("diagnostics=%v", got)
				}
			}
		})
	}
}
