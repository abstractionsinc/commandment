package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDomainCandidateMatchIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		Scalar string
		Seq    []string
		Map    map[string]string
		Plain  string
	}
	for _, dynamic := range []bool{false, true} {
		for _, typed := range []bool{false, true} {
			name := "static"
			if dynamic {
				name = "dynamic"
			}
			if typed {
				name += "/typed"
			} else {
				name += "/text"
			}
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				calls := 0
				entries := func(d *cli.ValueDomainBuilder[string]) {
					one := d.Value("one", "typed-one")
					d.Alias("alias", one)
					d.Value("two", "typed-two")
				}
				definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
					var domain cli.ValueLanguage[string]
					if dynamic {
						domain = b.Values.Domain(func(_ context.Context, _ *config, _ cli.Dependencies, d *cli.ValueDomainBuilder[string]) error {
							calls++
							entries(d)
							return nil
						})
					} else {
						domain = cli.Value.Domain(cli.Value.Assign[string](), entries)
					}
					separate := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) { d.Value("two", "other-two") })
					scalar := b.Values.Value(&b.Config.Scalar, domain)
					seq := b.Values.Sequence(&b.Config.Seq, domain)
					keyed := b.Values.Keyed(&b.Config.Map, cli.Value.Keyed(domain, separate))
					b.Flags.ValueFor(scalar).Long("scalar").Sensitive()
					b.Flags.Sequence(seq).DelimitedBy(",").Long("seq")
					b.Flags.Keyed(keyed).Long("map")
					b.Flags.String(&b.Config.Plain).Long("plain")
					if typed {
						b.Values.Default(scalar, "typed-one").Sensitive()
						b.Values.Default(seq, []string{"typed-two", "typed-one"})
						b.Values.Default(keyed, map[string]string{"typed-two": "other-two", "typed-one": "other-two"})
					}
				}, Run: func(context.Context, *config) error { return nil }}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				args := []string{"--scalar=alias", "--seq=two,one", "--map=alias=two", "--plain=one"}
				if typed {
					args = []string{"--plain=one"}
				}
				proof := clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: args})
				result, err := proof.Inspection()
				if err != nil || result.Status != cli.InspectionStatusReady || result.Truncated {
					t.Fatalf("status=%v truncated=%v err=%v", result.Status, result.Truncated, err)
				}
				wantCalls := 0
				if dynamic {
					wantCalls = 1
				}
				if calls != wantCalls {
					t.Fatalf("domain calls=%d want=%d", calls, wantCalls)
				}
				dests := map[string]cli.ValueID{}
				for _, flag := range result.Flags {
					for _, id := range flag.Spellings {
						dests[result.FlagSpellings[id].Spelling.Text] = flag.Destination
					}
				}
				candidate := func(flag string) cli.ValueCandidateInspection {
					t.Helper()
					v := result.Values[dests[flag]]
					if len(v.Contributors) != 1 {
						t.Fatalf("%s contributors=%v", flag, v.Contributors)
					}
					return result.ValueCandidates[v.Contributors[0]]
				}
				match := func(flag string, kind cli.ValueDomainUseKind, id cli.ValueDomainEntryID, name string) {
					t.Helper()
					var expected cli.ValueDomainEntryID
					for _, domain := range result.ValueDomains {
						for _, use := range domain.Uses {
							if use.Destination != dests[flag] || use.Kind != kind {
								continue
							}
							for _, entryID := range domain.Entries {
								if result.ValueDomainEntries[entryID].Name == name {
									expected = entryID
								}
							}
						}
					}
					if expected == 0 || id != expected {
						t.Errorf("%s role=%v match=%d want=%d (%s)", flag, kind, id, expected, name)
					}
				}
				scalar := candidate("--scalar")
				seq := candidate("--seq")
				keyed := candidate("--map")
				plain := candidate("--plain")
				scalarName := "alias"
				if typed {
					scalarName = "one"
				}
				match("--scalar", cli.ValueDomainUseDestination, scalar.DomainEntry, scalarName)
				root := clitest.RootCommand()
				scalarLocator := root.Flag("--scalar").Value()
				seqLocator := root.Flag("--seq").Value()
				mapLocator := root.Flag("--map").Value()
				keyName := "alias"
				if typed {
					keyName = "one"
				}
				proof.Require(t,
					scalarLocator.ContributorAt(0).DomainEntry(scalarLocator.Domain(cli.ValueDomainUseDestination).Entry(scalarName)),
					seqLocator.ContributorAt(0).ElementAt(0).DomainEntry(seqLocator.Domain(cli.ValueDomainUseSequenceElement).Entry("two")),
					mapLocator.ContributorAt(0).EntryAt(0).Key().DomainEntry(mapLocator.Domain(cli.ValueDomainUseMapKey).Entry(keyName)),
					mapLocator.ContributorAt(0).EntryAt(0).Value().DomainEntry(mapLocator.Domain(cli.ValueDomainUseMapValue).Entry("two")),
				)
				if !scalar.Sensitive || scalar.Representation == nil || !scalar.Representation.Redacted || scalar.Representation.Text != "" {
					t.Errorf("scalar protection=%+v", scalar)
				}
				if plain.DomainEntry != 0 {
					t.Errorf("plain match=%d", plain.DomainEntry)
				}
				if len(seq.Elements) != 2 || seq.DomainEntry != 0 {
					t.Fatalf("sequence=%+v", seq)
				}
				match("--seq", cli.ValueDomainUseSequenceElement, seq.Elements[0].DomainEntry, "two")
				match("--seq", cli.ValueDomainUseSequenceElement, seq.Elements[1].DomainEntry, "one")
				if typed {
					if len(keyed.Entries) != 2 {
						t.Fatalf("keyed=%+v", keyed)
					}
					match("--map", cli.ValueDomainUseMapKey, keyed.Entries[0].Key.DomainEntry, "one")
					match("--map", cli.ValueDomainUseMapKey, keyed.Entries[1].Key.DomainEntry, "two")
				} else {
					if len(keyed.Entries) != 1 {
						t.Fatalf("keyed=%+v", keyed)
					}
					match("--map", cli.ValueDomainUseMapKey, keyed.Entries[0].Key.DomainEntry, "alias")
				}
				for _, entry := range keyed.Entries {
					match("--map", cli.ValueDomainUseMapValue, entry.Value.DomainEntry, "two")
				}
				if keyed.DomainEntry != 0 {
					t.Errorf("keyed scalar match=%d", keyed.DomainEntry)
				}
			})
		}
	}
}

func TestRejectedDomainMatchIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		Scalar string
		Seq    []string
		Map    map[string]string
	}
	for _, tc := range []struct {
		flag, input string
		component   int
		known       bool
	}{
		{"scalar", "old", 0, true},
		{"scalar", "unknown", 0, false},
		{"seq", "one,old,two", 1, true},
		{"seq", "one,unknown,two", 1, false},
		{"map", "old=two", 0, true},
		{"map", "one=old", 1, true},
	} {
		t.Run(tc.flag+"/"+tc.input, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{Name: "proof", Release: cli.Release.SemVer("2.0.0"), Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
				domain := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) {
					one := d.Value("one", "typed-one")
					d.Alias("old", one).Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"})
					d.Value("two", "typed-two")
				})
				b.Flags.Value(&b.Config.Scalar, domain).Long("scalar")
				seq := b.Values.Sequence(&b.Config.Seq, domain)
				b.Flags.Sequence(seq).DelimitedBy(",").Long("seq")
				keyed := b.Values.Keyed(&b.Config.Map, cli.Value.Keyed(domain, domain))
				b.Flags.Keyed(keyed).Long("map")
			}, Run: func(context.Context, *config) error { return nil }}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatal(err)
			}
			result, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--" + tc.flag + "=" + tc.input}})
			if err == nil || len(result.Diagnostics) != 1 {
				t.Fatalf("err=%v diagnostics=%+v", err, result.Diagnostics)
			}
			if tc.known && result.Diagnostics[0].Code != cli.DiagnosticRemovedValue {
				t.Fatalf("diagnostic=%+v", result.Diagnostics[0])
			}
			var dest cli.ValueID
			for _, flag := range result.Flags {
				for _, id := range flag.Spellings {
					if result.FlagSpellings[id].Spelling.Text == "--"+tc.flag {
						dest = flag.Destination
					}
				}
			}
			v := result.Values[dest]
			if len(v.Candidates) != 1 {
				t.Fatalf("candidates=%v", v.Candidates)
			}
			c := result.ValueCandidates[v.Candidates[0]]
			check := func(id cli.ValueDomainEntryID, name string) {
				t.Helper()
				if name == "" {
					if id != 0 {
						t.Errorf("unestablished match=%v", id)
					}
					return
				}
				if entry, ok := result.ValueDomainEntries[id]; !ok || entry.Name != name {
					t.Errorf("match=%v entry=%+v want=%q", id, entry, name)
				}
			}
			name := ""
			if tc.known {
				name = "old"
			}
			switch tc.flag {
			case "scalar":
				check(c.DomainEntry, name)
				if c.Representation != nil {
					t.Error("failed scalar has representation")
				}
			case "seq":
				if len(c.Elements) != 3 {
					t.Fatalf("elements=%+v", c.Elements)
				}
				check(c.Elements[0].DomainEntry, "one")
				check(c.Elements[1].DomainEntry, name)
				check(c.Elements[2].DomainEntry, "")
				if c.Elements[1].Representation != nil || c.Elements[2].Representation != nil {
					t.Error("failed or unexamined element has representation")
				}
			case "map":
				if len(c.Entries) != 1 {
					t.Fatalf("entries=%+v", c.Entries)
				}
				if tc.component == 0 {
					check(c.Entries[0].Key.DomainEntry, name)
					check(c.Entries[0].Value.DomainEntry, "")
				} else {
					check(c.Entries[0].Key.DomainEntry, "one")
					check(c.Entries[0].Value.DomainEntry, name)
				}
			}
		})
	}
}

func TestDomainMatchIdentityInCallbackState(t *testing.T) {
	t.Parallel()
	type config struct{ Mode, Path string }
	var observed cli.ValueDomainEntryID
	calls := 0
	definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
		domain := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) { one := d.Value("one", "typed-one"); d.Alias("alias", one) })
		mode := b.Values.Value(&b.Config.Mode, domain)
		b.Flags.ValueFor(mode).Long("mode")
		b.Flags.String(&b.Config.Path).CompleteBy(func(_ context.Context, _ *config, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
			calls++
			state, ok := request.Dependencies.State(mode)
			if !ok || len(state.Contributors()) != 1 {
				t.Fatal("missing settled callback state")
			}
			observed = state.Contributors()[0].DomainEntry()
			return cli.CompletionContribution{}, nil
		}).From(mode).Long("path")
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	var want cli.ValueDomainEntryID
	for id, entry := range app.Schema().ValueDomainEntries {
		if entry.Name == "alias" {
			want = id
		}
	}
	request := cli.CompletionRequest{Args: []string{"--mode=alias", "--path", ""}, Cursor: cli.CompletionCursor{Argument: 2}}
	_, err = app.Complete(t.Context(), request)
	if err != nil || calls != 1 || want == 0 || observed != want {
		t.Fatalf("err=%v calls=%d observed=%v want=%v", err, calls, observed, want)
	}
}
