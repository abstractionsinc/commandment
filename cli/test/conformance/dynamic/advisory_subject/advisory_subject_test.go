package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProviderAdvisorySubjectsPreserveSettledState(t *testing.T) {
	t.Parallel()

	type config = struct{ Verb string }
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				cmd := cli.Command[config]{
					Name: "check",
					Declare: func(cb *cli.CommandBuilder[config]) {
						verb := cb.Values.String(&cb.Config.Verb)
						cb.Flags.ValueFor(verb).Long("verb")
						advisory := cli.Advisory{
							Code:     "unknown-verb",
							Severity: cli.NoticeSeverityWarning,
							Message:  "verb is not a known verb",
						}
						cb.Advisory.Always(advisory).Subject(verb)
					},
					Run: func(context.Context, *config) error { return nil },
				}
				batch.Command(cmd)
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.InspectionRequest{
		Args: []string{"check", "--verb", "frobnicate"},
	}
	inspection, err := app.Inspect(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	if len(inspection.Notices) != 1 || len(inspection.Notices[0].AdvisorySubjects) != 1 {
		t.Fatalf("provider Advisory subjects = %#v", inspection.Notices)
	}
	representation, ok := inspection.Notices[0].AdvisorySubjects[0].State.Representation()
	if !ok || representation.Text != "frobnicate" || representation.Redacted {
		t.Fatalf("provider Advisory subject representation = %#v, %v", representation, ok)
	}
}
