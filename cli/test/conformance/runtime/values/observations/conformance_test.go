package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type valueStateNameEnabledConfig struct {
	Name    string
	Enabled bool
}

type valueStateModeConfig struct{ Mode string }

type valueStateSecretPathConfig struct {
	Secret string
	Path   string
}

type valueStateModePathConfig struct {
	Mode string
	Path string
}

func TestInspectResolvedRootSelectionSelectsRootWithoutDiagnostics(t *testing.T) {
	t.Parallel()
	type config = valueStateNameEnabledConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Name).Long("name")
			root.Flags.Bool(&root.Config.Enabled).Long("enabled")
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "child",
			})
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"--name", "alpha", "--enabled"},
	}).Require(t,
		clitest.DiagnosticsExactly(),
		clitest.RootCommand().Selected(),
	)
}

func TestZeroValueStateContributorsAreEmpty(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueState{}).Contributors(); got != nil {
		t.Fatalf("Contributors() = %#v, want nil", got)
	}
}

func TestZeroValueStateProducersAreEmpty(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueState{}).Producers(); got != nil {
		t.Fatalf("Producers() = %#v, want nil", got)
	}
}

func TestZeroValueStateAndCandidateAreNotSensitive(t *testing.T) {
	t.Parallel()
	if (cli.ValueState{}).Sensitive() {
		t.Fatal("zero ValueState is sensitive")
	}
	if (cli.ValueCandidate{}).Sensitive() {
		t.Fatal("zero ValueCandidate is sensitive")
	}
}

func TestZeroValueCandidateSourceIsUnknown(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).ProducerKind(); got != cli.ValueProducerKindUnknown {
		t.Fatalf("Source() = %v, want unknown", got)
	}
}

func TestZeroValueCandidateTierIsUnknown(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).Tier(); got != cli.ResolutionTierUnknown {
		t.Fatalf("Tier() = %v, want unknown", got)
	}
}

func TestZeroValueCandidateDispositionIsUnknown(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).Disposition(); got != cli.ValueCandidateDispositionUnknown {
		t.Fatalf("Disposition() = %v, want unknown", got)
	}
}

func TestZeroValueCandidateContributionIsUnknown(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).Contribution(); got != cli.ValueCandidateContributionUnknown {
		t.Fatalf("Contribution() = %v, want unknown", got)
	}
}

func TestZeroValueCandidateDeclarationIsZero(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).Declaration(); got != (cli.DeclarationIdentity{}) {
		t.Fatalf("Declaration() = %#v, want zero", got)
	}
}

func TestZeroValueCandidateInputSourceIsAbsent(t *testing.T) {
	t.Parallel()
	if got, ok := (cli.ValueCandidate{}).InputSource(); ok || got != (cli.InputSourceID{}) {
		t.Fatalf("InputSource() = %#v, %v, want zero, false", got, ok)
	}
}

func TestZeroValueCandidateOriginsAreEmpty(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).Origins(); got != nil {
		t.Fatalf("Origins() = %#v, want nil", got)
	}
}

func TestZeroValueCandidateInputIsAbsent(t *testing.T) {
	t.Parallel()
	if got, ok := (cli.ValueCandidate{}).Input(); ok || got != "" {
		t.Fatalf("Input() = %q, %v, want empty, false", got, ok)
	}
}

func TestZeroValueCandidateInputIsNotRedacted(t *testing.T) {
	t.Parallel()
	if (cli.ValueCandidate{}).InputRedacted() {
		t.Fatal("zero ValueCandidate reports redacted input")
	}
}

func TestZeroValueCandidateRepresentationIsAbsent(t *testing.T) {
	t.Parallel()
	if got, ok := (cli.ValueCandidate{}).Representation(); ok || got.Kind != cli.ValueRepresentationUnknown ||
		got.Text != "" ||
		got.Tokens != nil ||
		got.Redacted {
		t.Fatalf("Representation() = %#v, %v, want zero, false", got, ok)
	}
}

func TestZeroValueCandidateDomainEntryIsZero(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).DomainEntry(); got != 0 {
		t.Fatalf("DomainEntry() = %v, want zero", got)
	}
}

func TestZeroValueCandidateSuppressionIsUnknown(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).Suppression(); got != cli.ValueCandidateSuppressionUnknown {
		t.Fatalf("Suppression() = %v, want unknown", got)
	}
}

func TestZeroValueCandidateSuppressedByIsEmpty(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).SuppressedBy(); got != nil {
		t.Fatalf("SuppressedBy() = %#v, want nil", got)
	}
}

func TestZeroValueCandidateConflictsWithIsEmpty(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueCandidate{}).ConflictsWith(); got != nil {
		t.Fatalf("ConflictsWith() = %#v, want nil", got)
	}
}

func TestZeroDependenciesStateReturnsUnknown(t *testing.T) {
	t.Parallel()
	type config = valueStateModeConfig
	var mode cli.Destination[config, string]
	var dependencies cli.Dependencies
	if state, ok := dependencies.State(mode); ok || state.State() != cli.ResolutionStateUnknown {
		t.Fatalf("empty Dependencies.State = (%#v, %v), want unknown,false", state, ok)
	}
}

func TestZeroValueStateResolutionStateIsUnknown(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueState{}).State(); got != cli.ResolutionStateUnknown {
		t.Fatalf("zero ValueState.State() = %v, want unknown", got)
	}
}

func TestValueStateCandidatesExposeCompletionDependencyCandidates(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueState{}).Candidates(); got != nil {
		t.Fatalf("zero ValueState.Candidates() = %#v, want nil", got)
	}

	type config = valueStateModePathConfig
	observed := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Values.ResolveWith(mode, cli.Value.KeepLast())
			root.Flags.ValueFor(mode).Occurrences(cli.Count.Between(1, 2)).Long("mode")
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(mode)
				if !ok {
					t.Fatal("completion dependency ValueState is unavailable")
				}
				if len(state.Candidates()) != 2 {
					t.Fatalf("Candidates() = %#v, want two candidates", state.Candidates())
				}
				if len(state.Contributors()) != 1 {
					t.Fatalf("Contributors() = %#v, want one effective contributor", state.Contributors())
				}
				observed = true
				return cli.CompletionContribution{}, nil
			}).From(mode).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--mode", "first", "--mode", "second", "--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 5,
		},
	}).Require(t, clitest.DiagnosticsExactly())
	if !observed {
		t.Fatal("completion dependency callback did not observe ValueState")
	}
}

func TestValueStateProducersExposeExplicitAndDefaultProducers(t *testing.T) {
	t.Parallel()
	if got := (cli.ValueState{}).Producers(); got != nil {
		t.Fatalf("zero ValueState.Producers() = %#v, want nil", got)
	}

	type config = valueStateModePathConfig
	observed := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Values.Default(mode, "default")
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(mode)
				if !ok {
					t.Fatal("completion dependency ValueState is unavailable")
				}
				producers := state.Producers()
				if len(producers) < 2 {
					t.Fatalf("Producers() = %#v, want explicit and default producers", producers)
				}
				if producers[0].Kind == cli.ValueProducerKindUnknown || producers[0].Tier == cli.ResolutionTierUnknown ||
					producers[0].Outcome == cli.ValueProducerOutcomeUnknown {
					t.Fatalf("producer semantics = %#v", producers[0])
				}
				observed = true
				return cli.CompletionContribution{}, nil
			}).From(mode).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--mode", "explicit", "--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 3,
		},
	}).Require(t, clitest.DiagnosticsExactly())
	if !observed {
		t.Fatal("completion dependency callback did not observe producers")
	}
}

func TestValueStateSensitivityPropagatesToCandidates(t *testing.T) {
	t.Parallel()
	if (cli.ValueState{}).Sensitive() {
		t.Fatal("zero ValueState is sensitive")
	}
	var zeroCandidate cli.ValueCandidate
	if zeroCandidate.Sensitive() {
		t.Fatal("zero ValueCandidate is sensitive")
	}

	type config = valueStateSecretPathConfig
	observed := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret").Sensitive()
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(secret)
				if !ok || !state.Sensitive() || len(state.Candidates()) != 1 || !state.Candidates()[0].Sensitive() {
					t.Fatalf("sensitive ValueState = %#v, ok=%v", state, ok)
				}
				observed = true
				return cli.CompletionContribution{}, nil
			}).From(secret).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--secret", "hidden", "--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 3,
		},
	}).Require(t, clitest.DiagnosticsExactly())
	if !observed {
		t.Fatal("completion dependency callback did not observe sensitivity")
	}
}

func TestValueCandidateInspectionAccessorsExposeResolvedMetadata(t *testing.T) {
	t.Parallel()
	var zero cli.ValueCandidate
	if zero.Disposition() != cli.ValueCandidateDispositionUnknown ||
		zero.Contribution() != cli.ValueCandidateContributionUnknown ||
		zero.Declaration() != (cli.DeclarationIdentity{}) {
		t.Fatalf("zero candidate inspection methods returned nonzero semantics")
	}

	type config = valueStateModePathConfig
	observed := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(mode)
				if !ok || len(state.Candidates()) != 1 {
					t.Fatalf("ValueState = %#v, ok=%v", state, ok)
				}
				candidate := state.Candidates()[0]
				if candidate.Disposition() == cli.ValueCandidateDispositionUnknown ||
					candidate.Contribution() == cli.ValueCandidateContributionUnknown ||
					candidate.Declaration() == (cli.DeclarationIdentity{}) {
					t.Fatalf("candidate inspection semantics are incomplete")
				}
				observed = true
				return cli.CompletionContribution{}, nil
			}).From(mode).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--mode", "fast", "--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 3,
		},
	}).Require(t, clitest.DiagnosticsExactly())
	if !observed {
		t.Fatal("completion dependency callback did not inspect a candidate")
	}
}

func TestValueCandidateInputSourceIsAvailableForObservedInput(t *testing.T) {
	t.Parallel()
	var zero cli.ValueCandidate
	if source, ok := zero.InputSource(); ok || source != (cli.InputSourceID{}) {
		t.Fatalf("zero ValueCandidate.InputSource() = (%#v,%v)", source, ok)
	}

	type config = valueStateModePathConfig
	observed := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(mode)
				if !ok || len(state.Candidates()) != 1 {
					t.Fatalf("ValueState = %#v, ok=%v", state, ok)
				}
				if source, ok := state.Candidates()[0].InputSource(); !ok || source == (cli.InputSourceID{}) {
					t.Fatalf("candidate InputSource() = (%#v,%v)", source, ok)
				}
				observed = true
				return cli.CompletionContribution{}, nil
			}).From(mode).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--mode", "fast", "--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 3,
		},
	}).Require(t, clitest.DiagnosticsExactly())
	if !observed {
		t.Fatal("completion dependency callback did not observe input source")
	}
}

func TestValueCandidateInputReturnsObservedInput(t *testing.T) {
	t.Parallel()
	type config = valueStateModePathConfig
	observed := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(mode)
				if !ok || len(state.Candidates()) != 1 {
					t.Fatalf("ValueState = %#v, ok=%v", state, ok)
				}
				input, ok := state.Candidates()[0].Input()
				if !ok || input != "fast" {
					t.Fatalf("candidate Input() = (%q,%v), want fast,true", input, ok)
				}
				observed = true
				return cli.CompletionContribution{}, nil
			}).From(mode).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--mode", "fast", "--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 3,
		},
	}).Require(t, clitest.DiagnosticsExactly())
	if !observed {
		t.Fatal("completion dependency callback did not observe candidate input")
	}
}

func TestValueCandidateRepresentationReturnsObservedText(t *testing.T) {
	t.Parallel()
	type config = valueStateModePathConfig
	observed := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(mode)
				if !ok || len(state.Candidates()) != 1 {
					t.Fatalf("ValueState = %#v, ok=%v", state, ok)
				}
				representation, ok := state.Candidates()[0].Representation()
				if !ok || representation.Text != "fast" || representation.Redacted {
					t.Fatalf("candidate Representation() = (%#v,%v)", representation, ok)
				}
				observed = true
				return cli.CompletionContribution{}, nil
			}).From(mode).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--mode", "fast", "--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 3,
		},
	}).Require(t, clitest.DiagnosticsExactly())
	if !observed {
		t.Fatal("completion dependency callback did not observe representation")
	}
}

func TestValueCandidateRelationsExposeSuppressionAndConflicts(t *testing.T) {
	t.Parallel()
	t.Run("suppression", func(t *testing.T) {
		t.Parallel()
		type config = valueStateModePathConfig
		observed := false
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				mode := root.Values.String(&root.Config.Mode)
				root.Values.ResolveWith(mode, cli.Value.KeepLast())
				root.Flags.ValueFor(mode).Occurrences(cli.Count.Between(1, 2)).Long("mode")
				root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
					state, ok := request.Dependencies.State(mode)
					if !ok || len(state.Candidates()) != 2 {
						t.Fatalf("ValueState = %#v, ok=%v", state, ok)
					}
					found := false
					for _, candidate := range state.Candidates() {
						_ = candidate.ConflictsWith()
						if related := candidate.SuppressedBy(); len(related) != 0 {
							found = true
							if candidate.Suppression() != cli.ValueCandidateSuppressionKeepLast {
								t.Fatalf("suppressed candidate reason = %v", candidate.Suppression())
							}
						}
					}
					if !found {
						t.Fatal("no candidate exposed its suppressing candidate")
					}
					observed = true
					return cli.CompletionContribution{}, nil
				}).From(mode).
					Long("path")
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Complete(t.Context(), app, cli.CompletionRequest{
			Args: []string{"--mode", "first", "--mode", "second", "--path", ""},
			Cursor: cli.CompletionCursor{
				Argument: 5,
			},
		}).Require(t, clitest.DiagnosticsExactly())
		if !observed {
			t.Fatal("completion dependency callback did not observe suppression relation")
		}
	})

	t.Run("conflict", func(t *testing.T) {
		t.Parallel()
		type config = valueStateModePathConfig
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			Declare: func(root *cli.CommandBuilder[config]) {
				mode := root.Values.String(&root.Config.Mode)
				root.Flags.ValueFor(mode).Occurrences(cli.Count.Between(1, 2)).Long("mode")
			},
		}
		app := clitest.Compile(t, definition)
		value := clitest.RootCommand().Flag("--mode").Value()
		first, second := value.CandidateAt(0), value.CandidateAt(1)
		request := cli.InspectionRequest{
			Args: []string{"--mode", "first", "--mode", "second"},
		}
		clitest.Inspect(t.Context(), app, request).Require(t,
			clitest.InspectionRejected(),
			clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
			value.Failed(),
			value.CandidatesExactly(first, second),
			first.ConflictsWithExactly(second),
			second.ConflictsWithExactly(first),
		)
	})
}

func TestZeroValueObservationsAreUnknownAndEmpty(t *testing.T) {
	t.Parallel()

	state := cli.ValueState{}
	if got := state.State(); got != cli.ResolutionStateUnknown {
		t.Fatalf("ValueState.State() = %v, want unknown", got)
	}
	if got := state.Contributors(); got != nil {
		t.Fatalf("ValueState.Contributors() = %#v, want nil", got)
	}
	if got := state.Producers(); got != nil {
		t.Fatalf("ValueState.Producers() = %#v, want nil", got)
	}
	if got := state.Candidates(); got != nil {
		t.Fatalf("ValueState.Candidates() = %#v, want nil", got)
	}
	if state.Sensitive() {
		t.Fatal("zero ValueState is sensitive")
	}

	candidate := cli.ValueCandidate{}
	if candidate.Sensitive() {
		t.Fatal("zero ValueCandidate is sensitive")
	}
	if got := candidate.ProducerKind(); got != cli.ValueProducerKindUnknown {
		t.Fatalf("ValueCandidate.ProducerKind() = %v, want unknown", got)
	}
	if got := candidate.Tier(); got != cli.ResolutionTierUnknown {
		t.Fatalf("ValueCandidate.Tier() = %v, want unknown", got)
	}
	if got := candidate.Disposition(); got != cli.ValueCandidateDispositionUnknown {
		t.Fatalf("ValueCandidate.Disposition() = %v, want unknown", got)
	}
	if got := candidate.Contribution(); got != cli.ValueCandidateContributionUnknown {
		t.Fatalf("ValueCandidate.Contribution() = %v, want unknown", got)
	}
	if got := candidate.Declaration(); got != (cli.DeclarationIdentity{}) {
		t.Fatalf("ValueCandidate.Declaration() = %#v, want zero", got)
	}
	if got, ok := candidate.InputSource(); ok || got != (cli.InputSourceID{}) {
		t.Fatalf("ValueCandidate.InputSource() = %#v, %v, want zero, false", got, ok)
	}
	if got := candidate.Origins(); got != nil {
		t.Fatalf("ValueCandidate.Origins() = %#v, want nil", got)
	}
	if got, ok := candidate.Input(); ok || got != "" {
		t.Fatalf("ValueCandidate.Input() = %q, %v, want empty, false", got, ok)
	}
	if candidate.InputRedacted() {
		t.Fatal("zero ValueCandidate reports redacted input")
	}
	if got, ok := candidate.Representation(); ok || got.Kind != cli.ValueRepresentationUnknown ||
		got.Text != "" || got.Tokens != nil || got.Redacted {
		t.Fatalf("ValueCandidate.Representation() = %#v, %v, want zero, false", got, ok)
	}
	if got := candidate.DomainEntry(); got != 0 {
		t.Fatalf("ValueCandidate.DomainEntry() = %v, want zero", got)
	}
	if got := candidate.Suppression(); got != cli.ValueCandidateSuppressionUnknown {
		t.Fatalf("ValueCandidate.Suppression() = %v, want unknown", got)
	}
	if got := candidate.SuppressedBy(); got != nil {
		t.Fatalf("ValueCandidate.SuppressedBy() = %#v, want nil", got)
	}
	if got := candidate.ConflictsWith(); got != nil {
		t.Fatalf("ValueCandidate.ConflictsWith() = %#v, want nil", got)
	}
}

func TestValueStateCompletionDependenciesExposeCandidatesProducersAndSensitivity(t *testing.T) {
	t.Parallel()
	type config struct {
		Mode   string
		Secret string
		Path   string
	}

	observed := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Values.ResolveWith(mode, cli.Value.KeepLast())
			root.Values.Default(mode, "default")
			root.Flags.ValueFor(mode).Occurrences(cli.Count.Between(1, 2)).Long("mode")

			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Flags.ValueFor(secret).Long("secret").Sensitive()

			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				modeState, ok := request.Dependencies.State(mode)
				if !ok {
					t.Fatal("mode completion dependency ValueState is unavailable")
				}
				candidates := modeState.Candidates()
				if len(candidates) != 3 {
					t.Fatalf("mode Candidates() = %#v, want two explicit candidates plus declared default", candidates)
				}
				flagCandidates := 0
				for _, candidate := range candidates {
					if candidate.ProducerKind() == cli.ValueProducerKindFlag {
						flagCandidates++
					}
				}
				if flagCandidates != 2 {
					t.Fatalf("mode flag candidates = %d, want 2", flagCandidates)
				}
				if len(modeState.Contributors()) != 1 {
					t.Fatalf("mode Contributors() = %#v, want one effective contributor", modeState.Contributors())
				}
				producers := modeState.Producers()
				if len(producers) < 2 {
					t.Fatalf("mode Producers() = %#v, want explicit and default producers", producers)
				}
				for _, producer := range producers {
					if producer.Kind == cli.ValueProducerKindUnknown || producer.Tier == cli.ResolutionTierUnknown || producer.Outcome == cli.ValueProducerOutcomeUnknown {
						t.Fatalf("mode producer semantics = %#v", producer)
					}
				}

				secretState, ok := request.Dependencies.State(secret)
				if !ok || !secretState.Sensitive() || len(secretState.Candidates()) != 1 || !secretState.Candidates()[0].Sensitive() {
					t.Fatalf("sensitive ValueState = %#v, ok=%v", secretState, ok)
				}
				observed = true
				return cli.CompletionContribution{}, nil
			}).From(mode, secret).Long("path")
		},
	}
	app := clitest.Compile(t, definition)

	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--mode", "first", "--mode", "second", "--secret", "hidden", "--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 7,
		},
	}).Require(t, clitest.DiagnosticsExactly())
	if !observed {
		t.Fatal("completion dependency callback did not observe ValueState")
	}
}

func TestValueCandidateAccessorsExposeResolvedInputMetadata(t *testing.T) {
	t.Parallel()
	type config = valueStateModePathConfig
	observed := false
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			mode := root.Values.String(&root.Config.Mode)
			root.Flags.ValueFor(mode).Long("mode")
			root.Flags.String(&root.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				state, ok := request.Dependencies.State(mode)
				if !ok || len(state.Candidates()) != 1 {
					t.Fatalf("ValueState = %#v, ok=%v", state, ok)
				}
				candidate := state.Candidates()[0]
				if candidate.Disposition() == cli.ValueCandidateDispositionUnknown ||
					candidate.Contribution() == cli.ValueCandidateContributionUnknown ||
					candidate.Declaration() == (cli.DeclarationIdentity{}) {
					t.Fatalf("candidate semantic metadata is incomplete: %#v", candidate)
				}
				if source, ok := candidate.InputSource(); !ok || source == (cli.InputSourceID{}) {
					t.Fatalf("candidate InputSource() = (%#v,%v)", source, ok)
				}
				if input, ok := candidate.Input(); !ok || input != "fast" {
					t.Fatalf("candidate Input() = (%q,%v), want fast,true", input, ok)
				}
				representation, ok := candidate.Representation()
				if !ok || representation.Kind != cli.ValueRepresentationText || representation.Text != "fast" || representation.Redacted {
					t.Fatalf("candidate Representation() = (%#v,%v)", representation, ok)
				}
				observed = true
				return cli.CompletionContribution{}, nil
			}).From(mode).
				Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	clitest.Complete(t.Context(), app, cli.CompletionRequest{
		Args: []string{"--mode", "fast", "--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 3,
		},
	}).Require(t, clitest.DiagnosticsExactly())
	if !observed {
		t.Fatal("completion dependency callback did not observe candidate metadata")
	}
}

func TestComputedCandidateProvenanceSeparatesDependencySource(t *testing.T) {
	t.Parallel()
	type config struct{ Source, Derived string }
	var executed []config
	definition := cli.Definition[config]{
		Name: "derived-provenance",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			source := root.Values.String(&root.Config.Source)
			root.Flags.ValueFor(source).Long("source")
			derived := root.Values.Derive(&root.Config.Derived, cli.Value.ComputedBy(func(_ context.Context, _ *config, deps cli.Dependencies) (string, error) {
				value, ok := deps.Get(source)
				if !ok {
					return "", errors.New("source unavailable")
				}
				return "derived:" + value, nil
			}).From(source))
			// Demand the derived value through a runnable Rule so Inspection
			// must settle it before projecting candidate provenance.
			root.Rule.Require(derived)
		},
		Run: func(_ context.Context, value *config) error {
			executed = append(executed, *value)
			return nil
		},
	}
	app := clitest.Compile(t, definition)
	inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--source", "alpha"}})
	if err != nil || inspection.Status != cli.InspectionStatusReady {
		t.Fatalf("Inspect status=%v err=%v", inspection.Status, err)
	}
	root := inspection.Commands[inspection.Selection.Command.Root]
	if len(root.Values) != 2 {
		t.Fatalf("root values=%#v", root.Values)
	}
	input := inspection.Values[root.Values[0]]
	derived := inspection.Values[root.Values[1]]
	if len(input.Candidates) != 1 || len(derived.Candidates) != 1 || len(derived.Producers) != 1 {
		t.Fatalf("input=%#v derived=%#v", input, derived)
	}
	inputCandidate := inspection.ValueCandidates[input.Candidates[0]]
	derivedCandidate := inspection.ValueCandidates[derived.Candidates[0]]
	if inputCandidate.Input == nil || inputCandidate.Input.Text != "alpha" || len(inputCandidate.Origins) == 0 {
		t.Fatalf("flag input provenance=%#v", inputCandidate)
	}
	if derivedCandidate.Input != nil || derived.Producers[0].Kind != cli.ValueProducerKindDerived ||
		len(derived.Producers[0].Dependencies) != 1 || derived.Producers[0].Dependencies[0] != root.Values[0] {
		t.Fatalf("computed candidate borrowed direct input or lost dependency: candidate=%#v producer=%#v", derivedCandidate, derived.Producers[0])
	}
	// The detached candidate proves provenance. The independent typed Run
	// observation proves the computed result without assuming that Inspect
	// publishes an optional representation for this derived destination.
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--source", "alpha"}}); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(executed) != 1 || executed[0] != (config{Source: "alpha", Derived: "derived:alpha"}) {
		t.Fatalf("typed derived execution=%#v", executed)
	}
}

func TestEnvironmentContributionKindsRespectSelectedOwnerAndPrecedence(t *testing.T) { //nolint:tparallel // Subtests share the executed-run history and assert the total run count afterwards.
	t.Parallel()
	type config struct{ Name string }
	var executed []string
	definition := cli.Definition[config]{
		Name: "precedence", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Values.Default(name, "default")
			root.Values.Environment(name, "TOOL_NAME")
			root.Flags.ValueFor(name).Long("name")
		},
		Run: func(_ context.Context, c *config) error { executed = append(executed, c.Name); return nil },
	}
	app := clitest.Compile(t, definition)
	for _, tc := range []struct { //nolint:paralleltest // Shares the executed-run history; parallel execution would race.
		name string
		args []string
		env  cli.Env
		want string
		kind cli.ValueProducerKind
	}{
		{name: "static-default", want: "default", kind: cli.ValueProducerKindStaticDefault},
		{name: "environment", env: cli.Env{{Name: "TOOL_NAME", Value: "environment"}}, want: "environment", kind: cli.ValueProducerKindEnvironment},
		{name: "flag-over-environment", args: []string{"--name", "explicit"}, env: cli.Env{{Name: "TOOL_NAME", Value: "environment"}}, want: "explicit", kind: cli.ValueProducerKindFlag},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request := cli.InspectionRequest{Args: tc.args, Env: tc.env}
			inspection, err := app.Inspect(t.Context(), request)
			if err != nil || inspection.Status != cli.InspectionStatusReady {
				t.Fatalf("Inspect status=%v err=%v", inspection.Status, err)
			}
			root := inspection.Commands[inspection.Selection.Command.Root]
			if len(root.Values) != 1 {
				t.Fatalf("root values=%#v", root.Values)
			}
			value := inspection.Values[root.Values[0]]
			if value.Representation == nil || value.Representation.Text != tc.want || len(value.Contributors) != 1 {
				t.Fatalf("effective value=%#v want %q with one contributor", value, tc.want)
			}
			winner := inspection.ValueCandidates[value.Contributors[0]]
			if winner.ProducerIndex < 0 || winner.ProducerIndex >= len(value.Producers) || value.Producers[winner.ProducerIndex].Kind != tc.kind {
				t.Fatalf("effective producer=%#v candidate=%#v want kind=%v", value.Producers, winner, tc.kind)
			}
			runRequest := cli.RunRequest{Args: tc.args, Env: tc.env}
			if err := app.Run(t.Context(), runRequest); err != nil {
				t.Fatalf("typed Run: %v", err)
			}
			if len(executed) == 0 || executed[len(executed)-1] != tc.want {
				t.Fatalf("typed Run configurations=%#v want last %q", executed, tc.want)
			}
		})
	}
	if len(executed) != 3 {
		t.Fatalf("Run calls=%d want 3", len(executed))
	}
}

func TestValuePrecedenceUsesSourceOrderNotProducerCompletion(t *testing.T) {
	t.Parallel()
	// A delayed producer must not outrank an explicit argument merely because
	// the source callback is evaluated after lexical input has been accepted.
	type config struct{ Name string }
	calls := 0
	definition := cli.Definition[config]{
		Name: "precedence-order", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			name := root.Values.String(&root.Config.Name)
			root.Flags.ValueFor(name).Long("name")
			root.Values.ComputedDefault(name, cli.Value.ComputedBy(func(_ context.Context, _ *config, _ cli.Dependencies) (string, error) {
				calls++
				return "computed", nil
			}))
		},
	}
	app := clitest.Compile(t, definition)
	value := clitest.RootCommand().Flag("--name").Value()
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--name", "explicit"}}).Require(t,
		clitest.InspectionReady(), value.Resolved(), value.Text("explicit"))
	if calls != 0 {
		t.Fatalf("suppressed low-precedence producer invoked %d times", calls)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(), value.Resolved(), value.Text("computed"))
	if calls != 1 {
		t.Fatalf("demanded computed default invoked %d times want 1", calls)
	}
}
