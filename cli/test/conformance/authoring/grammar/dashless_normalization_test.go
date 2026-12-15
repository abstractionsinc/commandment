package conformance

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestInitialClusterIntersectsNormalizedCommandNames(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B, C bool
		Output  string
	}
	for _, tc := range []struct {
		name, command         string
		letters               []rune
		commandMode, flagMode cli.NameNormalization
		matching              cli.NameMatching
		end                   []string
		reject                bool
	}{
		{"uppercase witness", "ab", []rune{'A', 'B'}, cli.NameNormalizationASCIICaseFold, cli.NameNormalizationExact, cli.NameMatchingExact, nil, true},
		{"mixed witness", "abc", []rune{'A', 'b', 'C'}, cli.NameNormalizationASCIICaseFold, cli.NameNormalizationExact, cli.NameMatchingExact, nil, true},
		{"prefix witness", "abc", []rune{'A', 'B'}, cli.NameNormalizationASCIICaseFold, cli.NameNormalizationExact, cli.NameMatchingUniquePrefix, nil, true},
		{"exact disjoint", "ab", []rune{'A', 'B'}, cli.NameNormalizationExact, cli.NameNormalizationExact, cli.NameMatchingExact, nil, false},
		{"flag folded", "AB", []rune{'a', 'b'}, cli.NameNormalizationExact, cli.NameNormalizationASCIICaseFold, cli.NameMatchingExact, nil, true},
		{"incomplete cluster", "abc", []rune{'A', 'B'}, cli.NameNormalizationASCIICaseFold, cli.NameNormalizationExact, cli.NameMatchingExact, nil, false},
		{"transfer removes only witness", "ab", []rune{'A', 'B'}, cli.NameNormalizationASCIICaseFold, cli.NameNormalizationExact, cli.NameMatchingExact, []string{"AB"}, false},
		{"transfer leaves other witnesses", "ab", []rune{'a', 'b'}, cli.NameNormalizationASCIICaseFold, cli.NameNormalizationASCIICaseFold, cli.NameMatchingExact, []string{"ab"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
				b.Dialect.CommandNormalization(tc.commandMode)
				b.Dialect.FlagNormalization(tc.flagMode)
				b.Dialect.CommandMatching(tc.matching)
				if len(tc.end) != 0 {
					b.Dialect.EndOfOptions(tc.end...)
				}
				fields := []*bool{&b.Config.A, &b.Config.B, &b.Config.C}
				for i, letter := range tc.letters {
					b.Flags.Bool(fields[i]).Short(letter).FixedValue(true)
				}
				b.Subcommands.Command(cli.Command[struct{}]{Name: tc.command, Run: func(context.Context, *struct{}) error { return nil }})
			}}
			_, err := cli.Compile(definition)
			if (err != nil) != tc.reject {
				t.Fatalf("Compile() err=%v want reject=%t", err, tc.reject)
			}
		})
	}
}

func TestInitialClusterIntersectionHonorsTerminalMember(t *testing.T) {
	t.Parallel()
	type config struct {
		A      bool
		Output string
	}
	for _, joined := range []bool{false, true} {
		definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			b.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
			b.Flags.Bool(&b.Config.A).Short('A').FixedValue(true)
			output := b.Flags.String(&b.Config.Output).Short('B')
			if joined {
				output.ValueForms(cli.FlagValueFormJoined)
			} else {
				output.ValueForms(cli.FlagValueFormSeparate)
			}
			b.Subcommands.Command(cli.Command[struct{}]{Name: "abc", Run: func(context.Context, *struct{}) error { return nil }})
		}}
		_, err := cli.Compile(definition)
		if (err != nil) != joined {
			t.Fatalf("joined=%t err=%v", joined, err)
		}
	}
}

func TestInitialClusterNormalizedProviderConflictIsAtomic(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	for _, reverse := range []bool{false, true} {
		var calls atomic.Int32
		definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
			b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			b.Dialect.CommandNormalization(cli.NameNormalizationASCIICaseFold)
			b.Flags.Bool(&b.Config.A).Short('A').FixedValue(true)
			b.Flags.Bool(&b.Config.B).Short('B').FixedValue(true)
			names := []string{"ab", "survivor"}
			if reverse {
				names[0], names[1] = names[1], names[0]
			}
			for _, name := range names {
				b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
					calls.Add(1)
					batch.Command(cli.Command[struct{}]{Name: name})
					return nil
				})
			}
		}}
		app, err := cli.Compile(definition)
		if err != nil {
			t.Fatal(err)
		}
		got, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"survivor"}})
		if err == nil || len(got.Diagnostics) != 1 || got.Diagnostics[0].Code != cli.DiagnosticInvalidCommandBatch || calls.Load() != 2 {
			t.Fatalf("reverse=%t err=%v calls=%d diagnostics=%+v", reverse, err, calls.Load(), got.Diagnostics)
		}
		accepted, rejected := 0, 0
		for _, provider := range got.CommandProviders {
			switch provider.Outcome {
			case cli.CommandProviderOutcomeAccepted:
				if len(provider.CommandEntries) != 1 {
					t.Fatalf("accepted provider=%+v", provider)
				}
				accepted++
			case cli.CommandProviderOutcomeRejected:
				if len(provider.CommandEntries) != 0 {
					t.Fatalf("rejected provider=%+v", provider)
				}
				rejected++
			default:
				t.Fatalf("unexpected provider outcome %v", provider.Outcome)
			}
		}
		if accepted != 1 || rejected != 1 {
			t.Fatalf("accepted=%d rejected=%d", accepted, rejected)
		}
	}
}
