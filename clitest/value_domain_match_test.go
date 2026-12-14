package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A candidate must retain the match identity established by the value domain.
// The names intentionally differ from the application-owned typed values.
func TestCandidateDomainEntryIdentity(t *testing.T) {
	t.Parallel()
	for _, dynamic := range []bool{false, true} {
		name := "static"
		if dynamic {
			name = "dynamic"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			type configuration struct {
				Scalar   string
				Sequence []string
				Keyed    map[string]string
			}
			var calls int
			declareDomain := func(b *cli.ValueDomainBuilder[string]) {
				b.Value("one", "typed-one")
				b.Value("two", "typed-two")
			}
			run := func(context.Context, *configuration) error { return nil }
			definition := cli.Definition[configuration]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				ShellCompletion: cli.ShellCompletion{
					Disabled: true,
				},
				Run: run,
				Declare: func(root *cli.CommandBuilder[configuration]) {
					var domain cli.ValueDomain[string]
					if dynamic {
						domain = root.Values.Domain(func(_ context.Context, _ *configuration, _ cli.Dependencies, b *cli.ValueDomainBuilder[string]) error {
							calls++
							declareDomain(b)
							return nil
						})
					} else {
						domain = cli.Value.Domain(cli.Value.Assign[string](), declareDomain)
					}
					root.Flags.ValueFor(root.Values.Value(&root.Config.Scalar, domain)).Long("scalar")
					root.Flags.Sequence(root.Values.Sequence(&root.Config.Sequence, domain)).Long("seq")
					root.Flags.Keyed(root.Values.Keyed(&root.Config.Keyed, cli.Value.Keyed(domain, domain))).Long("map")
				},
			}
			app := clitest.Compile(t, definition)
			request := cli.InspectionRequest{
				Args: []string{"--scalar", "one", "--seq", "two", "--map", "one=two"},
			}
			ctx := t.Context()
			proof := clitest.Inspect(ctx, app, request)
			inspection, err := proof.Inspection()
			if err != nil {
				t.Fatal("invalid domain fixture: status (check 1): err is non-nil, want nil")
			}
			if inspection.Status != cli.InspectionStatusReady {
				t.Fatalf("invalid domain fixture: status (check 2): inspection.Status = %v, want %v", inspection.Status, cli.InspectionStatusReady)
			}
			if inspection.Truncated {
				t.Fatal("invalid domain fixture: status (check 3): inspection.Truncated = true, want false")
			}

			if (dynamic && calls != 1) || (!dynamic && calls != 0) {
				t.Fatalf("domain demand count = %d", calls)
			}
			schema := app.Schema()
			root := clitest.RootCommand()
			var one, two cli.ValueDomainEntryID
			for id, entry := range inspection.ValueDomainEntries {
				switch entry.Name {
				case "one":
					one = id
				case "two":
					two = id
				}
			}
			if one == 0 || two == 0 || one == two || len(inspection.ValueDomains) != 1 || inspection.ValueDomains[0].Outcome != cli.ValueDomainOutcomeReady {
				t.Fatal("invalid domain catalog premise")
			}
			check := func(label string, actual, expected cli.ValueDomainEntryID, representation *cli.ValueRepresentation, text string) {
				t.Helper()
				if representation == nil || representation.Redacted {
					t.Fatal("verification premise: representation == nil || representation.Redacted = true, want false")
				}
				if representation.Text != text {
					t.Fatal("verification premise: representation.Text != text = true, want false")
				}

				if actual != expected {
					t.Errorf("%s: exact domain entry = %d, want %d", label, actual, expected)
				}
			}
			for _, flagID := range schema.Commands[schema.Root].Flags {
				flag := schema.Flags[flagID]
				name := schema.FlagSpellings[flag.Spellings[0]].Spelling.Text
				value := inspection.Values[flag.Destination]
				if len(value.Contributors) != 1 {
					t.Fatalf("%s: invalid contributor premise", name)
				}
				candidate, exists := inspection.ValueCandidates[value.Contributors[0]]
				if !exists || candidate.Disposition != cli.ValueCandidateDispositionEffective {
					t.Fatalf("%s: invalid candidate premise", name)
				}
				switch name {
				case "--scalar":
					check(name, candidate.DomainEntry, one, candidate.Representation, "one")
				case "--seq":
					if len(candidate.Elements) != 1 {
						t.Fatal("invalid sequence premise")
					}
					c := candidate.Elements[0]
					check(name, c.DomainEntry, two, c.Representation, "two")
				case "--map":
					if len(candidate.Entries) != 1 {
						t.Fatal("invalid keyed premise")
					}
					c := candidate.Entries[0]
					check(name+" key", c.Key.DomainEntry, one, c.Key.Representation, "one")
					check(name+" value", c.Value.DomainEntry, two, c.Value.Representation, "two")
				default:
					t.Fatalf("unexpected flag %q", name)
				}
			}
			scalar := root.Flag("--scalar").Value()
			sequence := root.Flag("--seq").Value()
			keyed := root.Flag("--map").Value()
			candidate := scalar.ContributorAt(0)
			element := sequence.ContributorAt(0).ElementAt(0)
			key := keyed.ContributorAt(0).EntryAt(0).Key()
			value := keyed.ContributorAt(0).EntryAt(0).Value()
			inspectionExpectations := []clitest.InspectionExpectation{
				candidate.DomainEntry(clitest.ValueDomainEntryByID(one)),
				element.DomainEntry(clitest.ValueDomainEntryByID(two)),
				key.DomainEntry(clitest.ValueDomainEntryByID(one)),
				value.DomainEntry(clitest.ValueDomainEntryByID(two)),
				candidate.DomainEntry(scalar.Domain(cli.ValueDomainUseDestination).Entry("one")),
				element.DomainEntry(sequence.Domain(cli.ValueDomainUseSequenceElement).Entry("two")),
			}
			proof.Require(t, inspectionExpectations...)
		})
	}
}
