//go:build !windows

package shelltest_test

import (
	"context"
	_ "embed"
	"encoding/binary"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

//go:embed testdata/application_peer.bash
var applicationPeerSource string

type applicationPeerResult struct {
	ResponseText string `json:"response_text"`
	AckWritten   bool   `json:"ack_written"`
	NoiseChecked bool   `json:"noise_checked"`
	NoiseBytes   int    `json:"noise_bytes"`
	NoiseEOF     bool   `json:"noise_eof"`
}

func buildApplicationPeer(t testing.TB) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	executable := filepath.Join(t.TempDir(), "applicationpeer")
	// #nosec G204 G702 -- Build the fixed package-local application peer fixture with the local Go toolchain.
	command := exec.CommandContext(ctx, "go", "build", "-o", executable, "./testdata/applicationpeer")
	command.Env = selectedShelltestBuildEnv()
	output, err := command.CombinedOutput()
	if err != nil {
		t.Fatalf("build applicationpeer: %v, context %v, output %s", err, ctx.Err(), output)
	}
	return executable
}

func selectedShelltestBuildEnv() []string {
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

// This peer exercises the actual native helper transport. Unlike a synthetic
// bridge state, its response must be produced by the supplied application.
func TestNativeApplicationExchangeAdmission(t *testing.T) {
	t.Parallel()
	executable := buildApplicationPeer(t)
	for _, scenario := range []string{"valid", "empty-shell-version"} {
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			resultPath := filepath.Join(t.TempDir(), "peer-result.json")
			target := applicationPeerTarget(t, executable, scenario, resultPath)
			app := applicationPeerApplication(t)
			input := shelltest.Input{
				BeforeCursor: "alienctl re",
			}
			got := shelltest.Complete(t, app, target, input)
			if got != "interpreted" {
				t.Fatalf("application peer completion = %q", got)
			}
			result := readApplicationPeerResult(t, resultPath)
			if !result.AckWritten || !strings.Contains(result.ResponseText, "item\t0\tremote\t") || !strings.HasSuffix(result.ResponseText, "end\n") {
				t.Fatalf("application peer wire result = %#v", result)
			}
		})
	}
}

func TestNativeApplicationExchangeAdmitsAfterRejectedNoise(t *testing.T) {
	t.Parallel()
	executable := buildApplicationPeer(t)
	resultPath := filepath.Join(t.TempDir(), "peer-result.json")
	target := applicationPeerTarget(t, executable, "noise", resultPath)
	app := applicationPeerApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	got := shelltest.Complete(t, app, target, input)
	if got != "interpreted" {
		t.Fatalf("application peer completion = %q", got)
	}
	result := readApplicationPeerResult(t, resultPath)
	if !result.NoiseChecked || result.NoiseBytes != 0 || !result.NoiseEOF {
		t.Fatalf("rejected noise observation = %#v", result)
	}
	if !result.AckWritten || !strings.Contains(result.ResponseText, "item\t0\tremote\t") || !strings.HasSuffix(result.ResponseText, "end\n") {
		t.Fatalf("application peer wire result = %#v", result)
	}
}

func readApplicationPeerResult(t *testing.T, path string) applicationPeerResult {
	t.Helper()
	// #nosec G304 -- Private temp result path owned by this test.
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read application peer result: %v", err)
	}
	var result applicationPeerResult
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatalf("decode application peer result: %v", err)
	}
	return result
}

func applicationPeerTarget(t *testing.T, executablePath, scenario, resultPath string) shelltest.Target[string] {
	t.Helper()
	generate := func(g cli.ShellCompletionGeneration) (string, error) {
		peer := shellQuote(scenario)
		application := shellQuote(g.ApplicationName)
		activation := shellQuote(g.ActivationEnvironment + "=" + g.ActivationValue)
		executable := shellQuote(executablePath)
		pairs := []string{
			"@SHELLTEST_PEER@", peer,
			"@SHELLTEST_APPLICATION@", application,
			"@SHELLTEST_ACTIVATION@", activation,
			"@SHELLTEST_EXECUTABLE@", executable,
		}
		replacer := strings.NewReplacer(pairs...)
		script := replacer.Replace(applicationPeerSource)
		return script, nil
	}
	provider := cli.Shell.Custom("application-wire-peer", generate)
	bash := bashRuntime(t)
	target := bashTarget(t, bash, provider)
	prepare := func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		path := shellQuote(integration)
		boundary := bashBoundary(t)
		gate := setup.CompletionBoundary("\x1d")
		script := "source " + path + "\nPS1='audit> '\n" + boundary
		rc := setup.File("bashrc", script)
		setup.Env("SHELLTEST_BOUNDARY_HELPER", gate)
		setup.Env("SHELLTEST_PEER_RESULT", resultPath)
		setup.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	target.Prepare = prepare
	interpret := func(shelltest.Observation) (string, error) {
		return "interpreted", nil
	}
	target.Interpret = interpret
	return target
}

// The actual application declares an observable destination for both an
// independent environment variable and the private activation name. A direct
// request proves the latter is not an intrinsically invisible CLI value.
func applicationPeerApplication(t *testing.T) cli.Application {
	t.Helper()
	const canaryName = "EXCHANGE_CANARY"
	var generation cli.ShellCompletionGeneration
	generate := func(g cli.ShellCompletionGeneration) (string, error) { generation = g; return "", nil }
	observer := cli.Shell.Custom("wire-peer-generation", generate)
	preliminary, err := cli.Compile(cli.Definition[struct{}]{
		Name: "alienctl",
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := preliminary.ShellCompletionScript(observer); err != nil {
		t.Fatal(err)
	}
	type config struct{ Value, Canary, Private string }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[config]) {
			canary := root.Values.String(&root.Config.Canary)
			root.Values.Environment(canary, canaryName)
			private := root.Values.String(&root.Config.Private)
			root.Values.Environment(private, generation.ActivationEnvironment)
			complete := func(_ context.Context, cfg *config, _ cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				value := "rejected-environment"
				if cfg.Canary == "peer" && cfg.Private == "" {
					value = "remote"
				}
				if cfg.Canary == "peer" && cfg.Private == "direct-private" {
					value = "revealed-private"
				}
				result := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: value,
					}},
				}
				return result, nil
			}
			root.Arguments.String(&root.Config.Value, "value").CompleteBy(complete).From(canary, private.OptionalDependency())
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	parent := t.Context()
	request := cli.CompletionRequest{
		Args: []string{"re"},
		Cursor: cli.CompletionCursor{
			Argument: 0,
			Byte:     2,
		},
		Env: cli.Env{{
			Name:  canaryName,
			Value: "peer",
		}, {
			Name:  generation.ActivationEnvironment,
			Value: "direct-private",
		}},
	}
	direct, err := app.Complete(parent, request)
	if err != nil {
		t.Fatalf("application peer fixture failure: direct environment control %#v %v", direct.Items, err)
	}
	if len(direct.Items) != 1 {
		t.Fatalf("application peer fixture failure: direct environment control %#v %v", direct.Items, err)
	}
	if direct.Items[0].Value != "revealed-private" {
		t.Fatalf("application peer fixture failure: direct environment control %#v %v", direct.Items, err)
	}
	return app
}

func peerCount(payload []byte, size int) []byte {
	return binary.BigEndian.AppendUint32(payload, uint32(size)) //nolint:gosec // Bounded test data.
}

func peerString(payload []byte, value string) []byte {
	frame := peerCount(payload, len(value))
	return append(frame, value...)
}

func TestCompletionBoundaryWithIncompletePresentation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, output string
		lines        []string
	}{
		{
			name:   "complete",
			output: "\x1b[2J\x1b[Hheld",
			lines:  []string{"held"},
		},
		{
			name:   "empty",
			output: "\x1b[2J\x1b[H",
			lines:  []string{},
		},
		{
			name:   "osc",
			output: "\x1b]0;unfinished",
		},
		{
			name:   "dcs",
			output: "\x1bPunfinished",
		},
		{
			name:   "csi",
			output: "\x1b[123",
		},
		{
			name:   "utf8",
			output: "\xe2\x82",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertHeldScreen(t, test.output, test.lines)
		})
	}
}
