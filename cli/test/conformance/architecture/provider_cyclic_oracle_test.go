package conformance

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

const allFour = 15

type graphFixture struct {
	deps                                      [4]int
	roots, ambiguity, aliases, missing, fixed int
	disjoint                                  bool
}
type graphFact struct {
	victims              int
	removable            int
	ambiguous, canonical bool
}

func bit(i int) int { return 1 << i }
func (f graphFixture) reach(seed, alive, exclude int) int {
	seed &= alive &^ exclude
	for {
		next := seed
		for i := range 4 {
			if seed&bit(i) != 0 {
				next |= f.deps[i] & alive &^ exclude
			}
		}
		if next == seed {
			return seed
		}
		seed = next
	}
}

// Independent bitset relation, Floyd closure of fact dependencies, no SCC algorithm.
// Concrete language subset: exact root names; one possible alternate root per batch;
// lifecycle-disjoint alternatives remain exact authored targets.
func (f graphFixture) expected() int {
	alive := allFour
	for alive != 0 {
		removed := 0
		for i := range 4 {
			if alive&bit(i) != 0 && (f.deps[i]&^alive != 0 || f.missing&bit(i) != 0 || (f.ambiguity&bit(i) != 0 && f.roots&alive == 0)) {
				removed |= bit(i)
			}
		}
		if removed != 0 {
			alive &^= removed
			continue
		}
		if fixed := alive & f.fixed; fixed != 0 {
			alive &^= fixed
			continue
		}
		roots := f.roots & alive
		var facts []graphFact
		for i := range 4 {
			if alive&bit(i) == 0 {
				continue
			}
			for j := i + 1; j < 4; j++ {
				if alive&bit(j) == 0 {
					continue
				}
				pair := bit(i) | bit(j)
				canonical := !f.disjoint && roots&pair == pair
				if canonical || f.aliases&pair == pair {
					facts = append(facts, graphFact{victims: pair, canonical: canonical})
				}
			}
		}
		deps := f
		for i := range 4 {
			if alive&bit(i) == 0 || f.ambiguity&bit(i) == 0 {
				continue
			}
			if roots&(roots-1) == 0 {
				deps.deps[i] |= roots
				continue
			}
			facts = append(facts, graphFact{victims: bit(i), removable: roots &^ bit(i), ambiguous: true})
		}
		if len(facts) == 0 {
			return alive
		}
		n := len(facts)
		r := make([][]bool, n)
		ready := 0
		for i, v := range facts {
			r[i] = make([]bool, n)
			var external int
			if v.ambiguous {
				external = deps.reach(v.removable, alive, v.victims)
			} else {
				external = deps.reach(v.victims, alive, 0) &^ v.victims
			}
			for j, w := range facts {
				if i == j {
					continue
				}
				needs := external&w.victims != 0
				if !v.ambiguous && w.ambiguous && v.victims&w.victims != 0 {
					other := v.victims &^ w.victims
					needs = needs || !v.canonical || w.removable&other == 0
				}
				r[i][j] = needs
			}
			none := true
			for _, needed := range r[i] {
				none = none && !needed
			}
			if none {
				ready |= v.victims
			}
		}
		if ready != 0 {
			alive &^= ready
			continue
		}
		// Reachability (not SCC implementation): every reachable fact must reach back.
		for i := range n {
			r[i][i] = true
		}
		for k := range n {
			for i := range n {
				for j := range n {
					r[i][j] = r[i][j] || r[i][k] && r[k][j]
				}
			}
		}
		for i, v := range facts {
			closed := true
			for j := range n {
				if r[i][j] && !r[j][i] {
					closed = false
				}
			}
			if closed {
				removed |= v.victims
			}
		}
		if removed == 0 {
			panic("finite fact relation must have a closed class")
		}
		alive &^= removed
	}
	return alive
}

func cyclicApp(tb testing.TB, f graphFixture, order, calls []int) cli.Application {
	tb.Helper()
	definition := cli.Definition[struct{}]{Name: "cycles", Release: cli.Release.Ordered("2", "1", "2", "3", "4", "5"), Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[struct{}]) {
		b.Subcommands.Command(cli.Command[struct{}]{Name: "fixed"})
		for _, i := range order {
			b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[struct{}]) error {
				calls[i]++
				batch.Command(cli.Command[struct{}]{Name: fmt.Sprintf("p%d", i)})
				if f.roots&bit(i) != 0 {
					c := cli.Command[struct{}]{Name: "x"}
					if f.disjoint {
						c.Release = cli.ReleaseLifecycle{IntroducedIn: strconv.Itoa(i + 1), RemovedIn: strconv.Itoa(i + 2)}
					}
					batch.Command(c)
				}
				if f.fixed&bit(i) != 0 {
					batch.Command(cli.Command[struct{}]{Name: "fixed"})
				}
				for j := range 4 {
					if f.deps[i]&bit(j) != 0 {
						batch.Alias(cli.CommandPath{fmt.Sprintf("p%d", j)}, cli.CommandAlias{Name: fmt.Sprintf("link%d-%d", i, j)})
					}
				}
				if f.ambiguity&bit(i) != 0 {
					batch.Alias(cli.CommandPath{"x"}, cli.CommandAlias{Name: fmt.Sprintf("choose%d", i)})
				}
				if f.aliases&bit(i) != 0 {
					batch.Alias(cli.CommandPath{"fixed"}, cli.CommandAlias{Name: "clash"})
				}
				if f.missing&bit(i) != 0 {
					batch.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: fmt.Sprintf("bad%d", i)})
				}
				return nil
			})
		}
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		tb.Fatal(err)
	}
	return app
}

func TestMixedCyclicAcceptedSet(t *testing.T) {
	t.Parallel()
	variants := []graphFixture{{roots: 3, ambiguity: 12, aliases: 12}, {roots: 7, ambiguity: 11, aliases: 12}, {roots: 3, ambiguity: 12, aliases: 6, missing: 1}, {roots: 7, ambiguity: 9, aliases: 10, fixed: 2}, {roots: 3, ambiguity: 12, aliases: 6, disjoint: true}, {roots: 7, ambiguity: 11, aliases: 10, disjoint: true, missing: 2}, {roots: 0, aliases: 15}, {roots: 15, ambiguity: 15, disjoint: true}}
	cases := 0
	// All directed 4-vertex non-self graphs, distributed over mixed conflict forms.
	for mask := range 4096 {
		f := variants[mask%len(variants)]
		k := 0
		for i := range 4 {
			for j := range 4 {
				if i == j {
					continue
				}
				if mask&bit(k) != 0 {
					f.deps[i] |= bit(j)
				}
				k++
			}
		}
		want := f.expected()
		order := []int{0, 1, 2, 3}
		if mask&16 != 0 {
			slices.Reverse(order)
		}
		calls := make([]int, 4)
		app := cyclicApp(t, f, order, calls)
		in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"p0"}})
		ps := make([]cli.CommandProviderInspection, 0, 4)
		for _, p := range in.CommandProviders {
			ps = append(ps, p)
		}
		slices.SortFunc(ps, func(a, b cli.CommandProviderInspection) int { return a.DeclarationIndex - b.DeclarationIndex })
		if len(ps) != 4 {
			t.Fatalf("mask=%d count=%d err=%v", mask, len(ps), err)
		}
		got := 0
		for j, p := range ps {
			i := order[j]
			if calls[i] != 1 {
				t.Fatalf("mask=%d callback %d=%d", mask, i, calls[i])
			}
			if acceptedCyclicProvider(t, mask, in, p, f, i) {
				got |= bit(i)
			}
		}
		if got != want {
			t.Fatalf("mask=%d fixture=%+v got=%04b want=%04b err=%v", mask, f, got, want, err)
		}
		cases++
	}
	t.Logf("mixed directed topology cases=%d", cases)
}

func BenchmarkProviderCascade(b *testing.B) {
	for _, n := range []int{4, 8, 16, 32} {
		for _, reject := range []bool{false, true} {
			b.Run(fmt.Sprintf("n%d/reject%t", n, reject), func(b *testing.B) {
				definition := cli.Definition[struct{}]{Name: "cascade", Help: cli.HelpConfig{Disabled: true}, Declare: func(root *cli.CommandBuilder[struct{}]) {
					for i := range n {
						root.Subcommands.CommandsFrom(func(_ context.Context, p *cli.CommandBatch[struct{}]) error {
							p.Command(cli.Command[struct{}]{Name: fmt.Sprintf("p%d", i)})
							if i > 0 {
								p.Alias(cli.CommandPath{fmt.Sprintf("p%d", i-1)}, cli.CommandAlias{Name: fmt.Sprintf("link%d", i)})
							} else if reject {
								p.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: "bad"})
							}
							return nil
						})
					}
					root.Subcommands.CommandsFrom(func(_ context.Context, p *cli.CommandBatch[struct{}]) error {
						p.Command(cli.Command[struct{}]{Name: "safe"})
						return nil
					})
				}}
				app, err := cli.Compile(definition)
				if err != nil {
					b.Fatal(err)
				}
				b.ReportAllocs()
				b.ResetTimer()
				for range b.N {
					in, err := app.Inspect(b.Context(), cli.InspectionRequest{Args: []string{"safe"}})
					if (err != nil) != reject {
						b.Fatalf("unexpected error %v", err)
					}
					accepted := 0
					for _, p := range in.CommandProviders {
						if p.Outcome == cli.CommandProviderOutcomeAccepted {
							accepted++
						}
					}
					want := n + 1
					if reject {
						want = 1
					}
					if accepted != want {
						b.Fatalf("accepted=%d want=%d", accepted, want)
					}
				}
			})
		}
	}
}

// A deleted canonical supplier changes the complete-token ownership relation.
// Merely filtering previously detected conflict edges is unsound.
func TestProviderDeletionCreatesUniquePrefixConflict(t *testing.T) {
	t.Parallel()
	for _, bad := range []bool{false, true} {
		t.Run(strconv.FormatBool(bad), func(t *testing.T) {
			t.Parallel()
			type C struct{ Flag bool }
			calls := [3]int{}
			definition := cli.Definition[C]{Name: "prefix", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[C]) {
				b.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
				b.Flags.Bool(&b.Config.Flag).Literal("a").FixedValue(true)
				b.Subcommands.CommandsFrom(func(_ context.Context, p *cli.CommandBatch[C]) error {
					calls[0]++
					p.Command(cli.Command[struct{}]{Name: "apple"})
					if bad {
						p.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: "bad"})
					}
					return nil
				})
				b.Subcommands.CommandsFrom(func(_ context.Context, p *cli.CommandBatch[C]) error {
					calls[1]++
					p.Command(cli.Command[struct{}]{Name: "apricot"})
					return nil
				})
				b.Subcommands.CommandsFrom(func(_ context.Context, p *cli.CommandBatch[C]) error {
					calls[2]++
					p.Command(cli.Command[struct{}]{Name: "safe"})
					return nil
				})
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"safe"}})
			if (err != nil) != bad {
				t.Fatalf("bad=%t err=%v", bad, err)
			}
			ps := make([]cli.CommandProviderInspection, 0, 3)
			for _, p := range in.CommandProviders {
				ps = append(ps, p)
			}
			slices.SortFunc(ps, func(a, b cli.CommandProviderInspection) int { return a.DeclarationIndex - b.DeclarationIndex })
			if len(ps) != 3 || calls != [3]int{1, 1, 1} {
				t.Fatalf("providers=%v calls=%v", ps, calls)
			}
			for i, p := range ps {
				want := !bad || i == 2
				if (p.Outcome == cli.CommandProviderOutcomeAccepted) != want || !want && len(p.CommandEntries) != 0 {
					t.Fatalf("provider %d outcome=%+v want=%t", i, p, want)
				}
			}
		})
	}
}

func acceptedCyclicProvider(t *testing.T, mask int, in cli.Inspection, p cli.CommandProviderInspection, f graphFixture, i int) bool {
	t.Helper()
	if p.Outcome != cli.CommandProviderOutcomeAccepted {
		if len(p.CommandEntries) != 0 {
			t.Fatalf("mask=%d leaked rejected entries", mask)
		}
		return false
	}
	names := []string{}
	for _, id := range p.CommandEntries {
		e, ok := in.CommandEntries[id]
		if !ok || e.Provider != p.ID {
			t.Fatalf("mask=%d dangling provider entry", mask)
		}
		names = append(names, e.Name)
		for _, target := range e.TargetPath {
			if _, ok := in.Commands[target]; !ok {
				t.Fatalf("mask=%d dangling target", mask)
			}
		}
	}
	if !slices.Equal(names, cyclicExpectedNames(f, i)) {
		t.Fatalf("mask=%d names=%v want=%v", mask, names, cyclicExpectedNames(f, i))
	}
	return true
}

func cyclicExpectedNames(f graphFixture, i int) []string {
	expected := []string{fmt.Sprintf("p%d", i)}
	if f.roots&bit(i) != 0 {
		expected = append(expected, "x")
	}
	for k := range 4 {
		if f.deps[i]&bit(k) != 0 {
			expected = append(expected, fmt.Sprintf("link%d-%d", i, k))
		}
	}
	if f.ambiguity&bit(i) != 0 {
		expected = append(expected, fmt.Sprintf("choose%d", i))
	}
	if f.aliases&bit(i) != 0 {
		expected = append(expected, "clash")
	}
	return expected
}
