package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Static declaration lexical coordinates are proved from a real compiled
// declaration and observed by Schema, Reference and Inspection. The donor
// synthetic literals exercised the same public locators without a producer.
func TestDeclarationLexicalFormsFromRealCompilation(t *testing.T) {
	t.Parallel()

	type configuration struct {
		Locale string
		Value  string
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "lexical",
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Long("help").Description(cli.Description{
					Short: "show help",
				})
				entries.Short('h').Description(cli.Description{
					Short: "show help",
				})
				entries.Literal("?").Description(cli.Description{
					Short: "show help",
				})
				entries.Command("help").Description(cli.Description{
					Short: "show help",
				})
			},
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.String(&root.Config.Locale).LocaleSelector().Occurrences(cli.Count.Optional()).Long("locale")
			root.Flags.String(&root.Config.Value).Long("value").
				ValueForms(cli.FlagValueFormSeparate, cli.FlagValueFormAssigned)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				form.Literal("stop").EndOfOptions()
			})
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				form.Literal("plain")
			})
		},
	}
	app := clitest.Compile(t, definition)

	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"stop"},
	}
	inspection := clitest.Inspect(ctx, app, request)

	locale := clitest.RootCommand().Flag("--locale")
	valueSpelling := clitest.RootCommand().Flag("--value").SpellingAt(0)
	endOfOptions := clitest.RootCommand().ArgumentFormAt(0).Literal("stop")
	declarations := []clitest.DeclarationExpectation{
		locale.LocaleSelector(),
		valueSpelling.ValueFormsExactly(cli.FlagValueFormSeparate, cli.FlagValueFormAssigned),
		endOfOptions.Exists(),
		endOfOptions.EndOfOptions(),
	}
	for _, expectation := range declarations {
		schema.Require(t, expectation)
		reference.Require(t, expectation)
		inspection.Require(t, expectation)
	}

	help := clitest.RootCommand().ActionEntries(cli.InvocationActionHelp)
	long, short, literal, command := help.Long("--help"), help.Short('h'), help.Literal("?"), help.Command("help")
	entries := help.Exactly(long, short, literal, command)
	expectations := []clitest.SchemaExpectation{
		entries,
		long.Kind(cli.ActionEntryFlag),
		short.Kind(cli.ActionEntryFlag),
		literal.Kind(cli.ActionEntryFlag),
		command.Kind(cli.ActionEntryCommand),
	}
	schema.Require(t, expectations...)
	reference.Require(t, entries)
	inspection.Require(t, entries)
}
