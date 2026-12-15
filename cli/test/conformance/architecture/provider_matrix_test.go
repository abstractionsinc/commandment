package conformance

import (
	"context"
	"fmt"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Two independent lower-tier canonical suppliers and two upper-tier dependents.
// Evaluate the two-tier specification without the product's rejection graph.
func TestProviderTieredAcceptedSetOracle(t *testing.T) {
	t.Parallel()
	type C = struct{}
	type lowCase struct {
		name    string
		collide bool
		dead    int
		missing bool
	}
	lowCases := []lowCase{{"disjoint", false, -1, false}, {"peer", true, -1, false}, {"static0", false, 0, false}, {"static1", false, 1, false}, {"missing0", false, 0, true}, {"missing1", false, 1, true}, {"static-breaks-peer", true, 0, false}, {"missing-breaks-peer", true, 1, true}}
	cases := 0
	for _, low := range lowCases {
		for dep2 := range 5 {
			for dep3 := range 5 {
				for _, highConflict := range []bool{false, true} {
					for _, reverse := range []bool{false, true} {
						label := fmt.Sprintf("%s/%d/%d/%t/%t", low.name, dep2, dep3, highConflict, reverse)
						want := [4]bool{true, true, true, true}
						if low.dead >= 0 {
							want[low.dead] = false
						}
						if low.collide && want[0] && want[1] {
							want[0], want[1] = false, false
						}
						want[2] = dependencyAccepted(dep2, want[0], want[1])
						want[3] = dependencyAccepted(dep3, want[0], want[1])
						if highConflict && want[2] && want[3] {
							want[2], want[3] = false, false
						}
						var calls [4]atomic.Int32
						expectedNames := [4][]string{}
						for i := range expectedNames {
							expectedNames[i] = []string{fmt.Sprintf("p%d", i)}
							if i < 2 && low.collide {
								expectedNames[i] = append(expectedNames[i], "low-clash")
							}
							if i >= 2 && highConflict {
								expectedNames[i] = append(expectedNames[i], "high-clash")
							}
							if i == low.dead && !low.missing {
								expectedNames[i] = append(expectedNames[i], "fixed")
							}
							if i >= 2 {
								dep := dep2
								if i == 3 {
									dep = dep3
								}
								if dep == 1 || dep == 3 {
									expectedNames[i] = append(expectedNames[i], fmt.Sprintf("link%d-0", i))
								}
								if dep == 2 || dep == 3 {
									expectedNames[i] = append(expectedNames[i], fmt.Sprintf("link%d-1", i))
								}
							}
						}
						order := []int{0, 1, 2, 3}
						if reverse {
							slices.Reverse(order)
						}
						definition := cli.Definition[C]{Name: "oracle", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[C]) {
							b.Subcommands.Command(cli.Command[C]{Name: "fixed"})
							for _, i := range order {
								b.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[C]) error {
									calls[i].Add(1)
									for _, name := range expectedNames[i] {
										if len(name) >= 4 && name[:4] == "link" {
											target := "p" + name[len(name)-1:]
											batch.Alias(cli.CommandPath{target}, cli.CommandAlias{Name: name})
											continue
										}
										batch.Command(cli.Command[C]{Name: name})
									}
									if (i == low.dead && low.missing) || (i == 2 && dep2 == 4) || (i == 3 && dep3 == 4) {
										batch.Alias(cli.CommandPath{"absent"}, cli.CommandAlias{Name: fmt.Sprintf("bad%d", i)})
									}
									return nil
								})
							}
						}}
						app, err := cli.Compile(definition)
						if err != nil {
							t.Fatalf("%s Compile: %v", label, err)
						}
						in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"p0"}})
						ps := make([]cli.CommandProviderInspection, 0, len(in.CommandProviders))
						for _, p := range in.CommandProviders {
							ps = append(ps, p)
						}
						slices.SortFunc(ps, func(a, b cli.CommandProviderInspection) int { return a.DeclarationIndex - b.DeclarationIndex })
						if len(ps) != 4 {
							t.Fatalf("%s provider count=%d err=%v", label, len(ps), err)
						}
						for j, p := range ps {
							i := order[j]
							got := p.Outcome == cli.CommandProviderOutcomeAccepted
							if got != want[i] || calls[i].Load() != 1 {
								t.Fatalf("%s provider=%d got=%+v want=%t calls=%d err=%v", label, i, p, want[i], calls[i].Load(), err)
							}
							if !got {
								if len(p.CommandEntries) != 0 {
									t.Fatalf("%s rejected entries %v", label, p.CommandEntries)
								}
								continue
							}
							names := []string{}
							for _, id := range p.CommandEntries {
								e, ok := in.CommandEntries[id]
								if !ok || e.Provider != p.ID || e.ID != id {
									t.Fatalf("%s invalid entry %v", label, e)
								}
								names = append(names, e.Name)
								for _, target := range e.TargetPath {
									if _, ok := in.Commands[target]; !ok {
										t.Fatalf("%s missing target %v", label, target)
									}
								}
							}
							if !slices.Equal(names, expectedNames[i]) {
								t.Fatalf("%s provider=%d names=%v want=%v", label, i, names, expectedNames[i])
							}
						}
						for _, e := range in.CommandEntries {
							if e.Provider == 0 {
								continue
							}
							found := false
							for j, p := range ps {
								if p.ID == e.Provider {
									found = want[order[j]] && slices.Contains(p.CommandEntries, e.ID)
								}
							}
							if !found {
								t.Fatalf("%s leaked entry=%+v", label, e)
							}
						}
						cases++
					}
				}
			}
		}
	}
	t.Logf("checked %d exact accepted sets", cases)
}

// dependencyAccepted is the two-tier oracle for one upper-tier dependent.
func dependencyAccepted(dep int, first, second bool) bool {
	switch dep {
	case 1:
		return first
	case 2:
		return second
	case 3:
		return first && second
	case 4:
		return false
	default:
		return true
	}
}
