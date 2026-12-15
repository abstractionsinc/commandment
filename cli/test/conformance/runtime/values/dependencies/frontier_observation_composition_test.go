package conformance

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type frontierObservation struct {
	configured, get, representation string
}

type frontierCounts struct{ computed, provider int }

func compileFrontierObservationApp(t *testing.T, events *[]string, observations *[]frontierObservation, codec cli.ValueLanguage[string]) (cli.Application, func() frontierCounts) {
	t.Helper()
	if codec == nil {
		codec = cli.Value.String()
	}
	type config struct{ Source, Derived string }
	var counts frontierCounts
	definition := cli.Definition[config]{
		Name: "tool", Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			source := root.Values.Value(&root.Config.Source, codec)
			root.Flags.ValueFor(source).Long("source")
			derived := root.Values.String(&root.Config.Derived)
			root.Values.ComputedDefault(derived, cli.Value.ComputedBy(func(_ context.Context, current *config, dependencies cli.Dependencies) (string, error) {
				counts.computed++
				value, _ := dependencies.Get(source)
				state, _ := dependencies.State(source)
				representation, _ := state.Representation()
				*observations = append(*observations, frontierObservation{
					configured:     current.Source,
					get:            value,
					representation: representation.Text,
				})
				*events = append(*events, "derived:"+value)
				return "derived:" + value, nil
			}).From(source))
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				counts.provider++
				value, _ := batch.Dependencies.Get(derived)
				if batch.Config.Derived != value || batch.Config.Source != "" {
					t.Errorf("provider configuration = %+v, dependency = %q", *batch.Config, value)
				}
				*events = append(*events, "provider:"+value)
				batch.Command(cli.Command[struct{}]{Name: "child"})
				return nil
			}, derived)
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	return app, func() frontierCounts { return counts }
}

// A/B/A operations observe the current authorized value and history each time;
// the third observation equals the first and never reuses stale computed output.
func TestFrontierObservationABAEquivalence(t *testing.T) {
	t.Parallel()
	var events []string
	var observations []frontierObservation
	app, counts := compileFrontierObservationApp(t, &events, &observations, nil)
	final := make([]string, 0, 3)
	for _, value := range []string{"A", "B", "A"} {
		events = events[:0]
		observations = observations[:0]
		in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--source", value, "child"}})
		if err != nil {
			t.Fatal(err)
		}
		schema := app.Schema()
		derived := in.Values[schema.Commands[schema.Root].Values[1]]
		final = append(final, derived.Representation.Text)
		want := "derived:" + value
		if len(observations) != 1 || len(events) != 2 {
			t.Fatalf("value %s observations/events = %+v/%v", value, observations, events)
		}
		if observations[0].configured != value || observations[0].get != value || observations[0].representation != value {
			t.Errorf("value %s observation = %+v", value, observations[0])
		}
		if !slices.Equal(events, []string{"derived:" + value, "provider:" + want}) {
			t.Fatalf("value %s events = %v", value, events)
		}
	}
	if !slices.Equal(final, []string{"derived:A", "derived:B", "derived:A"}) {
		t.Fatalf("final values = %v", final)
	}
	if got := counts(); got != (frontierCounts{computed: 3, provider: 3}) {
		t.Fatalf("callback counts = %+v, want 3 computed and 3 provider", got)
	}
}

// A changed prerequisite that fails retains its failure history: the dependent
// computation and provider do not observe a stale prior value, and a later
// successful prerequisite is observed normally.
func TestFrontierObservationChangedPrerequisiteFailureHistory(t *testing.T) {
	t.Parallel()
	var events []string
	var observations []frontierObservation
	app, counts := compileFrontierObservationApp(t, &events, &observations, valueRejectingString())
	root := clitest.RootCommand()
	schema := app.Schema()
	sourceID := schema.Commands[schema.Root].Values[0]
	derivedID := schema.Commands[schema.Root].Values[1]

	success := func(value string) {
		t.Helper()
		events = events[:0]
		observations = observations[:0]
		if _, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--source", value, "child"}}); err != nil {
			t.Fatal(err)
		}
		if len(observations) != 1 || observations[0].get != value {
			t.Fatalf("value %s observations = %+v", value, observations)
		}
	}

	success("A")
	if got := counts(); got != (frontierCounts{computed: 1, provider: 1}) {
		t.Fatalf("first success counts = %+v", got)
	}

	events = events[:0]
	observations = observations[:0]
	in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--source", "bad", "child"}})
	clitest.Diagnostics(err).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidValue).Present())
	if len(events) != 0 || len(observations) != 0 {
		t.Fatalf("failed prerequisite observations = %+v events = %v", observations, events)
	}
	if got := counts(); got != (frontierCounts{computed: 1, provider: 1}) {
		t.Fatalf("failed prerequisite counts = %+v, want no extra calls", got)
	}
	if got := in.Values[sourceID].State; got != cli.ResolutionStateFailed {
		t.Errorf("source state = %v, want failed", got)
	}
	if got := in.Values[derivedID].State; got != cli.ResolutionStateBlocked {
		t.Errorf("derived state = %v, want blocked", got)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--source", "bad", "child"}}).Require(t,
		clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticInvalidValue).Present()),
		root.ProviderAt(0).Outcome(cli.CommandProviderOutcomeBlocked),
		root.ProviderAt(0).EntriesExactly(),
	)

	success("A")
	if got := counts(); got != (frontierCounts{computed: 2, provider: 2}) {
		t.Fatalf("recovered counts = %+v", got)
	}
}

// A rejected response branch cannot publish its changed prerequisite or erase
// the accepted prefix observation; a later operation demands fresh evaluation
// instead of reusing the rejected branch or the previous operation.
func TestFrontierObservationRejectedResponseBranch(t *testing.T) {
	t.Parallel()
	var events []string
	var observations []frontierObservation
	app, counts := compileFrontierObservationApp(t, &events, &observations, nil)
	failedLoad := errors.New("rejected branch")
	load := func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		switch request.Path {
		case "accepted":
			return cli.ResponseFile{Key: "accepted", Content: []byte("--source A child")}, nil
		case "rejected":
			return cli.ResponseFile{}, failedLoad
		case "fresh":
			return cli.ResponseFile{Key: "fresh", Content: []byte("--source B child")}, nil
		default:
			return cli.ResponseFile{}, errors.New("unexpected response path")
		}
	}
	inspectionRequest := cli.InspectionRequest{
		Args:          []string{"@accepted", "@rejected"},
		ResponseFiles: cli.ResponseFileAccess{Load: load},
	}
	in, err := app.Inspect(t.Context(), inspectionRequest)
	if !errors.Is(err, failedLoad) {
		t.Fatalf("rejected branch error = %v, want loader cause", err)
	}
	if len(observations) != 1 || observations[0].get != "A" || observations[0].representation != "A" {
		t.Fatalf("accepted prefix observations = %+v", observations)
	}
	if !slices.Equal(events, []string{"derived:A", "provider:derived:A"}) {
		t.Fatalf("accepted prefix events = %v", events)
	}
	if got := counts(); got != (frontierCounts{computed: 1, provider: 1}) {
		t.Fatalf("prefix callback counts = %+v", got)
	}
	if in.Status != cli.InspectionStatusRejected {
		t.Fatalf("inspection status = %v, want rejected", in.Status)
	}

	events = events[:0]
	observations = observations[:0]
	freshInspectionRequest := cli.InspectionRequest{
		Args:          []string{"@fresh"},
		ResponseFiles: cli.ResponseFileAccess{Load: load},
	}
	fresh, err := app.Inspect(t.Context(), freshInspectionRequest)
	if err != nil || fresh.Status != cli.InspectionStatusReady {
		t.Fatalf("fresh operation error=%v status=%v", err, fresh.Status)
	}
	if len(observations) != 1 || observations[0].get != "B" || observations[0].representation != "B" {
		t.Fatalf("fresh observations = %+v", observations)
	}
	if !slices.Equal(events, []string{"derived:B", "provider:derived:B"}) {
		t.Fatalf("fresh events = %v", events)
	}
	if got := counts(); got != (frontierCounts{computed: 2, provider: 2}) {
		t.Fatalf("fresh callback counts = %+v, want fresh evaluation", got)
	}
}
