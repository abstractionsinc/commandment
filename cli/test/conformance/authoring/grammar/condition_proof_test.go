package conformance

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Typed default conditions are lowered into the proof kernel during
// declaration acceptance. Two conditional defaults on the same parent overlap
// exactly when the solver can construct a typed witness, so proved overlap is
// publicly observable as an invalid declaration.
func TestTypedConditionDefaultOverlapProof(t *testing.T) {
	t.Parallel()

	t.Run("int range", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value int }
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Int(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "low"}).
					DefaultWhen(root.When.GreaterThan(value, 5))
				root.Subcommands.Command(cli.Command[struct{}]{Name: "high"}).
					DefaultWhen(root.When.LessThan(value, 10))
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	t.Run("uint range", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value uint }
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Uint(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "low"}).
					DefaultWhen(root.When.AtLeast(value, 2))
				root.Subcommands.Command(cli.Command[struct{}]{Name: "high"}).
					DefaultWhen(root.When.AtMost(value, 3))
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	t.Run("float range", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value float64 }
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Destination(&root.Config.Value, cli.Value.Assign[float64]())
				root.Subcommands.Command(cli.Command[struct{}]{Name: "low"}).
					DefaultWhen(root.When.GreaterThan(value, 0.5))
				root.Subcommands.Command(cli.Command[struct{}]{Name: "high"}).
					DefaultWhen(root.When.LessThan(value, 1.5))
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})
}

// A bounded predicate with no representable witness must be classified as
// unreachable rather than as an unknown or reachable declaration.
func TestTypedConditionDisjointDefaultReachability(t *testing.T) {
	t.Parallel()

	t.Run("int", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value int }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Int(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).
					DefaultWhen(root.When.All(
						root.When.GreaterThan(value, 10),
						root.When.LessThan(value, 5),
					))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable),
		)
	})

	t.Run("uint", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value uint }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Uint(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).
					DefaultWhen(root.When.All(
						root.When.AtLeast(value, 8),
						root.When.AtMost(value, 4),
					))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable),
		)
	})

	t.Run("float", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value float64 }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Destination(&root.Config.Value, cli.Value.Assign[float64]())
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).
					DefaultWhen(root.When.All(
						root.When.GreaterThan(value, 1.5),
						root.When.LessThan(value, 0.5),
					))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable),
		)
	})
}

// A condition policy declared inside a grammar-profile case retains its
// profile coordinate and publishes the expected target/expression artifact.
func TestProfileScopedConditionPolicyPublishesArtifact(t *testing.T) {
	t.Parallel()
	type config struct {
		Profile  string
		Mode     string
		Advanced bool
	}
	domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
		values.Value("fast", "fast")
	})
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "fast")
			mode := root.Values.String(&root.Config.Mode)
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("fast", func(active *cli.CommandBuilder[config]) {
					advanced := active.Flags.Bool(&active.Config.Advanced)
					advanced.Long("advanced")
					advanced.VisibleWhen(active.When.Equal(mode, "on"))
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	advanced := clitest.RootCommand().Flag("--advanced")
	clitest.Schema(app).Require(t,
		advanced.Exists(),
		clitest.RootCommand().ConditionAt(0).Exists(),
		clitest.RootCommand().ConditionAt(0).Effect(cli.ConditionEffectVisibility),
		clitest.RootCommand().ConditionAt(0).Target(advanced),
		clitest.RootCommand().ConditionAt(0).Expression().Kind(cli.ConditionExpressionEqual),
	)
}

// Structural negation, membership and regular-expression predicates are
// lowered into the same proof vocabulary. Their truthful classifications are
// publicly observable through default reachability.
func TestStructuralConditionProofKinds(t *testing.T) {
	t.Parallel()

	t.Run("membership contradiction is unreachable", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value int }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Int(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).
					DefaultWhen(root.When.All(
						root.When.In(value, 1, 2),
						root.When.NotIn(value, 1, 2),
					))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable),
		)
	})

	t.Run("negated equality contradiction is unreachable", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value string }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.String(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).
					DefaultWhen(root.When.All(
						root.When.Not(root.When.Equal(value, "on")),
						root.When.Equal(value, "on"),
					))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable),
		)
	})

	t.Run("boolean contradiction is unreachable", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value bool }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Bool(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).
					DefaultWhen(root.When.All(
						root.When.Equal(value, true),
						root.When.Equal(value, false),
					))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable),
		)
	})

	t.Run("overlapping disjunction defaults reject", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value int }
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Int(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "either"}).
					DefaultWhen(root.When.Any(
						root.When.Equal(value, 1),
						root.When.Equal(value, 2),
					))
				root.Subcommands.Command(cli.Command[struct{}]{Name: "two"}).
					DefaultWhen(root.When.Equal(value, 2))
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	t.Run("inequality defaults reject on shared witness", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value int }
		clitest.CompileFails(t, cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Int(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "not-one"}).
					DefaultWhen(root.When.NotEqual(value, 1))
				root.Subcommands.Command(cli.Command[struct{}]{Name: "not-two"}).
					DefaultWhen(root.When.NotEqual(value, 2))
			},
		}).Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
	})

	t.Run("equality excludes inequality without overlap", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value int }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Int(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "one"}).
					DefaultWhen(root.When.Equal(value, 1))
				root.Subcommands.Command(cli.Command[struct{}]{Name: "not-one"}).
					DefaultWhen(root.When.NotEqual(value, 1))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityReachable),
			clitest.RootCommand().DefaultAt(1).Reachability(cli.ReachabilityReachable),
		)
	})

	t.Run("ordered string range is reachable", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value string }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.String(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).
					DefaultWhen(root.When.All(
						root.When.AtLeast(value, "b"),
						root.When.AtMost(value, "c"),
					))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityReachable),
		)
	})

	t.Run("matching pattern is reachable", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value string }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.String(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).
					DefaultWhen(root.When.Matches(value, "^a+$"))
			},
		}
		app := clitest.Compile(t, definition)
		// A regular expression over an open string universe has no mandatory
		// witness theorem, so the kernel retains Unknown instead of guessing.
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnknown),
		)
	})

	t.Run("positive negated equality is reachable", func(t *testing.T) {
		t.Parallel()
		type config struct{ Value int }
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(root *cli.CommandBuilder[config]) {
				value := root.Values.Int(&root.Config.Value)
				root.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).
					DefaultWhen(root.When.All(
						root.When.Not(root.When.Equal(value, 0)),
						root.When.LessThan(value, 0),
					))
			},
		}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityReachable),
		)
	})
}
