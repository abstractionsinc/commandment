package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// One validated domain snapshot is frozen at the operation owner for the exact
// declared domain and observation, then reused across every equivalent view in
// that operation. A later operation or a different observation evaluates again.
func TestPreparedDomainSnapshotReusesEquivalentViews(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode   string
		First  string
		Second string
	}
	calls := 0
	var observed []string
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			domain := root.Values.Domain(
				func(_ context.Context, cfg *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					calls++
					observed = append(observed, cfg.Mode)
					builder.Value(cfg.Mode, cfg.Mode)
					return nil
				},
				mode,
			)
			first := root.Values.Value(&root.Config.First, domain)
			second := root.Values.Value(&root.Config.Second, domain)
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.ValueFor(first).Long("first")
			root.Flags.ValueFor(second).Long("second")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	first := clitest.RootCommand().Flag("--first").Value()
	second := clitest.RootCommand().Flag("--second").Value()

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "a", "--first", "a", "--second", "a"},
	}).Require(t,
		clitest.DiagnosticsExactly(),
		first.Resolved(), first.Text("a"),
		second.Resolved(), second.Text("a"),
	)
	if calls != 1 || len(observed) != 1 || observed[0] != "a" {
		t.Fatalf("one operation equivalent views = calls %d observations %v, want one snapshot for observation a", calls, observed)
	}

	// A later independent operation owns its own frozen snapshot.
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "a", "--first", "a", "--second", "a"},
	}).Require(t,
		clitest.DiagnosticsExactly(),
		first.Resolved(), first.Text("a"),
		second.Resolved(), second.Text("a"),
	)
	if calls != 2 {
		t.Fatalf("second operation calls = %d, want an independent operation snapshot", calls)
	}

	// A different observation must not reuse the previous validated snapshot.
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--mode", "b", "--first", "b", "--second", "b"},
	}).Require(t,
		clitest.DiagnosticsExactly(),
		first.Resolved(), first.Text("b"),
		second.Resolved(), second.Text("b"),
	)
	if calls != 3 || observed[2] != "b" {
		t.Fatalf("different observation = calls %d observations %v, want a fresh evaluation", calls, observed)
	}
}

// Two candidate aliases of one declaration are equivalent views of the same
// domain birth/observation. One validated snapshot is frozen and reused; the
// fixed response occurrence is likewise acquired once.
func TestCandidateAliasesSharePreparedDomainSnapshot(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type child struct {
		Seed string
		Mode string
	}
	calls, loads := 0, 0
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[rootConfig]{
				Name: "serve",
				Declare: func(parent *cli.CommandBuilder[rootConfig]) {
					parent.Dialect.ResponseFiles(false)
					parent.Subcommands.Command(cli.Command[child]{
						Name:    "alpha",
						Aliases: cli.Aliases("alpine"),
						Declare: func(command *cli.CommandBuilder[child]) {
							command.Dialect.ResponseFiles(true)
							seed := command.Values.Value(&command.Config.Seed, command.Values.Domain(
								func(_ context.Context, _ *child, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
									calls++
									builder.Value("allowed", "allowed")
									return nil
								},
							))
							command.Flags.ValueFor(seed).Long("seed")
							flag := command.Flags.String(&command.Config.Mode)
							flag.Long("mode")
							flag.AvailableWhen(command.When.Equal(seed, "allowed"))
						},
					})
					parent.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"@cfg"}})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"quick", "al"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: 2},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: "cfg", Revision: cli.Revision("r1"), Content: []byte("--seed=allowed --mode tail")}, nil
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.CompletionNotPartial(),
		clitest.CompletionItem("alpha").Present(),
		clitest.CompletionItem("alpine").Present(),
	)
	if calls != 1 || loads != 1 {
		t.Fatalf("alias views = domain %d loads %d, want one frozen snapshot and one occurrence", calls, loads)
	}
}

// A failed domain birth is evaluated once across equivalent candidate views.
// Both dependent aliases remain rejected with the exact single diagnostic.
func TestCandidateAliasesShareFailedPreparedDomainSnapshot(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type child struct {
		Seed string
		Mode string
	}
	calls, loads := 0, 0
	cause := errors.New("domain callback failure")
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[rootConfig]{
				Name: "serve",
				Declare: func(parent *cli.CommandBuilder[rootConfig]) {
					parent.Dialect.ResponseFiles(false)
					parent.Subcommands.Command(cli.Command[child]{
						Name:    "alpha",
						Aliases: cli.Aliases("alpine"),
						Declare: func(command *cli.CommandBuilder[child]) {
							command.Dialect.ResponseFiles(true)
							seed := command.Values.Value(&command.Config.Seed, command.Values.Domain(
								func(context.Context, *child, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
									calls++
									return cause
								},
							))
							command.Flags.ValueFor(seed).Long("seed")
							flag := command.Flags.String(&command.Config.Mode)
							flag.Long("mode")
							flag.AvailableWhen(command.When.Equal(seed, "allowed"))
						},
					})
					parent.Shortcut(cli.CommandShortcut{Name: "quick", AppendArgs: []string{"@cfg"}})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"quick", "al"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: 2},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: "cfg", Revision: cli.Revision("r1"), Content: []byte("--seed=allowed --mode tail")}, nil
			},
		},
	}
	result, err := app.Complete(t.Context(), request)
	if !result.Partial || !errors.Is(err, cause) {
		t.Fatalf("partial=%t error=%v, want failed domain custody", result.Partial, err)
	}
	if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != cli.DiagnosticValueDomainProvisionFailure {
		t.Fatalf("diagnostics = %+v, want one domain-provision failure", result.Diagnostics)
	}
	for _, item := range result.Items {
		if item.Value == "alpha" || item.Value == "alpine" {
			t.Fatalf("failed alias candidate committed: %+v", item)
		}
	}
	if calls != 1 || loads != 1 {
		t.Fatalf("alias views = domain %d loads %d, want one frozen failed snapshot and one occurrence", calls, loads)
	}
}

// Distinct declarations are distinct births even when their callbacks are
// textually equal. Each birth owns its own validated snapshot.
func TestPreparedDomainSnapshotDistinctBirthsEvaluateIndependently(t *testing.T) {
	t.Parallel()
	type config struct {
		First  string
		Second string
	}
	firstCalls, secondCalls := 0, 0
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			firstDomain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					firstCalls++
					builder.Value("x", "x")
					return nil
				},
			)
			secondDomain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					secondCalls++
					builder.Value("y", "y")
					return nil
				},
			)
			first := root.Values.Value(&root.Config.First, firstDomain)
			second := root.Values.Value(&root.Config.Second, secondDomain)
			root.Flags.ValueFor(first).Long("first")
			root.Flags.ValueFor(second).Long("second")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"--first", "x", "--second", "y"},
	}
	if _, err := app.Inspect(t.Context(), request); err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("distinct births = %d/%d, want each declaration evaluated independently", firstCalls, secondCalls)
	}
}
