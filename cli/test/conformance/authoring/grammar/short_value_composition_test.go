package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// When assigned and joined forms are both accepted, the exact assignment
// separator wins and never becomes part of the joined value. The same spelling
// remains a single declaration across clustering and separate occurrences.
func TestShortAssignedJoinedSeparateCompositionMatrix(t *testing.T) {
	t.Parallel()
	type config struct {
		Verbose bool
		Output  string
	}
	for _, test := range []struct {
		name     string
		cluster  cli.ShortFlagClustering
		args     []string
		want     config
		rejected bool
	}{
		{name: "assigned", cluster: cli.ShortFlagClusteringDisabled, args: []string{"-o=JSON"}, want: config{Output: "JSON"}},
		{name: "joined", cluster: cli.ShortFlagClusteringDisabled, args: []string{"-oJSON"}, want: config{Output: "JSON"}},
		{name: "separate", cluster: cli.ShortFlagClusteringDisabled, args: []string{"-o", "JSON"}, want: config{Output: "JSON"}},
		{name: "assigned literal equals", cluster: cli.ShortFlagClusteringDisabled, args: []string{"-o==JSON"}, want: config{Output: "=JSON"}},
		{name: "assigned empty", cluster: cli.ShortFlagClusteringDisabled, args: []string{"-o="}, want: config{Output: ""}},
		{name: "assigned double equals only", cluster: cli.ShortFlagClusteringDisabled, args: []string{"-o=="}, want: config{Output: "="}},
		{name: "joined literal equals", cluster: cli.ShortFlagClusteringDisabled, args: []string{"-oJSON=rest"}, want: config{Output: "JSON=rest"}},
		{name: "cluster assigned", cluster: cli.ShortFlagClusteringEnabled, args: []string{"-vo=JSON"}, want: config{Verbose: true, Output: "JSON"}},
		{name: "cluster joined", cluster: cli.ShortFlagClusteringEnabled, args: []string{"-voJSON"}, want: config{Verbose: true, Output: "JSON"}},
		{name: "cluster assignment wins over joined", cluster: cli.ShortFlagClusteringEnabled, args: []string{"-vo==JSON"}, want: config{Verbose: true, Output: "=JSON"}},
		{name: "cluster empty assigned", cluster: cli.ShortFlagClusteringEnabled, args: []string{"-vo="}, want: config{Verbose: true, Output: ""}},
		{name: "cluster missing separate value", cluster: cli.ShortFlagClusteringEnabled, args: []string{"-vo"}, rejected: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got config
			calls := 0
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ShortFlagClustering(test.cluster)
				b.Flags.Bool(&b.Config.Verbose).Short('v').FixedValue(true)
				b.Flags.String(&b.Config.Output).Short('o').ValueForms(cli.FlagValueFormAssigned, cli.FlagValueFormJoined, cli.FlagValueFormSeparate)
			}, Run: func(_ context.Context, c *config) error { calls++; got = *c; return nil }}
			app := clitest.Compile(t, definition)
			err := app.Run(t.Context(), cli.RunRequest{Args: slices.Clone(test.args)})
			if test.rejected {
				if err == nil || calls != 0 {
					t.Fatalf("Run(%v) err=%v calls=%d, want rejection", test.args, err, calls)
				}
				return
			}
			if err != nil || calls != 1 || got != test.want {
				t.Fatalf("Run(%v) got=%+v want=%+v calls=%d err=%v", test.args, got, test.want, calls, err)
			}
		})
	}
}

// An implicit Boolean spelling selects its explicit attached input; a rejected
// value is not replaced by the implicit true value.
func TestShortAssignedExplicitBooleanRejectsWithoutImplicitFallback(t *testing.T) {
	t.Parallel()
	type config struct{ Toggle bool }
	for _, test := range []struct {
		name     string
		args     []string
		want     bool
		rejected bool
	}{
		{name: "bare implicit", args: []string{"-t"}, want: true},
		{name: "explicit false", args: []string{"-t=false"}, want: false},
		{name: "explicit true", args: []string{"-t=true"}, want: true},
		{name: "invalid explicit", args: []string{"-t=no"}, rejected: true},
		{name: "literal equals is invalid boolean", args: []string{"-t==true"}, rejected: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got config
			calls := 0
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Flags.ValueFor(b.Values.Bool(&b.Config.Toggle)).Short('t').ValueForms(cli.FlagValueFormAssigned).ImplicitValue(true)
			}, Run: func(_ context.Context, c *config) error { calls++; got = *c; return nil }}
			app := clitest.Compile(t, definition)
			err := app.Run(t.Context(), cli.RunRequest{Args: test.args})
			if test.rejected {
				if err == nil || calls != 0 {
					t.Fatalf("Run(%v) err=%v calls=%d, want rejection without implicit fallback", test.args, err, calls)
				}
				return
			}
			if err != nil || calls != 1 || got.Toggle != test.want {
				t.Fatalf("Run(%v) toggle=%t want=%t calls=%d err=%v", test.args, got.Toggle, test.want, calls, err)
			}
		})
	}
}

// The same literal assignment spelling is normalized before ownership; exact
// normalization keeps case-distinct literals, case folding removes the witness.
func TestShortAssignedLiteralNormalization(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	for _, test := range []struct {
		name     string
		norm     cli.NameNormalization
		args     []string
		want     string
		rejected bool
	}{
		{name: "exact canonical", norm: cli.NameNormalizationExact, args: []string{"OUTPUT=JSON"}, want: "JSON"},
		{name: "exact case witness remains unowned", norm: cli.NameNormalizationExact, args: []string{"output=JSON"}, rejected: true},
		{name: "folded case witness", norm: cli.NameNormalizationASCIICaseFold, args: []string{"output=JSON"}, want: "JSON"},
		{name: "folded literal equals", norm: cli.NameNormalizationASCIICaseFold, args: []string{"OuTpUt==JSON"}, want: "=JSON"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			var got config
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.FlagNormalization(test.norm)
				b.Flags.String(&b.Config.Value).Literal("OUTPUT").ValueForms(cli.FlagValueFormAssigned)
			}, Run: func(_ context.Context, c *config) error { got = *c; return nil }}
			app := clitest.Compile(t, definition)
			err := app.Run(t.Context(), cli.RunRequest{Args: test.args})
			if test.rejected {
				if err == nil {
					t.Fatalf("Run(%v) accepted a non-normalized literal owner", test.args)
				}
				return
			}
			if err != nil || got.Value != test.want {
				t.Fatalf("Run(%v) value=%q want=%q err=%v", test.args, got.Value, test.want, err)
			}
		})
	}
}

// Two declarations cannot own the same exact short spelling; a disjoint
// literal remains a legal sibling.
func TestShortAssignedCompetingOwnersRemainAmbiguous(t *testing.T) {
	t.Parallel()
	type config struct {
		First, Second string
	}
	conflict := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
		b.Flags.String(&b.Config.First).Short('o').ValueForms(cli.FlagValueFormAssigned)
		b.Flags.String(&b.Config.Second).Short('o').ValueForms(cli.FlagValueFormJoined)
	}}
	if _, err := cli.Compile(conflict); err == nil {
		t.Fatal("two flags owning short -o accepted")
	}
	var got config
	definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
		b.Flags.String(&b.Config.First).Short('o').ValueForms(cli.FlagValueFormAssigned)
		b.Flags.String(&b.Config.Second).Literal("o").ValueForms(cli.FlagValueFormAssigned)
	}, Run: func(_ context.Context, c *config) error { got = *c; return nil }}
	disjoint := clitest.Compile(t, definition)
	if err := disjoint.Run(t.Context(), cli.RunRequest{Args: []string{"o=literal"}}); err != nil {
		t.Fatalf("disjoint literal Run: %v", err)
	}
	if got.Second != "literal" || got.First != "" {
		t.Fatalf("literal owner config=%+v", got)
	}
	if err := disjoint.Run(t.Context(), cli.RunRequest{Args: []string{"-o=short"}}); err != nil {
		t.Fatalf("short Run: %v", err)
	}
	if got.First != "short" || got.Second != "" {
		t.Fatalf("short owner config=%+v", got)
	}
}

// Completion exposes a flag-value target only for the separately accepted
// value form; assigned-only and joined-only spellings do not invent a separate
// occurrence.
func TestShortAssignedCompletionRequiresAcceptedSeparateForm(t *testing.T) {
	t.Parallel()
	type config struct{ Output string }
	for _, test := range []struct {
		name      string
		forms     []cli.FlagValueForm
		wantValue bool
	}{
		{name: "assigned only", forms: []cli.FlagValueForm{cli.FlagValueFormAssigned}},
		{name: "joined only", forms: []cli.FlagValueForm{cli.FlagValueFormJoined}},
		{name: "assigned and joined", forms: []cli.FlagValueForm{cli.FlagValueFormAssigned, cli.FlagValueFormJoined}},
		{name: "all forms", forms: []cli.FlagValueForm{cli.FlagValueFormAssigned, cli.FlagValueFormJoined, cli.FlagValueFormSeparate}, wantValue: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{Name: "tool", Declare: func(b *cli.CommandBuilder[config]) {
				b.Flags.String(&b.Config.Output).Short('o').ValueForms(test.forms...)
			}, Run: func(context.Context, *config) error { return nil }}
			app := clitest.Compile(t, definition)
			request := cli.CompletionRequest{
				Args:   []string{"-o", ""},
				Cursor: cli.CompletionCursor{Argument: 1},
			}
			completion, err := app.Complete(t.Context(), request)
			gotValue := false
			for _, target := range completion.Targets {
				if target.Kind == cli.CompletionTargetFlagValue {
					gotValue = true
					if target.Spelling != "-o" || target.FlagValueForm != cli.FlagValueFormSeparate {
						t.Fatalf("Completion targets=%+v, want -o separate", completion.Targets)
					}
				}
			}
			if gotValue != test.wantValue {
				t.Fatalf("Completion(-o <empty>) value target=%t want=%t targets=%+v err=%v", gotValue, test.wantValue, completion.Targets, err)
			}
		})
	}
}

func TestSameLetterLongAndShortSpellings(t *testing.T) {
	t.Parallel()

	type config struct{ Verbosity int }
	cases := []struct {
		name string
		args []string
		want int
	}{
		{name: "long assigned", args: []string{"--v=1"}, want: 1},
		{name: "long separate", args: []string{"--v", "2"}, want: 2},
		{name: "short joined", args: []string{"-v3"}, want: 3},
		{name: "short separate", args: []string{"-v", "4"}, want: 4},
		{name: "short assigned", args: []string{"-v=5"}, want: 5},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got config
			calls := 0
			definition := cli.Definition[config]{
				Name: "tool",
				Declare: func(cb *cli.CommandBuilder[config]) {
					verbosity := cb.Flags.Int(&cb.Config.Verbosity)
					verbosity.Long("v").ValueForms(cli.FlagValueFormSeparate, cli.FlagValueFormAssigned)
					verbosity.Short('v').ValueForms(cli.FlagValueFormSeparate, cli.FlagValueFormJoined, cli.FlagValueFormAssigned)
				},
				Run: func(_ context.Context, cfg *config) error {
					got = *cfg
					calls++
					return nil
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.RunRequest{Args: tc.args}
			if err := app.Run(t.Context(), request); err != nil {
				t.Fatalf("Run(%q): %v", tc.args, err)
			}
			if got.Verbosity != tc.want || calls != 1 {
				t.Fatalf("Run(%q): verbosity=%d calls=%d, want %d and one call", tc.args, got.Verbosity, calls, tc.want)
			}
		})
	}
}
