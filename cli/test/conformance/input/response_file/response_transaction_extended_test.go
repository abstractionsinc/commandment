package conformance

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestResponseFileMalformedNestedIncludeHasNoCommittedPrefix(t *testing.T) {
	t.Parallel()
	app := responseFileSequenceApp(t)
	bad := errors.New("nested load failed")
	request := cli.InspectionRequest{Args: []string{"@outer"}, ResponseFiles: cli.ResponseFileAccess{Load: func(_ context.Context, r cli.ResponseFileRequest) (cli.ResponseFile, error) {
		if r.Path == "outer" {
			return cli.ResponseFile{Key: "outer", Content: []byte("prefix @missing suffix")}, nil
		}
		return cli.ResponseFile{}, bad
	}}}
	in, err := app.Inspect(t.Context(), request)
	if !errors.Is(err, bad) {
		t.Fatalf("error=%v want nested loader cause", err)
	}
	found := false
	for _, diagnostic := range cli.Diagnostics(err).Diagnostics {
		if diagnostic.Code == cli.DiagnosticResponseFileLoadFailure {
			found = true
		}
	}
	if !found {
		t.Fatalf("diagnostics=%#v want loader failure", cli.Diagnostics(err).Diagnostics)
	}
	for _, tok := range in.Tokens {
		if tok.Text == "prefix" || tok.Text == "suffix" {
			t.Fatalf("uncommitted include prefix leaked: %#v", in.Tokens)
		}
	}
	// The outer response source was acquired and can be retained as the
	// diagnostic's parent provenance. Only the failed child (which the
	// loader never supplied) must not acquire a fictitious source record.
	for _, source := range in.Sources {
		if source.Kind == cli.InputKindResponseFile && source.Key == "missing" {
			t.Fatalf("failed nested include invented source: %#v", source)
		}
	}
}

// A rejected later include must not erase an earlier committed response source
// or publish the provider declarations staged only inside the rejected include.
// A subsequent operation must demand and publish its own provider contribution.
func TestResponseFileEarlierCommittedSourceSurvivesRejectedProviderBranch(t *testing.T) {
	t.Parallel()
	type config struct {
		Target string
		Stable string
	}
	providerCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.String(&root.Config.Stable).Long("stable")
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				batch.Command(cli.Command[config]{
					Name: "remote",
					Declare: func(child *cli.CommandBuilder[config]) {
						child.Dialect.ResponseFiles(true)
						child.Flags.String(&child.Config.Target).Long("target")
					},
				})
				return nil
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	failedLoad := errors.New("rejected nested response")
	load := func(_ context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
		switch request.Path {
		case "first":
			return cli.ResponseFile{Key: "first", Revision: cli.Revision("r1"), Content: []byte("--stable=kept")}, nil
		case "second":
			return cli.ResponseFile{Key: "second", Revision: cli.Revision("r2"), Content: []byte("remote --target=rejected @broken")}, nil
		case "broken":
			return cli.ResponseFile{}, failedLoad
		case "third":
			return cli.ResponseFile{Key: "third", Revision: cli.Revision("r3"), Content: []byte("remote --target=kept")}, nil
		default:
			return cli.ResponseFile{}, errors.New("unexpected response path")
		}
	}
	inspectionRequest := cli.InspectionRequest{
		Args: []string{"@first", "@second"}, ResponseFiles: cli.ResponseFileAccess{Load: load},
	}
	failed, err := app.Inspect(t.Context(), inspectionRequest)
	if !errors.Is(err, failedLoad) {
		t.Fatalf("rejected include error = %v, want original loader cause", err)
	}
	if failed.Status != cli.InspectionStatusRejected {
		t.Fatalf("failed inspection status = %v, want Rejected", failed.Status)
	}
	firstSource := false
	var failedResponseSources []string
	for _, source := range failed.Sources {
		if source.Kind == cli.InputKindResponseFile {
			failedResponseSources = append(failedResponseSources, source.Key)
			firstSource = firstSource || source.Key == "first"
		}
	}
	if !firstSource {
		t.Fatalf("earlier accepted source missing after later rollback: %#v", failed.Sources)
	}
	firstAcquired, secondAcquired := false, false
	for _, key := range failedResponseSources {
		switch key {
		case "first":
			firstAcquired = true
		case "second":
			secondAcquired = true
		}
	}
	if len(failedResponseSources) != 2 || !firstAcquired || !secondAcquired {
		t.Fatalf("rejected branch response sources = %v, want the acquired first/second sources and no failed child", failedResponseSources)
	}
	for _, command := range failed.Commands {
		if command.Name == "remote" {
			t.Fatalf("rejected branch published provider command: %#v", command)
		}
	}
	acceptedToken := false
	for _, token := range failed.Tokens {
		if token.Text == "remote" || token.Text == "--target=rejected" {
			t.Fatalf("rejected branch published lexical token: %#v", failed.Tokens)
		}
		acceptedToken = acceptedToken || token.Text == "--stable=kept"
	}
	if !acceptedToken {
		t.Fatalf("accepted response prefix token missing after rollback: %#v", failed.Tokens)
	}
	if providerCalls != 1 {
		t.Fatalf("provider calls on rejected branch = %d, want 1", providerCalls)
	}

	freshInspectionRequest := cli.InspectionRequest{
		Args: []string{"@third"}, ResponseFiles: cli.ResponseFileAccess{Load: load},
	}
	fresh, err := app.Inspect(t.Context(), freshInspectionRequest)
	if err != nil || fresh.Status != cli.InspectionStatusReady {
		t.Fatalf("fresh operation status = %v err = %v", fresh.Status, err)
	}
	if providerCalls != 2 {
		t.Fatalf("fresh provider calls = %d, want 2", providerCalls)
	}
	selectedRemote := false
	for _, command := range fresh.Commands {
		if command.Name == "remote" {
			selectedRemote = true
		}
	}
	if !selectedRemote {
		t.Fatal("fresh operation lost independently published provider command")
	}
	foundThird := false
	var freshResponseSources []string
	for _, source := range fresh.Sources {
		if source.Kind != cli.InputKindResponseFile {
			continue
		}
		if source.Key == "first" || source.Key == "second" || source.Key == "broken" {
			t.Fatalf("prior operation response source leaked into fresh operation: %#v", source)
		}
		freshResponseSources = append(freshResponseSources, source.Key)
		foundThird = foundThird || source.Key == "third"
	}
	if !foundThird || len(freshResponseSources) != 1 || freshResponseSources[0] != "third" {
		t.Fatalf("fresh response sources = %v, want only third", freshResponseSources)
	}
}
