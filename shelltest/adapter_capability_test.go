//go:build !windows

package shelltest_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

func TestNativeAdapterProjectsNativeCapabilities(t *testing.T) {
	t.Parallel()
	tokens := []string{"paths", "files", "directories", "executables", "users", "hosts", "environment-variables"}
	kinds := []cli.CompletionNativeKind{cli.CompletionNativePaths, cli.CompletionNativeFiles, cli.CompletionNativeDirectories, cli.CompletionNativeExecutables, cli.CompletionNativeUsers, cli.CompletionNativeHosts, cli.CompletionNativeEnvironmentVariables}
	type configuration struct{ Value string }
	complete := func(_ context.Context, _ *configuration, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		for index, token := range tokens {
			if request.Text == token {
				result := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: token,
						Kind:  cli.CompletionCandidateFlag,
					}},
					Messages: []cli.CompletionMessage{{
						Kind: cli.CompletionMessageWarning,
						Text: "careful",
					}},
					Native: &cli.CompletionNativeIntent{
						Kind: kinds[index],
						Mode: cli.CompletionNativeAlways,
					},
				}
				return result, nil
			}
		}
		return cli.CompletionContribution{}, fmt.Errorf("unexpected request %q", request.Text)
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			argument := root.Arguments.String(&root.Config.Value, "value")
			argument.CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	requests := make([]string, 0, 2*len(tokens))
	for _, token := range tokens {
		base := fmt.Sprintf("records\nshell\tbash\t5.2\ninput\texact\t1\t0\t%d\targument-bytes\nword\t0\t%s\texact\ncapability\tcandidate-kinds\ncapability\tmessages\n", len(token), token)
		requests = append(requests, base+"native-capability\tfuture-native\nend\n", base+"native-capability\t"+token+"\nend\n")
	}
	record := t.TempDir()
	target := wireTarget(t, requests, record)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, input)
	for index, token := range tokens {
		without := wireResponse(t, record, 2*index)
		with := wireResponse(t, record, 2*index+1)
		for _, output := range []string{without, with} {
			if !strings.Contains(output, "item-kind\t0\tflag\n") {
				t.Fatalf("candidate projection for %s: %s", token, output)
			}
			if !strings.Contains(output, "message\t0\twarning\tcareful\n") {
				t.Fatalf("candidate projection for %s: %s", token, output)
			}
		}
		if strings.Contains(without, "native\t") {
			t.Fatalf("native capability %s: without=%q with=%q", token, without, with)
		}
		if !strings.Contains(with, "native\t0\t"+token+"\n") {
			t.Fatalf("native capability %s: without=%q with=%q", token, without, with)
		}
	}
}

func TestNativeAdapterProjectsDelegation(t *testing.T) {
	t.Parallel()
	type configuration struct{ Rest []string }
	delegate := func(_ context.Context, _ *configuration, request cli.CompletionDelegationRequest) (cli.CompletionDelegation, error) { //nolint:unparam // The public delegation callback contract includes the error result.
		result := cli.CompletionDelegation{
			Args:   request.Args,
			Cursor: request.Cursor,
		}
		return result, nil
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			destination := root.Values.Sequence(&root.Config.Rest, cli.Value.String())
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				argument := form.Remainder(destination, "rest", cli.Count.ZeroOrMore())
				argument.DelegateCompletionBy(delegate)
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	const records = "records\nshell\tbash\t5.2\ninput\texact\t2\t1\t2\targument-bytes\nword\t0\tleft\texact\nword\t1\tri\texact\n"
	const jsonRequest = `{"shell":{"family":"bash","version":"5.2"},"input":{"topology":"exact","words":[{"value":"left","fidelity":"exact"},{"value":"ri","fidelity":"exact"}],"cursor":{"word":1,"byte":2,"space":"argument-bytes"}}}`
	requests := []string{records + "end\n", records + "capability\tdelegation\nend\n", "json\n" + jsonRequest, "json\n" + strings.TrimSuffix(jsonRequest, "}") + `,"capabilities":["delegation"]}`}
	record := t.TempDir()
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	target := wireTarget(t, requests, record)
	shelltest.Complete(t, app, target, input)

	if output := wireResponse(t, record, 0); strings.Contains(output, "delegation") {
		t.Fatalf("unrequested delegation: %s", output)
	}
	output := wireResponse(t, record, 1)
	for _, line := range []string{"delegation\t1\t2\n", "delegation-arg\t0\tleft\n", "delegation-arg\t1\tri\n"} {
		if !strings.Contains(output, line) {
			t.Fatalf("delegation missing %q: %s", line, output)
		}
	}
	for index := 2; index < 4; index++ {
		var response struct {
			Delegation json.RawMessage `json:"delegation"`
		}
		wireValue := wireResponse(t, record, index)
		if err := json.Unmarshal([]byte(wireValue), &response); err != nil {
			t.Fatal(err)
		}
		var want string
		if index == 3 {
			want = `{"args":["left","ri"],"cursor":{"argument":1,"byte":2}}`
		}
		if string(response.Delegation) != want {
			t.Fatalf("delegation = %s, want %s", response.Delegation, want)
		}
	}
}

func TestNativeRecordsPreservesOpaqueWord(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	complete := func(_ context.Context, _ *configuration, request cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
		if request.Text != "a\xffb" || request.Cursor != 3 {
			return cli.CompletionContribution{}, fmt.Errorf("opaque input changed: %q/%d", request.Text, request.Cursor)
		}
		result := cli.CompletionContribution{
			Candidates: []cli.CompletionCandidate{{
				Value:  "remote",
				Detail: request.Text,
			}},
		}
		return result, nil
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			argument := root.Arguments.String(&root.Config.Value, "value")
			argument.CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	request := "records\nshell\tbash\t\ninput\texact\t-1\t0\t3\targument-bytes\nword\t0\ta\\xFFb\texact\nmatching\tclient\ncapability\tdetails\nend\n"
	record := t.TempDir()
	requests := []string{request}
	target := wireTarget(t, requests, record)
	completionInput := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, completionInput)
	output := wireResponse(t, record, 0)
	for line := range strings.SplitSeq(output, "\n") {
		fields := strings.Split(line, "\t")
		if len(fields) == 5 && fields[0] == "item" && fields[2] == "remote" && strings.Contains(output, "item-detail\t"+fields[1]+"\ta\\xFFb\n") {
			return
		}
	}
	t.Fatalf("opaque value not preserved: %q", output)
}
