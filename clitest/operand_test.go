package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// An opaque operand is a present semantic subject without a canonical literal.
func TestOperandNoLiteralOnOpaqueRuleAndConditionOperands(t *testing.T) {
	t.Parallel()
	type opaque struct{ N int }
	type configuration struct {
		Opaque opaque
		Public string
		Secret string
		A, B   bool
	}
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			o := root.Values.Destination(&root.Config.Opaque, cli.Value.Assign[opaque]())
			root.Values.Default(o, opaque{
				N: 7,
			})
			s := root.Values.String(&root.Config.Public)
			root.Values.Default(s, "public")
			secret := root.Values.String(&root.Config.Secret).Sensitive()
			root.Values.Default(secret, "protected-operand-canary")
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
			root.Rule.Equal(o, opaque{
				N: 7,
			})
			root.Rule.Equal(s, "public")
			root.Rule.Equal(secret, "protected-operand-canary")
			run := func(context.Context, *struct{}) error { return nil }
			command := cli.Command[struct{}]{
				Name: "child",
				Run:  run,
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					child.AvailableWhen(root.When.Equal(o, opaque{
						N: 7,
					}))
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--a", "--b", "child"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	s := schema.Schema()
	r, referenceErr := reference.Reference()
	i, inspectionErr := inspection.Inspection()
	if referenceErr != nil {
		t.Fatal("invalid operand producer premise: reference (check 1): referenceErr is non-nil, want nil")
	}
	if inspectionErr != nil {
		t.Fatal("invalid operand producer premise: reference (check 2): inspectionErr is non-nil, want nil")
	}
	if i.Truncated {
		t.Fatal("invalid operand producer premise: reference (check 3): i.Truncated = true, want false")
	}
	if len(s.CommandOrder) < 2 {
		t.Fatal("invalid operand producer premise: reference (check 4): len(s.CommandOrder) < 2 = true, want false")
	}

	rootID := s.CommandOrder[0]
	childID := i.Selection.Command.Selected
	if childID == 0 || s.Commands[childID].Name != "child" {
		t.Fatal("fixture did not select authored child")
	}
	check := func(_ string, opaqueRule, publicRule, protectedRule, condition []cli.ValueOperand) {
		t.Helper()
		if len(opaqueRule) != 1 {
			t.Fatalf("verification premise: len(opaqueRule) = %d, want %d", len(opaqueRule), 1)
		}
		if opaqueRule[0].Literal != nil {
			t.Fatal("verification premise: opaqueRule[0].Literal is non-nil, want nil")
		}
		if len(publicRule) != 1 {
			t.Fatalf("verification premise: len(publicRule) = %d, want %d", len(publicRule), 1)
		}
		if publicRule[0].Literal == nil || publicRule[0].Literal.Text != "public" {
			t.Fatal("verification premise: publicRule[0].Literal == nil || publicRule[0].Literal.Text != \"public\" = true, want false")
		}
		if len(protectedRule) != 1 {
			t.Fatal("verification premise: len(protectedRule) != 1 = true, want false")
		}
		if protectedRule[0].Literal == nil || !protectedRule[0].Literal.Redacted {
			t.Fatal("verification premise: protectedRule[0].Literal == nil || !protectedRule[0].Literal.Redacted = true, want false")
		}
		if len(condition) != 1 {
			t.Fatalf("verification premise: len(condition) = %d, want %d", len(condition), 1)
		}
		if condition[0].Literal != nil {
			t.Fatal("verification premise: condition[0].Literal is non-nil, want nil")
		}
	}
	sr, rr, ir := s.Commands[rootID].Rules, r.Commands[rootID].Rules, i.Commands[rootID].Rules
	sc, rc, ic := s.Commands[childID].Conditions, r.Commands[childID].Conditions, i.Commands[childID].Conditions
	if len(sr) != 3 {
		t.Fatalf("unexpected rule or condition producer cardinality (check 1): len(sr) = %d, want %d", len(sr), 3)
	}
	if len(rr) != 3 {
		t.Fatalf("unexpected rule or condition producer cardinality (check 2): len(rr) = %d, want %d", len(rr), 3)
	}
	if len(ir) != 3 {
		t.Fatalf("unexpected rule or condition producer cardinality (check 3): len(ir) = %d, want %d", len(ir), 3)
	}
	if len(sc) != 1 {
		t.Fatalf("unexpected rule or condition producer cardinality (check 4): len(sc) = %d, want %d", len(sc), 1)
	}
	if len(rc) != 1 {
		t.Fatalf("unexpected rule or condition producer cardinality (check 5): len(rc) = %d, want %d", len(rc), 1)
	}
	if len(ic) != 1 {
		t.Fatalf("unexpected rule or condition producer cardinality (check 6): len(ic) = %d, want %d", len(ic), 1)
	}

	check("schema", sr[0].Operands, sr[1].Operands, sr[2].Operands, sc[0].Expression.Operands)
	check("reference", rr[0].Operands, rr[1].Operands, rr[2].Operands, rc[0].Expression.Operands)
	check("inspection", ir[0].Operands, ir[1].Operands, ir[2].Operands, ic[0].Expression.Operands)

	root := clitest.RootCommand()
	condition := clitest.Command("child").ConditionAt(0).Expression()
	positive := []clitest.DeclarationExpectation{root.RuleAt(0).OperandAt(0).NoLiteral(), condition.OperandAt(0).NoLiteral()}
	for _, e := range positive {
		schema.Require(t, e)
		reference.Require(t, e)
		inspection.Require(t, e)
	}
	partialRequest := cli.InspectionRequest{
		Args: []string{"child"},
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	partial := clitest.Inspect(ctx, app, partialRequest)
	p, partialErr := partial.Inspection()
	if partialErr == nil {
		t.Fatal("invalid partial operand premise: err (check 1): partialErr is nil, want non-nil")
	}
	if !p.Truncated {
		t.Fatal("invalid partial operand premise: err (check 2): p.Truncated = false, want true")
	}
	if len(p.Diagnostics) != 1 {
		t.Fatalf("invalid partial operand premise: err (check 3): len(p.Diagnostics) = %d, want %d", len(p.Diagnostics), 1)
	}
	if len(p.Commands[rootID].Rules) != 3 {
		t.Fatalf("invalid partial operand premise: err (check 4): len(p.Commands[rootID].Rules) = %d, want %d", len(p.Commands[rootID].Rules), 3)
	}
	if len(p.Commands[childID].Conditions) != 1 {
		t.Fatalf("invalid partial operand premise: err (check 5): len(p.Commands[childID].Conditions) = %d, want %d", len(p.Commands[childID].Conditions), 1)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	partial.Require(t, failure, positive[0], positive[1])
	// Built-in Equal rules have the same empty custom code. Their distinct
	// ordered identities survive the partial observation.
	for _, rule := range p.Commands[rootID].Rules {
		if rule.Code != "" || rule.Kind != cli.RuleEqual {
			t.Fatalf("invalid duplicate rule-code premise: %+v", rule)
		}
	}
}
