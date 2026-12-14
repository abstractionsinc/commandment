package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func proofSensitiveGroup(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type config struct{ Path string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Groups: []cli.CompletionGroup{{
						ID:        "group-id",
						Label:     "private-group-label",
						Sensitive: true,
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Client: cli.CompletionClient{
			Capabilities: cli.CompletionClientCapabilities{
				Groups: true,
			},
		},
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

func proofSensitiveResponseSource(t *testing.T) (clitest.InspectionResult, cli.InputSourceID) {
	t.Helper()
	type config struct{ Count int }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.Int(&root.Config.Count).Long("count")
		},
	}
	app := clitest.Compile(t, definition)
	load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:       "private-response-source",
			Revision:  cli.Revision("v1"),
			Location:  "private-source-location",
			Content:   []byte("--count 7"),
			Sensitive: true,
		}
		return response, nil
	}
	request := cli.InspectionRequest{
		Args: []string{"@private"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatalf("real response-file input source: %v", err)
	}
	for id, source := range inspection.Sources {
		if source.Sensitive && id != (cli.InputSourceID{}) {
			return proof, id
		}
	}
	t.Fatalf("real CLI producer did not expose sensitive nonzero response-file source: %+v", inspection.Sources)
	return proof, cli.InputSourceID{}
}

func proofIncompleteNamespaceApp(t *testing.T) cli.Application {
	t.Helper()
	type config struct{ Path string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Values.Environment(root.Values.String(&root.Config.Path), "PATH")
			provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
				return errors.New("intentional provider failure")
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	return clitest.Compile(t, definition)
}

// The producer marks a returned snapshot truncated after a legitimate limit.
// Observed membership remains certain; exhaustive semantic completion does not.
func TestProofTruncatedObservedSnapshot(t *testing.T) {
	t.Parallel()
	proof := proofTruncatedCompletion(t)
	completed, err := proof.Completion()
	if err != nil {
		t.Fatal("expected one observed member of truncated public completion (check 1): err is non-nil, want nil")
	}
	if !completed.Truncated {
		t.Fatal("expected one observed member of truncated public completion (check 2): completed.Truncated = false, want true")
	}
	if len(completed.Items) != 1 {
		t.Fatalf("expected one observed member of truncated public completion (check 3): len(completed.Items) = %d, want %d", len(completed.Items), 1)
	}

	proof.Require(t, clitest.CompletionObservedItemsExactly(clitest.CompletionItemAt(0)), clitest.CompletionItemAt(0).Value("alpha"))
}

func proofTruncatedCompletion(t *testing.T) clitest.CompletionResult {
	t.Helper()
	type config struct{ Path string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			complete := func(context.Context, *config, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "alpha",
					}, {
						Value: "beta",
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Path).CompleteBy(complete).Long("path")
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.CompletionRequest{
		Args: []string{"--path", ""},
		Cursor: cli.CompletionCursor{
			Argument: 1,
		},
		Limit: 1,
	}
	ctx := t.Context()
	return clitest.Complete(ctx, app, request)
}

// Real response-file expansion creates parent/child origin identities and a
// value candidate. The test uses only those publicly produced coordinates.
func proofInputOrigins(t *testing.T) (clitest.InspectionResult, cli.InputOriginID, cli.ValueCandidateID, cli.InputOriginID) {
	t.Helper()
	type config struct{ Count int }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			root.Flags.Int(&root.Config.Count).Long("count")
		},
	}
	app := clitest.Compile(t, definition)
	load := func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
		response := cli.ResponseFile{
			Key:      "response-input",
			Revision: cli.Revision("r1"),
			Content:  []byte("--count 7"),
		}
		return response, nil
	}
	request := cli.InspectionRequest{
		Args: []string{"@input"},
		ResponseFiles: cli.ResponseFileAccess{
			Load: load,
		},
	}
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, request)
	inspection, err := proof.Inspection()
	if err != nil {
		t.Fatal("expected a CLI-produced response-file candidate and parent origin (check 1): err is non-nil, want nil")
	}
	if len(inspection.ValueCandidates) != 1 {
		t.Fatal("expected a CLI-produced response-file candidate and parent origin (check 2): len(inspection.ValueCandidates) != 1 = true, want false")
	}
	if len(inspection.Origins) < 2 {
		t.Fatal("expected a CLI-produced response-file candidate and parent origin (check 3): len(inspection.Origins) < 2 = true, want false")
	}

	var candidateID cli.ValueCandidateID
	for id := range inspection.ValueCandidates {
		candidateID = id
	}
	var child, parent cli.InputOriginID
	for id, origin := range inspection.Origins {
		if len(origin.Parents) > 0 {
			child, parent = id, origin.Parents[0]
			break
		}
	}
	if child == (cli.InputOriginID{}) || parent == (cli.InputOriginID{}) {
		t.Fatalf("expected a nonzero parent/child origin relation: %+v", inspection.Origins)
	}
	return proof, child, candidateID, parent
}

func TestProofResponseOriginGraphAndKnownID(t *testing.T) {
	t.Parallel()
	proof, child, _, parent := proofInputOrigins(t)
	expectations := []clitest.InspectionExpectation{
		clitest.InputOriginByID(child).Present(),
		clitest.InputOriginByID(child).ParentsExactly(clitest.InputOriginByID(parent)),
		clitest.InputOriginByID(child).ParentsExactly(clitest.InputOriginByID(child).ParentAt(0)),
	}
	proof.Require(t, expectations...)
}

// These positive checks are performed on exact CLI-produced observations.
func TestProofObservedSnapshotsAndOriginRelations(t *testing.T) {
	t.Parallel()
	t.Run("truncated completion snapshot", func(t *testing.T) {
		t.Parallel()
		proof := proofTruncatedCompletion(t)
		actual, err := proof.Completion()
		if err != nil {
			t.Fatal("expected truncated result (check 1): err is non-nil, want nil")
		}
		if !actual.Truncated {
			t.Fatal("expected truncated result (check 2): actual.Truncated = false, want true")
		}

		targets := make([]clitest.CompletionTargetLocator, 0, len(actual.Targets))
		for i := range actual.Targets {
			targets = append(targets, clitest.CompletionTargetAt(i))
		}
		native := make([]clitest.CompletionNativeRequestLocator, 0, len(actual.NativeRequests))
		for i := range actual.NativeRequests {
			native = append(native, clitest.CompletionNativeRequestAt(i))
		}
		expectations := []clitest.CompletionExpectation{
			clitest.CompletionObservedItemsExactly(clitest.CompletionItemAt(0)),
			clitest.CompletionObservedTargetsExactly(targets...),
			clitest.CompletionObservedNativeRequestsExactly(native...),
		}
		proof.Require(t, expectations...)
	})
	t.Run("sensitive group observed membership", func(t *testing.T) {
		t.Parallel()
		proof := proofSensitiveGroup(t)
		actual, err := proof.Completion()
		if err != nil {
			t.Fatal("expected real group (check 1): err is non-nil, want nil")
		}
		if len(actual.Groups) != 1 {
			t.Fatalf("expected real group (check 2): len(actual.Groups) = %d, want %d", len(actual.Groups), 1)
		}

		proof.Require(t, clitest.CompletionObservedGroupsExactly(clitest.CompletionGroupAt(0)), clitest.CompletionGroupAt(0).ID("group-id"))
	})
	t.Run("observed inspection maps", func(t *testing.T) {
		t.Parallel()
		proof, sourceID := proofSensitiveResponseSource(t)
		proof.Require(t, clitest.InspectionObservedInputSourcesExactly(cli.InputKindResponseFile, clitest.InputSourceByID(sourceID)))
		ctx := t.Context()
		app := proofIncompleteNamespaceApp(t)
		providerProof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
		inspection, _ := providerProof.Inspection()
		providers := make([]clitest.CommandProviderLocator, 0, len(inspection.CommandProviders))
		for id := range inspection.CommandProviders {
			providers = append(providers, clitest.CommandProviderByID(id))
		}
		providerProof.Require(t, clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present()), clitest.InspectionObservedCommandProvidersExactly(providers...))
	})
	t.Run("real nested response origins and producer relations", func(t *testing.T) {
		t.Parallel()
		proof, child, candidateID, parent := proofInputOrigins(t)
		inspection, err := proof.Inspection()
		if err != nil {
			t.Fatal(err)
		}
		candidate := inspection.ValueCandidates[candidateID]
		if len(candidate.Origins) < 2 {
			t.Fatalf("expected two distinct response-file argument origins, got %+v", candidate.Origins)
		}
		locators := make([]clitest.InputOriginLocator, 0, len(candidate.Origins))
		for _, id := range candidate.Origins {
			locators = append(locators, clitest.InputOriginByID(id))
		}
		parentIDs := clitest.InputOriginByID(child).ParentsExactly(clitest.InputOriginByID(parent))
		parentCoordinates := clitest.InputOriginByID(child).ParentsExactly(clitest.InputOriginByID(child).ParentAt(0))
		candidateOrigins := clitest.ValueCandidateByID(candidateID).OriginsExactly(locators...)
		proof.Require(t, parentIDs, parentCoordinates, candidateOrigins)
		for valueID, value := range inspection.Values {
			if len(value.Producers) == 0 {
				continue
			}
			producerLocators := make([]clitest.InputOriginLocator, 0, len(value.Producers[0].Origins))
			for _, id := range value.Producers[0].Origins {
				producerLocators = append(producerLocators, clitest.InputOriginByID(id))
			}
			proof.Require(t, clitest.ValueByID(valueID).ProducerAt(0).OriginsExactly(producerLocators...))
		}
	})
}
