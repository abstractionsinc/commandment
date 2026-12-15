package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestZeroDeclarationCapabilitiesReportBuilderMisuse(t *testing.T) {
	t.Parallel()

	t.Run("zero command builder is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				zero.VisibleWhen(cli.Condition{})
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero access is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				var locale cli.Locale
				zero.Access.Locale(&locale)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero dialect is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				zero.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero flags is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				var value string
				zero.Flags.String(&value)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero facts is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				var value string
				zero.Facts.Require(&value)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero arguments is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				var value string
				zero.Arguments.String(&value, "value")
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero values is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				var value string
				zero.Values.String(&value)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero conditions is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				zero.When.Resolved(cli.Destination[struct{}, string]{})
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero rules is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				zero.Rule.All(cli.Condition{})
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero advisories is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				zero.Advisory.Always(cli.Advisory{})
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero notices is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				noticeMatch := cli.NoticeMatch{
					All: true,
				}
				zero.Notice.SuppressWhen(cli.Condition{}, noticeMatch)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero profiles is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				zero.Profiles.Switch(cli.Destination[struct{}, string]{}, nil)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero signals is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				zero.Signals.ClearInherited()
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero subcommands is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				zero.Subcommands.Commands(nil)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero shortcut is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(_ *cli.CommandBuilder[struct{}]) {
				var zero cli.CommandBuilder[struct{}]
				shortcut := cli.CommandShortcut{
					Name: "shortcut",
					Args: []string{"x"},
				}
				zero.Shortcut(shortcut)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero destination is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.Destination[struct{}, string]
				zero.Sensitive()
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero flag declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.FlagDeclaration[struct{}, string]
				zero.Hidden()
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero flag spelling declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.FlagSpellingDeclaration[struct{}, string]
				zero.ValueForms(cli.FlagValueFormSeparate)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero argument declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.ArgumentDeclaration[struct{}, string]
				zero.Hidden()
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero argument form declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.ArgumentFormDeclaration[struct{}]
				zero.VisibleWhen(cli.Condition{})
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero argument form availability is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.ArgumentFormDeclaration[struct{}]
				zero.AvailableWhen(cli.Condition{})
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero argument form selection is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.ArgumentFormDeclaration[struct{}]
				var destination cli.Destination[struct{}, string]
				zero.Selects(destination, "value")
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero argument literal declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.ArgumentLiteralDeclaration[struct{}]
				zero.EndOfOptions()
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero command declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.CommandDeclaration[struct{}]
				zero.Default()
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero advisory declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.AdvisoryDeclaration[struct{}]
				zero.DependsOn(nil)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero rule declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.RuleDeclaration[struct{}]
				zero.DependsOn(nil)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero shortcut declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.CommandShortcutDeclaration[struct{}]
				zero.ReplacedBy(cli.CommandShortcutDeclaration[struct{}]{})
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero provider shortcut binding is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.CommandShortcutBinding
				zero.DefaultFlag("--value", nil)
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero environment declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.EnvironmentInputDeclaration[struct{}, string]
				zero.Sensitive()
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero domain value declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.DomainValueDeclaration[string]
				zero.Hidden()
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})

	t.Run("zero domain alias declaration is builder misuse", func(t *testing.T) {
		t.Parallel()
		definition := cli.Definition[struct{}]{
			Name: "zero-capability",
			Declare: func(*cli.CommandBuilder[struct{}]) {
				var zero cli.DomainAliasDeclaration[string]
				zero.Hidden()
			},
		}
		clitest.CompileFails(t, definition).Require(
			t,
			clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
		)
	})
}

func TestCopiedDeclarationCapabilityMutatesSameStagedDeclaration(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	copyDefinition := cli.Definition[config]{
		Name: "copy",
		Declare: func(root *cli.CommandBuilder[config]) {
			flag := root.Flags.String(&root.Config.Value)
			copied := flag
			copied.Description("copied declaration")
			flag.Hidden()
			copied.Long("value")
		},
	}
	app := clitest.Compile(t, copyDefinition)
	clitest.Schema(app).Require(t,
		clitest.RootCommand().Flag("--value").Hidden(),
		clitest.RootCommand().Flag("--value").Description("copied declaration"),
	)
}

func TestNestedDeclarationCapabilitySuspendsParentCapability(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	suspendedParentDefinition := cli.Definition[config]{
		Name: "suspended-parent",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(*cli.ArgumentFormBuilder[config]) {
				root.Values.String(&root.Config.Value)
			})
		},
	}
	clitest.CompileFails(t, suspendedParentDefinition).Require(t, clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)))
}

func TestInvalidDeclarationContentRemainsInvalidDeclarationNotBuilderMisuse(t *testing.T) {
	t.Parallel()
	invalidContentDefinition := cli.Definition[struct{}]{
		Name: "invalid-content",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			cmd := cli.Command[struct{}]{
				Name: "",
			}
			root.Subcommands.Command(cmd)
		},
	}
	clitest.CompileFails(t, invalidContentDefinition).Require(t, clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticInvalidDeclaration)))
}

func TestDeclarationCallbackPanicPropagatesUnchanged(t *testing.T) {
	t.Parallel()

	panicValue := &struct{ marker string }{
		marker: "application panic",
	}
	defer func() {
		if got := recover(); got != panicValue {
			t.Fatalf("recovered panic = %#v, want original panic %#v", got, panicValue)
		}
	}()

	panicDefinition := cli.Definition[struct{}]{
		Name: "panic",
		Declare: func(*cli.CommandBuilder[struct{}]) {
			panic(panicValue)
		},
	}
	_, _ = cli.Compile(panicDefinition)
}

func TestConcurrentNestedDeclarationCapabilityUseIsRejected(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	concurrentDefinition := cli.Definition[config]{
		Name: "concurrent",
		Declare: func(root *cli.CommandBuilder[config]) {
			started := make(chan struct{})
			release := make(chan struct{})
			done := make(chan struct{})
			defer func() {
				close(release)
				<-done
			}()
			go func() {
				defer close(done)
				childCmd := cli.Command[struct{}]{
					Name: "child",
					Declare: func(*cli.CommandBuilder[struct{}]) {
						close(started)
						<-release
					},
				}
				root.Subcommands.Command(childCmd)
			}()
			<-started
			root.Values.String(&root.Config.Value)
		},
	}
	proof := clitest.CompileFails(t, concurrentDefinition)
	proof.Require(t, clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)))
}

func TestHelpActionEntryCapabilityExpiresAfterAuthoringCallback(t *testing.T) {
	t.Parallel()

	var escaped func()
	actionEntryDefinition := cli.Definition[struct{}]{
		Name: "action-entry",
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				first := entries.Long("first")
				second := entries.Long("second")
				escaped = func() { first.ReplacedBy(second) }
			},
		},
	}
	clitest.Compile(t, actionEntryDefinition)
	defer func() {
		if recover() == nil {
			t.Fatal("expired action-entry capability did not panic")
		}
	}()
	escaped()
}

func TestExpiredDeclarationCapabilityPanicsBeforeInputValidation(t *testing.T) {
	t.Parallel()
	type config struct{ Value string }
	// While a declaration capability is live, the malformed literal is a
	// declaration error, rather than a callback-lifetime failure.
	clitest.CompileFails(t, cli.Definition[config]{
		Name: "active",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("")
			})
		},
	}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())

	var retained *cli.ArgumentFormBuilder[config]
	expiredDefinition := cli.Definition[config]{
		Name: "expired",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				retained = form
				form.String(&form.Config.Value, "value")
			})
		},
	}
	_, err := cli.Compile(expiredDefinition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("expired declaration capability did not panic")
		}
	}()
	retained.Literal("")
}

// A zero command builder never owns a declaration session. Each public Rule
// operation must fail as builder misuse, not panic outside Compile's protocol.
func TestZeroRuleCapabilityPreservesBuilderMisuse(t *testing.T) {
	t.Parallel()
	type config struct{ V string }
	cases := []struct {
		name string
		call func(*cli.CommandBuilder[config])
	}{
		{
			name: "All",
			call: func(b *cli.CommandBuilder[config]) { b.Rule.All(cli.Condition{}) },
		},
		{
			name: "Any",
			call: func(b *cli.CommandBuilder[config]) { b.Rule.Any(cli.Condition{}) },
		},
		{
			name: "Not",
			call: func(b *cli.CommandBuilder[config]) { b.Rule.Not(cli.Condition{}) },
		},
		{
			name: "CommandSelected",
			call: func(b *cli.CommandBuilder[config]) { b.Rule.CommandSelected() },
		},
		{
			name: "ContributedBy",
			call: func(b *cli.CommandBuilder[config]) {
				b.Rule.ContributedBy(cli.Destination[config, string]{}, cli.ValueProducerKindFlag)
			},
		},
		{
			name: "When",
			call: func(b *cli.CommandBuilder[config]) { b.Rule.When(cli.Condition{}) },
		},
		{
			name: "Unless",
			call: func(b *cli.CommandBuilder[config]) { b.Rule.Unless(cli.Condition{}) },
		},
		{
			name: "Check",
			call: func(b *cli.CommandBuilder[config]) {
				b.Rule.Check("code", func(context.Context, *config, cli.Dependencies) (bool, error) { return true, nil })
			},
		},
		{
			name: "Validate",
			call: func(b *cli.CommandBuilder[config]) {
				b.Rule.Validate("code", func(context.Context, *config, cli.Dependencies) ([]cli.Violation, error) { return nil, nil })
			},
		},
		{
			name: "Require",
			call: func(b *cli.CommandBuilder[config]) { b.Rule.Require(cli.Destination[config, string]{}) },
		},
		{
			name: "Between",
			call: func(b *cli.CommandBuilder[config]) { b.Rule.Between(cli.Destination[config, string]{}, "z", "a") },
		},
		{
			name: "Compare",
			call: func(b *cli.CommandBuilder[config]) {
				b.Rule.Compare.Equal(cli.Destination[config, string]{}, cli.Destination[config, string]{})
			},
		},
		{
			name: "Group",
			call: func(b *cli.CommandBuilder[config]) { b.Rule.ExactlyOne(nil, nil) },
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{
				Name: "alienctl",
				Declare: func(*cli.CommandBuilder[config]) {
					var unbound cli.CommandBuilder[config]
					tc.call(&unbound)
				},
			}
			clitest.CompileFails(t, definition).Require(t,
				clitest.DiagnosticsExactly(clitest.Diagnostic(cli.DiagnosticBuilderMisuse)),
			)
		})
	}
}
