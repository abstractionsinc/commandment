package conformance

import (
	"context"
	"fmt"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestRepeatedResponsePhysicalSource(t *testing.T) {
	t.Parallel()
	type config struct{ Values []string }
	definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
		root.Dialect.ResponseFiles(true)
		values := root.Values.Sequence(&root.Config.Values, cli.Value.String())
		root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
			form.Sequence(values, "value", cli.Count.ZeroOrMore()).Greedy()
		})
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name         string
		args         []string
		wantLoads    int
		wantDistinct bool
	}{
		{"nested repeated key", []string{"@root"}, 3, false},
		{"separate accepted frames", []string{"@same", "@same"}, 2, false},
		{"distinct equal contents", []string{"@same", "@other"}, 2, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			loads := 0
			request := cli.InspectionRequest{Args: tc.args, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				text := "leaf"
				if r.Path == "root" {
					text = "@same @same"
				}
				return cli.ResponseFile{Key: r.Path, Content: []byte(text)}, nil
			}}}
			result, err := app.Inspect(t.Context(), request)
			if err != nil || result.Status != cli.InspectionStatusReady || loads != tc.wantLoads {
				t.Fatalf("status=%v loads=%d err=%v", result.Status, loads, err)
			}
			var origins []cli.InputOriginID
			var sources []cli.InputSourceID
			var parents []cli.InputOriginID
			for _, token := range result.Tokens {
				if token.Text != "leaf" {
					continue
				}
				origin, ok := result.Origins[token.Origin]
				if !ok || len(origin.Parents) != 1 {
					t.Fatalf("origin=%+v present=%v", origin, ok)
				}
				origins = append(origins, token.Origin)
				parents = append(parents, origin.Parents[0])
				sources = append(sources, origin.Span.Source)

			}
			if len(origins) != 2 || origins[0] == origins[1] || parents[0] == parents[1] {
				t.Fatalf("origin or parent identity lost: %v %v", origins, parents)
			}
			if distinct := sources[0] != sources[1]; distinct != tc.wantDistinct {
				t.Fatalf("physical source distinct=%v want %v", distinct, tc.wantDistinct)
			}
		})
	}
}

func TestRepeatedResponseFailureUsesAcceptedSource(t *testing.T) {
	t.Parallel()
	type config struct{ Values []string }
	definition := cli.Definition[config]{Name: "tool", Declare: func(root *cli.CommandBuilder[config]) {
		root.Dialect.ResponseFiles(true)
		values := root.Values.Sequence(&root.Config.Values, cli.Value.String())
		root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
			form.Sequence(values, "value", cli.Count.ZeroOrMore()).Greedy()
		})
	}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, second string
		same         bool
	}{{"accepted source", "alias", true}, {"independent source", "other", false}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			loads := 0
			access := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads++
				key := r.Path
				if key == "alias" {
					key = "same"
				}
				return cli.ResponseFile{Key: key, Content: []byte("leaf"), Revision: cli.Revision("r1")}, nil
			}}
			args := []string{"@same", "@" + tc.second}
			limits := cli.AnalysisLimits{ResponseFiles: cli.ResponseFileLimits{TotalTokens: 1}}
			request := cli.InspectionRequest{Args: args, Limits: limits, ResponseFiles: access}
			in, err := app.Inspect(t.Context(), request)
			if err == nil || loads != 2 || len(in.Diagnostics) != 1 || in.Diagnostics[0].Code != cli.DiagnosticResponseFileLimitExceeded {
				t.Fatalf("status=%v loads=%d diagnostics=%+v err=%v", in.Status, loads, in.Diagnostics, err)
			}
			var accepted cli.InputSourceID
			var present bool
			for _, token := range in.Tokens {
				if token.Text == "leaf" {
					accepted = in.Origins[token.Origin].Span.Source
					present = true
				}
			}
			if !present || in.Diagnostics[0].Span == nil {
				t.Fatalf("missing accepted token or span")
			}
			d := in.Diagnostics[0]
			if d.Span.Source != d.InputSource {
				t.Fatal("diagnostic source and span differ")
			}

			if (accepted == d.InputSource) != tc.same {
				t.Fatalf("source equality=%v want %v", accepted == d.InputSource, tc.same)
			}
			loads = 0
			completionRequest := cli.CompletionRequest{Args: append(args, ""), Cursor: cli.CompletionCursor{Argument: 2}, Limits: limits, ResponseFiles: access}
			out, err := app.Complete(t.Context(), completionRequest)
			if err == nil || !out.Partial || loads != 2 || len(out.Diagnostics) != 1 || out.Diagnostics[0].Code != cli.DiagnosticResponseFileLimitExceeded {
				t.Fatalf("Completion partial=%v loads=%d diagnostics=%+v err=%v", out.Partial, loads, out.Diagnostics, err)
			}
			count := 0
			for _, src := range out.Sources {
				if src.Kind == cli.InputKindResponseFile {
					count++
				}
			}
			want := 2
			if tc.same {
				want = 1
			}
			if count != want {
				t.Fatalf("Completion response sources=%d want %d", count, want)
			}
		})
	}
}

func TestRepeatedResponseRepairAndFailureSource(t *testing.T) {
	t.Parallel()
	type config struct {
		Bad, Good string
		Guard     bool
	}
	for _, same := range []bool{true, false} {
		for _, mode := range []string{"Run", "Inspect", "Complete"} {
			t.Run(fmt.Sprintf("same=%t/%s", same, mode), func(t *testing.T) {
				t.Parallel()
				parses, loads, runs := 0, 0, 0
				definition := cli.Definition[config]{Name: "tool", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.ResponseFiles(true)
					codec := cli.ValueCodec[string]{Name: "reject", Parse: func(v string) (string, error) {
						parses++
						return "", cli.Rejection.Message("bad", "bad value", cli.Rejection.At(0, 0, len(v)), cli.Rejection.ReplaceWith("fixed"))
					}, Format: func(v string) string { return v }, Snapshot: cli.Value.Assign[string]()}
					bad := root.Values.Value(&root.Config.Bad, codec)
					good := root.Values.String(&root.Config.Good)
					root.Flags.ValueFor(bad).Long("bad")
					root.Flags.ValueFor(good).Long("good")
					guard := root.Flags.Bool(&root.Config.Guard)
					guard.Long("guard")
					guard.AvailableWhen(root.When.Any(root.When.Resolved(bad), root.When.Resolved(good)))
				}, Run: func(context.Context, *config) error { runs++; return nil }}
				app, err := cli.Compile(definition)
				if err != nil {
					t.Fatal(err)
				}
				load := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
					loads++
					key := r.Path
					if same {
						key = "same"
					}
					return cli.ResponseFile{Key: key, Content: []byte("--bad=bad --good=ok --guard"), Revision: cli.Revision("r1")}, nil
				}}
				args := []string{"@first", "@second"}
				limits := cli.AnalysisLimits{Diagnostics: 8, ResponseFiles: cli.ResponseFileLimits{TotalTokens: 3}}
				var sources map[cli.InputSourceID]cli.InputSource
				var ds []cli.Diagnostic
				var repairs []cli.InputRepair
				switch mode {
				case "Run":
					request := cli.RunRequest{Args: args, Limits: limits, ResponseFiles: load}
					err = app.Run(t.Context(), request)
				case "Inspect":
					request := cli.InspectionRequest{Args: args, Limits: limits, ResponseFiles: load}
					in, e := app.Inspect(t.Context(), request)
					err = e
					sources, ds, repairs = in.Sources, in.Diagnostics, in.Repairs
				case "Complete":
					request := cli.CompletionRequest{Args: append(args, ""), Cursor: cli.CompletionCursor{Argument: 2}, Limits: limits, ResponseFiles: load}
					out, e := app.Complete(t.Context(), request)
					err = e
					sources, ds, repairs = out.Sources, out.Diagnostics, out.Repairs
				}
				if err == nil || parses != 1 || loads != 2 || runs != 0 {
					t.Fatalf("parses=%d loads=%d runs=%d err=%v", parses, loads, runs, err)
				}
				check := func(sources map[cli.InputSourceID]cli.InputSource, ds []cli.Diagnostic, repairs []cli.InputRepair) {
					t.Helper()
					if len(ds) != 2 || len(repairs) != 1 || ds[0].Code != cli.DiagnosticInvalidValue || ds[1].Code != cli.DiagnosticResponseFileLimitExceeded {
						t.Fatalf("diagnostics=%+v repairs=%+v", ds, repairs)
					}
					if ds[0].Span == nil || ds[1].Span == nil || len(repairs[0].Sources) != 1 || repairs[0].Sources[0].Source != ds[0].Span.Source {
						t.Fatalf("missing repair/source closure: %+v %+v", ds, repairs)
					}
					a, b := ds[0].Span.Source, ds[1].Span.Source
					if (a == b) != same {
						t.Fatalf("first/second diagnostic sources=%v %v keys=%q %q want same=%t", a, b, sources[a].Key, sources[b].Key, same)
					}
					n := 0
					for _, s := range sources {
						if s.Kind == cli.InputKindResponseFile {
							n++
						}
					}
					want := 2
					if same {
						want = 1
					}
					if n != want {
						t.Fatalf("response sources=%d want %d", n, want)
					}
				}
				if mode != "Run" {
					check(sources, ds, repairs)
				}
				report := cli.Diagnostics(err)
				check(report.Sources, report.Diagnostics, report.Repairs)
			})
		}
	}
}
