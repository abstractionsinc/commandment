package conformance

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Independent rejected components retain their own diagnostic participant and
// never link a peer's issue. A sensitive response-fork component remains
// redacted while its earlier successfully parsed argv peer stays unlinked.
func TestInspectionFailureParticipantsComposeMultipleIssuesAndResponseForks(t *testing.T) {
	t.Parallel()
	rejectingCodec := func(code string) cli.ValueCodec[int] {
		return cli.ValueCodec[int]{
			Name: code,
			Parse: func(text string) (int, error) {
				if text == "bad" || text == "nope" {
					return 0, cli.Rejection.Message(cli.InputRejectionCode(code), "invalid "+text, cli.Rejection.At(0, 0, len(text)))
				}
				return strconv.Atoi(text)
			},
			Format:   strconv.Itoa,
			Snapshot: cli.Value.Assign[int](),
		}
	}

	t.Run("multi issue", func(t *testing.T) {
		t.Parallel()
		type config struct{ First, Second int }
		definition := cli.Definition[config]{
			Name: "multi-issue",
			Declare: func(b *cli.CommandBuilder[config]) {
				b.Flags.ValueFor(b.Values.Value(&b.Config.First, rejectingCodec("first-value"))).Long("first")
				b.Flags.ValueFor(b.Values.Value(&b.Config.Second, rejectingCodec("second-value"))).Long("second")
			},
			Run: func(context.Context, *config) error { return nil },
		}
		app := clitest.Compile(t, definition)
		in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--first", "bad", "--second", "nope"}})
		if err == nil || len(in.Diagnostics) != 2 {
			t.Fatalf("multi-issue inspection = %v diagnostics=%+v", err, in.Diagnostics)
		}
		root := in.Commands[in.Selection.Command.Root]
		if len(root.Values) != 2 {
			t.Fatalf("root values = %v, want two", root.Values)
		}
		seen := map[string]int{}
		for _, valueID := range root.Values {
			value := in.Values[valueID]
			if len(value.Candidates) != 1 || len(value.Contributors) != 0 || len(value.Elements) != 0 || len(value.Entries) != 0 {
				t.Fatalf("failed value published partial state: %+v", value)
			}
			candidate := in.ValueCandidates[value.Candidates[0]]
			if candidate.Disposition != cli.ValueCandidateDispositionRejected || len(candidate.DiagnosticIndexes) != 1 || candidate.Input == nil {
				t.Fatalf("candidate participant = %+v", candidate)
			}
			index := candidate.DiagnosticIndexes[0]
			if index < 0 || index >= len(in.Diagnostics) || in.Diagnostics[index].Input != candidate.Input.Text {
				t.Fatalf("candidate linked wrong diagnostic: %+v diagnostics=%+v", candidate, in.Diagnostics)
			}
			if in.Diagnostics[index].Rejection == nil {
				t.Fatalf("structured rejection lost: %+v", in.Diagnostics[index])
			}
			seen[candidate.Input.Text] = index
		}
		if seen["bad"] == seen["nope"] || len(seen) != 2 {
			t.Fatalf("component participants collapse: %v", seen)
		}
	})

	t.Run("sensitive response fork", func(t *testing.T) {
		t.Parallel()
		type config struct{ Values []int }
		definition := cli.Definition[config]{
			Name: "response-fork",
			Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.ResponseFiles(true)
				value := b.Values.Sequence(&b.Config.Values, rejectingCodec("response-value"))
				value.Sensitive()
				b.Flags.Sequence(value).DelimitedBy(",").Long("v")
			},
			Run: func(context.Context, *config) error { return nil },
		}
		app := clitest.Compile(t, definition)
		request := cli.InspectionRequest{
			Args: []string{"--v", "1", "--v", "@source"},
			ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: "source", Content: []byte("bad"), Sensitive: true}, nil
			}},
		}
		in, err := app.Inspect(t.Context(), request)
		if err == nil || len(in.Diagnostics) != 1 {
			t.Fatalf("response-fork inspection = %v diagnostics=%+v", err, in.Diagnostics)
		}
		diagnostic := in.Diagnostics[0]
		if !diagnostic.Sensitive || !diagnostic.InputRedacted || diagnostic.Input != "" {
			t.Fatalf("sensitive participant disclosed: %+v", diagnostic)
		}
		if _, ok := in.Sources[diagnostic.InputSource]; !ok || in.Sources[diagnostic.InputSource].Kind != cli.InputKindResponseFile {
			t.Fatalf("participant source = %+v", in.Sources[diagnostic.InputSource])
		}
		root := in.Commands[in.Selection.Command.Root]
		value := in.Values[root.Values[0]]
		if value.State != cli.ResolutionStateFailed || len(value.Contributors) != 0 || len(value.Elements) != 0 {
			t.Fatalf("failed sequence published partial state: %+v", value)
		}
		if len(value.Candidates) != 2 {
			t.Fatalf("candidates = %v, want one per source fork", value.Candidates)
		}
		rejected := 0
		for _, id := range value.Candidates {
			candidate := in.ValueCandidates[id]
			if candidate.Disposition != cli.ValueCandidateDispositionRejected {
				continue
			}
			rejected++
			if !candidate.Sensitive || len(candidate.Elements) != 1 {
				t.Fatalf("rejected candidate lost its exact component: %+v", candidate)
			}
			component := candidate.Elements[0]
			if component.Input == nil || !component.Input.Redacted || component.Input.Text != "" || !component.Sensitive {
				t.Fatalf("rejected component input not redacted: %+v", component.Input)
			}
			if len(component.DiagnosticIndexes) != 1 || component.DiagnosticIndexes[0] != 0 ||
				len(candidate.DiagnosticIndexes) != 1 || candidate.DiagnosticIndexes[0] != 0 {
				t.Fatalf("rejected component linked wrong issue: candidate=%+v component=%+v", candidate, component)
			}
		}
		if rejected != 1 || strings.Contains(diagnostic.Message, "bad") {
			t.Fatalf("rejected participants=%d diagnostic=%+v", rejected, diagnostic)
		}
		report := cli.Diagnostics(err)
		if len(report.Diagnostics) != 1 || !report.Diagnostics[0].Sensitive || report.Diagnostics[0].Input != "" {
			t.Fatalf("standalone report differs: %+v", report.Diagnostics)
		}
		if !errors.Is(err, context.Canceled) && strings.Contains(err.Error(), "bad") {
			t.Fatalf("failure text disclosed protected input: %v", err)
		}
	})
}

// Prerequisite settlement order and final domain-failure order can differ.
// Every retained candidate must refer to its own diagnostic after budgeting.
func TestInspectionPrerequisiteDiagnosticIdentity(t *testing.T) {
	t.Parallel()
	type config struct {
		A, B, DA, DB, Other string
		Early, Guard        bool
	}
	aErr, bErr := errors.New("A failed"), errors.New("B failed")
	definition := cli.Definition[config]{Name: "tool", Declare: func(r *cli.CommandBuilder[config]) {
		codec := func(name string, cause error) cli.ValueCodec[string] {
			return cli.ValueCodec[string]{Name: name, Parse: func(string) (string, error) { return "", cause }, Format: func(s string) string { return s }, Snapshot: cli.Value.Assign[string]()}
		}
		a := r.Values.Value(&r.Config.A, codec("a", aErr))
		r.Flags.ValueFor(a).Long("a")
		b := r.Values.Value(&r.Config.B, codec("b", bErr))
		r.Flags.ValueFor(b).Long("b")
		o := r.Values.String(&r.Config.Other)
		r.Flags.ValueFor(o).Long("other")
		early := r.Flags.Bool(&r.Config.Early)
		early.Long("early")
		early.AvailableWhen(r.When.Any(r.When.Resolved(a), r.When.Resolved(o)))
		blocked := func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
			panic("blocked domain invoked")
		}
		db := r.Values.Value(&r.Config.DB, r.Values.Domain(blocked, b))
		r.Flags.ValueFor(db).Long("db")
		da := r.Values.Value(&r.Config.DA, r.Values.Domain(blocked, a))
		r.Flags.ValueFor(da).Long("da")
		guard := r.Flags.Bool(&r.Config.Guard)
		guard.Long("guard")
		guard.AvailableWhen(r.When.Any(r.When.Resolved(da), r.When.Resolved(db), r.When.Resolved(o)))
	}}
	app := clitest.Compile(t, definition)
	args := []string{"--a=badA", "--other=ok", "--early", "--b=badB", "--db=bad", "--da=bad", "--guard"}
	for _, limit := range []int{1, 2, 8} {
		t.Run(strconv.Itoa(limit), func(t *testing.T) {
			request := cli.InspectionRequest{Args: args, Limits: cli.AnalysisLimits{Diagnostics: limit}}
			in, err := app.Inspect(t.Context(), request)
			want := min(limit, 2)
			if !errors.Is(err, aErr) || errors.Is(err, bErr) != (limit > 1) || in.Truncated != (limit == 1) || len(in.Diagnostics) != want {
				t.Fatalf("limit %d: causes=%v diagnostics=%+v truncated=%v", limit, err, in.Diagnostics, in.Truncated)
			}
			seen := make(map[string]bool)
			for _, candidate := range in.ValueCandidates {
				if candidate.Input == nil || (candidate.Input.Text != "badA" && candidate.Input.Text != "badB") {
					continue
				}
				if len(candidate.DiagnosticIndexes) != 1 {
					t.Fatalf("unlinked candidate: %+v", candidate)
				}
				index := candidate.DiagnosticIndexes[0]
				if index < 0 || index >= len(in.Diagnostics) || in.Diagnostics[index].Input != candidate.Input.Text || in.Diagnostics[index].Declaration != candidate.Declaration {
					t.Fatalf("wrong diagnostic: %+v diagnostics=%+v", candidate, in.Diagnostics)
				}
				seen[candidate.Input.Text] = true
			}
			if len(seen) != want {
				t.Fatalf("missing accepted candidates: %v", seen)
			}
		})
	}
}

// A decisive condition can settle two failed candidates before a successful
// response include promotes them. Later acquisition failure must retain their
// distinct diagnostic relations without repeating either parser.
func TestFailureParticipantAcrossResponsePromotion(t *testing.T) {
	t.Parallel()
	for _, promotions := range []int{0, 1, 2} {
		t.Run(strconv.Itoa(promotions), func(t *testing.T) {
			t.Parallel()
			type config struct {
				First, Second, Peer string
				Guard               bool
			}
			firstErr := errors.New("first parser failure")
			secondErr := errors.New("second parser failure")
			loadErr := errors.New("response acquisition failure")
			var firstCalls, secondCalls, runs int
			firstCodec := cli.ValueCodec[string]{
				Name:     "first-value",
				Parse:    func(string) (string, error) { firstCalls++; return "", firstErr },
				Format:   func(s string) string { return s },
				Snapshot: cli.Value.Assign[string](),
			}
			secondCodec := cli.ValueCodec[string]{
				Name:     "second-value",
				Parse:    func(string) (string, error) { secondCalls++; return "", secondErr },
				Format:   func(s string) string { return s },
				Snapshot: cli.Value.Assign[string](),
			}
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{Disabled: true},
				Declare: func(b *cli.CommandBuilder[config]) {
					b.Dialect.ResponseFiles(true)
					first := b.Values.Value(&b.Config.First, firstCodec)
					b.Flags.ValueFor(first).Long("first")
					second := b.Values.Value(&b.Config.Second, secondCodec)
					b.Flags.ValueFor(second).Long("second")
					peer := b.Values.String(&b.Config.Peer)
					b.Flags.ValueFor(peer).Long("peer")
					guard := b.Flags.Bool(&b.Config.Guard)
					guard.Long("guard")
					guard.AvailableWhen(b.When.Any(b.When.Resolved(first), b.When.Resolved(second), b.When.Resolved(peer)))
				},
				Run: func(context.Context, *config) error { runs++; return nil },
			}
			app := clitest.Compile(t, definition)
			args := []string{"--first=left", "--second=right", "--peer=good", "--guard"}
			var wantLoads []string
			for i := range promotions {
				path := "empty" + strconv.Itoa(i)
				args = append(args, "@"+path)
				wantLoads = append(wantLoads, path)
			}
			args = append(args, "@missing", "@unreachable")
			wantLoads = append(wantLoads, "missing")
			var loads []string
			load := func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
				loads = append(loads, request.Path)
				if request.Path == "missing" {
					return cli.ResponseFile{}, loadErr
				}
				return cli.ResponseFile{Key: request.Path}, nil
			}
			request := cli.InspectionRequest{
				Args:          args,
				Limits:        cli.AnalysisLimits{Diagnostics: 8},
				ResponseFiles: cli.ResponseFileAccess{Load: load},
			}
			proof := clitest.Inspect(t.Context(), app, request)
			first := clitest.DiagnosticAt(0)
			second := clitest.DiagnosticAt(1)
			loader := clitest.DiagnosticAt(2)
			proof.Require(t, clitest.InspectionRejected(), clitest.FailsWith(
				clitest.DiagnosticsExactly(first, second, loader),
				first.Code(cli.DiagnosticInputParserFailure),
				second.Code(cli.DiagnosticInputParserFailure),
				loader.Code(cli.DiagnosticResponseFileLoadFailure),
			))
			in, err := proof.Inspection()
			if firstCalls != 1 || secondCalls != 1 || runs != 0 || !slices.Equal(loads, wantLoads) {
				t.Fatalf("parsers=%d/%d runs=%d loads=%v, want 1/1/0/%v", firstCalls, secondCalls, runs, loads, wantLoads)
			}
			for _, cause := range []error{firstErr, secondErr, loadErr} {
				if !errors.Is(err, cause) {
					t.Fatalf("missing cause %v in %v", cause, err)
				}
			}
			if in.Truncated || len(in.Diagnostics) != 3 {
				t.Fatalf("inspection truncated=%t diagnostics=%+v, want complete three diagnostics", in.Truncated, in.Diagnostics)
			}
			if in.Diagnostics[0].Code != cli.DiagnosticInputParserFailure || in.Diagnostics[1].Code != cli.DiagnosticInputParserFailure || in.Diagnostics[2].Code != cli.DiagnosticResponseFileLoadFailure {
				t.Fatalf("unexpected inspection diagnostic order: %+v", in.Diagnostics)
			}
			seen := map[string]int{}
			peerSeen := false
			for _, candidate := range in.ValueCandidates {
				if candidate.Input == nil {
					continue
				}
				switch candidate.Input.Text {
				case "left", "right":
					if candidate.Disposition != cli.ValueCandidateDispositionRejected || len(candidate.DiagnosticIndexes) != 1 {
						t.Fatalf("missing rejected participant: %+v", candidate)
					}
					index := candidate.DiagnosticIndexes[0]
					if index < 0 || index >= 2 || in.Diagnostics[index].Input != candidate.Input.Text || in.Diagnostics[index].Declaration != candidate.Declaration {
						t.Fatalf("wrong participant relation: %+v diagnostics=%+v", candidate, in.Diagnostics)
					}
					diagnostic := in.Diagnostics[index]
					if len(candidate.Origins) != 1 || !slices.Equal(candidate.Origins, diagnostic.Origins) {
						t.Fatalf("accepted candidate and diagnostic split one origin: %v / %v", candidate.Origins, diagnostic.Origins)
					}
					origin, present := in.Origins[candidate.Origins[0]]
					if !present || origin.Span.Source != diagnostic.InputSource || in.Sources[origin.Span.Source].Kind != cli.InputKindArguments || origin.Span.Entry != index {
						t.Fatalf("wrong accepted source/span: %+v diagnostic=%+v", origin, diagnostic)
					}
					if _, duplicate := seen[candidate.Input.Text]; duplicate {
						t.Fatalf("duplicate candidate: %+v", candidate)
					}
					seen[candidate.Input.Text] = index
				case "good":
					if peerSeen || len(candidate.DiagnosticIndexes) != 0 {
						t.Fatalf("successful peer has unexpected identity or diagnostics: %+v", candidate)
					}
					peerSeen = true
				}
			}
			proof.Require(t, clitest.FailsWith(clitest.DiagnosticsExactly(first, second, loader)),
				clitest.InspectionObservedInputSourcesExactly(cli.InputKindArguments, clitest.InputSource(cli.InputKindArguments)))
			// A separately detached report has its own IDs, but the two failures
			// still refer to the same argument-vector source within that report.
			report := cli.Diagnostics(err)
			if len(report.Diagnostics) != 3 || len(report.Sources) != 1 || len(report.Origins) != 2 ||
				len(report.Diagnostics[0].Origins) != 1 || len(report.Diagnostics[1].Origins) != 1 ||
				report.Diagnostics[0].InputSource != report.Diagnostics[1].InputSource ||
				report.Diagnostics[0].Origins[0] == report.Diagnostics[1].Origins[0] {
				t.Fatalf("detached report duplicated or collapsed provenance: %+v", report)
			}
			clitest.Diagnostics(err).Require(t, clitest.DiagnosticInputGraphClosed())
			if len(seen) != 2 || seen["left"] != 0 || seen["right"] != 1 || !peerSeen {
				t.Fatalf("participant links=%v peer=%t, want left:0 right:1 and unlinked peer", seen, peerSeen)
			}
		})
	}
}

// A rejected response acquisition must not alias already accepted sources,
// even when response revisions coincide. The accepted rejection's repair and
// participant still refer to the same physical input before and after failure.
func TestInspectionFailurePreservesAcceptedRepairAndDisjointResponseSource(t *testing.T) {
	t.Parallel()
	for _, fail := range []bool{false, true} {
		t.Run(strconv.FormatBool(fail), func(t *testing.T) {
			t.Parallel()
			type config struct {
				Bad, Good string
				Guard     bool
			}
			cause := errors.New("nested load failed")
			parseCalls := 0
			definition := cli.Definition[config]{
				Name: "tool",
				Help: cli.HelpConfig{
					Disabled: true,
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					root.Dialect.ResponseFiles(true)
					codec := cli.ValueCodec[string]{
						Name: "reject",
						Parse: func(value string) (string, error) {
							parseCalls++
							return "", cli.Rejection.Message("bad", "bad value", cli.Rejection.At(0, 0, len(value)), cli.Rejection.ReplaceWith("fixed"))
						},
						Format:   func(value string) string { return value },
						Snapshot: cli.Value.Assign[string](),
					}
					bad := root.Values.Value(&root.Config.Bad, codec)
					good := root.Values.String(&root.Config.Good)
					root.Flags.ValueFor(bad).Long("bad")
					root.Flags.ValueFor(good).Long("good")
					guard := root.Flags.Bool(&root.Config.Guard)
					guard.Long("guard")
					guard.AvailableWhen(root.When.Any(root.When.Resolved(bad), root.When.Resolved(good)))
				},
			}
			app := clitest.Compile(t, definition)
			args := []string{"--bad=bad-text", "--good=ok", "--guard", "@first"}
			if fail {
				args = append(args, "@outer")
			}
			request := cli.InspectionRequest{
				Args: args,
				ResponseFiles: cli.ResponseFileAccess{
					Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
						switch r.Path {
						case "first":
							return cli.ResponseFile{
								Key:      "first",
								Revision: cli.Revision("same"),
							}, nil
						case "outer":
							return cli.ResponseFile{
								Key:      "outer",
								Revision: cli.Revision("same"),
								Content:  []byte("@missing"),
							}, nil
						default:
							return cli.ResponseFile{}, cause
						}
					},
				},
			}
			proof := clitest.Inspect(t.Context(), app, request)
			invalid := clitest.DiagnosticAt(0)
			expected := []clitest.DiagnosticLocator{invalid}
			if fail {
				expected = append(expected, clitest.DiagnosticAt(1))
			}
			proof.Require(t, clitest.InspectionRejected(), clitest.FailsWith(clitest.DiagnosticsExactly(expected...), invalid.Code(cli.DiagnosticInvalidValue)))
			got, err := proof.Inspection()
			if parseCalls != 1 || errors.Is(err, cause) != fail || len(got.Repairs) != 1 {
				t.Fatalf("parses=%d err=%v repairs=%+v", parseCalls, err, got.Repairs)
			}
			d := got.Diagnostics[0]
			if d.Rejection == nil || len(d.Rejection.Spans) != 1 || d.Span == nil || len(d.Origins) != 1 || len(d.RepairIndexes) != 1 {
				t.Fatalf("invalid value lacks exact provenance: %+v", d)
			}
			o := got.Origins[d.Origins[0]]
			if d.Span.Source != d.InputSource || o.Span.Source != d.InputSource || got.Sources[d.InputSource].Kind != cli.InputKindArguments {
				t.Fatalf("accepted provenance split: %+v / %+v", d, o)
			}
			matches := 0
			for _, candidate := range got.ValueCandidates {
				if candidate.Input != nil && candidate.Input.Text == "bad-text" {
					matches++
					if !slices.Equal(candidate.Origins, d.Origins) || !slices.Equal(candidate.DiagnosticIndexes, []int{0}) {
						t.Fatalf("participant split: %+v / %+v", candidate, d)
					}
				}
			}
			if matches != 1 {
				t.Fatalf("rejected participants=%d", matches)
			}
			repair := got.Repairs[d.RepairIndexes[0]]
			if len(repair.Sources) != 1 || repair.Sources[0].Source != d.InputSource || len(repair.Sources[0].TextEdits) != 1 || repair.Sources[0].TextEdits[0].Span != d.Rejection.Spans[0] {
				t.Fatalf("repair lost exact source: %+v", repair)
			}
			var argv, first, outer int
			for _, source := range got.Sources {
				switch {
				case source.Kind == cli.InputKindArguments:
					argv++
				case source.Key == "first":
					first++
				case source.Key == "outer":
					outer++
				}
			}
			wantOuter := 0
			if fail {
				wantOuter = 1
			}
			if argv != 1 || first != 1 || outer != wantOuter {
				t.Fatalf("source graph: %+v", got.Sources)
			}
			if fail {
				f := got.Diagnostics[1]
				source := got.Sources[f.InputSource]
				if f.Code != cli.DiagnosticResponseFileLoadFailure || f.Span == nil || f.Span.Source != source.ID || source.Key != "outer" || source.Revision != cli.Revision("same") {
					t.Fatalf("rejected source aliased: %+v / %+v", f, source)
				}
			}
			clitest.Diagnostics(err).Require(t, clitest.DiagnosticInputGraphClosed())
		})
	}
}
