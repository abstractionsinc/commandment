package conformance

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func compileFailureCustody[C any](t testing.TB, d cli.Definition[C]) cli.Application {
	t.Helper()
	a, err := cli.Compile(d)
	if err != nil {
		t.Fatalf("invalid fixture: %v", err)
	}
	return a
}

// A rejected contribution retains the exact failing component and only that
// component links its diagnostic. Earlier successful components remain observed;
// no partial effective sequence or map is published.
func TestComponentFailureCustody(t *testing.T) {
	t.Parallel()
	type config struct {
		Seq []int
		Map map[string]int
	}
	cause := errors.New("parser unavailable")
	for _, shape := range []string{"sequence", "entry", "replacement"} {
		for _, mode := range []string{"success", "operational", "rejected"} {
			t.Run(shape+"/"+mode, func(t *testing.T) {
				t.Parallel()
				var calls []string
				codec := cli.ValueCodec[int]{
					Name: "int",
					Parse: func(text string) (int, error) {
						calls = append(calls, text)
						if text == "bad" {
							if mode == "operational" {
								return 0, cause
							}
							return 0, cli.Rejection.Message("bad", "bad", cli.Rejection.At(0, 0, len(text)))
						}
						return strconv.Atoi(text)
					},
					Format:   strconv.Itoa,
					Snapshot: cli.Value.Assign[int](),
				}
				definition := cli.Definition[config]{
					Name: "proof",
					Help: cli.HelpConfig{
						Disabled: true,
					},
					Declare: func(b *cli.CommandBuilder[config]) {
						if shape == "sequence" {
							d := b.Values.Sequence(&b.Config.Seq, codec)
							b.Flags.Sequence(d).DelimitedBy(",").Long("v")
							return
						}
						d := b.Values.Keyed(&b.Config.Map, cli.Value.Keyed(cli.Value.String(), codec))
						if shape == "entry" {
							b.Flags.Keyed(d).DelimitedBy(",").Long("v")
						} else {
							b.Values.Environment(d, "MAP").WholeKeyed(",")
						}
					},
					Run: func(context.Context, *config) error { return nil },
				}
				app := compileFailureCustody(t, definition)
				mid := "bad"
				if mode == "success" {
					mid = "2"
				}
				req := cli.InspectionRequest{
					Args: []string{"--v", "1," + mid + ",3"},
				}
				if shape == "entry" {
					req.Args = []string{"--v", "a=1,b=" + mid + ",c=3"}
				}
				if shape == "replacement" {
					req.Args = nil
					req.Env = cli.Env{{
						Name:  "MAP",
						Value: "a=1,b=" + mid + ",c=3",
					}}
				}
				in, err := app.Inspect(t.Context(), req)
				id := app.Schema().Commands[app.Schema().Root].Values[0]
				v := in.Values[id]
				if mode == "success" {
					if err != nil || !slices.Equal(calls, []string{"1", "2", "3"}) || len(v.Contributors) == 0 {
						t.Fatalf("success: calls=%v value=%+v err=%v", calls, v, err)
					}
					return
				}
				if err == nil || !slices.Equal(calls, []string{"1", "bad"}) || len(v.Contributors) != 0 || len(v.Elements) != 0 || len(v.Entries) != 0 || len(in.Diagnostics) != 1 {
					t.Fatalf("failed atomic contribution: calls=%v err=%v value=%+v diagnostics=%+v", calls, err, v, in.Diagnostics)
				}
				d := in.Diagnostics[0]
				report := cli.Diagnostics(err)
				if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != d.Code {
					t.Fatalf("report mismatch: %+v", report)
				}
				if mode == "operational" {
					if !errors.Is(err, cause) || d.Code != cli.DiagnosticInputParserFailure {
						t.Fatalf("cause/code: %v %+v", err, d)
					}
				} else if d.Code != cli.DiagnosticInvalidValue {
					t.Fatalf("rejection code: %+v", d)
				}
				if d.Input != "bad" || report.Diagnostics[0].Input != "bad" {
					t.Errorf("wrong failing input: inspection=%q report=%q", d.Input, report.Diagnostics[0].Input)
				}
				linked := 0
				for _, cid := range v.Candidates {
					c := in.ValueCandidates[cid]
					for _, item := range c.Elements {
						if len(item.DiagnosticIndexes) > 0 {
							linked++
							if item.Input == nil || item.Input.Text != "bad" || !slices.Equal(item.DiagnosticIndexes, []int{0}) {
								t.Errorf("wrong element link: %+v", item)
							}
						}
					}
					for _, entry := range c.Entries {
						if len(entry.Key.DiagnosticIndexes) > 0 {
							t.Errorf("key wrongly linked: %+v", entry.Key)
						}
						if len(entry.Value.DiagnosticIndexes) > 0 {
							linked++
							if entry.Value.Input == nil || entry.Value.Input.Text != "bad" || !slices.Equal(entry.Value.DiagnosticIndexes, []int{0}) {
								t.Errorf("wrong entry link: %+v", entry)
							}
						}
					}
				}
				if linked != 1 {
					t.Errorf("linked failing components=%d want 1", linked)
				}
			})
		}
	}
}

func TestCollisionParticipantCustody(t *testing.T) {
	t.Parallel()
	type config struct{ M map[int]int }
	codec := cli.ValueCodec[int]{
		Name:  "key",
		Parse: strconv.Atoi,
		Format: func(v int) string {
			if v == 1 || v == 2 {
				return "same"
			}
			return strconv.Itoa(v)
		},
		Snapshot: cli.Value.Assign[int](),
	}
	definition := cli.Definition[config]{
		Name: "proof",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(b *cli.CommandBuilder[config]) {
			d := b.Values.Keyed(&b.Config.M, cli.Value.Keyed(codec, cli.Value.Int()))
			b.Flags.Keyed(d).Long("m")
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := compileFailureCustody(t, definition)
	for range 32 {
		request := cli.InspectionRequest{
			Args: []string{"--m", "1=10", "--m", "2=20"},
		}
		in, err := app.Inspect(t.Context(), request)
		if err == nil || len(in.Diagnostics) != 1 {
			t.Fatalf("collision not rejected: %v %+v", err, in.Diagnostics)
		}
		id := app.Schema().Commands[app.Schema().Root].Values[0]
		v := in.Values[id]
		if len(v.Candidates) != 2 || len(v.Contributors) != 0 {
			t.Fatalf("candidate population: %+v", v)
		}
		for _, cid := range v.Candidates {
			c := in.ValueCandidates[cid]
			if c.Disposition != cli.ValueCandidateDispositionRejected || !slices.Equal(c.DiagnosticIndexes, []int{0}) || len(c.Entries) != 1 || !slices.Equal(c.Entries[0].Key.DiagnosticIndexes, []int{0}) || len(c.Entries[0].Value.DiagnosticIndexes) != 0 {
				t.Fatalf("collision participant not faithfully linked: %+v", c)
			}
		}
		report := cli.Diagnostics(err)
		if len(report.Diagnostics) != 1 || report.Diagnostics[0].Input != in.Diagnostics[0].Input {
			t.Fatalf("report projection differs: %+v vs %+v", report.Diagnostics, in.Diagnostics)
		}
	}
}

// An unexamined component cannot establish lifecycle failure or override the
// classification retained by the parser of the actual failed component.
func TestComponentLifecycleFailureCustody(t *testing.T) {
	t.Parallel()
	type config struct {
		Seq []string
		Map map[string]string
	}
	for _, shape := range []string{"sequence", "entry", "replacement"} {
		for _, mode := range []string{"domain", "rejected", "operational"} {
			if shape == "sequence" && mode != "domain" {
				continue
			}
			t.Run(shape+"/"+mode, func(t *testing.T) {
				t.Parallel()
				type testCase struct {
					text, input, entry string
					code               cli.DiagnosticCode
				}
				var cases []testCase
				switch {
				case shape == "sequence":
					cases = []testCase{{text: "active"}, {"bad", "bad", "", cli.DiagnosticInvalidValue}, {"bad,retired", "bad", "", cli.DiagnosticInvalidValue}, {"retired,bad", "retired", "retired", cli.DiagnosticRemovedValue}, {"future,retired", "future", "future", cli.DiagnosticNotIntroducedValue}}
				case mode == "domain":
					cases = []testCase{{text: "active=active"}, {"bad=active", "bad", "", cli.DiagnosticInvalidValue}, {"bad=retired", "bad", "", cli.DiagnosticInvalidValue}, {"retired=active", "retired", "retired", cli.DiagnosticRemovedValue}, {"active=future", "future", "future", cli.DiagnosticNotIntroducedValue}, {"active=retired", "retired", "retired", cli.DiagnosticRemovedValue}, {"future=active", "future", "future", cli.DiagnosticNotIntroducedValue}}
				default:
					code := cli.DiagnosticInvalidValue
					if mode == "operational" {
						code = cli.DiagnosticInputParserFailure
					}
					cases = []testCase{{text: "ok=active"}, {"bad=active", "bad", "", code}, {"bad=retired", "bad", "", code}}
				}
				for _, tc := range cases {
					t.Run(tc.text, func(t *testing.T) {
						t.Parallel()
						cause := errors.New("parser unavailable")
						var calls []string
						var runs int
						app := compileFailureCustody(t, cli.Definition[config]{
							Name: "proof", Help: cli.HelpConfig{Disabled: true}, Release: cli.Release.SemVer("2.0.0"),
							Declare: func(b *cli.CommandBuilder[config]) {
								declare := func(d *cli.ValueDomainBuilder[string]) {
									active := d.Value("active", "active")
									d.Value("retired", "retired").Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"})
									d.Alias("future", active).Release(cli.ReleaseLifecycle{IntroducedIn: "3.0.0"})
								}
								domain := cli.Value.Domain(cli.Value.Assign[string](), declare)
								if shape == "sequence" {
									d := b.Values.Sequence(&b.Config.Seq, domain)
									b.Flags.Sequence(d).DelimitedBy(",").Long("v")
									return
								}
								var key cli.ValueLanguage[string] = cli.Value.Domain(cli.Value.Assign[string](), declare)
								if mode != "domain" {
									key = cli.ValueCodec[string]{Name: "key", Snapshot: cli.Value.Assign[string](), Format: func(v string) string { return v }, Parse: func(text string) (string, error) {
										calls = append(calls, text)
										if text != "bad" {
											return text, nil
										}
										if mode == "operational" {
											return "", cause
										}
										return "", cli.Rejection.Message("bad-key", "bad key", cli.Rejection.At(0, 0, len(text)))
									}}
								}
								d := b.Values.Keyed(&b.Config.Map, cli.Value.Keyed(key, domain))
								if shape == "entry" {
									b.Flags.Keyed(d).DelimitedBy(",").Long("v")
								} else {
									b.Values.Environment(d, "MAP").WholeKeyed(",")
								}
							},
							Run: func(context.Context, *config) error { runs++; return nil },
						})
						args := []string{"--v", tc.text}
						var env cli.Env
						if shape == "replacement" {
							args = nil
							env = cli.Env{{Name: "MAP", Value: tc.text}}
						}
						request := cli.InspectionRequest{Args: args, Env: env}
						in, err := app.Inspect(t.Context(), request)
						if mode != "domain" {
							want := "bad"
							if tc.code == "" {
								want = "ok"
							}
							if !slices.Equal(calls, []string{want}) {
								t.Fatalf("Inspect parser calls = %v, want [%s]", calls, want)
							}
						}
						runRequest := cli.RunRequest{Args: args, Env: env}
						runErr := app.Run(t.Context(), runRequest)
						if mode != "domain" && (len(calls) != 2 || calls[0] != calls[1]) {
							t.Fatalf("parser calls across two operations = %v", calls)
						}
						if tc.code == "" {
							if err != nil || runErr != nil || runs != 1 {
								t.Fatalf("success: Inspect=%v Run=%v calls=%d", err, runErr, runs)
							}
							return
						}
						if err == nil || runErr == nil || runs != 0 {
							t.Fatalf("failure: Inspect=%v Run=%v calls=%d", err, runErr, runs)
						}
						if mode == "operational" && (!errors.Is(err, cause) || !errors.Is(runErr, cause)) {
							t.Fatal("original parser cause lost")
						}
						for _, diagnostics := range [][]cli.Diagnostic{in.Diagnostics, cli.Diagnostics(err).Diagnostics, cli.Diagnostics(runErr).Diagnostics} {
							if len(diagnostics) != 1 {
								t.Fatalf("diagnostics=%+v", diagnostics)
							}
							d := diagnostics[0]
							if d.Code != tc.code || d.Input != tc.input {
								t.Errorf("diagnostic code/input=%s/%q, want %s/%q", d.Code, d.Input, tc.code, tc.input)
							}
							assertLifecycleFailureIdentity(t, app.Schema(), d, shape, tc.text, tc.entry)
							if mode == "rejected" && (d.Rejection == nil || d.Rejection.Code != "bad-key") {
								t.Errorf("structured rejection lost: %+v", d.Rejection)
							}
							if mode == "operational" && d.Rejection != nil {
								t.Errorf("operational failure has rejection: %+v", d.Rejection)
							}
						}
					})
				}
			})
		}
	}
}

func assertLifecycleFailureIdentity(t *testing.T, schema cli.Schema, d cli.Diagnostic, shape, text, name string) {
	t.Helper()
	if name == "" {
		if d.Declaration.Kind == cli.DeclarationKindValueDomainEntry {
			t.Errorf("unrelated domain entry: %+v", d.Declaration)
		}
		return
	}
	kind := cli.ValueDomainUseSequenceElement
	switch {
	case shape == "sequence":
	case text == "active="+name:
		kind = cli.ValueDomainUseMapValue
	default:
		kind = cli.ValueDomainUseMapKey
	}
	expected := lifecycleEntryForUse(schema, kind, name)
	if expected == 0 || d.Declaration.Kind != cli.DeclarationKindValueDomainEntry || d.Declaration.ValueDomainEntry != expected {
		t.Errorf("wrong lifecycle identity: %+v, want %s in use %v (id %v)", d.Declaration, name, kind, expected)
	}
}

func lifecycleEntryForUse(schema cli.Schema, kind cli.ValueDomainUseKind, name string) cli.ValueDomainEntryID {
	for _, domain := range schema.ValueDomains {
		for _, use := range domain.Uses {
			if use.Kind != kind {
				continue
			}
			for _, id := range domain.Entries {
				if schema.ValueDomainEntries[id].Name == name {
					return id
				}
			}
		}
	}
	return 0
}

// An admitted response component owns its own provenance and redaction even
// when another component belongs to a different source.
func TestDynamicDomainLifecycleFailureCustodyAcrossSources(t *testing.T) {
	t.Parallel()
	type config struct {
		Values []string
	}
	for _, tc := range []struct {
		name, input, peer string
		sensitive         bool
		code              cli.DiagnosticCode
	}{
		{"success", "active", "active", false, ""},
		{"unknown", "bad", "retired", false, cli.DiagnosticInvalidValue},
		{"removed", "retired", "bad", false, cli.DiagnosticRemovedValue},
		{"protected", "private-canary", "retired", true, cli.DiagnosticInvalidValue},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var domains, runs int
			app := compileFailureCustody(t, cli.Definition[config]{
				Name: "proof", Help: cli.HelpConfig{Disabled: true}, Release: cli.Release.SemVer("2.0.0"),
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.ResponseFiles(true)
					domain := b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
						domains++
						d.Value("active", "active")
						d.Value("retired", "retired").Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"})
						return nil
					})
					values := b.Values.Sequence(&b.Config.Values, domain)
					b.Flags.Sequence(values).ValuesPerOccurrence(cli.Count.Exactly(2)).Long("v")
				},
				Run: func(context.Context, *config) error { runs++; return nil },
			})
			var loads int
			access := cli.ResponseFileAccess{Load: func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				return cli.ResponseFile{Key: request.Path, Content: []byte(tc.input), Sensitive: tc.sensitive}, nil
			}}
			args := []string{"--v", "@source", tc.peer}
			inspectionRequest := cli.InspectionRequest{Args: args, ResponseFiles: access}
			in, err := app.Inspect(t.Context(), inspectionRequest)
			if domains != 1 || loads != 1 {
				t.Fatalf("Inspect demands domains/load=%d/%d", domains, loads)
			}
			runRequest := cli.RunRequest{Args: args, ResponseFiles: access}
			runErr := app.Run(t.Context(), runRequest)
			if domains != 2 || loads != 2 {
				t.Fatalf("Run demands domains/load=%d/%d", domains, loads)
			}
			if tc.code == "" {
				if err != nil || runErr != nil || runs != 1 {
					t.Fatalf("success Inspect/Run=%v/%v, runs=%d", err, runErr, runs)
				}
				return
			}
			if err == nil || runErr == nil || runs != 0 {
				t.Fatalf("failure Inspect/Run=%v/%v, runs=%d", err, runErr, runs)
			}
			check := func(diagnostics []cli.Diagnostic, sources map[cli.InputSourceID]cli.InputSource, origins map[cli.InputOriginID]cli.InputOrigin) {
				t.Helper()
				if len(diagnostics) != 1 {
					t.Fatalf("diagnostics=%+v", diagnostics)
				}
				d := diagnostics[0]
				if d.Code != tc.code || len(d.Origins) != 1 || origins[d.Origins[0]].Span.Source != d.InputSource || sources[d.InputSource].Kind != cli.InputKindResponseFile {
					t.Errorf("wrong failure facts: %+v", d)
				}
				if tc.sensitive {
					if !d.Sensitive || !d.InputRedacted || d.Input != "" {
						t.Errorf("protected failure: %+v", d)
					}
				} else if d.Input != tc.input {
					t.Errorf("input=%q want %q", d.Input, tc.input)
				}
				if tc.code == cli.DiagnosticRemovedValue {
					entry := in.ValueDomainEntries[d.Declaration.ValueDomainEntry]
					if d.Declaration.Kind != cli.DeclarationKindValueDomainEntry || entry.Name != "retired" {
						t.Errorf("wrong dynamic identity: %+v", d.Declaration)
					}
				} else if d.Declaration.Kind == cli.DeclarationKindValueDomainEntry {
					t.Errorf("unrelated lifecycle identity: %+v", d.Declaration)
				}
			}
			check(in.Diagnostics, in.Sources, in.Origins)
			for _, cause := range []error{err, runErr} {
				report := cli.Diagnostics(cause)
				check(report.Diagnostics, report.Sources, report.Origins)
			}
		})
	}
}

// Completion dependency failure uses the same exact component evidence as
// ordinary value settlement. A failed dependency must not invoke its callback.
func TestCompletionLifecycleFailureCustody(t *testing.T) {
	t.Parallel()
	type config struct {
		Values []string
		Path   string
	}
	for _, tc := range []struct {
		input, failed string
		code          cli.DiagnosticCode
	}{
		{"active,active", "", ""},
		{"bad,retired", "bad", cli.DiagnosticInvalidValue},
		{"retired,bad", "retired", cli.DiagnosticRemovedValue},
	} {
		t.Run(tc.input, func(t *testing.T) {
			t.Parallel()
			var callbacks int
			app := compileFailureCustody(t, cli.Definition[config]{
				Name: "proof", Help: cli.HelpConfig{Disabled: true}, Release: cli.Release.SemVer("2.0.0"),
				Declare: func(b *cli.CommandBuilder[config]) {
					domain := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) {
						d.Value("active", "active")
						d.Value("retired", "retired").Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"})
					})
					values := b.Values.Sequence(&b.Config.Values, domain)
					b.Flags.Sequence(values).DelimitedBy(",").Long("v")
					b.Flags.String(&b.Config.Path).CompleteBy(func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
						callbacks++
						return cli.CompletionContribution{}, nil
					}).From(values).Long("path")
				},
			})
			request := cli.CompletionRequest{Args: []string{"--v=" + tc.input, "--path", ""}, Cursor: cli.CompletionCursor{Argument: 2}}
			completed, err := app.Complete(t.Context(), request)
			if tc.code == "" {
				if err != nil || callbacks != 1 {
					t.Fatalf("success: %v callbacks=%d diagnostics=%+v", err, callbacks, completed.Diagnostics)
				}
				return
			}
			if err == nil || callbacks != 0 {
				t.Fatalf("failure: %v callbacks=%d", err, callbacks)
			}
			for _, diagnostics := range [][]cli.Diagnostic{completed.Diagnostics, cli.Diagnostics(err).Diagnostics} {
				if len(diagnostics) != 1 || diagnostics[0].Code != tc.code || diagnostics[0].Input != tc.failed {
					t.Errorf("diagnostics=%+v want %s/%q", diagnostics, tc.code, tc.failed)
				}
			}
		})
	}
}
