package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type completionContinuationRootConfig struct {
	Mode    string
	Verbose bool
}

type completionContinuationChildConfig struct {
	Values []string
}

type completionContinuationAlphaConfig struct{ Values []string }

type completionContinuationBetaConfig struct {
	Value  string
	Values []string
}

// continuationApp compiles one shortcut whose fixed tail is an authored
// response occurrence. Root-level subtree flags and a permissive positional
// form keep both ordinary and candidate continuations viable.
func continuationApp(t *testing.T, shortcut cli.CommandShortcut) cli.Application {
	t.Helper()
	type rootConfig = completionContinuationRootConfig
	type childConfig = completionContinuationChildConfig
	type alphaConfig = completionContinuationAlphaConfig
	type betaConfig = completionContinuationBetaConfig
	declareValues := func(builder *cli.CommandBuilder[childConfig]) {
		values := builder.Values.Sequence(&builder.Config.Values, cli.Value.String())
		builder.Arguments.Form(func(form *cli.ArgumentFormBuilder[childConfig]) {
			form.Sequence(values, "value", cli.Count.ZeroOrMore())
		})
	}
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Flags.String(&root.Config.Mode).Placement(cli.FlagPlacementSubtree).Long("mode")
			root.Flags.Bool(&root.Config.Verbose).Placement(cli.FlagPlacementSubtree).Long("verbose")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Dialect.ResponseFiles(true)
					declareValues(child)
					child.Subcommands.Command(cli.Command[alphaConfig]{
						Name: "alpha",
						Declare: func(alpha *cli.CommandBuilder[alphaConfig]) {
							args := alpha.Values.Sequence(&alpha.Config.Values, cli.Value.String())
							alpha.Arguments.Form(func(form *cli.ArgumentFormBuilder[alphaConfig]) {
								form.Sequence(args, "value", cli.Count.ZeroOrMore())
							})
						},
					})
					child.Subcommands.Command(cli.Command[betaConfig]{
						Name: "beta",
						Declare: func(beta *cli.CommandBuilder[betaConfig]) {
							args := beta.Values.Sequence(&beta.Config.Values, cli.Value.String())
							beta.Arguments.Form(func(form *cli.ArgumentFormBuilder[betaConfig]) {
								form.Sequence(args, "value", cli.Count.ZeroOrMore())
							})
						},
					})
					child.Shortcut(shortcut)
				},
			})
		},
	}
	return clitest.Compile(t, definition)
}

// A fixed-tail candidate proof must fork from the same quiescent accepted
// prefix as ordinary residual work. The authored response occurrence is
// acquired once for the operation even though ordinary and several candidate
// continuations each consume it.
func TestCompleteShortcutFixedTailSharesCommonPrefixOccurrence(t *testing.T) {
	t.Parallel()
	app := continuationApp(t, cli.CommandShortcut{
		Name:       "quick",
		AppendArgs: []string{"@cfg"},
	})
	loads := map[string]int{}
	request := cli.CompletionRequest{
		Args:   []string{"quick", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{CandidateKinds: true},
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads[request.Path]++
				return cli.ResponseFile{Key: request.Path, Content: []byte("--mode fast")}, nil
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.CompletionNotPartial(),
		// Ordinary syntax candidates and fixed-tail candidate continuations coexist.
		clitest.CompletionItem("alpha").Present(),
		clitest.CompletionItem("beta").Present(),
		clitest.CompletionItem("--verbose").Present(),
	)
	if _, err := proof.Completion(); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if loads["cfg"] != 1 {
		t.Fatalf("authored occurrence loads = %v, want exactly one shared acquisition", loads)
	}
}

// The prepended shortcut direction settles its response input in the accepted
// prefix itself. Ordinary work and any candidate view observe that one
// established occurrence rather than a second physical acquisition.
func TestCompleteShortcutPrependedResponseSharesCommonPrefix(t *testing.T) {
	t.Parallel()
	app := continuationApp(t, cli.CommandShortcut{
		Name: "pre",
		Args: []string{"@cfg"},
	})
	loads := 0
	request := cli.CompletionRequest{
		Args:   []string{"pre", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{CandidateKinds: true},
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: request.Path, Content: []byte("--mode fast")}, nil
			},
		},
	}
	clitest.Complete(t.Context(), app, request).Require(t,
		clitest.CompletionNotPartial(),
		clitest.CompletionItem("alpha").Present(),
		clitest.CompletionItem("beta").Present(),
	)
	if loads != 1 {
		t.Fatalf("prepended response loads = %d, want one established occurrence", loads)
	}
}

// Distinct authored occurrences of the same path must acquire independently.
// One occurrence shared by ordinary and candidate continuations must not be
// mistaken for two, and two occurrences must not collapse into a path memo.
func TestCompleteShortcutDistinctOccurrencesAcquireIndependently(t *testing.T) {
	t.Parallel()
	app := continuationApp(t, cli.CommandShortcut{
		Name:       "quick",
		AppendArgs: []string{"@cfg", "@cfg"},
	})
	var loads []string
	request := cli.CompletionRequest{
		Args:   []string{"quick", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{CandidateKinds: true},
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads = append(loads, request.Path)
				return cli.ResponseFile{Key: request.Path, Content: []byte("value")}, nil
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.CompletionNotPartial(),
		clitest.CompletionItem("alpha").Present(),
		clitest.CompletionItem("beta").Present(),
	)
	if _, err := proof.Completion(); err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if len(loads) != 2 {
		t.Fatalf("distinct authored occurrence loads = %v, want two acquisitions", loads)
	}
}

// Candidate matching on Description is independent of candidate-conditioned
// grammar. A description beginning with a hyphen must not close the ordinary
// continuation window or suppress an otherwise viable candidate.
func TestCompleteShortcutFixedTailCandidateDescriptionMatching(t *testing.T) {
	t.Parallel()
	type rootConfig = completionContinuationRootConfig
	type childConfig = completionContinuationChildConfig
	type alphaConfig = completionContinuationAlphaConfig
	type betaConfig = completionContinuationBetaConfig
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Flags.Bool(&root.Config.Verbose).Placement(cli.FlagPlacementSubtree).Long("verbose")
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Dialect.ResponseFiles(true)
					child.Subcommands.Command(cli.Command[alphaConfig]{
						Name:        "alpha",
						Description: cli.Description{Short: "--alpha helper"},
					})
					child.Subcommands.Command(cli.Command[betaConfig]{
						Name:        "beta",
						Description: cli.Description{Short: "beta helper"},
					})
					child.Shortcut(cli.CommandShortcut{
						Name:       "quick",
						AppendArgs: []string{"@cfg"},
					})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"quick", "--a"},
		Cursor: cli.CompletionCursor{Argument: 1, Byte: 3},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode:   cli.CompletionMatchModePrefix,
				Case:   cli.CompletionCaseSensitive,
				Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldDescription},
			},
			Capabilities: cli.CompletionClientCapabilities{
				CandidateKinds: true,
				Descriptions:   true,
			},
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: request.Path, Content: []byte("--verbose")}, nil
			},
		},
	}
	clitest.Complete(t.Context(), app, request).Require(t,
		clitest.CompletionNotPartial(),
		clitest.CompletionItem("alpha").Present(),
		clitest.CompletionItem("beta").Absent(),
	)
}

// Candidate eligibility is decided on complete semantic facts before client
// capability projection. A description-only match remains eligible when the
// client cannot display descriptions; the admitted item's description is then
// omitted from the projected output.
func TestCompleteDescriptionMatchIndependentOfPresentationCapability(t *testing.T) {
	t.Parallel()
	type rootConfig = completionContinuationRootConfig
	type alphaConfig = completionContinuationAlphaConfig
	type betaConfig = completionContinuationBetaConfig
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[alphaConfig]{
				Name:        "alpha",
				Description: cli.Description{Short: "--alpha helper"},
			})
			root.Subcommands.Command(cli.Command[betaConfig]{
				Name:        "beta",
				Description: cli.Description{Short: "beta helper"},
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"--a"},
		Cursor: cli.CompletionCursor{Argument: 0, Byte: 3},
		Client: cli.CompletionClient{
			Match: cli.CompletionMatchOptions{
				Mode:   cli.CompletionMatchModePrefix,
				Case:   cli.CompletionCaseSensitive,
				Fields: []cli.CompletionMatchField{cli.CompletionMatchFieldDescription},
			},
			Capabilities: cli.CompletionClientCapabilities{
				CandidateKinds: true,
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.CompletionNotPartial(),
		clitest.CompletionItem("alpha").Present(),
		clitest.CompletionItem("beta").Absent(),
	)
	result, err := proof.Completion()
	if err != nil {
		t.Fatalf("Complete() error = %v", err)
	}
	if len(result.Items) != 1 || result.Items[0].Value != "alpha" {
		t.Fatalf("items = %+v, want exactly alpha", result.Items)
	}
	if result.Items[0].Description != "" {
		t.Fatalf("capability-off description leaked: %+v", result.Items[0])
	}
	if result.Items[0].Declaration.Kind != cli.DeclarationKindCommandEntry || result.Items[0].Declaration.CommandEntry == 0 {
		t.Fatalf("capability-independent declaration identity lost: %+v", result.Items[0].Declaration)
	}
	if result.Items[0].Match.Field != cli.CompletionMatchFieldDescription {
		t.Fatalf("match field = %v, want description", result.Items[0].Match.Field)
	}
}

// A pending-flag completion retains the fixed-tail response failure instead of
// dropping it when the pending route returns early.
func TestCompletePendingFlagRetainsFixedTailFailure(t *testing.T) {
	t.Parallel()
	type rootConfig = completionContinuationRootConfig
	type childConfig struct{ Mode string }
	cause := errors.New("pending fixed tail failed")
	calls := 0
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Dialect.ResponseFiles(true)
					child.Flags.String(&child.Config.Mode).CompleteBy(func(context.Context, *childConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						calls++
						return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "file"}}}, nil
					}).Long("mode")
					child.Shortcut(cli.CommandShortcut{
						Name:       "quick",
						Args:       []string{"--mode"},
						AppendArgs: []string{"@cfg"},
					})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"quick", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{}, cause
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.CompletionPartial(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present()),
	)
	if _, err := proof.Completion(); !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want pending fixed-tail cause", err)
	}
	if calls != 1 {
		t.Fatalf("pending callback calls = %d, want 1", calls)
	}
}

// A rejected candidate continuation retains its exact acquisition failure
// without publishing its rejected root and without re-acquiring the shared
// occurrence for an independent viable candidate.
func TestCompleteShortcutRejectedCandidateRootAccounting(t *testing.T) {
	t.Parallel()
	type rootConfig = completionContinuationRootConfig
	type childConfig = completionContinuationChildConfig
	type alphaConfig = completionContinuationAlphaConfig
	type betaConfig = completionContinuationBetaConfig
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Dialect.ResponseFiles(true)
					child.Subcommands.Command(cli.Command[alphaConfig]{
						Name: "alpha",
						Declare: func(alpha *cli.CommandBuilder[alphaConfig]) {
							alpha.Dialect.ResponseFiles(true)
						},
					})
					child.Subcommands.Command(cli.Command[betaConfig]{
						Name: "beta",
						Declare: func(beta *cli.CommandBuilder[betaConfig]) {
							beta.Dialect.ResponseFiles(false)
							beta.Arguments.Form(func(form *cli.ArgumentFormBuilder[betaConfig]) {
								form.String(&beta.Config.Value, "value")
							})
						},
					})
					child.Shortcut(cli.CommandShortcut{
						Name:       "quick",
						AppendArgs: []string{"@cfg"},
					})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	cause := errors.New("candidate response load failed")
	loads := 0
	request := cli.CompletionRequest{
		Args:   []string{"quick", ""},
		Cursor: cli.CompletionCursor{Argument: 1},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{CandidateKinds: true},
		},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{}, cause
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.CompletionPartial(),
		clitest.CompletionObservedItemsExactly(clitest.CompletionItem("beta")),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present()),
	)
	_, err := proof.Completion()
	if !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want candidate response cause", err)
	}
	diagnostics := cli.Diagnostics(err).Diagnostics
	if len(diagnostics) != 1 || diagnostics[0].Code != cli.DiagnosticResponseFileLoadFailure {
		t.Fatalf("rejected-root diagnostics = %+v, want one exact load failure", diagnostics)
	}
	if loads != 1 {
		t.Fatalf("rejected candidate loads = %d, want the shared occurrence acquired once", loads)
	}
}

func TestCompletePendingFlagResidualRetainsFixedTailFailure(t *testing.T) {
	t.Parallel()
	type rootConfig = completionContinuationRootConfig
	type childConfig struct{ Mode string }
	cause := errors.New("residual pending fixed tail failed")
	calls := 0
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Subcommands.Command(cli.Command[childConfig]{
				Name: "serve",
				Declare: func(child *cli.CommandBuilder[childConfig]) {
					child.Dialect.ResponseFiles(true)
					child.Flags.String(&child.Config.Mode).CompleteBy(func(context.Context, *childConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						calls++
						return cli.CompletionContribution{Candidates: []cli.CompletionCandidate{{Value: "fast"}}}, nil
					}).Long("mode")
					child.Shortcut(cli.CommandShortcut{
						Name:       "quick",
						AppendArgs: []string{"@cfg"},
					})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args:   []string{"quick", "--mode", ""},
		Cursor: cli.CompletionCursor{Argument: 2},
		ResponseFiles: cli.ResponseFileAccess{
			Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{}, cause
			},
		},
	}
	proof := clitest.Complete(t.Context(), app, request)
	proof.Require(t,
		clitest.CompletionPartial(),
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticResponseFileLoadFailure).Present()),
	)
	if _, err := proof.Completion(); !errors.Is(err, cause) {
		t.Fatalf("Complete() error = %v, want residual pending fixed-tail cause", err)
	}
	if calls != 1 {
		t.Fatalf("pending callback calls = %d, want 1", calls)
	}
}
