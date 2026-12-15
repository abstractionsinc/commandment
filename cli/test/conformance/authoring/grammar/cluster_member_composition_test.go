package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Cluster member recognition composes every member kind: fixed and count
// members continue, an assigned-only implicit member continues only without a
// separator, and a value-taking terminal member owns only its accepted suffix.
func TestClusterMemberKindComposition(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B, C, I bool
		Count      int
		Output     string
		Extra      string
	}
	for _, test := range []struct {
		name     string
		args     []string
		want     config
		rejected bool
	}{
		{
			name: "fixed count and assigned-only implicit continue",
			args: []string{"-acib"},
			want: config{A: true, B: true, C: true, I: true},
		},
		{
			name: "assigned implicit ends member recognition",
			args: []string{"-ai=true"},
			want: config{A: true, I: true},
		},
		{
			name:     "assigned implicit rejects invalid boolean without fallback",
			args:     []string{"-ai=not-bool"},
			rejected: true,
		},
		{
			name: "joined terminal owns suffix",
			args: []string{"-aoJSON"},
			want: config{A: true, Output: "JSON"},
		},
		{
			name: "assigned terminal owns suffix without separator",
			args: []string{"-ao=JSON"},
			want: config{A: true, Output: "JSON"},
		},
		{
			name: "assigned terminal keeps literal equals value",
			args: []string{"-ao==JSON"},
			want: config{A: true, Output: "=JSON"},
		},
		{
			name: "separate terminal without suffix takes next token",
			args: []string{"-ao", "JSON"},
			want: config{A: true, Output: "JSON"},
		},
		{
			name:     "separate terminal with joined suffix is invalid",
			args:     []string{"-asJSON"},
			rejected: true,
		},
		{
			name: "suffix remains literal after assignment",
			args: []string{"-ao=JSON=x"},
			want: config{A: true, Output: "JSON=x"},
		},
		{
			name:     "impossible member rejects the complete cluster",
			args:     []string{"-az"},
			rejected: true,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got config
			calls := 0
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Flags.Bool(&b.Config.B).Short('b').FixedValue(true)
				b.Flags.Bool(&b.Config.C).Short('c').FixedValue(true)
				b.Flags.ValueFor(b.Values.Bool(&b.Config.I)).Short('i').ValueForms(cli.FlagValueFormAssigned).ImplicitValue(true)
				b.Flags.Count(&b.Config.Count).Short('n')
				b.Flags.String(&b.Config.Output).Short('o').ValueForms(cli.FlagValueFormAssigned, cli.FlagValueFormJoined, cli.FlagValueFormSeparate)
				b.Flags.String(&b.Config.Extra).Short('s').ValueForms(cli.FlagValueFormSeparate)
			}, Run: func(_ context.Context, c *config) error { calls++; got = *c; return nil }}
			app := clitest.Compile(t, definition)
			err := app.Run(t.Context(), cli.RunRequest{Args: test.args})
			if test.rejected {
				if err == nil || calls != 0 {
					t.Fatalf("Run(%v) err=%v calls=%d, want rejection", test.args, err, calls)
				}
				return
			}
			if err != nil || calls != 1 || got != test.want {
				t.Fatalf("Run(%v) got=%+v want=%+v calls=%d err=%v", test.args, got, test.want, calls, err)
			}
			inspection, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{Args: slices.Clone(test.args)})
			if inspectErr != nil {
				t.Fatalf("Inspect(%v): %v", test.args, inspectErr)
			}
			flagTokens := 0
			for _, token := range inspection.Tokens {
				if token.Role == cli.TokenRoleFlag {
					flagTokens++
				}
				if token.Role == cli.TokenRoleUnknown {
					t.Fatalf("Inspect(%v) retained unowned token %+v", test.args, token)
				}
			}
			if flagTokens == 0 {
				t.Fatalf("Inspect(%v) lost flag ownership: %+v", test.args, inspection.Tokens)
			}
		})
	}
}

// Sibling value owners and Completion observe the same member recognition, so a
// cluster cannot be treated by one phase as an opaque spelling.
func TestClusterSiblingAndCompletionComposition(t *testing.T) {
	t.Parallel()
	type config struct {
		Verbose bool
		Output  string
		Format  string
	}
	definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
		b.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
		b.Flags.Bool(&b.Config.Verbose).Short('v').FixedValue(true)
		b.Flags.String(&b.Config.Output).Short('o').ValueForms(cli.FlagValueFormAssigned, cli.FlagValueFormJoined, cli.FlagValueFormSeparate)
		b.Flags.String(&b.Config.Format).Short('f').ValueForms(cli.FlagValueFormAssigned, cli.FlagValueFormJoined)
	}, Run: func(context.Context, *config) error { return nil }}
	app := clitest.Compile(t, definition)

	request := cli.CompletionRequest{
		Args:   []string{"-vo", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	completion, err := app.Complete(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	var outputTarget, formatTarget bool
	for _, target := range completion.Targets {
		switch {
		case target.Kind == cli.CompletionTargetFlagValue && target.Spelling == "-o" && target.FlagValueForm == cli.FlagValueFormSeparate:
			outputTarget = true
		case target.Kind == cli.CompletionTargetFlagValue && target.Spelling == "-f" && target.FlagValueForm == cli.FlagValueFormJoined:
			formatTarget = true
		}
	}
	if !outputTarget {
		t.Fatalf("Completion(-vo <empty>) targets=%+v, want -o separate value", completion.Targets)
	}
	if formatTarget {
		t.Fatalf("Completion(-vo <empty>) invented a joined -f suffix target: %+v", completion.Targets)
	}

	completionRequest := cli.CompletionRequest{
		Args:   []string{"-vo=", "JS"},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	assigned, err := app.Complete(t.Context(), completionRequest)
	if err != nil {
		t.Fatal(err)
	}
	for _, target := range assigned.Targets {
		if target.Kind == cli.CompletionTargetFlagValue && target.Spelling == "-o" {
			t.Fatalf("Completion(-vo= JS) treated the completed assigned value as a separate -o occurrence: %+v", assigned.Targets)
		}
	}

	ownerCompletionRequest := cli.CompletionRequest{
		Args:   []string{"-v", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
	}
	owner, err := app.Complete(t.Context(), ownerCompletionRequest)
	if err != nil {
		t.Fatal(err)
	}
	var flagTarget bool
	for _, target := range owner.Targets {
		if target.Kind == cli.CompletionTargetFlag {
			flagTarget = true
		}
	}
	if !flagTarget {
		t.Fatalf("Completion(-v <empty>) targets=%+v, want sibling flag candidates", owner.Targets)
	}
	var outputItem, formatItem bool
	for _, item := range owner.Items {
		switch item.Value {
		case "-o":
			outputItem = true
		case "-f":
			formatItem = true
		}
	}
	if !outputItem || !formatItem {
		t.Fatalf("Completion(-v <empty>) items=%+v, want -o and -f siblings", owner.Items)
	}
}

// Availability is settled before a cluster can commit ownership. The same
// token must not choose a different primary failure on different invocations.
func TestClusterAvailabilityDeclarationOrder(t *testing.T) {
	t.Parallel()
	type config struct {
		GateA, GateB string
		A, B         bool
	}
	first, second := errors.New("first availability failed"), errors.New("second availability failed")
	var calls []string
	var fail bool
	var runs int
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			gateA := root.Values.Value(&root.Config.GateA, cli.ValueCodec[string]{
				Name: "a", Parse: func(text string) (string, error) {
					calls = append(calls, "a")
					if fail {
						return "", first
					}
					return text, nil
				}, Format: func(text string) string { return text }, Snapshot: cli.Value.Assign[string](),
			})
			root.Values.Environment(gateA, "A")
			gateB := root.Values.Value(&root.Config.GateB, cli.ValueCodec[string]{
				Name: "b", Parse: func(text string) (string, error) {
					calls = append(calls, "b")
					if fail {
						return "", second
					}
					return text, nil
				}, Format: func(text string) string { return text }, Snapshot: cli.Value.Assign[string](),
			})
			root.Values.Environment(gateB, "B")
			a := root.Flags.Bool(&root.Config.A)
			a.Short('a').FixedValue(true)
			a.AvailableWhen(root.When.Resolved(gateA))
			b := root.Flags.Bool(&root.Config.B)
			b.Short('b').FixedValue(true)
			b.AvailableWhen(root.When.Resolved(gateB))
		},
		Run: func(_ context.Context, cfg *config) error {
			runs++
			if !cfg.A || !cfg.B {
				t.Errorf("configuration=%+v", cfg)
			}
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	env := cli.Env{{Name: "A", Value: "yes"}, {Name: "B", Value: "yes"}}
	for _, fail = range []bool{false, true} {
		for range 128 {
			calls, runs = nil, 0
			request := cli.RunRequest{Args: []string{"-ab"}, Env: env}
			err := app.Run(t.Context(), request)
			if fail {
				if !errors.Is(err, first) || errors.Is(err, second) || !slices.Equal(calls, []string{"a"}) || runs != 0 {
					t.Fatalf("failure: calls=%v runs=%d err=%v", calls, runs, err)
				}
			} else if err != nil || !slices.Equal(calls, []string{"a", "b"}) || runs != 1 {
				t.Fatalf("success: calls=%v runs=%d err=%v", calls, runs, err)
			}
		}
	}
}
