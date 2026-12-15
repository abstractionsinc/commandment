package conformance

import (
	"context"
	"io"
	"reflect"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// Static artifacts must preserve presence independently of canonical rendering,
// and must not materialize a domain merely to obtain a representation.
func TestSpellingContributionRepresentation(t *testing.T) {
	t.Parallel()
	type config struct {
		Scalar   string
		Sequence []string
		Keyed    map[string]string
	}
	for _, shape := range []string{"scalar", "sequence", "keyed"} {
		for _, mode := range []string{"fixed", "implicit"} {
			for _, representation := range []string{"static", "dynamic", "sensitive", "empty"} {
				if shape == "scalar" && representation == "empty" {
					continue
				}
				t.Run(shape+"/"+mode+"/"+representation, func(t *testing.T) {
					t.Parallel()
					var calls int
					var help cli.HelpPage
					definition := cli.Definition[config]{
						Name: "proof",
						Help: cli.HelpConfig{
							Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
								help = page
								return "", nil
							},
						},
						Declare: func(b *cli.CommandBuilder[config]) {
							language := cli.Value.String()
							if representation == "dynamic" {
								language = b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
									calls++
									d.Value("yes", "accepted")
									return nil
								})
							}
							var source []cli.SourceOption
							if representation == "sensitive" {
								source = append(source, cli.Source.Sensitive())
							}
							switch shape {
							case "scalar":
								dest := b.Values.Value(&b.Config.Scalar, language)
								spelling := b.Flags.ValueFor(dest).Long("v")
								if mode == "fixed" {
									spelling.FixedValue("accepted", source...)
								} else {
									spelling.ImplicitValue("accepted", source...)
								}
							case "sequence":
								dest := b.Values.Sequence(&b.Config.Sequence, language)
								spelling := b.Flags.Sequence(dest).Long("v")
								items := []string{"accepted", "accepted"}
								if representation == "empty" {
									items = []string{}
								}
								if mode == "fixed" {
									spelling.FixedValue(items, source...)
								} else {
									spelling.ImplicitValue(items, source...)
								}
							case "keyed":
								dest := b.Values.Keyed(&b.Config.Keyed, cli.Value.Keyed(cli.Value.String(), language))
								spelling := b.Flags.Keyed(dest).Long("v")
								items := map[string]string{"b": "accepted", "a": "accepted"}
								if representation == "empty" {
									items = map[string]string{}
								}
								if mode == "fixed" {
									spelling.FixedValue(items, source...)
								} else {
									spelling.ImplicitValue(items, source...)
								}
							}
						},
						Run: func(context.Context, *config) error { return nil },
					}
					app, compileErr := cli.Compile(definition)
					if compileErr != nil {
						t.Fatal(compileErr)
					}
					schema := app.Schema()
					var id cli.FlagSpellingID
					var got cli.FlagSpelling
					for key, record := range schema.FlagSpellings {
						if record.Spelling.Text == "--v" {
							id = key
							got = record.Spelling
							break
						}
					}
					if got.Text != "--v" {
						t.Fatal("missing spelling")
					}
					present, absent := got.FixedValue, got.ImplicitValue
					if mode == "implicit" {
						present, absent = absent, present
					}
					if present == nil || absent != nil {
						t.Fatalf("incorrect presence: %+v", got)
					}
					if representation == "dynamic" {
						if present.HasRepresentation || present.Redacted || present.Scalar != nil || present.Sequence != nil || present.Keyed != nil {
							t.Fatalf("fabricated representation: %+v", present)
						}
					} else {
						assertSpellingRepresentation(t, present, representation, shape)
					}
					reference, err := app.Reference(cli.ReferenceOptions{})
					if err != nil || !reflect.DeepEqual(got, reference.FlagSpellings[id].Spelling) {
						t.Fatalf("reference: %+v err=%v", reference.FlagSpellings[id].Spelling, err)
					}
					if calls != 0 {
						t.Fatalf("static operations demanded domain %d", calls)
					}
					request := cli.RunRequest{
						Args:   []string{"--help"},
						Stdout: io.Discard,
					}
					if err := app.Run(t.Context(), request); err != nil {
						t.Fatal(err)
					}
					if !reflect.DeepEqual(got, help.FlagSpellings[id].Spelling) {
						t.Fatalf("help: %+v want %+v", help.FlagSpellings[id].Spelling, got)
					}
					if calls != 0 {
						t.Fatalf("unexpected domain callback %d", calls)
					}
				})
			}
		}
	}
}

func assertSpellingRepresentation(t *testing.T, present *cli.ValueDefault, representation, shape string) {
	t.Helper()
	sensitive := representation == "sensitive"
	if !present.HasRepresentation || present.Redacted != sensitive || present.Sensitive != sensitive {
		t.Fatalf("metadata: %+v", present)
	}
	switch shape {
	case "scalar":
		if present.Scalar == nil || present.Sequence != nil || present.Keyed != nil {
			t.Fatalf("shape: %+v", present)
		}
		want := "accepted"
		if sensitive {
			want = ""
		}
		if present.Scalar.Text != want {
			t.Fatalf("scalar: %+v", present.Scalar)
		}
	case "sequence":
		if present.Sequence == nil || present.Scalar != nil || present.Keyed != nil {
			t.Fatalf("shape: %+v", present)
		}
		want := 2
		if sensitive || representation == "empty" {
			want = 0
		}
		if len(present.Sequence.Elements) != want {
			t.Fatalf("sequence: %+v", present.Sequence)
		}
		for _, item := range present.Sequence.Elements {
			if item.Text != "accepted" {
				t.Fatalf("element: %+v", item)
			}
		}
	case "keyed":
		if present.Keyed == nil || present.Sequence != nil || present.Scalar != nil {
			t.Fatalf("shape: %+v", present)
		}
		want := 2
		if sensitive || representation == "empty" {
			want = 0
		}
		if len(present.Keyed.Entries) != want {
			t.Fatalf("keyed: %+v", present.Keyed)
		}
		if want == 2 && (present.Keyed.Entries[0].Key.Text != "a" || present.Keyed.Entries[1].Key.Text != "b" || present.Keyed.Entries[0].Value.Text != "accepted" || present.Keyed.Entries[1].Value.Text != "accepted") {
			t.Fatalf("canonical entries: %+v", present.Keyed)
		}
	}
}
