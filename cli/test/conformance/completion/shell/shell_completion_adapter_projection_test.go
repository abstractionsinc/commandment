package conformance

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Run one fixture in its own process; tests never access private adapter seams.
func runShellProjectionFixture(t *testing.T, executable, request, variant string) []byte {
	t.Helper()
	dir := t.TempDir()
	requestPath := filepath.Join(dir, "request")
	responsePath := filepath.Join(dir, "response")
	if err := os.WriteFile(requestPath, []byte(request), 0o600); err != nil {
		t.Fatal(err)
	}
	runAdapterCommand(t, executable, "projection", requestPath, responsePath, variant)
	wire, err := os.ReadFile(responsePath) // #nosec G304 -- responsePath is the test-owned temp fixture path.
	if err != nil {
		t.Fatal(err)
	}
	return wire
}

func compareRecordLines(left, right []string) int {
	return cmp.Compare(strings.Join(left, "\x00"), strings.Join(right, "\x00"))
}

// The two codecs must publish the same contracted projection for equivalent
// requests. These expectations come from the documented wire grammar rather
// than the library's private adapter decoder or encoder.
func TestShellCompletionAdapterProjectsRequestedFieldsAcrossCodecs(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	const jsonCore = `"shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--value","fidelity":"exact"},{"value":"","fidelity":"exact"}],"cursor":{"word":1,"byte":0,"space":"argument-bytes"}},"matching":"client"`
	const recordsCore = "shell\tprobe\t1\ninput\texact\t1\t1\t0\targument-bytes\nword\t0\t--value\texact\nword\t1\t\texact\nmatching\tclient\n"
	const jsonCapabilities = `,"capabilities":["descriptions","details","groups","candidate-kinds","commit-characters","messages"]`
	const recordsCapabilities = "capability\tdescriptions\ncapability\tdetails\ncapability\tgroups\ncapability\tcandidate-kinds\ncapability\tcommit-characters\ncapability\tmessages\n"
	cases := []struct {
		name, request string
		rich, records bool
	}{
		{"JSON rich", "json\n{" + `"response_encoding":"json",` + jsonCore + jsonCapabilities + "}", true, false},
		{"Records rich", "records\nresponse-encoding\trecords\n" + recordsCore + recordsCapabilities + "end\n", true, true},
		{"JSON minimal", "json\n{" + `"response_encoding":"json",` + jsonCore + "}", false, false},
		{"Records minimal", "records\nresponse-encoding\trecords\n" + recordsCore + "end\n", false, true},
	}
	// Check all contracted record fields (including absence of extras), while
	// leaving unspecified optional-record interleaving unconstrained.
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wire := runShellProjectionFixture(t, executable, tc.request, "")
			if tc.records {
				actual := parseAdapterFuzzRecords(t, wire)
				expected := [][]string{{"result", "false"}, {"replace", "1", "0", "0"}, {"spacing", "default"}, {"item", "0", "candidate", "false", "default"}, {"item-display", "0", "display"}}
				if tc.rich {
					expected = append(expected, []string{"item-description", "0", "description"}, []string{"item-detail", "0", "detail"}, []string{"item-kind", "0", "value"}, []string{"item-group", "0", "paths"}, []string{"item-commit-character", "0", "0", "/"}, []string{"group", "0", "paths", "Paths"}, []string{"message", "0", "information", "message"})
				}
				expected = append(expected, []string{"end"})
				// Indexes preserve semantic collection order; optional record kinds
				// have no contractual interleaving order.
				slices.SortFunc(actual, compareRecordLines)
				slices.SortFunc(expected, compareRecordLines)
				if !slices.EqualFunc(actual, expected, slices.Equal) {
					t.Fatalf("unexpected Records projection:\nactual=%#v\nwant=%#v", actual, expected)
				}
				return
			}
			var document map[string]json.RawMessage
			if err := json.Unmarshal(wire, &document); err != nil {
				t.Fatalf("invalid JSON wire %q: %v", wire, err)
			}
			keys := make([]string, 0, len(document))
			for key := range document {
				keys = append(keys, key)
			}
			slices.Sort(keys)
			wantKeys := []string{"failed", "items", "replace", "spacing"}
			if tc.rich {
				wantKeys = append(wantKeys, "groups", "messages")
				slices.Sort(wantKeys)
			}
			if !slices.Equal(keys, wantKeys) {
				t.Fatalf("private/unsupported JSON fields or missing fields: %v, want %v; wire=%s", keys, wantKeys, wire)
			}
			var replacement map[string]json.RawMessage
			if err := json.Unmarshal(document["replace"], &replacement); err != nil ||
				len(replacement) != 3 || string(replacement["argument"]) != "1" ||
				string(replacement["start"]) != "0" || string(replacement["end"]) != "0" {
				t.Fatalf("replace must have exactly the public coordinate fields: %s err=%v", wire, err)
			}
			var failed bool
			if err := json.Unmarshal(document["failed"], &failed); err != nil || failed {
				t.Fatalf("failed status: %s err=%v", wire, err)
			}
			var items []map[string]json.RawMessage
			if err := json.Unmarshal(document["items"], &items); err != nil || len(items) != 1 {
				t.Fatalf("items: %s err=%v", wire, err)
			}
			itemKeys := make([]string, 0, len(items[0]))
			for key := range items[0] {
				itemKeys = append(itemKeys, key)
			}
			slices.Sort(itemKeys)
			wantItemKeys := []string{"display_text", "spacing", "value"}
			if tc.rich {
				wantItemKeys = append(wantItemKeys, "description", "detail", "group", "kind", "commit_characters")
				slices.Sort(wantItemKeys)
			}
			if !slices.Equal(itemKeys, wantItemKeys) {
				t.Fatalf("item projection keys %v, want %v; wire=%s", itemKeys, wantItemKeys, wire)
			}
			if string(items[0]["value"]) != `"candidate"` || string(items[0]["display_text"]) != `"display"` {
				t.Fatalf("wrong item core: %s", wire)
			}
			if tc.rich {
				for key, want := range map[string]string{"description": `"description"`, "detail": `"detail"`, "group": `"paths"`, "kind": `"value"`, "commit_characters": `["/"]`} {
					if string(items[0][key]) != want {
						t.Fatalf("field %s=%s, want %s", key, items[0][key], want)
					}
				}
				// A permissive struct decoder would accept extra private fields.
				// Inspect the actual nested wire objects and their exact keys.
				var groups []map[string]json.RawMessage
				if err := json.Unmarshal(document["groups"], &groups); err != nil ||
					len(groups) != 1 || len(groups[0]) != 2 ||
					string(groups[0]["id"]) != `"paths"` || string(groups[0]["label"]) != `"Paths"` {
					t.Fatalf("groups contain unexpected/missing fields: %s err=%v", wire, err)
				}
				var messages []map[string]json.RawMessage
				if err := json.Unmarshal(document["messages"], &messages); err != nil ||
					len(messages) != 1 || len(messages[0]) != 2 ||
					string(messages[0]["kind"]) != `"information"` || string(messages[0]["text"]) != `"message"` {
					t.Fatalf("messages contain unexpected/missing fields: %s err=%v", wire, err)
				}
			}
		})
	}
}

// A failed semantic callback may not publish its staged candidate, but must
// publish the semantic failure flag. Transport errors and writer errors have
// separate owners and do not substitute for this failure-class witness.
func TestShellCompletionAdapterDoesNotPublishFailedCallbackContribution(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	const jsonRequest = "json\n" + `{"response_encoding":"json","shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--value","fidelity":"exact"},{"value":"","fidelity":"exact"}],"cursor":{"word":1,"byte":0,"space":"argument-bytes"}},"matching":"client"}`
	const recordsRequest = "records\nresponse-encoding\trecords\nshell\tprobe\t1\ninput\texact\t1\t1\t0\targument-bytes\nword\t0\t--value\texact\nword\t1\t\texact\nmatching\tclient\nend\n"
	for _, tc := range []struct {
		name, request string
		records       bool
	}{{"JSON", jsonRequest, false}, {"Records", recordsRequest, true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wire := runShellProjectionFixture(t, executable, tc.request, "callback-error")
			if tc.records {
				records := parseAdapterFuzzRecords(t, wire)
				if !adapterFuzzRecordExists(records, "result", "true") {
					t.Fatalf("semantic failure flag absent: %#v", records)
				}
				for _, record := range records {
					if strings.HasPrefix(record[0], "item") {
						t.Fatalf("failed callback item leaked: %#v", records)
					}
				}
				return
			}
			var response struct {
				Failed bool `json:"failed"`
				Items  []struct {
					Value string `json:"value"`
				} `json:"items"`
			}
			if err := json.Unmarshal(wire, &response); err != nil || !response.Failed {
				t.Fatalf("semantic failure response: %s err=%v", wire, err)
			}
			if len(response.Items) != 0 {
				t.Fatalf("failed callback contribution leaked: %s", wire)
			}
		})
	}
}

// Structural multi-entry replacement is not equivalent to one flattened text
// edit. The public adapter must retain each ordered replacement entry.
func TestShellCompletionAdapterPreservesStructuralMultiEntryReplacement(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	const jsonRequest = "json\n" + `{"response_encoding":"json","shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--value","fidelity":"exact"},{"value":"","fidelity":"exact"}],"cursor":{"word":1,"byte":0,"space":"argument-bytes"}},"matching":"client"}`
	const recordsRequest = "records\nresponse-encoding\trecords\nshell\tprobe\t1\ninput\texact\t1\t1\t0\targument-bytes\nword\t0\t--value\texact\nword\t1\t\texact\nmatching\tclient\nend\n"
	for _, tc := range []struct {
		name, request string
		records       bool
	}{{"JSON", jsonRequest, false}, {"Records", recordsRequest, true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			wire := runShellProjectionFixture(t, executable, tc.request, "replacement")
			if tc.records {
				records := parseAdapterFuzzRecords(t, wire)
				if !adapterFuzzRecordExists(records, "result", "false") || !adapterFuzzRecordExists(records, "item", "0", "candidate", "true", "default") || !adapterFuzzRecordExists(records, "item-replacement", "0", "0", "first") || !adapterFuzzRecordExists(records, "item-replacement", "0", "1", "second") {
					t.Fatalf("missing ordered replacement: %#v", records)
				}
				entries := 0
				for _, record := range records {
					if record[0] == "item-replacement" {
						entries++
					}
				}
				if entries != 2 {
					t.Fatalf("unexpected replacement entry cardinality: %#v", records)
				}
				return
			}
			var response struct {
				Failed bool `json:"failed"`
				Items  []struct {
					Value       string   `json:"value"`
					Replacement []string `json:"replacement"`
				} `json:"items"`
			}
			if err := json.Unmarshal(wire, &response); err != nil || response.Failed || len(response.Items) != 1 || response.Items[0].Value != "candidate" || !slices.Equal(response.Items[0].Replacement, []string{"first", "second"}) {
				t.Fatalf("structural replacement flattened or lost: %s err=%v", wire, err)
			}
		})
	}
}

// An adapter receives only the active native categories it declared itself
// able to enumerate. It must never import the semantic Completion target,
// request indexes or Required/Conditional policy into the wire response.
// These public process fixtures are independent of the direct Complete owner.
func TestShellCompletionAdapterNativeProjectionIsCapabilityGated(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	const jsonCore = `"shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--native","fidelity":"exact"},{"value":"","fidelity":"exact"}],"cursor":{"word":1,"byte":0,"space":"argument-bytes"}},"matching":"client"`
	const recordsCore = "shell\tprobe\t1\ninput\texact\t1\t1\t0\targument-bytes\nword\t0\t--native\texact\nword\t1\t\texact\nmatching\tclient\n"
	for _, native := range []struct{ flag, kind string }{
		{"native", "files"},
		{"paths", "paths"},
		{"directories", "directories"},
		{"executables", "executables"},
		{"users", "users"},
		{"hosts", "hosts"},
		{"environment-variables", "environment-variables"},
	} {
		t.Run(native.kind, func(t *testing.T) {
			t.Parallel()
			coreJSON := strings.Replace(jsonCore, "--native", "--"+native.flag, 1)
			coreRecords := strings.Replace(recordsCore, "--native", "--"+native.flag, 1)
			other := "files"
			if native.kind == other {
				other = "directories"
			}
			for _, tc := range []struct {
				name, request       string
				records, wantNative bool
			}{
				{"JSON supported", "json\n{" + coreJSON + `,"native_capabilities":["` + native.kind + `"]}`, false, true},
				{"JSON absent", "json\n{" + coreJSON + "}", false, false},
				{"JSON unrelated", "json\n{" + coreJSON + `,"native_capabilities":["` + other + `"]}`, false, false},
				{"Records supported", "records\n" + coreRecords + "native-capability\t" + native.kind + "\nend\n", true, true},
				{"Records absent", "records\n" + coreRecords + "end\n", true, false},
				{"Records unrelated", "records\n" + coreRecords + "native-capability\t" + other + "\nend\n", true, false},
			} {
				t.Run(tc.name, func(t *testing.T) {
					t.Parallel()
					wire := runShellProjectionFixture(t, executable, tc.request, "")
					if tc.records {
						actual := parseAdapterFuzzRecords(t, wire)
						expected := [][]string{{"result", "false"}, {"replace", "1", "0", "0"}, {"spacing", "default"}, {"end"}}
						if tc.wantNative {
							expected = append(expected, []string{"native", "0", native.kind})
						}
						slices.SortFunc(actual, compareRecordLines)
						slices.SortFunc(expected, compareRecordLines)
						if !slices.EqualFunc(actual, expected, slices.Equal) {
							t.Fatalf("native Records projection exposed wrong category or private fields: actual=%#v want=%#v", actual, expected)
						}
						return
					}
					var response map[string]json.RawMessage
					if err := json.Unmarshal(wire, &response); err != nil {
						t.Fatalf("native JSON projection %q: %v", wire, err)
					}
					var failed bool
					if err := json.Unmarshal(response["failed"], &failed); err != nil || failed {
						t.Fatalf("native JSON failed: %q err=%v", wire, err)
					}
					nativeWire, present := response["native"]
					if present != tc.wantNative || (present && string(nativeWire) != `["`+native.kind+`"]`) {
						t.Fatalf("wrong native JSON category: kind=%s wantNative=%v wire=%q", native.kind, tc.wantNative, wire)
					}
					wantKeys := []string{"failed", "items", "replace", "spacing"}
					if tc.wantNative {
						wantKeys = append(wantKeys, "native")
					}
					keys := make([]string, 0, len(response))
					for key := range response {
						keys = append(keys, key)
					}
					slices.Sort(keys)
					slices.Sort(wantKeys)
					if !slices.Equal(keys, wantKeys) {
						t.Fatalf("native JSON leaked private response fields: keys=%v wanted=%v wire=%q", keys, wantKeys, wire)
					}
				})
			}
		})
	}
	// Future extension tokens must not suppress a recognized category.
	t.Run("JSON known plus future", func(t *testing.T) {
		t.Parallel()
		wire := runShellProjectionFixture(t, executable, "json\n{"+jsonCore+`,"native_capabilities":["files","future"]}`, "")
		var response map[string]json.RawMessage
		if err := json.Unmarshal(wire, &response); err != nil || string(response["native"]) != `["files"]` {
			t.Fatalf("unknown native extension suppressed known files: %s err=%v", wire, err)
		}
	})
}

func TestShellCompletionAdapterNativeFiltersRequireNegotiation(t *testing.T) {
	t.Parallel()
	executable := buildAdapter(t)
	for _, tc := range []struct {
		flag, kind, capability, filterJSON string
		records                            [][]string
	}{
		{"filtered-files", "files", "file-extensions", `[{"index":0,"extensions":[".yaml",".yml"]}]`, [][]string{{"native-extension", "0", ".yaml"}, {"native-extension", "0", ".yml"}}},
		{"rooted-directories", "directories", "directory-root", `[{"index":0,"directory":"config root"}]`, [][]string{{"native-directory", "0", "config root"}}},
	} {
		t.Run(tc.flag, func(t *testing.T) {
			t.Parallel()
			jsonCore := `"shell":{"family":"probe","version":"1"},"input":{"topology":"exact","exact_argv_prefix":1,"words":[{"value":"--` + tc.flag + `","fidelity":"exact"},{"value":"","fidelity":"exact"}],"cursor":{"word":1,"byte":0,"space":"argument-bytes"}},"matching":"client"`
			recordCore := "shell\tprobe\t1\ninput\texact\t1\t1\t0\targument-bytes\nword\t0\t--" + tc.flag + "\texact\nword\t1\t\texact\nmatching\tclient\nnative-capability\t" + tc.kind + "\n"
			for _, supported := range []bool{false, true} {
				caps := `"` + tc.kind + `"`
				records := recordCore
				if supported {
					caps += `,"` + tc.capability + `"`
					records += "native-capability\t" + tc.capability + "\n"
				}
				wire := runShellProjectionFixture(t, executable, "json\n{"+jsonCore+`,"native_capabilities":[`+caps+`]}`, "")
				var response map[string]json.RawMessage
				if err := json.Unmarshal(wire, &response); err != nil {
					t.Fatal(err)
				}
				if supported {
					if string(response["native"]) != `["`+tc.kind+`"]` || string(response["native_filters"]) != tc.filterJSON {
						t.Fatalf("native JSON=%s", wire)
					}
				} else if response["native"] != nil || response["native_filters"] != nil {
					t.Fatalf("unsupported filter became unrestricted: %s", wire)
				}
				actual := parseAdapterFuzzRecords(t, runShellProjectionFixture(t, executable, "records\n"+records+"end\n", ""))
				expected := [][]string{{"result", "false"}, {"replace", "1", "0", "0"}, {"spacing", "default"}, {"end"}}
				if supported {
					expected = append(expected, []string{"native", "0", tc.kind})
					expected = append(expected, tc.records...)
				}
				slices.SortFunc(actual, compareRecordLines)
				slices.SortFunc(expected, compareRecordLines)
				if !slices.EqualFunc(actual, expected, slices.Equal) {
					t.Fatalf("native records=%v, want %v", actual, expected)
				}
			}
		})
	}
}
