package conformance

import (
	"context"
	"math"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A finite resolved-value domain constrains resolved values; it never asserts
// that a destination is resolved. Negation of a scalar predicate also holds on
// absence, while a direct scalar predicate does not. The two alternatives must
// remain independently representable.
func TestConditionAbsenceProof(t *testing.T) {
	t.Parallel()

	for _, finite := range []bool{false, true} {
		for _, scenario := range []string{
			"absent",
			"not-equal-absent",
			"direct-inequality-absent",
			"negated-member-absent",
			"negated-bound-absent",
			"negated-pattern-absent",
			"overlap",
			"disjoint",
			"resolved",
		} {
			name := map[bool]string{false: "open", true: "finite"}[finite] + "/" + scenario
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				type cfg struct{ V string }
				definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
					language := cli.Value.String()
					if finite {
						language = cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) {
							d.Value("x", "x")
							d.Value("y", "y")
						})
					}
					value := r.Values.Value(&r.Config.V, language)
					r.Flags.ValueFor(value).Long("value")
					absent := r.When.Not(r.When.Resolved(value))
					var condition cli.Condition
					switch scenario {
					case "absent", "overlap":
						condition = absent
					case "not-equal-absent":
						condition = r.When.All(absent, r.When.Not(r.When.Equal(value, "x")))
					case "direct-inequality-absent":
						condition = r.When.All(absent, r.When.NotEqual(value, "x"))
					case "negated-member-absent":
						condition = r.When.All(absent, r.When.Not(r.When.In(value, "x", "y")))
					case "negated-bound-absent":
						condition = r.When.All(absent, r.When.Not(r.When.GreaterThan(value, "x")))
					case "negated-pattern-absent":
						condition = r.When.All(absent, r.When.Not(r.When.Matches(value, "^x$")))
					case "disjoint":
						condition = r.When.All(absent, r.When.Equal(value, "x"))
					case "resolved":
						condition = r.When.Equal(value, "x")
					}
					r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(condition)
					if scenario == "overlap" {
						r.Subcommands.Command(cli.Command[struct{}]{Name: "peer"}).DefaultWhen(r.When.Not(r.When.Equal(value, "x")))
					}
				}}
				app, err := cli.Compile(definition)
				if scenario == "overlap" {
					if err == nil {
						res, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{})
						t.Fatalf("accepted mandatory overlap: selection=%+v diagnostics=%+v err=%v", res.Selection, res.Diagnostics, inspectErr)
					}
					if !slices.ContainsFunc(cli.Diagnostics(err).Diagnostics, func(d cli.Diagnostic) bool {
						return d.Code == cli.DiagnosticInvalidDeclaration
					}) {
						t.Fatalf("unexpected rejection: %v", err)
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				want := cli.ReachabilityReachable
				wantSelected := true
				if scenario == "direct-inequality-absent" || scenario == "disjoint" {
					want = cli.ReachabilityUnreachable
					wantSelected = false
				}
				var args []string
				if scenario == "resolved" {
					args = []string{"--value=x"}
				}
				schema := app.Schema()
				for _, record := range schema.CommandDefaults {
					if record.Reachability != want {
						t.Errorf("reachability=%v want %v", record.Reachability, want)
					}
				}
				inspected, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
				if inspectErr != nil {
					t.Fatalf("inspection: %v", inspectErr)
				}
				if selected := inspected.Selection.Command.Selected; (selected != schema.Root) != wantSelected {
					t.Errorf("selected=%v root=%v want child=%v", selected, schema.Root, wantSelected)
				}
			})
		}
	}
}

// Floating predicate equivalence is ordinary typed Go equality, not bit
// identity. Ordered negation over a floating type also admits the resolved but
// unordered NaN alternative.
func TestTypedFloatProofSemantics(t *testing.T) {
	t.Parallel()

	t.Run("signed zero overlap", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V float64 }
		negativeZero := math.Copysign(0, -1)
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[float64]())
			r.Values.Default(value, negativeZero)
			r.Subcommands.Command(cli.Command[struct{}]{Name: "zero"}).DefaultWhen(r.When.Equal(value, 0))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "peer"}).DefaultWhen(r.When.Equal(value, negativeZero))
		}}
		app, err := cli.Compile(definition)
		if err == nil {
			res, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{})
			t.Fatalf("accepted predicate-equal signed-zero overlap: selection=%+v err=%v", res.Selection, inspectErr)
		}
	})

	t.Run("signed zero contradiction", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V float64 }
		negativeZero := math.Copysign(0, -1)
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[float64]())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.Equal(value, 0),
				r.When.NotEqual(value, negativeZero),
			))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable))
	})

	t.Run("nan is a resolved witness", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V float64 }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[float64]())
			r.Values.Default(value, math.NaN())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.Resolved(value),
				r.When.Not(r.When.GreaterThan(value, 0)),
				r.When.Not(r.When.AtMost(value, 0)),
			))
		}}
		app := clitest.Compile(t, definition)
		schema := app.Schema()
		for _, record := range schema.CommandDefaults {
			if record.Reachability == cli.ReachabilityUnreachable {
				t.Fatalf("NaN is a runtime witness: reachability=%v", record.Reachability)
			}
		}
		res, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if res.Selection.Command.Selected == schema.Root {
			t.Fatalf("NaN-dependent child was not selected: %+v", res.Selection)
		}
	})
}

// Ordered bounds use the exact representable width and adjacency of the
// authored type. A guessed widened candidate or a base-10 sentinel must not
// turn an impossible interval into a witness.
func TestTypedOrderedWitnessExactness(t *testing.T) {
	t.Parallel()

	t.Run("int8 maximum", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V int8 }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[int8]())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.GreaterThan(value, int8(math.MaxInt8)))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable))
	})

	t.Run("uint8 maximum", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V uint8 }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[uint8]())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.GreaterThan(value, uint8(math.MaxUint8)))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable))
	})

	t.Run("int8 adjacent gap", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V int8 }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[int8]())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.GreaterThan(value, int8(1)),
				r.When.LessThan(value, int8(2)),
			))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable))
	})

	t.Run("float32 adjacent gap", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V float32 }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[float32]())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.GreaterThan(value, float32(1)),
				r.When.LessThan(value, math.Nextafter32(1, 2)),
			))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable))
	})

	t.Run("float64 adjacent gap", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V float64 }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[float64]())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.GreaterThan(value, 1),
				r.When.LessThan(value, math.Nextafter(1, 2)),
			))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable))
	})

	t.Run("float64 excluded interval", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V float64 }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[float64]())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.AtLeast(value, 1),
				r.When.AtMost(value, math.Nextafter(1, 2)),
				r.When.NotEqual(value, 1),
				r.When.NotEqual(value, math.Nextafter(1, 2)),
			))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable))
	})

	t.Run("string adjacent gap", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V string }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.String(&r.Config.V)
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.GreaterThan(value, "a"),
				r.When.LessThan(value, "a\x00"),
			))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable))
	})

	t.Run("string excluded interval", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V string }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.String(&r.Config.V)
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.AtLeast(value, "a"),
				r.When.AtMost(value, "a\x00"),
				r.When.NotEqual(value, "a"),
				r.When.NotEqual(value, "a\x00"),
			))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityUnreachable))
	})

	t.Run("float64 interior witness", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V float64 }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[float64]())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.GreaterThan(value, 1),
				r.When.AtMost(value, math.Nextafter(1, 2)),
			))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityReachable))
	})

	t.Run("string interior witness", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V string }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.String(&r.Config.V)
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.All(
				r.When.GreaterThan(value, "a"),
				r.When.AtMost(value, "a\x00"),
			))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t, clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityReachable))
	})
}

// Equality, membership and finite domains retain nominal and interface dynamic
// type identity. A finite canonical domain constrains resolved members without
// admitting a nonmember spelling or inferring a destination universe from an
// operand's dynamic type.
func TestTypedProofNominalAndInterfaceAuthority(t *testing.T) {
	t.Parallel()

	t.Run("interface distinct dynamic types are disjoint", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V any }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[any]())
			r.Values.Default(value, any(int(1)))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "first"}).DefaultWhen(r.When.Equal(value, any(int(1))))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "second"}).DefaultWhen(r.When.Equal(value, any(int8(1))))
		}}
		app := clitest.Compile(t, definition)
		res, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		if err != nil {
			t.Fatal(err)
		}
		if res.Selection.Command.Selected == app.Schema().Root {
			t.Fatalf("disjoint interface defaults did not select: %+v", res.Selection)
		}
	})

	t.Run("interface same dynamic type overlaps", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V any }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[any]())
			r.Values.Default(value, any(int(1)))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "first"}).DefaultWhen(r.When.Equal(value, any(int(1))))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "second"}).DefaultWhen(r.When.Equal(value, any(int(1))))
		}}
		app, err := cli.Compile(definition)
		if err == nil {
			res, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{})
			t.Fatalf("accepted equal interface overlap: selection=%+v err=%v", res.Selection, inspectErr)
		}
	})

	t.Run("named finite member overlap", func(t *testing.T) {
		t.Parallel()
		type number int8
		type cfg struct{ V number }
		domain := cli.Value.Domain(cli.Value.Assign[number](), func(b *cli.ValueDomainBuilder[number]) {
			b.Value("one", 1)
			b.Value("two", 2)
		})
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Value(&r.Config.V, domain)
			r.Values.Default(value, number(1))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "one"}).DefaultWhen(r.When.AtLeast(value, number(1)))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "one-bound"}).DefaultWhen(r.When.AtMost(value, number(1)))
		}}
		app, err := cli.Compile(definition)
		if err == nil {
			res, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{})
			t.Fatalf("accepted named finite overlap: selection=%+v err=%v", res.Selection, inspectErr)
		}
	})

	t.Run("named finite disjoint members", func(t *testing.T) {
		t.Parallel()
		type number int8
		type cfg struct{ V number }
		domain := cli.Value.Domain(cli.Value.Assign[number](), func(b *cli.ValueDomainBuilder[number]) {
			b.Value("one", 1)
			b.Value("two", 2)
		})
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Value(&r.Config.V, domain)
			r.Values.Default(value, number(1))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "one"}).DefaultWhen(r.When.Equal(value, number(1)))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "two"}).DefaultWhen(r.When.Equal(value, number(2)))
		}}
		app := clitest.Compile(t, definition)
		clitest.Schema(app).Require(t,
			clitest.RootCommand().DefaultAt(0).Reachability(cli.ReachabilityReachable),
			clitest.RootCommand().DefaultAt(1).Reachability(cli.ReachabilityReachable),
		)
	})
}

// Opaque predicates remain unknown unless ordinary Boolean structure decides
// them. Their dynamic operands never establish a destination universe.
func TestTypedProofOpaqueAuthority(t *testing.T) {
	t.Parallel()

	t.Run("opaque singleton exclusion stays unknown", func(t *testing.T) {
		t.Parallel()
		type opaque struct{}
		type cfg struct{ V opaque }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[opaque]())
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.NotEqual(value, opaque{}))
		}}
		app := clitest.Compile(t, definition)
		for _, record := range app.Schema().CommandDefaults {
			if record.Reachability == cli.ReachabilityReachable {
				t.Fatalf("invented an inhabitant of an opaque universe: %+v", record)
			}
		}
	})

	t.Run("interface operands do not bound the universe", func(t *testing.T) {
		t.Parallel()
		type cfg struct{ V any }
		definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
			value := r.Values.Destination(&r.Config.V, cli.Value.Assign[any]())
			r.Values.Default(value, any("actual"))
			r.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(r.When.NotIn(value, any(false), any(true)))
		}}
		app := clitest.Compile(t, definition)
		schema := app.Schema()
		for _, record := range schema.CommandDefaults {
			if record.Reachability == cli.ReachabilityUnreachable || record.Reachability == cli.ReachabilityInherited {
				t.Fatalf("operand dynamic type incorrectly bounded destination universe: %+v", record)
			}
		}
		res, err := app.Inspect(t.Context(), cli.InspectionRequest{})
		if err != nil || res.Selection.Command.Selected == schema.Root {
			t.Fatalf("actual resolved witness was rejected: selection=%+v err=%v", res.Selection, err)
		}
	})
}

// An opaque leaf keeps its place in ordinary Boolean structure: false AND
// opaque is impossible, true OR opaque is possible, and the undecided
// combinations remain unknown.
func TestTypedProofMixedOpaqueLeaves(t *testing.T) {
	t.Parallel()

	for _, mode := range []string{"false-and-opaque", "true-or-opaque", "true-and-opaque", "false-or-opaque"} {
		t.Run(mode, func(t *testing.T) {
			t.Parallel()
			type cfg struct{ V string }
			definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
				value := r.Values.String(&r.Config.V)
				impossible := r.When.All(r.When.Equal(value, "a"), r.When.Equal(value, "b"))
				possible := r.When.Any(r.When.Resolved(value), r.When.Not(r.When.Resolved(value)))
				opaque := r.Rule.CommandSelected()
				switch mode {
				case "false-and-opaque":
					r.Rule.When(r.Rule.All(impossible, opaque)).Require(value)
				case "true-or-opaque":
					r.Rule.When(r.Rule.Any(possible, opaque)).Require(value)
				case "true-and-opaque":
					r.Rule.When(r.Rule.All(possible, opaque)).Require(value)
				case "false-or-opaque":
					r.Rule.When(r.Rule.Any(impossible, opaque)).Require(value)
				}
			}}
			app := clitest.Compile(t, definition)
			schema := app.Schema()
			rules := schema.Commands[schema.Root].Rules
			if len(rules) != 1 {
				t.Fatalf("rules=%+v", rules)
			}
			want := cli.ReachabilityUnknown
			switch mode {
			case "false-and-opaque":
				want = cli.ReachabilityUnreachable
			case "true-or-opaque":
				want = cli.ReachabilityReachable
			}
			if rules[0].Reachability != want {
				t.Errorf("rule reachability=%v want %v", rules[0].Reachability, want)
			}
		})
	}
}

// A default relationship is proved at its parent selection point. Ancestor
// profile activation is a stable fact; an ordinary availability gate is only
// stable when no later producer can change what it observed.
func TestTypedProofPhaseContext(t *testing.T) {
	t.Parallel()

	t.Run("profile correlation", func(t *testing.T) {
		t.Parallel()
		for _, mode := range []string{"correlated-impossible", "correlated-possible", "independent-impossible", "inherited-impossible"} {
			t.Run(mode, func(t *testing.T) {
				t.Parallel()
				type cfg struct{ Mode string }
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
					b.Value("a", "a")
					b.Value("b", "b")
				})
				definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
					value := r.Values.Value(&r.Config.Mode, domain)
					r.Values.Default(value, "a")
					r.Profiles.Switch(value, func(cases *cli.GrammarProfileCases[cfg, string]) {
						cases.Case("a", func(active *cli.CommandBuilder[cfg]) {
							if mode == "inherited-impossible" {
								return
							}
							switch mode {
							case "correlated-impossible":
								active.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(active.When.Equal(value, "b"))
							case "correlated-possible":
								active.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(active.When.Equal(value, "a"))
							case "independent-impossible":
								active.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(active.When.All(
									active.When.Equal(value, "a"),
									active.When.Equal(value, "b"),
								))
							}
						})
						cases.Case("b", func(*cli.CommandBuilder[cfg]) {})
						if mode == "inherited-impossible" {
							cases.Default(func(active *cli.CommandBuilder[cfg]) {
								active.Subcommands.Command(cli.Command[struct{}]{Name: "child"}).DefaultWhen(active.When.Resolved(value))
							})
						}
					})
				}}
				app := clitest.Compile(t, definition)
				schema := app.Schema()
				if len(schema.CommandDefaults) != 1 {
					t.Fatalf("expected one default: %+v", schema.CommandDefaults)
				}
				want := cli.ReachabilityUnreachable
				if mode == "correlated-possible" {
					want = cli.ReachabilityReachable
				}
				if mode == "inherited-impossible" {
					want = cli.ReachabilityInherited
				}
				for _, record := range schema.CommandDefaults {
					if record.Reachability != want {
						t.Errorf("reachability=%v want %v", record.Reachability, want)
					}
				}
				res, err := app.Inspect(t.Context(), cli.InspectionRequest{})
				if err != nil {
					t.Fatal(err)
				}
				if selected := res.Selection.Command.Selected != schema.Root; selected != (mode == "correlated-possible") {
					t.Errorf("unexpected selection: %+v", res.Selection)
				}
			})
		}
	})

	t.Run("ancestor profile and parent gate", func(t *testing.T) {
		t.Parallel()
		for _, mode := range []string{"ancestor-profile-disjoint", "ancestor-profile-overlap", "parent-gate-disjoint", "parent-gate-overlap", "child-gate-after-selection"} {
			t.Run(mode, func(t *testing.T) {
				t.Parallel()
				type cfg struct{ Mode string }
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
					b.Value("a", "a")
					b.Value("b", "b")
				})
				definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
					value := r.Values.Value(&r.Config.Mode, domain)
					r.Values.Default(value, "a")
					parent := cli.Command[cfg]{Name: "parent", Declare: func(c *cli.CommandBuilder[cfg]) {
						if mode == "ancestor-profile-disjoint" || mode == "parent-gate-disjoint" {
							c.Subcommands.Command(cli.Command[struct{}]{Name: "first"}).DefaultWhen(c.When.Equal(value, "b"))
						} else {
							c.Subcommands.Command(cli.Command[struct{}]{Name: "first"}).DefaultWhen(c.When.Equal(value, "a"))
						}
						c.Subcommands.Command(cli.Command[struct{}]{Name: "second"}).Default()
					}}
					switch mode {
					case "ancestor-profile-disjoint", "ancestor-profile-overlap":
						r.Profiles.Switch(value, func(cases *cli.GrammarProfileCases[cfg, string]) {
							cases.Case("a", func(active *cli.CommandBuilder[cfg]) { active.Subcommands.Command(parent) })
							cases.Case("b", func(*cli.CommandBuilder[cfg]) {})
						})
					case "parent-gate-disjoint", "parent-gate-overlap":
						r.Subcommands.Command(parent).AvailableWhen(r.When.Equal(value, "a"))
					case "child-gate-after-selection":
						r.Subcommands.Command(cli.Command[struct{}]{Name: "first"}).DefaultWhen(r.When.Equal(value, "a")).AvailableWhen(r.When.Equal(value, "b"))
						r.Subcommands.Command(cli.Command[struct{}]{Name: "second"}).Default()
					}
				}}
				app, err := cli.Compile(definition)
				wantReject := mode == "ancestor-profile-overlap" || mode == "parent-gate-overlap" || mode == "child-gate-after-selection"
				if (err != nil) != wantReject {
					t.Fatalf("Compile err=%v want rejection=%v", err, wantReject)
				}
				if wantReject {
					return
				}
				for _, record := range app.Schema().CommandDefaults {
					if record.Condition != nil && record.Reachability != cli.ReachabilityUnreachable {
						t.Fatalf("conditional relationship must be unreachable: %+v", record)
					}
					if record.Condition == nil && record.Reachability != cli.ReachabilityReachable {
						t.Fatalf("unconditional relationship must be reachable: %+v", record)
					}
				}
				if _, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"parent"}}); inspectErr != nil {
					t.Fatal(inspectErr)
				}
			})
		}
	})

	t.Run("later ordinary producer is not a timeless antecedent", func(t *testing.T) {
		t.Parallel()
		for _, mode := range []string{"ordinary", "stable-profile", "ordinary-overlap"} {
			t.Run(mode, func(t *testing.T) {
				t.Parallel()
				type cfg struct{ Mode string }
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
					b.Value("a", "a")
					b.Value("b", "b")
				})
				definition := cli.Definition[cfg]{Name: "tool", Declare: func(r *cli.CommandBuilder[cfg]) {
					value := r.Values.Value(&r.Config.Mode, domain)
					r.Values.Default(value, "a")
					parent := cli.Command[struct{}]{Name: "parent", Run: func(ctx context.Context, _ *struct{}) error { return nil }, Declare: func(c *cli.CommandBuilder[struct{}]) {
						c.Subcommands.Command(cli.Command[struct{}]{Name: "first", Run: func(ctx context.Context, _ *struct{}) error { return nil }}).DefaultWhen(c.When.Equal(value, "b"))
						if mode == "ordinary-overlap" {
							c.Subcommands.Command(cli.Command[struct{}]{Name: "second"}).Default()
						}
					}}
					if mode == "stable-profile" {
						r.Profiles.Switch(value, func(cases *cli.GrammarProfileCases[cfg, string]) {
							cases.Case("a", func(active *cli.CommandBuilder[cfg]) { active.Subcommands.Command(parent) })
							cases.Case("b", func(*cli.CommandBuilder[cfg]) {})
						})
					} else {
						r.Flags.ValueFor(value).Placement(cli.FlagPlacementSubtree).Long("mode")
						r.Subcommands.Command(parent).AvailableWhen(r.When.Equal(value, "a"))
					}
				}}
				app, err := cli.Compile(definition)
				if mode == "ordinary-overlap" {
					if err == nil {
						t.Fatal("must reject overlap: a later subtree flag can establish b")
					}
					return
				}
				if err != nil {
					t.Fatal(err)
				}
				args := []string{"parent"}
				want := "parent"
				if mode == "ordinary" {
					args = append(args, "--mode", "b")
					want = "first"
				}
				inspected, inspectErr := app.Inspect(t.Context(), cli.InspectionRequest{Args: args})
				got := inspected.Commands[inspected.Selection.Command.Selected].Name
				if inspectErr != nil || inspected.Status != cli.InspectionStatusReady || got != want {
					t.Fatalf("want %q, got %q status=%v err=%v diagnostics=%+v", want, got, inspected.Status, inspectErr, inspected.Diagnostics)
				}
			})
		}
	})
}
