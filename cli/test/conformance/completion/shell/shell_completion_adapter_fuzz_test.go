package conformance

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
)

type adapterFacts struct {
	DiagnosticCode    string `json:"diagnostic_code,omitempty"`
	SinkErrorRetained bool   `json:"sink_error_retained,omitempty"`
}

func selectedAdapterBuildEnv() []string {
	keys := []string{
		"PATH",
		"HOME",
		"USERPROFILE",
		"GOCACHE",
		"GOMODCACHE",
		"GOPATH",
		"GOROOT",
		"GOTOOLCHAIN",
		"GOENV",
		"TMPDIR",
		"TMP",
		"TEMP",
		"CC",
		"CXX",
		"CGO_ENABLED",
		"GOOS",
		"GOARCH",
		"SYSTEMROOT",
		"COMSPEC",
		"WINDIR",
		"PATHEXT",
	}
	env := make([]string, 0, len(keys)+2)
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	env = append(env, "GOWORK=off", "GOPROXY=off")
	return env
}

func selectedAdapterHostEnv() []string {
	keys := []string{
		"PATH",
		"HOME",
		"USERPROFILE",
		"TMPDIR",
		"TMP",
		"TEMP",
		"SYSTEMROOT",
		"COMSPEC",
		"WINDIR",
	}
	env := make([]string, 0, len(keys))
	for _, key := range keys {
		if value, ok := os.LookupEnv(key); ok {
			env = append(env, key+"="+value)
		}
	}
	return env
}

func buildAdapter(t testing.TB) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	binaryName := "adapter"
	if runtime.GOOS == "windows" {
		binaryName += ".exe"
	}
	executable := filepath.Join(t.TempDir(), binaryName)
	// #nosec G204 G702 -- Build the fixed package-local adapter fixture with the local Go toolchain.
	command := exec.CommandContext(ctx, "go", "build", "-o", executable, "./testdata/adapter")
	command.Env = selectedAdapterBuildEnv()
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build adapter: %v, context %v, output %s", err, ctx.Err(), output)
	}
	return executable
}

func runAdapterCommand(t testing.TB, executable string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	// #nosec G204 G702 -- Execute only the test-built adapter fixture with controlled arguments.
	command := exec.CommandContext(ctx, executable, args...)
	command.Env = selectedAdapterHostEnv()
	command.WaitDelay = time.Second
	var stderr bytes.Buffer
	command.Stderr = &stderr
	if err := command.Run(); err != nil {
		t.Fatalf("adapter %v failed: %v, context %v, stderr %s", args, err, ctx.Err(), stderr.String())
	}
}

func runAdapterWire(t *testing.T, executable, candidate, request string) ([]byte, adapterFacts) {
	t.Helper()
	return runAdapterWireWithSink(t, executable, candidate, request, false)
}

// This observes Application.RunFromProcess in an isolated process; the failing
// sink is a closed *os.File, not a private encoder or test-only production seam.
func runAdapterWireWithSink(t *testing.T, executable, candidate, request string, closedSink bool) ([]byte, adapterFacts) {
	t.Helper()
	dir := t.TempDir()
	requestPath := filepath.Join(dir, "request")
	candidatePath := filepath.Join(dir, "candidate")
	outputPath := filepath.Join(dir, "output")
	resultPath := filepath.Join(dir, "result.json")
	if err := os.WriteFile(requestPath, []byte(request), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(candidatePath, []byte(candidate), 0o600); err != nil {
		t.Fatal(err)
	}
	mode := "wire"
	if closedSink {
		mode = "closed-sink"
	}
	runAdapterCommand(t, executable, mode, requestPath, candidatePath, outputPath, resultPath)
	// #nosec G304 -- Private output path is constructed within this test case's TempDir.
	wire, err := os.ReadFile(outputPath)
	if err != nil {
		t.Fatal(err)
	}
	// #nosec G304 -- Private output path is constructed within this test case's TempDir.
	resultBytes, err := os.ReadFile(resultPath)
	if err != nil {
		t.Fatal(err)
	}
	var result adapterFacts
	if err := json.Unmarshal(resultBytes, &result); err != nil {
		t.Fatalf("decode result: %v bytes=%q", err, resultBytes)
	}
	return wire, result
}

func parseAdapterFuzzRecords(t *testing.T, data []byte) [][]string {
	t.Helper()
	if len(data) == 0 || data[len(data)-1] != '\n' {
		t.Fatalf("records response missing LF: %q", data)
	}
	lines := strings.Split(string(data[:len(data)-1]), "\n")
	out := make([][]string, 0, len(lines))
	for _, line := range lines {
		parts := strings.Split(line, "\t")
		for i := 1; i < len(parts); i++ {
			parts[i] = unescapeAdapterFuzzField(t, parts[i])
		}
		out = append(out, parts)
	}
	return out
}

func unescapeAdapterFuzzField(t *testing.T, value string) string {
	t.Helper()
	var b strings.Builder
	for i := 0; i < len(value); i++ {
		if value[i] != '\\' {
			b.WriteByte(value[i])
			continue
		}
		if i+1 >= len(value) {
			t.Fatalf("bad escape %q", value)
		}
		i++
		switch value[i] {
		case '\\':
			b.WriteByte('\\')
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		case 'x':
			if i+2 >= len(value) {
				t.Fatalf("short hex %q", value)
			}
			v, err := strconv.ParseUint(value[i+1:i+3], 16, 8)
			if err != nil {
				t.Fatalf("bad hex %q", value)
			}
			b.WriteByte(byte(v))
			i += 2
		default:
			t.Fatalf("unknown escape %q", value)
		}
	}
	return b.String()
}

func adapterFuzzRecordExists(records [][]string, want ...string) bool {
	return slices.ContainsFunc(records, func(record []string) bool { return slices.Equal(record, want) })
}

func recordsFuzzRequest(wordLines []string, cursorWord string) string {
	lines := make([]string, 0, 6+len(wordLines))
	lines = append(lines, "records", "shell\tprobe\t1", "input\tuncertain\t0\t"+cursorWord+"\t0\tobserved-word-bytes")
	lines = append(lines, wordLines...)
	lines = append(lines, "matching\tclient", "end", "")
	return strings.Join(lines, "\n")
}

func FuzzShellCompletionAdapterRecordsFieldRoundTrip(f *testing.F) {
	executable := buildAdapter(f)
	for _, seed := range []string{"plain", "tab\tvalue", "line\nvalue", "return\rvalue", `slash\\value`, "βash"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		request := strings.Join([]string{"records", "shell\tprobe\t1", "input\texact\t1\t1\t0\targument-bytes", "word\t0\t--value\texact", "word\t1\t\texact", "matching\tclient", "end", ""}, "\n")
		wire, result := runAdapterWire(t, executable, value, request)
		if strings.IndexByte(value, 0) >= 0 {
			if result.DiagnosticCode == "" {
				t.Fatalf("Records ABI accepted NUL candidate; wire=%q", wire)
			}
			return
		}
		if result.DiagnosticCode != "" {
			t.Fatalf("Records ABI round trip failed: %s wire=%q", result.DiagnosticCode, wire)
		}
		records := parseAdapterFuzzRecords(t, wire)
		if !adapterFuzzRecordExists(records, "item", "0", value, "false", "default") {
			t.Fatalf("candidate did not round-trip: records=%#v", records)
		}
	})
}

func FuzzShellCompletionAdapterCanonicalInteger(f *testing.F) {
	executable := buildAdapter(f)
	for _, seed := range []string{"0", "1", "-1", "01", "+1", "-0", "15", "16", "9223372036854775807", "not-an-int"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, value string) {
		parsed, err := strconv.ParseInt(value, 10, 0)
		canonical := err == nil && value != "" && value != "-0" && !strings.HasPrefix(value, "+") && (len(value) <= 1 || value[0] != '0') && strconv.FormatInt(parsed, 10) == value
		inProbeRange := canonical && parsed >= 0 && parsed < 16
		index := 0
		if inProbeRange {
			index = int(parsed)
		}
		lines := make([]string, 0, index+1)
		for i := range index {
			lines = append(lines, "word\t"+strconv.Itoa(i)+"\tx\tlexical")
		}
		lines = append(lines, "word\t"+value+"\tx\tlexical")
		wire, result := runAdapterWire(t, executable, "x", recordsFuzzRequest(lines, strconv.Itoa(index)))
		if inProbeRange && result.DiagnosticCode != "" {
			t.Fatalf("canonical in-range integer %q rejected: %s", value, result.DiagnosticCode)
		}
		if !inProbeRange && (result.DiagnosticCode != string(cli.DiagnosticCompletionProtocolMismatch) || len(wire) != 0) {
			t.Fatalf("invalid integer %q did not fail closed: diagnostic=%q wire=%q", value, result.DiagnosticCode, wire)
		}
	})
}

func FuzzShellCompletionAdapterRecordsRequireContiguousWordIndexes(f *testing.F) {
	executable := buildAdapter(f)
	for _, count := range []uint8{1, 2, 3, 8} {
		f.Add(count)
	}
	f.Fuzz(func(t *testing.T, rawCount uint8) {
		count := int(rawCount%16) + 1
		lines := make([]string, 0, count)
		for i := range count {
			lines = append(lines, "word\t"+strconv.Itoa(i)+"\tx\tlexical")
		}
		_, canonical := runAdapterWire(t, executable, "x", recordsFuzzRequest(lines, "0"))
		if canonical.DiagnosticCode != "" {
			t.Fatalf("contiguous indexes rejected: %s", canonical.DiagnosticCode)
		}
		if count == 1 {
			return
		}
		gap := append([]string(nil), lines...)
		gap[1] = "word\t" + strconv.Itoa(count+1) + "\tx\tlexical"
		wire, bad := runAdapterWire(t, executable, "x", recordsFuzzRequest(gap, "0"))
		if bad.DiagnosticCode != string(cli.DiagnosticCompletionProtocolMismatch) || len(wire) != 0 {
			t.Fatalf("non-contiguous word indexes did not fail closed: diagnostic=%q wire=%q", bad.DiagnosticCode, wire)
		}
	})
}

func FuzzShellCompletionAdapterJSONRejectsUnknownCoreField(f *testing.F) {
	executable := buildAdapter(f)
	for _, seed := range []string{"unknown", "future-core", "x", "shell_extra"} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, field string) {
		if field == "" || field == "response_encoding" || field == "shell" || field == "input" || field == "matching" || field == "capabilities" || field == "native_capabilities" {
			t.Skip()
		}
		core := `"shell":{"family":"probe","version":"1"},"input":{"words":[{"value":""}],"cursor":{"word":0,"byte":0}}`
		request := "json\n{" + core + "," + strconv.Quote(field) + `:true}`
		wire, result := runAdapterWire(t, executable, "x", request)
		if result.DiagnosticCode != string(cli.DiagnosticCompletionProtocolMismatch) || len(wire) != 0 {
			t.Fatalf("unknown JSON core field %q did not fail closed: diagnostic=%q wire=%q", field, result.DiagnosticCode, wire)
		}
	})
}
