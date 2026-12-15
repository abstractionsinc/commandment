package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A lawful nil interface component of a typed aggregate must be representable
// through an authored nil representation. The erased language must not turn the
// absent dynamic type into a type mismatch that drops the candidate detail while
// leaving its public candidate identity dangling.
func TestInspectionNullableAggregatePreservesCandidateDetail(t *testing.T) {
	t.Parallel()
	for _, row := range []struct {
		name  string
		value any
		text  string
	}{
		{name: "non-nil control", value: "value", text: "value"},
		{name: "nil interface representation", value: nil, text: "nil"},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Parallel()
			type config struct {
				Sequence []any
				Keyed    map[string]any
			}
			codec := cli.ValueCodec[any]{
				Name:     "nullable",
				Parse:    func(text string) (any, error) { return text, nil },
				Format:   func(value any) string { return nullableAggregateText(value) },
				Snapshot: cli.Value.Assign[any](),
			}
			definition := cli.Definition[config]{
				Name:            "tool",
				Help:            cli.HelpConfig{Disabled: true},
				ShellCompletion: cli.ShellCompletion{Disabled: true},
				Declare: func(root *cli.CommandBuilder[config]) {
					sequence := root.Values.Sequence(&root.Config.Sequence, codec)
					keyed := root.Values.Keyed(&root.Config.Keyed, cli.Value.Keyed(cli.Value.String(), codec))
					root.Flags.Sequence(sequence).Long("seq")
					root.Flags.Keyed(keyed).Long("map")
					root.Values.ComputedDefault(sequence, cli.Value.ComputedBy(
						func(context.Context, *config, cli.Dependencies) ([]any, error) {
							return []any{row.value}, nil
						},
					))
					root.Values.ComputedDefault(keyed, cli.Value.ComputedBy(
						func(context.Context, *config, cli.Dependencies) (map[string]any, error) {
							return map[string]any{"key": row.value}, nil
						},
					))
				},
				Run: func(context.Context, *config) error { return nil },
			}
			app := clitest.Compile(t, definition)
			observed, err := app.Inspect(t.Context(), cli.InspectionRequest{})
			if err != nil || observed.Status != cli.InspectionStatusReady || observed.Truncated {
				t.Fatalf("Inspection = status %v truncated %t err %v", observed.Status, observed.Truncated, err)
			}
			if len(observed.Values) != 2 {
				t.Fatalf("Inspection values = %+v, want two destinations", observed.Values)
			}
			for id, value := range observed.Values {
				if value.State != cli.ResolutionStateResolved {
					t.Fatalf("destination %v state = %v, want resolved", id, value.State)
				}
				if len(value.Candidates) != 1 || len(value.Contributors) != 1 {
					t.Fatalf("destination %v candidates/contributors = %v/%v", id, value.Candidates, value.Contributors)
				}
				for _, list := range [][]cli.ValueCandidateID{value.Candidates, value.Contributors} {
					for _, candidateID := range list {
						candidate, ok := observed.ValueCandidates[candidateID]
						if !ok || candidate.ID != candidateID || candidate.Destination != id {
							t.Fatalf("destination %v candidate %v lacks matching detail: %+v present=%t", id, candidateID, candidate, ok)
						}
					}
				}
				switch value.Kind {
				case cli.ValueDestinationSequence:
					if len(observed.ValueCandidates[value.Candidates[0]].Elements) != 1 {
						t.Fatalf("sequence candidate elements = %+v", observed.ValueCandidates[value.Candidates[0]].Elements)
					}
					element := observed.ValueCandidates[value.Candidates[0]].Elements[0]
					if element.Representation == nil || element.Representation.Text != row.text {
						t.Fatalf("sequence element representation = %+v, want %q", element.Representation, row.text)
					}
				case cli.ValueDestinationKeyed:
					entries := observed.ValueCandidates[value.Candidates[0]].Entries
					if len(entries) != 1 {
						t.Fatalf("keyed candidate entries = %+v", entries)
					}
					entry := entries[0]
					if entry.Key.Representation == nil || entry.Key.Representation.Text != "key" {
						t.Fatalf("keyed entry key representation = %+v, want key", entry.Key.Representation)
					}
					if entry.Value.Representation == nil || entry.Value.Representation.Text != row.text {
						t.Fatalf("keyed entry value representation = %+v, want %q", entry.Value.Representation, row.text)
					}
				default:
					t.Fatalf("destination %v kind = %v", id, value.Kind)
				}
			}
		})
	}
}

func nullableAggregateText(value any) string {
	if value == nil {
		return "nil"
	}
	return value.(string)
}

func TestInspectionTypedNilPointerComponent(t *testing.T) {
	t.Parallel()
	type config struct{ Values []*int }
	var called bool
	parse := func(string) (*int, error) { return nil, nil }
	format := func(value *int) string {
		if value == nil {
			return "nil"
		}
		return "present"
	}
	codec := cli.ValueCodec[*int]{
		Name:     "nullable-pointer",
		Parse:    parse,
		Format:   format,
		Snapshot: cli.Value.Assign[*int](),
	}
	declare := func(r *cli.CommandBuilder[config]) {
		values := r.Values.Sequence(&r.Config.Values, codec)
		r.Flags.Sequence(values).Long("value")
		var pointer *int
		r.Values.Default(values, []*int{pointer})
	}
	run := func(_ context.Context, c *config) error {
		called = true
		if len(c.Values) != 1 || c.Values[0] != nil {
			t.Errorf("configuration values = %v, want one typed nil", c.Values)
		}
		return nil
	}
	definition := cli.Definition[config]{
		Name:            "tool",
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare:         declare,
		Run:             run,
	}
	app := clitest.Compile(t, definition)
	observed, err := app.Inspect(t.Context(), cli.InspectionRequest{})
	if err != nil || observed.Status != cli.InspectionStatusReady {
		t.Fatalf("inspection status = %v, error = %v", observed.Status, err)
	}
	if len(observed.Values) != 1 {
		t.Fatalf("values = %v, want one destination", observed.Values)
	}
	for _, value := range observed.Values {
		if value.State != cli.ResolutionStateResolved || len(value.Contributors) != 1 {
			t.Fatalf("resolution = %+v, want one resolved contribution", value)
		}
		candidate, ok := observed.ValueCandidates[value.Contributors[0]]
		if !ok || len(candidate.Elements) != 1 {
			t.Fatalf("candidate = %+v, want one element", candidate)
		}
		representation := candidate.Elements[0].Representation
		if representation == nil || representation.Text != "nil" {
			t.Fatalf("representation = %+v, want nil text", representation)
		}
	}
	if err := app.Run(t.Context(), cli.RunRequest{}); err != nil {
		t.Fatal(err)
	}
	if !called {
		t.Fatal("handler did not execute")
	}
}
