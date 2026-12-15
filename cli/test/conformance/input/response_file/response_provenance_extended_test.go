package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestResponseFileInspectionSpansUseOriginalUTF8ByteOffsets(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	// The second token starts after a two-byte UTF-8 rune plus a space.
	source := []byte("é token")
	request := cli.InspectionRequest{Args: []string{"@file"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		return cli.ResponseFile{Key: r.Path, Content: source}, nil
	}}}
	in, err := app.Inspect(t.Context(), request)
	if err != nil || in.Status != cli.InspectionStatusReady {
		t.Fatalf("UTF-8 Inspect status=%v err=%v", in.Status, err)
	}
	found := false
	for _, token := range in.Tokens {
		if token.Text != "token" {
			continue
		}
		origin, ok := in.Origins[token.Origin]
		if !ok {
			t.Fatal("token lacks origin")
		}
		accepted, ok := in.Sources[origin.Span.Source]
		if !ok || accepted.Key != "file" || accepted.Kind != cli.InputKindResponseFile {
			t.Fatalf("origin source=%#v, ok=%v", accepted, ok)
		}
		if origin.Span.Start.Offset != 3 || origin.Span.End.Offset != 8 {
			t.Fatalf("UTF-8 byte span=%#v want [3,8)", origin.Span)
		}
		found = true
	}
	if !found {
		t.Fatalf("second response token missing: %#v", in.Tokens)
	}
}

func TestResponseFileNestedTokenProvenancePreservesImmediateIncludeAncestry(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	request := cli.InspectionRequest{Args: []string{"@outer"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		if r.Path == "outer" {
			return cli.ResponseFile{Key: "outer-key", Content: []byte("@inner")}, nil
		}
		if r.Path == "inner" {
			return cli.ResponseFile{Key: "inner-key", Content: []byte("leaf")}, nil
		}
		t.Fatalf("unexpected load %s", r.Path)
		return cli.ResponseFile{}, nil
	}}}
	in, err := app.Inspect(t.Context(), request)
	if err != nil || in.Status != cli.InspectionStatusReady {
		t.Fatalf("nested provenance status=%v err=%v", in.Status, err)
	}
	found := false
	for _, token := range in.Tokens {
		if token.Text != "leaf" {
			continue
		}
		origin, ok := in.Origins[token.Origin]
		if !ok {
			t.Fatal("leaf has no origin")
		}
		source := in.Sources[origin.Span.Source]
		if source.Key != "inner-key" || len(origin.Parents) != 1 {
			t.Fatalf("leaf origin=%#v source=%#v", origin, source)
		}
		parent, ok := in.Origins[origin.Parents[0]]
		if !ok || in.Sources[parent.Span.Source].Key != "outer-key" || len(parent.Parents) != 1 {
			t.Fatalf("nested include parent=%#v ok=%v", parent, ok)
		}
		grandparent, ok := in.Origins[parent.Parents[0]]
		if !ok || in.Sources[grandparent.Span.Source].Kind != cli.InputKindArguments || len(grandparent.Parents) != 0 {
			t.Fatalf("argv root origin=%#v ok=%v", grandparent, ok)
		}
		found = true
	}
	if !found {
		t.Fatalf("leaf token missing: %#v", in.Tokens)
	}
}
