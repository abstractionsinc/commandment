package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestOrdinaryKeyedProducerOutcomes(t *testing.T) {
	t.Parallel()
	type config struct{ Labels map[string]string }
	testDefinition := cli.Definition[config]{Name: "tool", Run: func(context.Context, *config) error { return nil }, Declare: func(root *cli.CommandBuilder[config]) {
		labels := root.Values.Keyed(&root.Config.Labels, cli.Value.Keyed(cli.Value.String(), cli.Value.String()))
		root.Flags.Keyed(labels).Long("label")
		root.Values.Environment(labels, "LABELS").KeyedEntries(",")
		root.Values.EnvironmentPrefix(labels, "LABEL_")
	}}
	app := clitest.Compile(t, testDefinition)
	id := app.Schema().Commands[app.Schema().Root].Values[0]
	tests := []struct {
		name    string
		request cli.InspectionRequest
		kind    cli.ValueProducerKind
		count   int
	}{
		{name: "flag", request: cli.InspectionRequest{Args: []string{"--label", "a=b"}}, kind: cli.ValueProducerKindFlag, count: 1},
		{name: "environment", request: cli.InspectionRequest{Env: cli.Env{{Name: "LABELS", Value: "a=b"}}}, kind: cli.ValueProducerKindEnvironment, count: 1},
		{name: "environment prefix", request: cli.InspectionRequest{Env: cli.Env{{Name: "LABEL_a", Value: "b"}}}, kind: cli.ValueProducerKindEnvironment, count: 1},
		{name: "empty environment", request: cli.InspectionRequest{Env: cli.Env{{Name: "LABELS", Value: ""}}}, kind: cli.ValueProducerKindEnvironment, count: 0},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			in, err := app.Inspect(t.Context(), test.request)
			if err != nil {
				t.Fatal(err)
			}
			value := in.Values[id]
			if value.State != cli.ResolutionStateResolved || len(value.Entries) != test.count || len(value.Producers) != 1 {
				t.Fatalf("value=%+v", value)
			}
			producer := value.Producers[0]
			if producer.Kind != test.kind || producer.Outcome != cli.ValueProducerOutcomeContributed {
				t.Fatalf("producer=%+v", producer)
			}
			for _, entry := range value.Entries {
				candidate := in.ValueCandidates[entry.Candidate]
				if candidate.Disposition != cli.ValueCandidateDispositionEffective || candidate.ProducerIndex != 0 {
					t.Fatalf("candidate=%+v", candidate)
				}
			}
		})
	}
}
