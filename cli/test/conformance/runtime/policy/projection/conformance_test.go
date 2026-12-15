package conformance

import (
	"context"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type policyProjectionOpaque struct{ N int }

type policyProjectionDynamicItemsOpaqueConfig struct {
	Dynamic string
	Items   []string
	Opaque  policyProjectionOpaque
}

type policyProjectionNSConfig struct {
	N int
	S string
}

type policyProjectionCountConfig struct{ Count int }

type policyProjectionSItemsConfig struct {
	S     string
	Items []string
}

type policyProjectionSConfig struct{ S string }

func TestProjectPolicyConditionExpression(t *testing.T) {
	t.Parallel()
	type config = policyProjectionNSConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			n := root.Values.Int(&root.Config.N)
			s := root.Values.String(&root.Config.S)
			root.Rule.When(root.When.All(root.When.Equal(n, 1), root.When.NotEqual(n, 2), root.When.In(n, 1, 2), root.When.NotIn(n, 3, 4), root.When.GreaterThan(n, 0), root.When.AtLeast(n, 1), root.When.LessThan(n, 9), root.When.AtMost(n, 8), root.When.Matches(s, "x+"))).
				Require(n)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	n := root.ValueAt(0)
	s := root.ValueAt(1)
	activation := root.RuleAt(0).Activation()
	expectations := []clitest.SchemaExpectation{activation.Kind(cli.ConditionExpressionAll), activation.ChildCount(9)}
	kinds := []cli.ConditionExpressionKind{
		cli.ConditionExpressionEqual,
		cli.ConditionExpressionNotEqual,
		cli.ConditionExpressionIn,
		cli.ConditionExpressionNotIn,
		cli.ConditionExpressionGreaterThan,
		cli.ConditionExpressionAtLeast,
		cli.ConditionExpressionLessThan,
		cli.ConditionExpressionAtMost,
		cli.ConditionExpressionMatch,
	}
	operands := [][]string{{"1"}, {"2"}, {"1", "2"}, {"3", "4"}, {"0"}, {"1"}, {"9"}, {"8"}, nil}
	for i, kind := range kinds {
		child := activation.ChildAt(i)
		expectations = append(expectations, child.Kind(kind), child.Destination(n))
		if i == 8 {
			expectations[len(expectations)-1] = child.Destination(s)
			expectations = append(expectations, child.Pattern("x+"), child.OperandCount(0))
			continue
		}
		expectations = append(expectations, child.OperandCount(len(operands[i])))
		for j, text := range operands[i] {
			expectations = append(expectations, child.OperandAt(j).Literal().Text(text))
		}
	}
	clitest.Schema(app).Require(t, expectations...)
}

func TestProjectRuleOperand(t *testing.T) {
	t.Parallel()
	type config = policyProjectionCountConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			count := root.Flags.Count(&root.Config.Count)
			count.Long("verbose")
			root.Rule.Equal(count, 2)
		},
	}
	app := clitest.Compile(t, definition)
	rule := clitest.RootCommand().RuleAt(0)
	clitest.Schema(app).Require(t,
		rule.Kind(cli.RuleEqual), rule.OperandCount(1),
		rule.OperandAt(0).Literal().Text("2"),
	)
}

func TestRuleOperandLanguage(t *testing.T) {
	t.Parallel()
	type opaque = policyProjectionOpaque
	type config = policyProjectionDynamicItemsOpaqueConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, values *cli.ValueDomainBuilder[string]) error {
					values.Value("x", "x")
					return nil
				},
			)
			d := root.Values.Value(&root.Config.Dynamic, domain)
			root.Rule.Equal(d, "x")
			s := root.Values.Sequence(&root.Config.Items, domain)
			root.Rule.Contains(s, "x")
			o := root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaque]())
			root.Rule.Equal(o, opaque{
				N: 1,
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.RulesExactly(root.RuleAt(0), root.RuleAt(1), root.RuleAt(2)),
		root.RuleAt(0).OperandCount(1), root.RuleAt(0).OperandAt(0).NoLiteral(),
		root.RuleAt(1).OperandCount(1), root.RuleAt(1).OperandAt(0).NoLiteral(),
		root.RuleAt(2).OperandCount(1), root.RuleAt(2).OperandAt(0).NoLiteral(),
	)
}

func TestProjectRuleFailure(t *testing.T) {
	t.Parallel()
	type config = policyProjectionSItemsConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			s := root.Values.String(&root.Config.S)
			root.Rule.Match(s, "x+")
			root.Rule.Equal(s, "x")
			items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
			root.Rule.ItemCount(items, cli.Count.Between(1, 3))
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	clitest.Schema(app).Require(t,
		root.RulesExactly(root.RuleAt(0), root.RuleAt(1), root.RuleAt(2)),
		root.RuleAt(0).Kind(cli.RuleMatch), root.RuleAt(0).Pattern("x+"),
		root.RuleAt(1).
			Kind(cli.RuleEqual),
		root.RuleAt(1).OperandCount(1), root.RuleAt(1).OperandAt(0).Literal().Text("x"),
		root.RuleAt(2).Kind(cli.RuleItemCount), root.RuleAt(2).Count(cli.Count.Between(1, 3)),
	)
}

func TestProjectValueProducerKind(t *testing.T) {
	t.Parallel()
	type config = policyProjectionSConfig
	all := []cli.ValueProducerKind{
		cli.ValueProducerKindArgument,
		cli.ValueProducerKindRemainder,
		cli.ValueProducerKindPassThrough,
		cli.ValueProducerKindShortcutDefault,
		cli.ValueProducerKindInvocationDefault,
		cli.ValueProducerKindComputedDefault,
		cli.ValueProducerKindStaticDefault,
		cli.ValueProducerKindInitial,
		cli.ValueProducerKindSuppliedFact,
		cli.ValueProducerKindResolvedFact,
		cli.ValueProducerKindDerived,
	}
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			s := root.Values.String(&root.Config.S)
			root.Rule.When(root.Rule.ContributedBy(s, all[0], all[1:]...)).Require(s)
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	activation := root.RuleAt(0).Activation()
	clitest.Schema(app).Require(t,
		activation.Kind(cli.ConditionExpressionContributedBy),
		activation.Destination(root.ValueAt(0)),
		activation.ProducerKindsExactly(all...),
	)
}

// The former internal coordinate representation is verified through the
// compiled, publicly detached declaration identities, not private variants.
func TestConditionTargetsCarryOneDeclarationIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ Gate, Flag, Argument string }
	definition := cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		gate := root.Values.String(&root.Config.Gate)
		root.Values.Default(gate, "yes")
		root.AvailableWhen(root.When.Equal(gate, "yes"))
		flag := root.Flags.String(&root.Config.Flag)
		flag.Long("value")
		flag.AvailableWhen(root.When.Equal(gate, "yes"))
		argValue := root.Values.String(&root.Config.Argument)
		argumentForm := root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
			form.ValueFor(argValue, "value").AvailableWhen(root.When.Equal(gate, "yes"))
		})
		argumentForm.AvailableWhen(root.When.Equal(gate, "yes"))
	}}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	command := schema.Commands[schema.Root]
	if len(command.Conditions) != 4 {
		t.Fatalf("published condition targets=%d, want four distinct declarations", len(command.Conditions))
	}
	want := map[cli.DeclarationKind]bool{cli.DeclarationKindCommand: true, cli.DeclarationKindFlag: true, cli.DeclarationKindArgumentForm: true, cli.DeclarationKindArgumentTerm: true}
	for i, condition := range command.Conditions {
		target := condition.Target
		if !want[target.Kind] {
			t.Fatalf("condition %d targets unexpected kind %v", i, target.Kind)
		}
		delete(want, target.Kind)
		ids := []bool{target.Command != 0, target.Flag != 0, target.ArgumentForm != 0, target.ArgumentTerm != 0}
		count := 0
		for _, v := range ids {
			if v {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("condition %d leaked another identity: %+v", i, target)
		}
	}
	if len(want) != 0 {
		t.Fatalf("unrepresented condition targets: %+v", want)
	}
}

func TestLogicalConditionsExcludeUnusedLeafOperands(t *testing.T) {
	t.Parallel()
	type config struct{ Name string }
	definition := cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		name := root.Values.String(&root.Config.Name)
		root.Rule.When(root.When.All(root.When.Resolved(name), root.When.Not(root.When.Equal(name, "blocked")))).Require(name)
	}}
	app := clitest.Compile(t, definition)
	expr := app.Schema().Commands[app.Schema().Root].Rules[0].Activation
	if expr == nil || expr.Kind != cli.ConditionExpressionAll || len(expr.Children) != 2 || expr.Destination != 0 || len(expr.Operands) != 0 || expr.Pattern != "" {
		t.Fatalf("logical conjunction carried leaf-only state: %+v", expr)
	}
	if child := expr.Children[1]; child.Kind != cli.ConditionExpressionNot || len(child.Children) != 1 || child.Destination != 0 || len(child.Operands) != 0 {
		t.Fatalf("logical negation carried discarded predicate: %+v", child)
	}
}

func TestConditionVariantsDetachOperandsAndChildren(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	values := []string{"one", "two"}
	definition := cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		value := root.Values.String(&root.Config.Value)
		root.Flags.ValueFor(value).Long("value")
		root.Rule.When(root.When.Not(root.When.Any(root.When.Resolved(value), root.When.Equal(value, "first"), root.When.In(value, values...)))).Forbid(value)
	}}
	app := clitest.Compile(t, definition)
	values[0] = "mutated after publication"
	read := func() cli.ConditionExpression {
		schema := app.Schema()
		return *schema.Commands[schema.Root].Rules[0].Activation
	}
	expression := read()
	if expression.Kind != cli.ConditionExpressionNot || len(expression.Children) != 1 || expression.Children[0].Kind != cli.ConditionExpressionAny || len(expression.Children[0].Children) != 3 {
		t.Fatalf("published condition tree=%+v", expression)
	}
	members := expression.Children[0].Children
	if members[0].Kind != cli.ConditionExpressionResolved || len(members[0].Operands) != 0 || members[1].Kind != cli.ConditionExpressionEqual || len(members[1].Operands) != 1 || members[2].Kind != cli.ConditionExpressionIn || len(members[2].Operands) != 2 {
		t.Fatalf("variant-specific operands lost: %+v", members)
	}
	if members[2].Operands[0].Literal.Text != "one" {
		t.Fatalf("compiled operands alias caller: %+v", members[2].Operands)
	}
	expression.Children[0].Children[2].Operands[0].Literal.Text = "mutated detached observation"
	if read().Children[0].Children[2].Operands[0].Literal.Text != "one" {
		t.Fatal("published condition shares mutable schema storage")
	}
}

func TestPolicyConditionsExcludeInactiveVariantState(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	definition := cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		value := root.Values.String(&root.Config.Value)
		root.Rule.When(root.Rule.Not(root.Rule.Any(root.Rule.CommandSelected(), root.Rule.ContributedBy(value, cli.ValueProducerKindFlag)))).Require(value)
	}}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	activation := schema.Commands[schema.Root].Rules[0].Activation
	if activation == nil || activation.Kind != cli.ConditionExpressionNot || len(activation.Children) != 1 {
		t.Fatalf("policy negation=%+v", activation)
	}
	options := activation.Children[0]
	if options.Kind != cli.ConditionExpressionAny || len(options.Children) != 2 {
		t.Fatalf("policy group=%+v", options)
	}
	selected, provenance := options.Children[0], options.Children[1]
	if selected.Kind != cli.ConditionExpressionCommandSelected || selected.Destination != 0 || len(selected.ProducerKinds) != 0 || len(selected.Children) != 0 {
		t.Fatalf("selected condition carries unrelated data: %+v", selected)
	}
	if provenance.Kind != cli.ConditionExpressionContributedBy || provenance.Destination == 0 || !slices.Equal(provenance.ProducerKinds, []cli.ValueProducerKind{cli.ValueProducerKindFlag}) {
		t.Fatalf("provenance lost source identity: %+v", provenance)
	}
}

func TestStructuralAndRuleConditionsRetainAuthoredMeaning(t *testing.T) {
	t.Parallel()
	type config struct{ Gate, Mode string }
	definition := cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		mode := root.Values.String(&root.Config.Mode)
		gate := root.Values.String(&root.Config.Gate)
		root.Values.Default(gate, "ready")
		root.Flags.ValueFor(mode).Long("mode")
		condition := root.When.Any(root.When.Equal(gate, "ready"), root.When.Matches(gate, "^good$"))
		flag := root.Flags.ValueFor(mode)
		flag.Long("ready")
		flag.AvailableWhen(condition)
		root.Rule.When(condition).Require(mode)
	}}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	command := schema.Commands[schema.Root]
	if len(command.Conditions) != 1 || len(command.Rules) != 1 || command.Rules[0].Activation == nil {
		t.Fatalf("static structural projections=%+v", command)
	}
	a, b := command.Conditions[0].Expression, *command.Rules[0].Activation
	if a.Kind != b.Kind || len(a.Children) != 2 || len(b.Children) != 2 || a.Children[0].Kind != b.Children[0].Kind || a.Children[1].Pattern != b.Children[1].Pattern {
		t.Fatalf("policy and declaration did not retain the same authored condition meaning: %+v %+v", a, b)
	}
}

func TestMixedPolicyConditionsRetainStructuralAndPolicyOnlyAlternatives(t *testing.T) {
	t.Parallel()
	type config struct{ Mode string }
	definition := cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		mode := root.Values.String(&root.Config.Mode)
		structural := root.When.Equal(mode, "expected")
		policyOnly := root.Rule.Any(root.Rule.CommandSelected(), root.Rule.ContributedBy(mode, cli.ValueProducerKindFlag))
		root.Rule.When(root.Rule.Not(root.Rule.All(structural, policyOnly))).Require(mode)
	}}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	a := schema.Commands[schema.Root].Rules[0].Activation
	if a == nil || a.Kind != cli.ConditionExpressionNot || len(a.Children) != 1 || a.Children[0].Kind != cli.ConditionExpressionAll || len(a.Children[0].Children) != 2 {
		t.Fatalf("mixed policy lost topology: %+v", a)
	}
	children := a.Children[0].Children
	if children[0].Kind != cli.ConditionExpressionEqual || children[1].Kind != cli.ConditionExpressionAny || len(children[1].Children) != 2 || children[1].Children[0].Kind != cli.ConditionExpressionCommandSelected || children[1].Children[1].Kind != cli.ConditionExpressionContributedBy {
		t.Fatalf("mixed policy lost structural vs policy-only alternatives: %+v", children)
	}
}

func TestBuiltinRuleSchemaDetachesVariantPayloads(t *testing.T) {
	t.Parallel()
	type config struct {
		Value string
		Items []string
	}
	alternatives := []string{"before", "other"}
	definition := cli.Definition[config]{Name: "alienctl", Declare: func(root *cli.CommandBuilder[config]) {
		value := root.Values.String(&root.Config.Value)
		items := root.Values.Sequence(&root.Config.Items, cli.Value.String())
		root.Rule.Require(value)
		root.Rule.NotEmpty(value)
		root.Rule.In(value, alternatives[0], alternatives[1:]...)
		root.Rule.Match(value, "^before$")
		root.Rule.ItemCount(items, cli.Count.Between(1, 2))
	}}
	app := clitest.Compile(t, definition)
	alternatives[0] = "changed"
	read := func() []cli.RuleSchema { schema := app.Schema(); return schema.Commands[schema.Root].Rules }
	rules := read()
	kinds := []cli.RuleKind{cli.RuleRequire, cli.RuleNotEmpty, cli.RuleIn, cli.RuleMatch, cli.RuleItemCount}
	if len(rules) != len(kinds) {
		t.Fatalf("rule count=%d", len(rules))
	}
	for i, rule := range rules {
		if rule.Kind != kinds[i] {
			t.Fatalf("rule %d kind=%v, want=%v", i, rule.Kind, kinds[i])
		}
	}
	if len(rules[2].Operands) != 2 || rules[2].Operands[0].Literal.Text != "before" || rules[3].Pattern != "^before$" || rules[4].Count != cli.Count.Between(1, 2) {
		t.Fatalf("builtin payload projection=%+v", rules)
	}
	rules[2].Operands[0].Literal.Text = "changed detached"
	if read()[2].Operands[0].Literal.Text != "before" {
		t.Fatal("published builtin operand aliases detached schema")
	}
}
