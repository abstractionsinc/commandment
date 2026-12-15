package conformance

import (
	"math/rand/v2"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type finiteAssignment struct {
	x int
	y int
	z int
	o int
}

// The finite coordinates enumerate all int8 values, both booleans, the
// three declared strings, and the three declared ordered domain members.
// Coordinate -1 means absent (x uses -129, outside the int8 universe).
func finiteAssignments() []finiteAssignment {
	states := make([]finiteAssignment, 0, 257*3*4*4)
	for x := -129; x <= 127; x++ {
		for y := -1; y <= 1; y++ {
			for z := -1; z <= 2; z++ {
				for o := -1; o <= 2; o++ {
					state := finiteAssignment{
						x: x,
						y: y,
						z: z,
						o: o,
					}
					states = append(states, state)
				}
			}
		}
	}
	return states
}

type finiteTruth uint8

const (
	finiteFalse finiteTruth = iota
	finiteTrue
	finiteUnknown
)

func finiteTest(value bool) finiteTruth {
	if value {
		return finiteTrue
	}
	return finiteFalse
}

type finitePredicate struct {
	authored cli.RuleCondition
	evaluate func(finiteAssignment) finiteTruth
}

func (p finitePredicate) reachability(states []finiteAssignment) cli.Reachability {
	result := cli.ReachabilityUnreachable
	for _, state := range states {
		switch p.evaluate(state) {
		case finiteTrue:
			return cli.ReachabilityReachable
		case finiteUnknown:
			result = cli.ReachabilityUnknown
		}
	}
	return result
}

// Each case constructs its actual authored expression through the public
// builders. Expected reachability comes from enumerating concrete finite
// assignments, not from a second call to the implementation's proof search.
func TestFiniteRuleActivationReachability(t *testing.T) {
	t.Parallel()
	type config struct {
		X int8
		Y bool
		Z string
		O int8
	}
	states := finiteAssignments()
	rng := rand.New(rand.NewPCG(1207, 1))
	stringsByIndex := []string{"a", "b", "a\x00"}
	ordered := []int{-1, 0, 1}
	for i := range 2000 {
		var expected cli.Reachability
		definition := cli.Definition[config]{
			Name: "tool",
			Declare: func(r *cli.CommandBuilder[config]) {
				x := r.Values.Destination(&r.Config.X, cli.Value.Assign[int8]())
				y := r.Values.Bool(&r.Config.Y)
				stringDomain := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) {
					d.Value("a", "a")
					d.Value("b", "b")
					d.Value("a-nul", "a\x00")
				})
				z := r.Values.Value(&r.Config.Z, stringDomain)
				orderedDomain := cli.Value.Domain(cli.Value.Assign[int8](), func(d *cli.ValueDomainBuilder[int8]) {
					d.Value("negative", -1)
					d.Value("zero", 0)
					d.Value("positive", 1)
				})
				o := r.Values.Value(&r.Config.O, orderedDomain)
				resolved := r.When.Resolved(x)
				absent := r.When.Not(resolved)
				atoms := []finitePredicate{
					{
						authored: r.When.Any(resolved, absent),
						evaluate: func(finiteAssignment) finiteTruth { return finiteTrue },
					},
					{
						authored: r.When.All(resolved, absent),
						evaluate: func(finiteAssignment) finiteTruth { return finiteFalse },
					},
					{
						authored: r.Rule.CommandSelected(),
						evaluate: func(finiteAssignment) finiteTruth { return finiteUnknown },
					},
					{
						authored: resolved,
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.x != -129) },
					},
					{
						authored: absent,
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.x == -129) },
					},
					{
						authored: r.When.Resolved(y),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.y >= 0) },
					},
					{
						authored: r.When.Not(r.When.Resolved(z)),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.z < 0) },
					},
					{
						authored: r.When.Equal(x, int8(0)),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.x == 0) },
					},
					{
						authored: r.When.NotEqual(x, int8(1)),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.x != -129 && s.x != 1) },
					},
					{
						authored: r.When.AtLeast(x, int8(-1)),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.x >= -1) },
					},
					{
						authored: r.When.LessThan(x, int8(2)),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.x != -129 && s.x < 2) },
					},
					{
						authored: r.When.In(x, int8(0), int8(2)),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.x == 0 || s.x == 2) },
					},
					{
						authored: r.When.NotIn(x, int8(1)),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.x != -129 && s.x != 1) },
					},
					{
						authored: r.When.Equal(y, false),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.y == 0) },
					},
					{
						authored: r.When.Equal(y, true),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.y == 1) },
					},
					{
						authored: r.When.NotIn(y, false, true),
						evaluate: func(finiteAssignment) finiteTruth { return finiteFalse },
					},
					{
						authored: r.When.Equal(z, "a"),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.z == 0) },
					},
					{
						authored: r.When.NotEqual(z, "b"),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.z >= 0 && s.z != 1) },
					},
					{
						authored: r.When.In(z, "a", "b"),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.z == 0 || s.z == 1) },
					},
					{
						authored: r.When.Matches(z, "^a+$"),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.z >= 0 && stringsByIndex[s.z] == "a") },
					},
					{
						authored: r.When.Matches(z, "^b$"),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.z >= 0 && stringsByIndex[s.z] == "b") },
					},
					{
						authored: r.When.AtLeast(o, int8(0)),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.o >= 0 && ordered[s.o] >= 0) },
					},
					{
						authored: r.When.AtMost(o, int8(1)),
						evaluate: func(s finiteAssignment) finiteTruth { return finiteTest(s.o >= 0 && ordered[s.o] <= 1) },
					},
				}
				var build func(int) finitePredicate
				build = func(depth int) finitePredicate {
					if depth == 0 || rng.IntN(4) == 0 {
						return atoms[rng.IntN(len(atoms))]
					}
					switch rng.IntN(3) {
					case 0:
						child := build(depth - 1)
						negate := func(s finiteAssignment) finiteTruth {
							switch child.evaluate(s) {
							case finiteTrue:
								return finiteFalse
							case finiteFalse:
								return finiteTrue
							default:
								return finiteUnknown
							}
						}
						authored := r.Rule.Not(child.authored)
						predicate := finitePredicate{
							authored: authored,
							evaluate: negate,
						}
						return predicate
					case 1:
						a, b, c := build(depth-1), build(depth-1), build(depth-1)
						conjunction := func(s finiteAssignment) finiteTruth {
							values := [3]finiteTruth{a.evaluate(s), b.evaluate(s), c.evaluate(s)}
							result := finiteTrue
							for _, value := range values {
								if value == finiteFalse {
									return finiteFalse
								}
								if value == finiteUnknown {
									result = finiteUnknown
								}
							}
							return result
						}
						authored := r.Rule.All(a.authored, b.authored, c.authored)
						predicate := finitePredicate{
							authored: authored,
							evaluate: conjunction,
						}
						return predicate
					default:
						a, b := build(depth-1), build(depth-1)
						disjunction := func(s finiteAssignment) finiteTruth {
							left, right := a.evaluate(s), b.evaluate(s)
							if left == finiteTrue || right == finiteTrue {
								return finiteTrue
							}
							if left == finiteUnknown || right == finiteUnknown {
								return finiteUnknown
							}
							return finiteFalse
						}
						authored := r.Rule.Any(a.authored, b.authored)
						predicate := finitePredicate{
							authored: authored,
							evaluate: disjunction,
						}
						return predicate
					}
				}
				predicate := build(4)
				expected = predicate.reachability(states)
				r.Rule.When(predicate.authored).Require(x)
			},
		}
		app, err := cli.Compile(definition)
		if err != nil {
			t.Fatalf("case %d: %v", i, err)
		}
		schema := app.Schema()
		rules := schema.Commands[schema.Root].Rules
		if len(rules) != 1 {
			t.Fatalf("case %d: rules = %+v, want one rule", i, rules)
		}
		clitest.Schema(app).Require(t, clitest.RootCommand().RuleAt(0).Reachability(expected))
	}
}
