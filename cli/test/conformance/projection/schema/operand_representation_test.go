package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A typed finite domain decides representability by exact captured membership.
// A nonmember remains a legal semantic operand with no literal; a protected
// member is representable but redacted. Neither outcome is a topology failure.
func TestDomainOperandRepresentation(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"member", "nonmember", "protected-member", "protected-nonmember"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			type cfg struct{ V string }
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
				b.Value("one", "one")
			})
			member := mode == "member" || mode == "protected-member"
			protected := mode == "protected-member" || mode == "protected-nonmember"
			definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
				value := r.Values.Value(&r.Config.V, domain)
				if protected {
					value.Sensitive()
				}
				r.Values.Default(value, "one")
				operand := "not-a-domain-value"
				if member {
					operand = "one"
				}
				r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.Equal(value, operand))
			}}
			app := clitest.Compile(t, definition)
			check := func(where string, expression *cli.ConditionExpression) {
				t.Helper()
				if expression == nil || len(expression.Operands) != 1 {
					t.Errorf("%s: lost operand: %+v", where, expression)
					return
				}
				operand := expression.Operands[0]
				if operand.Sensitive != protected || (operand.Literal != nil) != member {
					t.Errorf("%s: operand=%+v literal=%+v want sensitive=%v representable=%v", where, operand, operand.Literal, protected, member)
				}
				if operand.Literal != nil && operand.Literal.Redacted != protected {
					t.Errorf("%s: redaction=%+v", where, operand.Literal)
				}
			}
			func() {
				defer func() {
					if recovered := recover(); recovered != nil {
						t.Errorf("Schema panic: %v", recovered)
					}
				}()
				for _, record := range app.Schema().CommandDefaults {
					check("Schema", record.Condition)
				}
			}()
			reference, err := app.Reference(cli.ReferenceOptions{})
			if err != nil {
				t.Errorf("Reference: %v", err)
			} else {
				for _, record := range reference.CommandDefaults {
					check("Reference", record.Condition)
				}
			}
			inspected, err := app.Inspect(t.Context(), cli.InspectionRequest{})
			if err != nil {
				t.Errorf("Inspect: %v", err)
				return
			}
			if (inspected.Selection.Command.Root != inspected.Selection.Command.Selected) != member {
				t.Errorf("Inspect: unexpected selection %+v", inspected.Selection)
			}
		})
	}
}

// Sequence elements and keyed keys use the same canonical typed representation
// owner as scalar operands. A nonmember element/key has no literal, and a
// protected member is redacted instead of invoking an opaque formatter.
func TestSequenceAndKeyedOperandRepresentation(t *testing.T) {
	t.Parallel()

	for _, kind := range []string{"sequence", "keyed"} {
		for _, mode := range []string{"member", "nonmember", "protected-nonmember"} {
			t.Run(kind+"/"+mode, func(t *testing.T) {
				t.Parallel()
				type cfg struct {
					Items []string
					Keys  map[string]int
				}
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
					b.Value("one", "one")
				})
				member := mode == "member"
				definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
					operand := "not-a-domain-value"
					if member {
						operand = "one"
					}
					switch kind {
					case "sequence":
						destination := r.Values.Sequence(&r.Config.Items, domain)
						if mode != "member" {
							destination.Sensitive()
						}
						r.Rule.Contains(destination, operand)
					case "keyed":
						destination := r.Values.Keyed(&r.Config.Keys, cli.Value.Keyed(domain, cli.Value.Int()))
						if mode != "member" {
							destination.Sensitive()
						}
						r.Rule.HasKeys(destination, operand)
					}
				}}
				app := clitest.Compile(t, definition)
				schema := app.Schema()
				rules := schema.Commands[schema.Root].Rules
				if len(rules) != 1 || len(rules[0].Operands) != 1 {
					t.Fatalf("lost rule operand: %+v", rules)
				}
				operand := rules[0].Operands[0]
				wantSensitive := mode != "member"
				if operand.Sensitive != wantSensitive || (operand.Literal != nil) != member {
					t.Errorf("operand=%+v want sensitive=%v representable=%v", operand, wantSensitive, member)
				}
				if operand.Literal != nil && operand.Literal.Redacted != wantSensitive {
					t.Errorf("redaction=%+v", operand.Literal)
				}
			})
		}
	}
}

// An unmaterialized dynamic domain has no optional literal representation at
// static authoring. That is a valid representation outcome, not invalid
// topology and not a demand to run the dynamic provider.
func TestUnmaterializedDynamicDomainOperand(t *testing.T) {
	t.Parallel()

	type cfg struct{ V string }
	definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
		domain := r.Values.Domain(func(context.Context, *cfg, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
			return nil
		})
		value := r.Values.Value(&r.Config.V, domain)
		r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.Equal(value, "one"))
	}}
	app := clitest.Compile(t, definition)
	func() {
		defer func() {
			if recovered := recover(); recovered != nil {
				t.Errorf("Schema panic: %v", recovered)
			}
		}()
		for _, record := range app.Schema().CommandDefaults {
			if record.Condition == nil || len(record.Condition.Operands) != 1 {
				t.Fatalf("lost dynamic operand: %+v", record.Condition)
			}
			if record.Condition.Operands[0].Literal != nil {
				t.Errorf("unmaterialized operand invented representation: %+v", record.Condition.Operands[0])
			}
		}
	}()
	reference, err := app.Reference(cli.ReferenceOptions{})
	if err != nil {
		t.Fatalf("Reference: %v", err)
	}
	for _, record := range reference.CommandDefaults {
		if record.Condition == nil || len(record.Condition.Operands) != 1 {
			t.Fatalf("lost dynamic operand: %+v", record.Condition)
		}
		if record.Condition.Operands[0].Literal != nil {
			t.Errorf("unmaterialized operand invented representation: %+v", record.Condition.Operands[0])
		}
	}
}

// A resolved member failing a legal equality Rule against a nonmember keeps the
// exact structured Rule violation for Run and Inspect. The protected case must
// not fabricate a literal from a sensitive formatter.
func TestRuleDomainOperandFailureCustody(t *testing.T) {
	t.Parallel()

	for _, sensitive := range []bool{false, true} {
		name := "visible"
		if sensitive {
			name = "protected"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type cfg struct{ V string }
			definition := cli.Definition[cfg]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, Run: func(context.Context, *cfg) error { return nil }, Declare: func(r *cli.CommandBuilder[cfg]) {
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
					b.Value("one", "one")
				})
				value := r.Values.Value(&r.Config.V, domain)
				if sensitive {
					value.Sensitive()
				}
				r.Values.Default(value, "one")
				r.Rule.Equal(value, "not-a-member")
			}}
			app := clitest.Compile(t, definition)
			check := func(where string, err error) {
				t.Helper()
				if err == nil {
					t.Errorf("%s: lost Rule violation", where)
					return
				}
				diagnostics := cli.Diagnostics(err).Diagnostics
				found := false
				for _, diagnostic := range diagnostics {
					if diagnostic.Code != cli.DiagnosticRuleViolation {
						continue
					}
					found = true
					if diagnostic.Rule == nil || len(diagnostic.Rule.Operands) != 1 ||
						diagnostic.Rule.Operands[0].Sensitive != sensitive || diagnostic.Rule.Operands[0].Literal != nil {
						t.Errorf("%s: wrong Rule operand: %+v", where, diagnostic.Rule)
					}
				}
				if !found {
					t.Errorf("%s: missing structured Rule violation: %v diagnostics=%+v", where, err, diagnostics)
				}
			}
			func() {
				defer func() {
					if recovered := recover(); recovered != nil {
						t.Errorf("Inspect panic: %v", recovered)
					}
				}()
				_, err := app.Inspect(t.Context(), cli.InspectionRequest{})
				check("Inspect", err)
			}()
			func() {
				defer func() {
					if recovered := recover(); recovered != nil {
						t.Errorf("Run panic: %v", recovered)
					}
				}()
				check("Run", app.Run(t.Context(), cli.RunRequest{}))
			}()
		})
	}
}

// Visible representable operands remain canonical text. This is the positive
// contrast for the nonmember and protected controls above.
func TestRepresentableOperandLiteralText(t *testing.T) {
	t.Parallel()

	type cfg struct{ V string }
	definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
			b.Value("one", "one")
		})
		value := r.Values.Value(&r.Config.V, domain)
		r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.Equal(value, "one"))
	}}
	app := clitest.Compile(t, definition)
	for _, record := range app.Schema().CommandDefaults {
		if record.Condition == nil || len(record.Condition.Operands) != 1 {
			t.Fatalf("lost operand: %+v", record.Condition)
		}
		operand := record.Condition.Operands[0]
		if operand.Literal == nil || !strings.EqualFold(operand.Literal.Text, "one") || operand.Literal.Redacted {
			t.Fatalf("canonical literal=%+v", operand.Literal)
		}
	}
}
