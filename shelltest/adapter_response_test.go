//go:build !windows

package shelltest_test

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

// The expected envelopes are independent of the implementation under test.
type responseEnvelope struct {
	name    string
	request string
	prefix  string
	suffix  string
}

const responseLimit = 8 << 20

var responseEnvelopes = [...]responseEnvelope{ //nolint:gochecknoglobals // Read-only wire fixtures.
	{
		name:    "records",
		request: wireRecordsRequest + "capability\tdetails\nend\n",
		prefix:  "result\tfalse\nreplace\t0\t0\t2\nspacing\tdefault\nitem\t0\tremote\tfalse\tdefault\nitem-detail\t0\t",
		suffix:  "\nend\n",
	},
	{
		name:    "json",
		request: "json\n" + `{"shell":{"family":"bash","version":"5.2"},"input":{"topology":"exact","words":[{"value":"re","fidelity":"exact"}],"cursor":{"word":0,"byte":2,"space":"argument-bytes"}},"capabilities":["details"]}`,
		prefix:  `{"failed":false,"replace":{"argument":0,"start":0,"end":2},"spacing":"default","items":[{"value":"remote","spacing":"default","detail":"`,
		suffix:  "\"}]}\n",
	},
}

func responseApplication(t *testing.T, contribution cli.CompletionContribution, invoked *atomic.Bool) cli.Application {
	t.Helper()
	type configuration struct{ Value string }
	complete := func(context.Context, *configuration, cli.ValueCompletionRequest) (cli.CompletionContribution, error) { //nolint:unparam // The public callback contract includes the error result.
		invoked.Store(true)
		return contribution, nil
	}
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Arguments.String(&root.Config.Value, "value").CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func TestNativeAdapterPublishesExactLimit(t *testing.T) {
	t.Parallel()
	for _, envelope := range responseEnvelopes {
		t.Run(envelope.name, func(t *testing.T) {
			t.Parallel()
			size := responseLimit - len(envelope.prefix) - len(envelope.suffix)
			detail := strings.Repeat("x", size)
			contribution := cli.CompletionContribution{
				Candidates: []cli.CompletionCandidate{
					{
						Value:  "remote",
						Detail: detail,
					},
				},
			}
			got := publishResponse(t, envelope.request, contribution)
			if len(got) != responseLimit {
				t.Fatalf("exact frame = %d bytes, want %d", len(got), responseLimit)
			}
			want := envelope.prefix + detail + envelope.suffix
			if got != want {
				t.Fatal("exact frame differs from the independent wire expectation")
			}
		})
	}
}

func TestNativeAdapterPreservesJSONText(t *testing.T) {
	t.Parallel()
	const detail = "valid\ufffd<&\\\t\r\n\x00\u2028\u2029"
	contribution := cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{
				Value:  "remote",
				Detail: detail,
			},
		},
	}
	request := "json\n" + strings.TrimSuffix(wireJSONRequest, "}") + `,"capabilities":["details"]}`
	output := publishResponse(t, request, contribution)
	var decoded struct {
		Items []struct {
			Detail string `json:"detail"`
		} `json:"items"`
	}
	if err := json.Unmarshal([]byte(output), &decoded); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(decoded.Items) != 1 {
		t.Fatalf("JSON items = %d, want 1", len(decoded.Items))
	}
	if decoded.Items[0].Detail != detail {
		t.Fatalf("JSON text changed: %q", output)
	}
	if !strings.Contains(output, "\ufffd<&") {
		t.Fatalf("JSON wire text changed: %q", output)
	}
	if !strings.Contains(output, `\u0000`) {
		t.Fatalf("JSON wire text changed: %q", output)
	}
}

func TestNativeAdapterPreservesRecordsText(t *testing.T) {
	t.Parallel()
	contribution := cli.CompletionContribution{
		Candidates: []cli.CompletionCandidate{
			{
				Value:  "remote",
				Detail: "valid\ufffd<&\\\t\r\n",
			},
		},
	}
	request := wireRecordsRequest + "capability\tdetails\nend\n"
	output := publishResponse(t, request, contribution)
	want := `item-detail` + "\t0\t" + `valid\xEF\xBF\xBD<&\\\t\r\n` + "\n"
	if !strings.Contains(output, want) {
		t.Fatalf("Records exact byte field missing: %q", output)
	}
}

func publishResponse(t *testing.T, request string, contribution cli.CompletionContribution) string {
	t.Helper()
	var invoked atomic.Bool
	app := responseApplication(t, contribution, &invoked)
	record := t.TempDir()
	requests := []string{request}
	target := wireTarget(t, requests, record)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, input)
	if !invoked.Load() {
		t.Fatal("application completion was not invoked")
	}
	return wireResponse(t, record, 0)
}

// Failure of an application contribution is a semantic response, not a
// failure of the helper exchange. Preserve valid replacement presence and
// reject a present zero-entry replacement as a semantic failure.
func TestNativeAdapterProjectsSemanticFailureAndReplacement(t *testing.T) {
	t.Parallel()
	type configuration struct{ Value string }
	definition := cli.Definition[configuration]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			complete := func(_ context.Context, _ *configuration, r cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				if r.Text == "fail" {
					return cli.CompletionContribution{}, errors.New("semantic source failure")
				}
				var replacement []string
				switch r.Text {
				case "empty":
					replacement = []string{}
				case "re":
					replacement = []string{""}
				case "multi":
					replacement = []string{"first", "second"}
				}
				result := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{
						{
							Value:       r.Text + "-candidate",
							Replacement: replacement,
							Spacing:     cli.CompletionSpacingNoSpace,
						},
					},
					Spacing: cli.CompletionSpacingAppendSpace,
				}
				return result, nil
			}
			root.Arguments.String(&root.Config.Value, "value").CompleteBy(complete)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		text          string
		failed        bool
		records, json string
	}{
		{
			text:   "fail",
			failed: true,
		},
		{
			text: "absent",
		},
		{
			text:   "empty",
			failed: true,
		},
		{
			text:    "re",
			records: "item-replacement\t0\t0\t\n",
			json:    `[""]`,
		},
		{
			text:    "multi",
			records: "item-replacement\t0\t0\tfirst\nitem-replacement\t0\t1\tsecond\n",
			json:    `["first","second"]`,
		},
	}
	requests := make([]string, 0, 2*len(cases))
	for _, tc := range cases {
		text := tc.text
		length := strconv.Itoa(len(text))
		recordsRequest := strings.Replace(wireRecordsRequest, "0\t2\targument-bytes", "0\t"+length+"\targument-bytes", 1)
		records := strings.Replace(recordsRequest, "word\t0\tre\t", "word\t0\t"+text+"\t", 1) + "end\n"
		jsonRequestInput := strings.Replace(wireJSONRequest, `"value":"re"`, `"value":"`+text+`"`, 1)
		jsonRequest := "json\n" + strings.Replace(jsonRequestInput, `"byte":2`, `"byte":`+length, 1)
		requests = append(requests, records, jsonRequest)
	}
	record := t.TempDir()
	target := wireTarget(t, requests, record)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, input)
	for i, tc := range cases {
		records, jsonWire := wireResponse(t, record, 2*i), wireResponse(t, record, 2*i+1)
		if tc.failed {
			assertFailedContributionResponse(t, records, jsonWire, len(tc.text))
		} else {
			assertReplacementResponse(t, records, jsonWire, tc.text, tc.records, tc.json)
		}
	}
}

// These literal envelopes require both encodings to publish semantic failure,
// the known replacement span, and no rejected item or replacement data.
func assertFailedContributionResponse(t *testing.T, records, jsonWire string, length int) {
	t.Helper()
	end := strconv.Itoa(length)
	wantRecords := "result\ttrue\nreplace\t0\t0\t" + end + "\nspacing\tdefault\nend\n"
	wantJSON := `{"failed":true,"replace":{"argument":0,"start":0,"end":` + end + `},"spacing":"default","items":[]}` + "\n"
	if records != wantRecords {
		t.Fatalf("failed contribution response: %q / %s", records, jsonWire)
	}
	if jsonWire != wantJSON {
		t.Fatalf("failed contribution response: %q / %s", records, jsonWire)
	}
}

func assertReplacementResponse(t *testing.T, records, jsonWire, value, wantRecords, wantJSON string) {
	t.Helper()
	var response struct {
		Failed bool                         `json:"failed"`
		Items  []map[string]json.RawMessage `json:"items"`
	}
	err := json.Unmarshal([]byte(jsonWire), &response)
	if err != nil {
		t.Fatalf("invalid completion response: %s: %v", jsonWire, err)
	}
	if response.Failed {
		t.Fatalf("invalid completion response: %s: %v", jsonWire, err)
	}
	if len(response.Items) != 1 {
		t.Fatalf("invalid completion response: %s: %v", jsonWire, err)
	}
	present := wantRecords != ""
	item := "item\t0\t" + value + "-candidate\t" + strconv.FormatBool(present) + "\tno-space\n"
	if !strings.Contains(records, item) {
		t.Fatalf("replacement presence or bytes changed: %q / %s", records, jsonWire)
	}
	if strings.Contains(records, "item-replacement\t") != present {
		t.Fatalf("replacement presence or bytes changed: %q / %s", records, jsonWire)
	}
	if present && !strings.Contains(records, wantRecords) {
		t.Fatalf("replacement presence or bytes changed: %q / %s", records, jsonWire)
	}
	if string(response.Items[0]["replacement"]) != wantJSON {
		t.Fatalf("replacement presence or bytes changed: %q / %s", records, jsonWire)
	}
}
