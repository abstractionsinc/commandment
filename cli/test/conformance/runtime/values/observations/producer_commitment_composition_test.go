package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A successful zero-entry keyed contribution is committed without candidate
// entries and still suppresses a static fallback. Optional failure is distinct
// from omission: the failed producer publishes no candidate and leaves the
// destination failed rather than falling through.
func TestProducerCommitmentZeroEntryAndOptionalFailureHistory(t *testing.T) {
	t.Parallel()

	t.Run("zero-entry keyed contribution", func(t *testing.T) {
		t.Parallel()
		type config struct{ M map[string]int }
		calls := 0
		definition := cli.Definition[config]{
			Name: "tool", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				m := root.Values.Keyed(&root.Config.M, cli.Value.Keyed(cli.Value.String(), cli.Value.Int()))
				root.Values.Default(m, map[string]int{"static": 1})
				root.Values.ComputedDefault(m, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (map[string]int, error) {
					calls++
					return map[string]int{}, nil
				}))
			},
		}
		app := clitest.Compile(t, definition)
		in, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		if err != nil {
			t.Fatal(err)
		}
		schema := app.Schema()
		value := in.Values[schema.Commands[schema.Root].Values[0]]
		if value.State != cli.ResolutionStateResolved || len(value.Producers) != 2 {
			t.Fatalf("keyed value = %+v", value)
		}
		static, computed := value.Producers[0], value.Producers[1]
		if static.Kind != cli.ValueProducerKindStaticDefault || static.Outcome != cli.ValueProducerOutcomeContributed ||
			computed.Kind != cli.ValueProducerKindComputedDefault || computed.Outcome != cli.ValueProducerOutcomeContributed {
			t.Fatalf("producer commitment = computed %+v static %+v", computed, static)
		}
		if len(value.Candidates) != 2 || len(value.Contributors) != 1 {
			t.Fatalf("candidate population = %+v", value)
		}
		effective := in.ValueCandidates[value.Contributors[0]]
		suppressed := in.ValueCandidates[value.Candidates[1]]
		if effective.ProducerIndex != 1 || effective.Disposition != cli.ValueCandidateDispositionEffective ||
			effective.Contribution != cli.ValueCandidateContributionKeyedReplacement || len(effective.Entries) != 0 {
			t.Errorf("effective empty keyed candidate = %+v", effective)
		}
		if suppressed.ProducerIndex != 0 || suppressed.Disposition != cli.ValueCandidateDispositionSuppressed || len(suppressed.Entries) != 0 {
			t.Errorf("suppressed static candidate = %+v", suppressed)
		}
		if calls != 1 {
			t.Fatalf("computed calls = %d, want 1", calls)
		}
	})

	t.Run("invocation provider suppresses failed computed default", func(t *testing.T) {
		t.Parallel()
		type config struct{ S string }
		cause := errors.New("computed failure behind provider")
		calls := 0
		var destination cli.Destination[config, string]
		definition := cli.Definition[config]{
			Name: "tool", Help: cli.HelpConfig{Disabled: true},
			Declare: func(root *cli.CommandBuilder[config]) {
				destination = root.Values.String(&root.Config.S)
				root.Values.Default(destination, "static")
				root.Values.ComputedDefault(destination, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
					calls++
					return "", cause
				}))
			},
		}
		app := clitest.Compile(t, definition)
		schema := app.Schema()
		source := schema.Commands[schema.Root].Values[0]

		failed, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		if !errors.Is(err, cause) || calls != 1 {
			t.Fatalf("without provider: calls=%d error=%v", calls, err)
		}
		failedValue := failed.Values[source]
		if failedValue.State != cli.ResolutionStateFailed || len(failedValue.Producers) != 2 ||
			failedValue.Producers[0].Kind != cli.ValueProducerKindStaticDefault ||
			failedValue.Producers[1].Kind != cli.ValueProducerKindComputedDefault ||
			failedValue.Producers[1].Outcome != cli.ValueProducerOutcomeFailed {
			t.Fatalf("without provider value = %+v", failedValue)
		}
		if len(failedValue.Candidates) != 1 ||
			failed.ValueCandidates[failedValue.Candidates[0]].Disposition != cli.ValueCandidateDispositionUnresolved {
			t.Fatalf("without provider candidates = %+v", failedValue.Candidates)
		}

		defaults := []cli.DefaultProvider{cli.DefaultsFor[config](func(_ context.Context, supply *cli.DefaultSupply[config]) error {
			supply.Set(destination, "provider-value")
			return nil
		})}
		supplied, err := app.Inspect(t.Context(), cli.InspectionRequest{Defaults: defaults})
		if err != nil || calls != 1 {
			t.Fatalf("with provider: calls=%d error=%v", calls, err)
		}
		value := supplied.Values[source]
		if value.State != cli.ResolutionStateResolved || len(value.Producers) != 3 || len(value.Contributors) != 1 {
			t.Fatalf("with provider value = %+v", value)
		}
		provider, static, computed := value.Producers[0], value.Producers[1], value.Producers[2]
		if provider.Kind != cli.ValueProducerKindInvocationDefault || provider.Outcome != cli.ValueProducerOutcomeContributed ||
			static.Kind != cli.ValueProducerKindStaticDefault || static.Outcome != cli.ValueProducerOutcomeContributed ||
			computed.Kind != cli.ValueProducerKindComputedDefault || computed.Outcome != cli.ValueProducerOutcomeSkipped {
			t.Fatalf("with provider producers = provider %+v static %+v computed %+v", provider, static, computed)
		}
		effective := supplied.ValueCandidates[value.Contributors[0]]
		suppressed := supplied.ValueCandidates[value.Candidates[1]]
		if effective.ProducerIndex != 0 || effective.Disposition != cli.ValueCandidateDispositionEffective ||
			suppressed.ProducerIndex != 1 || suppressed.Disposition != cli.ValueCandidateDispositionSuppressed {
			t.Fatalf("with provider candidates = effective %+v suppressed %+v", effective, suppressed)
		}
	})

	t.Run("optional failure versus omission", func(t *testing.T) {
		t.Parallel()
		for _, failure := range []bool{false, true} {
			name := "omission"
			if failure {
				name = "failure"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				type config struct{ S string }
				cause := errors.New("optional computed failure")
				calls := 0
				definition := cli.Definition[config]{
					Name: "tool", Help: cli.HelpConfig{Disabled: true},
					Declare: func(root *cli.CommandBuilder[config]) {
						s := root.Values.String(&root.Config.S)
						root.Values.Default(s, "static")
						root.Values.OptionalComputedDefault(s, cli.Value.OptionallyComputedBy(func(context.Context, *config, cli.Dependencies) (cli.ValueContribution[string], error) {
							calls++
							if failure {
								return cli.OmitValue[string](), cause
							}
							return cli.OmitValue[string](), nil
						}))
					},
				}
				app := clitest.Compile(t, definition)
				in, err := app.Inspect(t.Context(), cli.InspectionRequest{})
				if failure {
					if !errors.Is(err, cause) {
						t.Fatalf("Inspect() error = %v, want optional cause", err)
					}
				} else if err != nil {
					t.Fatal(err)
				}
				schema := app.Schema()
				value := in.Values[schema.Commands[schema.Root].Values[0]]
				if calls != 1 || len(value.Producers) != 2 {
					t.Fatalf("calls=%d value=%+v", calls, value)
				}
				static, computed := value.Producers[0], value.Producers[1]
				if computed.Kind != cli.ValueProducerKindComputedDefault ||
					static.Kind != cli.ValueProducerKindStaticDefault ||
					static.Outcome != cli.ValueProducerOutcomeContributed {
					t.Fatalf("producer identity = computed %+v static %+v", computed, static)
				}
				if failure {
					if value.State != cli.ResolutionStateFailed ||
						computed.Outcome != cli.ValueProducerOutcomeFailed ||
						len(value.Candidates) != 1 || len(value.Contributors) != 0 {
						t.Fatalf("failure history = %+v", value)
					}
					candidate := in.ValueCandidates[value.Candidates[0]]
					if candidate.ProducerIndex != 0 ||
						candidate.Disposition != cli.ValueCandidateDispositionUnresolved {
						t.Errorf("static candidate after failure = %+v", candidate)
					}
				} else if value.State != cli.ResolutionStateResolved ||
					computed.Outcome != cli.ValueProducerOutcomeOmitted ||
					len(value.Contributors) != 1 {
					t.Fatalf("omission history = %+v", value)
				}
			})
		}
	})
}

// A response source commits one effective explicit candidate and suppresses the
// computed default without calling it. A later failure and a repeated failure
// retain the exact failure history and never reuse the accepted response value.
func TestProducerCommitmentResponseBranchHistory(t *testing.T) {
	t.Parallel()
	type config struct{ S string }
	cause := errors.New("computed default failure")
	calls := 0
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			s := root.Values.String(&root.Config.S)
			root.Values.Default(s, "static")
			root.Values.ComputedDefault(s, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
				calls++
				return "", cause
			}))
			root.Flags.ValueFor(s).Long("s")
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	source := schema.Commands[schema.Root].Values[0]

	checkExplicit := func(args []string, responseValue string, response bool) {
		t.Helper()
		var access cli.ResponseFileAccess
		if response {
			access = cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: "input", Content: []byte("--s " + responseValue)}, nil
			}}
		}
		request := cli.InspectionRequest{Args: args, ResponseFiles: access}
		in, err := app.Inspect(t.Context(), request)
		if err != nil {
			t.Fatalf("Inspect() error = %v", err)
		}
		value := in.Values[source]
		if value.State != cli.ResolutionStateResolved || len(value.Producers) != 3 || len(value.Candidates) != 2 || len(value.Contributors) != 1 {
			t.Fatalf("explicit value = %+v", value)
		}
		flag, computed := value.Producers[0], value.Producers[2]
		if flag.Kind != cli.ValueProducerKindFlag || flag.Outcome != cli.ValueProducerOutcomeContributed ||
			computed.Kind != cli.ValueProducerKindComputedDefault || computed.Outcome != cli.ValueProducerOutcomeSkipped {
			t.Fatalf("explicit producer history = flag %+v computed %+v", flag, computed)
		}
		candidate := in.ValueCandidates[value.Candidates[0]]
		if candidate.ProducerIndex != 0 || candidate.Disposition != cli.ValueCandidateDispositionEffective {
			t.Fatalf("explicit candidate = %+v", candidate)
		}
		if response {
			found := false
			for _, originID := range candidate.Origins {
				origin, ok := in.Origins[originID]
				if !ok {
					t.Fatalf("missing explicit origin %v", originID)
				}
				if originInput, ok := in.Sources[origin.Span.Source]; ok && originInput.Kind == cli.InputKindResponseFile {
					found = true
				}
			}
			if !found {
				t.Fatalf("response candidate origins = %+v sources = %+v", candidate.Origins, in.Sources)
			}
		}
		if calls != 0 {
			t.Fatalf("computed calls after explicit input = %d, want 0", calls)
		}
	}

	// The accepted response candidate and the argv candidate are independent
	// operations and never share candidate identity or producer history.
	checkExplicit([]string{"--s", "argv-value"}, "", false)
	checkExplicit([]string{"@input"}, "response-value", true)

	for attempt := 1; attempt <= 2; attempt++ {
		in, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		if !errors.Is(err, cause) || calls != attempt {
			t.Fatalf("attempt %d: calls=%d error=%v", attempt, calls, err)
		}
		value := in.Values[source]
		if value.State != cli.ResolutionStateFailed || len(value.Producers) != 2 || len(value.Contributors) != 0 {
			t.Fatalf("attempt %d failed value = %+v", attempt, value)
		}
		computed := value.Producers[1]
		if computed.Kind != cli.ValueProducerKindComputedDefault || computed.Outcome != cli.ValueProducerOutcomeFailed {
			t.Fatalf("attempt %d computed producer = %+v", attempt, computed)
		}
		if len(value.Candidates) != 1 {
			t.Fatalf("attempt %d candidates = %+v", attempt, value.Candidates)
		}
		candidate := in.ValueCandidates[value.Candidates[0]]
		if candidate.ProducerIndex != 0 || candidate.Disposition != cli.ValueCandidateDispositionUnresolved {
			t.Fatalf("attempt %d static candidate = %+v", attempt, candidate)
		}
		for _, candidateID := range value.Candidates {
			if in.ValueCandidates[candidateID].ProducerIndex == 1 {
				t.Fatalf("attempt %d published failed computed candidate", attempt)
			}
		}
	}
}
