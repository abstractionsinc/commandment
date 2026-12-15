package conformance

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type responseRepairConfig struct{ Code string }

// A rejection raised by text inside an acquired response source repairs that
// exact child source and its verified revision, not a phantom response model.
func TestResponseFileRejectionRepairTargetsExactVerifiedChildSource(t *testing.T) {
	t.Parallel()
	app := responseRepairApp(t)
	revision := cli.Revision("child-r1")
	request := cli.InspectionRequest{
		Args: []string{"@one"},
		ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, _ cli.ResponseFileRequest) (cli.ResponseFile, error) {
			return cli.ResponseFile{
				Key:      "one",
				Location: "virtual:one",
				Revision: revision,
				Content:  []byte("ZZ"),
			}, nil
		}},
	}
	_, err := app.Inspect(t.Context(), request)
	if err == nil {
		t.Fatal("Inspect() error = nil")
	}
	report := cli.Diagnostics(err)
	if len(report.Diagnostics) != 1 || len(report.Repairs) != 1 {
		t.Fatalf("Diagnostics/Repairs = %d/%d, want 1/1", len(report.Diagnostics), len(report.Repairs))
	}
	repair := report.Repairs[0]
	if repair.PreservesMeaning || len(repair.Sources) != 1 {
		t.Fatalf("repair = %#v, want one unproven single-source alternative", repair)
	}
	sourceRepair := repair.Sources[0]
	source, present := report.Sources[sourceRepair.Source]
	if !present || source.Kind != cli.InputKindResponseFile || source.Revision != revision ||
		source.Key != "one" || source.Location != "virtual:one" {
		t.Fatalf("repair source = %#v present=%t, want exact verified child source", source, present)
	}
	if len(sourceRepair.EntryEdits) != 0 || len(sourceRepair.TextEdits) != 1 {
		t.Fatalf("source repair = %#v, want one flat-text edit", sourceRepair)
	}
	edit := sourceRepair.TextEdits[0]
	if edit.Span.Source != sourceRepair.Source || edit.Span.Entry != -1 ||
		edit.Span.Start.Offset != 0 || edit.Span.End.Offset != 2 {
		t.Fatalf("edit span = %#v, want flat child bytes 0..2", edit.Span)
	}
	if len(edit.Replacement) != 1 || edit.Replacement[0].Literal != "A1" || edit.Replacement[0].Copy != nil {
		t.Fatalf("replacement = %#v, want exact literal A1", edit.Replacement)
	}
	report.Repairs[0].Sources[0].TextEdits[0].Replacement[0].Literal = "mutated"
	fresh := cli.Diagnostics(err)
	if fresh.Repairs[0].Sources[0].TextEdits[0].Replacement[0].Literal != "A1" {
		t.Fatalf("Diagnostics() shared mutable repair state: %#v", fresh.Repairs[0])
	}
	originals := make(map[cli.InputSourceID]repairSourceContent, len(report.Sources))
	for id, candidate := range report.Sources {
		switch candidate.Kind {
		case cli.InputKindArguments:
			originals[id] = repairSourceContent{entries: []string{"@one"}}
		case cli.InputKindResponseFile:
			originals[id] = repairSourceContent{flat: "ZZ"}
		default:
			t.Fatalf("unexpected source kind %v", candidate.Kind)
		}
	}
	applied, applyErr := applyRepair(report.Sources, originals, fresh.Repairs[0])
	if applyErr != nil {
		t.Fatalf("product repair failed independent model validation: %v", applyErr)
	}
	if got := applied[sourceRepair.Source]; got != "A1" {
		t.Fatalf("applied product repair = %q, want exact child replacement A1", got)
	}
}

// Grammar tokens can move or disappear during expansion. The repair still
// addresses the unchanged physical argv entry and revision.
func TestResponseExpansionPreservesOriginalArgumentRepair(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		args  []string
		entry int
	}{
		{name: "direct", args: []string{"ZZ"}},
		{name: "empty before", args: []string{"@empty", "ZZ"}, entry: 1},
		{name: "empty after", args: []string{"ZZ", "@empty"}},
		{name: "two empty before", args: []string{"@empty", "@empty", "ZZ"}, entry: 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			app := responseRepairApp(t)
			access := cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: "empty", Content: []byte(" ")}, nil
			}}
			for _, protocol := range []string{"Run", "Inspect"} {
				t.Run(protocol, func(t *testing.T) {
					var err error
					if protocol == "Run" {
						request := cli.RunRequest{Args: tc.args, ResponseFiles: access}
						err = app.Run(t.Context(), request)
					} else {
						var inspection cli.Inspection
						request := cli.InspectionRequest{Args: tc.args, ResponseFiles: access}
						inspection, err = app.Inspect(t.Context(), request)
						if len(inspection.Diagnostics) != 1 || len(inspection.Repairs) != 1 || !slices.Equal(inspection.Diagnostics[0].RepairIndexes, []int{0}) {
							t.Fatalf("inspection diagnostics/repairs = %d/%d, want one linked repair", len(inspection.Diagnostics), len(inspection.Repairs))
						}
						item := inspection.Diagnostics[0]
						if item.Span == nil || item.Span.Entry != tc.entry || len(item.Origins) != 1 || inspection.Origins[item.Origins[0]].Span.Source != item.Span.Source {
							t.Fatalf("inspection diagnostic coordinates = %#v", item)
						}
						found := false
						for _, token := range inspection.Tokens {
							if token.Text == "ZZ" && token.Origin == item.Origins[0] {
								found = true
							}
						}
						if !found {
							t.Fatalf("diagnostic origins = %v; tokens = %+v", item.Origins, inspection.Tokens)
						}
						applied, applyErr := applyRepair(inspection.Sources, map[cli.InputSourceID]repairSourceContent{item.Span.Source: {entries: slices.Clone(tc.args)}}, inspection.Repairs[0])
						want := slices.Clone(tc.args)
						want[tc.entry] = "A1"
						if applyErr != nil || applied[item.Span.Source] != strings.Join(want, "\x00") {
							t.Fatalf("apply inspection repair: %q, %v; want %q", applied[item.Span.Source], applyErr, strings.Join(want, "\x00"))
						}
					}
					report := cli.Diagnostics(err)
					if err == nil || len(report.Diagnostics) != 1 || len(report.Repairs) != 1 {
						t.Fatalf("error = %v; diagnostics/repairs = %d/%d, want rejection with one repair", err, len(report.Diagnostics), len(report.Repairs))
					}
					diagnostic := report.Diagnostics[0]
					repair := report.Repairs[0]
					if diagnostic.Span == nil || len(repair.Sources) != 1 || len(repair.Sources[0].TextEdits) != 1 {
						t.Fatalf("diagnostic span = %v, repair = %#v", diagnostic.Span, repair)
					}
					edit := repair.Sources[0].TextEdits[0]
					if edit.Span != *diagnostic.Span || edit.Span.Entry != tc.entry || edit.Span.Start.Offset != 0 || edit.Span.End.Offset != 2 || report.Sources[edit.Span.Source].Kind != cli.InputKindArguments {
						t.Fatalf("edit = %#v; want original argument %d bytes 0..2", edit, tc.entry)
					}
					originals := map[cli.InputSourceID]repairSourceContent{edit.Span.Source: {entries: slices.Clone(tc.args)}}
					applied, applyErr := applyRepair(report.Sources, originals, repair)
					want := slices.Clone(tc.args)
					want[tc.entry] = "A1"
					if applyErr != nil || applied[edit.Span.Source] != strings.Join(want, "\x00") {
						t.Fatalf("apply original snapshot: %q, %v; want %q", applied[edit.Span.Source], applyErr, strings.Join(want, "\x00"))
					}
				})
			}
		})
	}
}

// Independent repair-model control: a multi-source repair may edit one source
// and carry a copy/precondition-only source; Copy is verbatim bytes, and
// overlapping edits are structurally rejected.
func TestInputRepairModelRequiresNonOverlapAndVerbatimVerifiedCopies(t *testing.T) {
	t.Parallel()
	app := responseRepairApp(t)
	const opaque = "q\"uote\\ téxt"
	request := cli.InspectionRequest{
		Args: []string{opaque, "@one"},
		ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, _ cli.ResponseFileRequest) (cli.ResponseFile, error) {
			return cli.ResponseFile{
				Key:      "one",
				Revision: cli.Revision("child-r1"),
				Content:  []byte("ZZ"),
			}, nil
		}},
	}
	_, err := app.Inspect(t.Context(), request)
	if err == nil {
		t.Fatal("Inspect() error = nil")
	}
	report := cli.Diagnostics(err)
	var argvID, responseID cli.InputSourceID
	for id, source := range report.Sources {
		switch source.Kind {
		case cli.InputKindArguments:
			argvID = id
		case cli.InputKindResponseFile:
			responseID = id
		default:
			t.Fatalf("unexpected source kind %v", source.Kind)
		}
	}
	if argvID == (cli.InputSourceID{}) || responseID == (cli.InputSourceID{}) {
		t.Fatalf("report sources = %#v, want arguments and response sources", report.Sources)
	}
	if report.Sources[argvID].Revision == (cli.InputRevision{}) ||
		report.Sources[responseID].Revision == (cli.InputRevision{}) {
		t.Fatalf("verified source revisions = %#v", report.Sources)
	}

	originals := map[cli.InputSourceID]repairSourceContent{
		argvID: {
			entries: []string{opaque, "@one"},
		},
		responseID: {
			flat: "ZZ",
		},
	}
	copySpan := cli.InputSpan{
		Source: argvID,
		Entry:  0,
		Start:  cli.InputPosition{Offset: 0},
		End:    cli.InputPosition{Offset: len(opaque)},
	}
	multiSource := cli.InputRepair{
		Sources: []cli.InputRepairSource{
			{
				Source: responseID,
				TextEdits: []cli.InputTextEdit{{
					Span: cli.InputSpan{
						Source: responseID,
						Entry:  -1,
						Start:  cli.InputPosition{Offset: 0},
						End:    cli.InputPosition{Offset: 2},
					},
					Replacement: cli.InputReplacement{
						{Literal: "A1"},
						{Copy: &copySpan},
					},
				}},
			},
			{Source: argvID}, // copy/precondition-only source with no edits
		},
	}
	applied, err := applyRepair(report.Sources, originals, multiSource)
	if err != nil {
		t.Fatalf("multi-source repair application error = %v", err)
	}
	if got, want := applied[responseID], "A1"+opaque; got != want {
		t.Fatalf("verbatim copy result = %q, want %q", got, want)
	}
	if got := applied[argvID]; got != opaque+"\x00@one" {
		t.Fatalf("precondition-only source changed: %q", got)
	}

	overlapping := cli.InputRepair{Sources: []cli.InputRepairSource{{
		Source: responseID,
		TextEdits: []cli.InputTextEdit{
			{
				Span: cli.InputSpan{Source: responseID, Entry: -1, Start: cli.InputPosition{Offset: 0}, End: cli.InputPosition{Offset: 2}},
				Replacement: cli.InputReplacement{
					{Literal: "first"},
				},
			},
			{
				Span: cli.InputSpan{Source: responseID, Entry: -1, Start: cli.InputPosition{Offset: 1}, End: cli.InputPosition{Offset: 2}},
				Replacement: cli.InputReplacement{
					{Literal: "second"},
				},
			},
		},
	}}}
	if _, err := applyRepair(report.Sources, originals, overlapping); !errors.Is(err, errOverlappingRepairEdits) {
		t.Fatalf("overlapping edit error = %v, want structural rejection", err)
	}

	unverified := report.Sources
	unverifiedSource := unverified[argvID]
	unverifiedSource.Revision = cli.InputRevision{}
	unverified[argvID] = unverifiedSource
	if _, err := applyRepair(unverified, originals, multiSource); !errors.Is(err, errUnverifiedRepairSource) {
		t.Fatalf("unverified copy source error = %v, want revision rejection", err)
	}
}

var (
	errOverlappingRepairEdits = errors.New("overlapping repair edits")
	errUnverifiedRepairSource = errors.New("unverified repair source")
)

type repairSourceContent struct {
	entries []string
	flat    string
}

// applyRepair independently validates and applies one complete repair
// alternative to verified original snapshots. It is deliberately test-local:
// the production frontend does not apply repairs.
func applyRepair(
	sources map[cli.InputSourceID]cli.InputSource,
	originals map[cli.InputSourceID]repairSourceContent,
	repair cli.InputRepair,
) (map[cli.InputSourceID]string, error) {
	result := make(map[cli.InputSourceID]string, len(originals))
	for id, content := range originals {
		result[id] = content.text()
	}
	for _, sourceRepair := range repair.Sources {
		source, present := sources[sourceRepair.Source]
		if !present || source.ID != sourceRepair.Source || source.Revision == (cli.InputRevision{}) {
			return nil, fmt.Errorf("%w: source %v", errUnverifiedRepairSource, sourceRepair.Source)
		}
		content, present := originals[sourceRepair.Source]
		if !present {
			return nil, fmt.Errorf("%w: source %v", errUnverifiedRepairSource, sourceRepair.Source)
		}
		textEdits := append([]cli.InputTextEdit(nil), sourceRepair.TextEdits...)
		slices.SortStableFunc(textEdits, func(left, right cli.InputTextEdit) int {
			return cmp.Or(
				cmp.Compare(left.Span.Entry, right.Span.Entry),
				cmp.Compare(left.Span.Start.Offset, right.Span.Start.Offset),
				cmp.Compare(left.Span.End.Offset, right.Span.End.Offset),
			)
		})
		for index, edit := range textEdits {
			if edit.Span.Source != sourceRepair.Source ||
				edit.Span.Start.Offset < 0 || edit.Span.End.Offset < edit.Span.Start.Offset {
				return nil, fmt.Errorf("invalid text edit: %#v", edit)
			}
			if content.flat != "" {
				if edit.Span.Entry != -1 || edit.Span.End.Offset > len(content.flat) {
					return nil, fmt.Errorf("invalid flat text edit: %#v", edit)
				}
			} else {
				if edit.Span.Entry < 0 || edit.Span.Entry >= len(content.entries) ||
					edit.Span.End.Offset > len(content.entries[edit.Span.Entry]) {
					return nil, fmt.Errorf("invalid entry text edit: %#v", edit)
				}
			}
			if index > 0 && textEdits[index-1].Span.Entry == edit.Span.Entry &&
				textEdits[index-1].Span.End.Offset > edit.Span.Start.Offset {
				return nil, fmt.Errorf("%w: %#v overlaps %#v", errOverlappingRepairEdits, textEdits[index-1].Span, edit.Span)
			}
		}
		entryEdits := append([]cli.InputEntryEdit(nil), sourceRepair.EntryEdits...)
		slices.SortStableFunc(entryEdits, func(left, right cli.InputEntryEdit) int {
			return cmp.Or(cmp.Compare(left.Start, right.Start), cmp.Compare(left.End, right.End))
		})
		for index, edit := range entryEdits {
			if content.flat != "" || edit.Start < 0 || edit.End < edit.Start || edit.End > len(content.entries) {
				return nil, fmt.Errorf("invalid entry edit: %#v", edit)
			}
			if index > 0 && entryEdits[index-1].End > edit.Start {
				return nil, fmt.Errorf("%w: %#v overlaps %#v", errOverlappingRepairEdits, entryEdits[index-1], edit)
			}
		}
		for _, textEdit := range textEdits {
			for _, entryEdit := range entryEdits {
				if entryEdit.Start <= textEdit.Span.Entry && textEdit.Span.Entry < entryEdit.End {
					return nil, fmt.Errorf("text edit targets replaced entry: %#v", textEdit)
				}
			}
			replacement, err := applyReplacement(sources, originals, textEdit.Replacement)
			if err != nil {
				return nil, err
			}
			if content.flat != "" {
				result[sourceRepair.Source] = content.flat[:textEdit.Span.Start.Offset] + replacement + content.flat[textEdit.Span.End.Offset:]
				content.flat = result[sourceRepair.Source]
				originals[sourceRepair.Source] = content
			} else {
				entries := content.entries
				entries[textEdit.Span.Entry] = content.entries[textEdit.Span.Entry][:textEdit.Span.Start.Offset] +
					replacement + content.entries[textEdit.Span.Entry][textEdit.Span.End.Offset:]
				content.entries = entries
				originals[sourceRepair.Source] = content
				result[sourceRepair.Source] = content.text()
			}
		}
	}
	return result, nil
}

func applyReplacement(
	sources map[cli.InputSourceID]cli.InputSource,
	originals map[cli.InputSourceID]repairSourceContent,
	replacement cli.InputReplacement,
) (string, error) {
	var result strings.Builder
	for _, part := range replacement {
		if part.Copy != nil && part.Literal != "" {
			return "", fmt.Errorf("invalid replacement part: %#v", part)
		}
		if part.Copy == nil {
			result.WriteString(part.Literal)
			continue
		}
		span := *part.Copy
		source, present := sources[span.Source]
		if !present || source.Revision == (cli.InputRevision{}) {
			return "", fmt.Errorf("%w: copy source %v", errUnverifiedRepairSource, span.Source)
		}
		content, present := originals[span.Source]
		if !present {
			return "", fmt.Errorf("%w: copy source %v", errUnverifiedRepairSource, span.Source)
		}
		var text string
		switch {
		case span.Entry == -1:
			text = content.flat
		case span.Entry >= 0 && span.Entry < len(content.entries):
			text = content.entries[span.Entry]
		default:
			return "", fmt.Errorf("invalid copy span: %#v", span)
		}
		if span.Start.Offset < 0 || span.End.Offset < span.Start.Offset || span.End.Offset > len(text) {
			return "", fmt.Errorf("invalid copy span: %#v", span)
		}
		result.WriteString(text[span.Start.Offset:span.End.Offset])
	}
	return result.String(), nil
}

func (c repairSourceContent) text() string {
	if c.flat != "" || c.entries == nil {
		return c.flat
	}
	return joinRepairEntries(c.entries)
}

func joinRepairEntries(entries []string) string {
	return strings.Join(entries, "\x00")
}

func responseRepairApp(t *testing.T) cli.Application {
	t.Helper()
	language := cli.TokenLanguage[string]{
		Name:  "code",
		Count: cli.Count.Exactly(1),
		Parse: func(context.Context, []string) (string, error) {
			return "", cli.Rejection.Message(
				"dock-code",
				"invalid dock code",
				cli.Rejection.At(0, 0, 2),
				cli.Rejection.ReplaceWith("A1"),
			)
		},
		Format: func(value string) []string { return []string{value} },
	}
	definition := cli.Definition[responseRepairConfig]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[responseRepairConfig]) {
			root.Dialect.ResponseFiles(true)
			value := root.Values.String(&root.Config.Code)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[responseRepairConfig]) {
				form.Tokens(value, "code", language)
			})
		},
	}
	return clitest.Compile(t, definition)
}
