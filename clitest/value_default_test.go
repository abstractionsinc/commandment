package clitest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestPublicEmptyAndProtectedSensitiveDeclarationLiteral(t *testing.T) {
	t.Parallel()
	type config struct{ Public, Secret string }
	const secret = "protected-literal-canary"
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			public := root.Values.String(&root.Config.Public)
			protected := root.Values.String(&root.Config.Secret).Sensitive()
			root.Values.Default(public, "")
			root.Values.Default(protected, secret)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("public") }).AvailableWhen(root.When.Equal(public, ""))
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("secret") }).AvailableWhen(root.When.Equal(protected, secret))
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	root := clitest.RootCommand()
	public := root.ValueAt(0).StaticDefault().Scalar()
	protected := root.ValueAt(1).StaticDefault().Scalar()
	publicOperand := root.ConditionAt(0).Expression().OperandAt(0).Literal()
	protectedOperand := root.ConditionAt(1).Expression().OperandAt(0).Literal()
	expectations := []clitest.SchemaExpectation{
		public.Text(""),
		protected.Sensitive(),
		publicOperand.Text(""),
		protectedOperand.Sensitive(),
	}
	schema.Require(t, expectations...)
}

func TestLongDeclarationLiteralMatchesExactly(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	prefix := strings.Repeat("a", 1024)
	actual := prefix + "x"
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			value := root.Values.String(&root.Config.Value)
			root.Values.Default(value, actual)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("public") }).AvailableWhen(root.When.Equal(value, actual))
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	literal := root.ValueAt(0).StaticDefault().Scalar()
	operand := root.ConditionAt(0).Expression().OperandAt(0).Literal()
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	schema.Require(t, literal.Text(actual), operand.Text(actual))
	reference.Require(t, literal.Text(actual), operand.Text(actual))
}

// Static defaults are typed detached literals, not rendered prose. Sequence,
// keyed and condition-operand literals remain independently addressable.
func TestValueStaticDefaultSequenceKeyedAndOperandLiterals(t *testing.T) {
	t.Parallel()
	app := valueLiteralApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	root := schema.Commands[schema.Root]
	if len(root.Values) != 3 {
		t.Fatalf("declared root values = %v, want sequence, keyed and count", root.Values)
	}
	sequenceRecord := schema.Values[root.Values[0]]
	keyedRecord := schema.Values[root.Values[1]]
	sequenceLiteral := sequenceRecord.StaticDefault.Sequence
	keyedLiteral := keyedRecord.StaticDefault.Keyed
	if !sequenceRecord.HasStaticDefault {
		t.Fatal("missing sequence literal premise: sequenceRecord.HasStaticDefault = false, want true")
	}
	if sequenceLiteral == nil || len(sequenceLiteral.Elements) != 2 {
		t.Fatal("missing sequence literal premise: sequenceLiteral == nil || len(sequenceLiteral.Elements) != 2 = true, want false")
	}

	if sequenceLiteral.Elements[0].Text != "one" || sequenceLiteral.Elements[1].Text != "two" {
		t.Fatal("incorrect sequence literal order")
	}
	if !keyedRecord.HasStaticDefault {
		t.Fatal("missing keyed literal premise: keyedRecord.HasStaticDefault = false, want true")
	}
	if keyedLiteral == nil || len(keyedLiteral.Entries) != 2 {
		t.Fatal("missing keyed literal premise: keyedLiteral == nil || len(keyedLiteral.Entries) != 2 = true, want false")
	}

	first := keyedLiteral.Entries[0]
	second := keyedLiteral.Entries[1]
	if first.Key.Text != "a" {
		t.Fatal("incorrect keyed literal order (check 1): first.Key.Text != \"a\" = true, want false")
	}
	if first.Value.Text != "one" {
		t.Fatal("incorrect keyed literal order (check 2): first.Value.Text != \"one\" = true, want false")
	}
	if second.Key.Text != "z" {
		t.Fatal("incorrect keyed literal order (check 3): second.Key.Text != \"z\" = true, want false")
	}
	if second.Value.Text != "two" {
		t.Fatal("incorrect keyed literal order (check 4): second.Value.Text != \"two\" = true, want false")
	}

	command := clitest.RootCommand()
	sequence := command.ValueAt(0)
	keyed := command.ValueAt(1)
	sequenceByID := clitest.ValueByID(root.Values[0])
	keyedByID := clitest.ValueByID(root.Values[1])
	sequenceDefault := sequence.StaticDefault()
	keyedDefault := keyed.StaticDefault()
	sequenceByIDDefault := sequenceByID.StaticDefault()
	keyedByIDDefault := keyedByID.StaticDefault()
	elements := sequenceDefault.Sequence()
	entries := keyedDefault.Keyed()
	element0 := elements.ElementAt(0)
	element1 := elements.ElementAt(1)
	entry0 := entries.EntryAt(0)
	entry1 := entries.EntryAt(1)
	key0 := entry0.Key()
	value0 := entry0.Value()
	key1 := entry1.Key()
	value1 := entry1.Value()
	condition := command.ConditionAt(0)
	expression := condition.Expression()
	operand := expression.OperandAt(0)
	literal := operand.Literal()
	stringType := cli.ValueType{
		Kind: cli.ValueKindString,
	}
	sequenceKind := sequence.Kind(cli.ValueDestinationSequence)
	keyedKind := keyed.Kind(cli.ValueDestinationKeyed)
	schemaResult.Require(t, sequenceKind, keyedKind)
	static := []clitest.StaticDeclarationExpectation{
		sequenceByIDDefault.Exists(),
		elements.ElementType(stringType),
		elements.ElementCount(2),
		element0.Text("one"),
		element1.Text("two"),
		keyedByIDDefault.Exists(),
		entries.KeyType(stringType),
		entries.ValueType(stringType),
		entries.EntryCount(2),
		key0.Text("a"),
		value0.Text("one"),
		key1.Text("z"),
		value1.Text("two"),
	}
	for _, e := range static {
		schemaResult.Require(t, e)
	}
	operandText := literal.Text("1")
	schemaResult.Require(t, operandText)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	for _, e := range static {
		reference.Require(t, e)
	}
}

func valueLiteralApplication(t *testing.T) cli.Application {
	t.Helper()
	type configuration struct {
		Tags   []string
		Labels map[string]string
		Count  int
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			kind := cli.Value.String()
			tags := root.Values.Sequence(&root.Config.Tags, kind)
			root.Values.Default(tags, []string{"one", "two"})
			keyed := cli.Value.Keyed(kind, kind)
			labels := root.Values.Keyed(&root.Config.Labels, keyed)
			root.Values.Default(labels, map[string]string{"a": "one", "z": "two"})
			count := root.Values.Int(&root.Config.Count)
			root.Values.Default(count, 1)
			form := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				form.Literal("run")
			})
			condition := root.When.Equal(count, 1)
			form.AvailableWhen(condition)
		},
	}
	return clitest.Compile(t, definition)
}
