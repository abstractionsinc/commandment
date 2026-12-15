package conformance

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestResponseFileContentDerivedRevisionUsesAcceptedExactBytes(t *testing.T) {
	t.Parallel()
	app := responseFileApp(t)
	content := []byte("--name alpha")
	load := func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		return cli.ResponseFile{Key: r.Path, Content: content}, nil
	}
	request := cli.InspectionRequest{Args: []string{"@file"}, ResponseFiles: cli.ResponseFileAccess{Load: load}}
	first, err := app.Inspect(t.Context(), request)
	if err != nil || first.Status != cli.InspectionStatusReady {
		t.Fatalf("first Inspect: %v, %v", first.Status, err)
	}
	source := func(in cli.Inspection) cli.InputSource {
		t.Helper()
		for _, s := range in.Sources {
			if s.Kind == cli.InputKindResponseFile && s.Key == "file" {
				return s
			}
		}
		t.Fatalf("missing accepted source: %#v", in.Sources)
		return cli.InputSource{}
	}
	old := source(first)
	if old.Revision == (cli.InputRevision{}) {
		t.Fatal("exact accepted bytes did not produce a revision")
	}
	content[7] = 'b' // Modify the host buffer after the first accepted snapshot.
	inspectionRequest := cli.InspectionRequest{Args: []string{"@file"}, ResponseFiles: cli.ResponseFileAccess{Load: load}}
	second, err := app.Inspect(t.Context(), inspectionRequest)
	if err != nil || second.Status != cli.InspectionStatusReady {
		t.Fatalf("second Inspect: %v, %v", second.Status, err)
	}
	newer := source(second)
	if newer.Revision == (cli.InputRevision{}) || newer.Revision == old.Revision {
		t.Fatalf("content-derived revisions did not distinguish two byte snapshots: first=%#v next=%#v", old.Revision, newer.Revision)
	}
	if source(first).Revision != old.Revision {
		t.Fatal("later host mutation changed detached first source")
	}
}

func TestResponseFileCycleUsesLogicalKeyRatherThanConsumerLocation(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	calls := 0
	request := cli.InspectionRequest{Args: []string{"@first"}, ResponseFiles: cli.ResponseFileAccess{
		Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
			calls++
			switch r.Path {
			case "first":
				return cli.ResponseFile{Key: "shared", Location: "display:A", Content: []byte("@second")}, nil
			case "second":
				return cli.ResponseFile{Key: "shared", Location: "display:B", Content: []byte("leaf")}, nil
			default:
				return cli.ResponseFile{}, errors.New("unexpected include")
			}
		},
	}}
	_, err := app.Inspect(t.Context(), request)
	if err == nil {
		t.Fatal("active duplicate logical key with different consumer locations succeeded")
	}
	found := false
	for _, d := range cli.Diagnostics(err).Diagnostics {
		if d.Code == cli.DiagnosticResponseFileCycle {
			found = true
		}
	}
	if !found || calls != 2 {
		t.Fatalf("cycle diagnostic=%#v loads=%d, want logical-key cycle after second load", cli.Diagnostics(err), calls)
	}
}

func TestResponseFileNestedIncludePathsDoNotExpandShellMetacharacters(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	paths := []string{}
	access := cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		paths = append(paths, r.Path)
		switch r.Path {
		case "outer":
			return cli.ResponseFile{Key: "outer", Content: []byte("@'${HOME}*~' ")}, nil
		case "${HOME}*~":
			return cli.ResponseFile{Key: "inner", Content: []byte("leaf")}, nil
		default:
			return cli.ResponseFile{}, errors.New("shell expansion unexpectedly occurred")
		}
	}}
	request := cli.InspectionRequest{Args: []string{"@outer"}, ResponseFiles: access}
	in, err := app.Inspect(t.Context(), request)
	if err != nil || in.Status != cli.InspectionStatusReady {
		t.Fatalf("shell metacharacter input: %v status=%v", err, in.Status)
	}
	if !reflect.DeepEqual(paths, []string{"outer", "${HOME}*~"}) {
		t.Fatalf("loader paths = %q", paths)
	}
	found := false
	for _, tok := range in.Tokens {
		if tok.Text == "leaf" {
			found = true
		}
	}
	if !found {
		t.Fatalf("nested literal include did not yield leaf: %#v", in.Tokens)
	}
}

func TestResponseFileNestedLoaderBaseFromContainingIncludeBase(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	requests := []cli.ResponseFileRequest{}
	request := cli.InspectionRequest{
		Args: []string{"@outer"}, WorkingDirectory: "/working", ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
			requests = append(requests, r)
			switch r.Path {
			case "outer":
				return cli.ResponseFile{Key: "outer", IncludeBase: "/nested/dir", Content: []byte("@child")}, nil
			case "child":
				return cli.ResponseFile{Key: "child", Content: []byte("leaf")}, nil
			default:
				return cli.ResponseFile{}, errors.New("unexpected include")
			}
		}},
	}
	in, err := app.Inspect(t.Context(), request)
	if err != nil || in.Status != cli.InspectionStatusReady {
		t.Fatalf("nested include: %v status=%v", err, in.Status)
	}
	if !reflect.DeepEqual(requests, []cli.ResponseFileRequest{{Path: "outer", Base: "/working"}, {Path: "child", Base: "/nested/dir"}}) {
		t.Fatalf("loader bases = %#v", requests)
	}
}

func TestResponseFileNilContentIsAcceptedEmptySource(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	calls := 0
	request := cli.InspectionRequest{Args: []string{"@empty"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		calls++
		return cli.ResponseFile{Key: r.Path, Content: nil}, nil
	}}}
	in, err := app.Inspect(t.Context(), request)
	if err != nil || in.Status != cli.InspectionStatusReady || calls != 1 {
		t.Fatalf("nil-content source rejected: status=%v loads=%d err=%v", in.Status, calls, err)
	}
	sources := 0
	for _, s := range in.Sources {
		if s.Kind == cli.InputKindResponseFile {
			sources++
			if s.Key != "empty" {
				t.Fatalf("source=%#v", s)
			}
		}
	}
	if sources != 1 {
		t.Fatalf("accepted response sources=%d want 1", sources)
	}
	for _, tok := range in.Tokens {
		if tok.Text == "empty" || tok.Text == "@empty" && tok.Role != cli.TokenRoleResponseFile {
			t.Fatalf("empty response leaked text token: %#v", tok)
		}
	}
}
