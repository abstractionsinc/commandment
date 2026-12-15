package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type cutoverAvailabilityConfig struct{ Value string }

type cutoverGrammarConfig struct {
	Value   string
	Values  []string
	Profile string
}

func TestCompileRejectsFormAvailabilityDependingOnCompetingFormOutput(t *testing.T) {
	t.Parallel()
	clitest.CompileFails(t, cli.Definition[cutoverAvailabilityConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[cutoverAvailabilityConfig]) {
			value := root.Values.String(&root.Config.Value)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[cutoverAvailabilityConfig]) {
				form.ValueFor(value, "first")
			})
			second := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[cutoverAvailabilityConfig]) {
				form.Literal("second")
			})
			second.AvailableWhen(root.When.Resolved(value))
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}

func TestCompileRejectsGreedyAllocationOnFixedArgumentTerm(t *testing.T) {
	t.Parallel()
	clitest.CompileFails(t, cli.Definition[cutoverGrammarConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[cutoverGrammarConfig]) {
			root.Arguments.String(&root.Config.Value, "value").Greedy()
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
}
