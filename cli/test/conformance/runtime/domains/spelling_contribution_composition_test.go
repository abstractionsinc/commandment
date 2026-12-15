package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Fixed and implicit spelling contributions preserve canonical shape, presence,
// sensitivity and deferred representation through static artifacts and effective
// Inspection without making the effective materialization mutate static output.
func TestSpellingContributionEffectiveComposition(t *testing.T) {
	t.Parallel()
	type config struct {
		Scalar   string
		Sequence []string
		Keyed    map[string]string
	}
	for _, shape := range []string{"scalar", "sequence", "keyed"} {
		for _, mode := range []string{"fixed", "implicit"} {
			for _, sensitive := range []bool{false, true} {
				for _, deferred := range []bool{false, true} {
					name := shape + "/" + mode
					if sensitive {
						name += "/sensitive"
					} else {
						name += "/public"
					}
					if deferred {
						name += "/deferred"
					} else {
						name += "/static"
					}
					t.Run(name, func(t *testing.T) {
						t.Parallel()
						domainCalls := 0
						var all cli.SourceOption
						if sensitive {
							all = cli.Source.Sensitive()
						}
						definition := cli.Definition[config]{
							Name: "proof",
							Declare: func(b *cli.CommandBuilder[config]) {
								var language cli.ValueLanguage[string]
								if deferred {
									language = b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
										domainCalls++
										d.Value("yes", "accepted")
										return nil
									})
								} else {
									language = cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) {
										d.Value("yes", "accepted")
									})
								}
								var options []cli.SourceOption
								if sensitive {
									options = append(options, all)
								}
								switch shape {
								case "scalar":
									dest := b.Values.Value(&b.Config.Scalar, language)
									spelling := b.Flags.ValueFor(dest).Long("v")
									if mode == "fixed" {
										spelling.FixedValue("accepted", options...)
									} else {
										spelling.ImplicitValue("accepted", options...)
									}
								case "sequence":
									dest := b.Values.Sequence(&b.Config.Sequence, language)
									spelling := b.Flags.Sequence(dest).Long("v")
									items := []string{"accepted", "accepted"}
									if mode == "fixed" {
										spelling.FixedValue(items, options...)
									} else {
										spelling.ImplicitValue(items, options...)
									}
								case "keyed":
									dest := b.Values.Keyed(&b.Config.Keyed, cli.Value.Keyed(cli.Value.String(), language))
									spelling := b.Flags.Keyed(dest).Long("v")
									items := map[string]string{"b": "accepted", "a": "accepted"}
									if mode == "fixed" {
										spelling.FixedValue(items, options...)
									} else {
										spelling.ImplicitValue(items, options...)
									}
								}
							},
							Run: func(context.Context, *config) error { return nil },
						}
						app, err := cli.Compile(definition)
						if err != nil {
							t.Fatal(err)
						}
						schema := app.Schema()
						reference, err := app.Reference(cli.ReferenceOptions{})
						if err != nil {
							t.Fatal(err)
						}
						schemaCarrier := spellingCarrier(t, schema.FlagSpellings, func(record cli.FlagSpellingSchema) cli.FlagSpelling { return record.Spelling }, mode)
						referenceCarrier := spellingCarrier(t, reference.FlagSpellings, func(record cli.FlagSpellingReference) cli.FlagSpelling { return record.Spelling }, mode)
						if domainCalls != 0 {
							t.Fatalf("static artifacts demanded dynamic domain %d times", domainCalls)
						}
						assertContributionCarrier(t, shape, sensitive, deferred, schemaCarrier)
						assertContributionCarrier(t, shape, sensitive, deferred, referenceCarrier)

						inspection, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--v"}})
						if err != nil {
							t.Fatal(err)
						}
						wantCalls := 0
						if deferred {
							wantCalls = 1
						}
						if domainCalls != wantCalls {
							t.Fatalf("effective Inspection domain calls=%d want=%d", domainCalls, wantCalls)
						}
						effective := spellingCarrier(t, inspection.FlagSpellings, func(record cli.FlagSpellingInspection) cli.FlagSpelling { return record.Spelling }, mode)
						assertContributionCarrier(t, shape, sensitive, false, effective)
						if effective.Sensitive != sensitive || effective.Redacted != sensitive {
							t.Fatalf("effective sensitivity=%+v", effective)
						}

						repeated := app.Schema()
						repeatedCarrier := spellingCarrier(t, repeated.FlagSpellings, func(record cli.FlagSpellingSchema) cli.FlagSpelling { return record.Spelling }, mode)
						assertContributionCarrier(t, shape, sensitive, deferred, repeatedCarrier)
					})
				}
			}
		}
	}
}

func spellingCarrier[V any](t *testing.T, spellings map[cli.FlagSpellingID]V, spellingOf func(V) cli.FlagSpelling, mode string) *cli.ValueDefault {
	t.Helper()
	for _, record := range spellings {
		spelling := spellingOf(record)
		if spelling.Text != "--v" {
			continue
		}
		if mode == "fixed" {
			if spelling.FixedValue == nil || spelling.ImplicitValue != nil {
				t.Fatalf("fixed presence=%+v", spelling)
			}
			return spelling.FixedValue
		}
		if spelling.ImplicitValue == nil || spelling.FixedValue != nil {
			t.Fatalf("implicit presence=%+v", spelling)
		}
		return spelling.ImplicitValue
	}
	t.Fatal("missing --v spelling")
	return nil
}

func assertContributionCarrier(t *testing.T, shape string, sensitive, deferred bool, carrier *cli.ValueDefault) {
	t.Helper()
	if deferred {
		if carrier.HasRepresentation || carrier.Redacted || carrier.Sensitive != sensitive || carrier.Scalar != nil || carrier.Sequence != nil || carrier.Keyed != nil {
			t.Fatalf("deferred carrier fabricated representation: %+v", carrier)
		}
		return
	}
	if !carrier.HasRepresentation || carrier.Sensitive != sensitive || carrier.Redacted != sensitive {
		t.Fatalf("carrier metadata=%+v sensitive=%t", carrier, sensitive)
	}
	switch shape {
	case "scalar":
		if carrier.Scalar == nil || carrier.Sequence != nil || carrier.Keyed != nil {
			t.Fatalf("scalar shape=%+v", carrier)
		}
		text := "yes"
		if sensitive {
			text = ""
		}
		if carrier.Scalar.Text != text {
			t.Fatalf("scalar text=%q want=%q", carrier.Scalar.Text, text)
		}
	case "sequence":
		if carrier.Sequence == nil || carrier.Scalar != nil || carrier.Keyed != nil {
			t.Fatalf("sequence shape=%+v", carrier)
		}
		count := 2
		if sensitive {
			count = 0
		}
		if len(carrier.Sequence.Elements) != count {
			t.Fatalf("sequence elements=%d want=%d", len(carrier.Sequence.Elements), count)
		}
		for _, item := range carrier.Sequence.Elements {
			if item.Text != "yes" {
				t.Fatalf("sequence element=%+v", item)
			}
		}
	case "keyed":
		if carrier.Keyed == nil || carrier.Scalar != nil || carrier.Sequence != nil {
			t.Fatalf("keyed shape=%+v", carrier)
		}
		count := 2
		if sensitive {
			count = 0
		}
		if len(carrier.Keyed.Entries) != count {
			t.Fatalf("keyed entries=%d want=%d", len(carrier.Keyed.Entries), count)
		}
		if count == 2 {
			if carrier.Keyed.Entries[0].Key.Text != "a" || carrier.Keyed.Entries[1].Key.Text != "b" {
				t.Fatalf("keyed canonical order=%+v", carrier.Keyed.Entries)
			}
		}
	}
}
