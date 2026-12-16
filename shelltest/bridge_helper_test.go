//go:build !windows

package shelltest_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Execute the actual copied helper, including its init discriminator. The peer
// encodes the private wire independently and observes the native stdout, exit
// status and acknowledgement. It does not call the engine's serializer.
func TestNativeHelperTransportsExactProcessRequest(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name          string
		length        int
		emptyResponse bool
	}{{
		name:          "empty-stdin",
		length:        0,
		emptyResponse: true,
	}, {
		name:   "binary-stdin",
		length: 4,
	}, {
		name:   "maximum-stdin",
		length: 8 << 20,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			length := tc.length
			t.Parallel()
			parent := t.Context()
			listener, err := (&net.ListenConfig{}).Listen(parent, "tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = listener.Close() }()
			capability := bytes.Repeat([]byte{0x1a}, 32)
			helper := copyNativeHelper(t)
			addressValue := listener.Addr()
			address := addressValue.String()
			bootstrapValue := helperBootstrap(address, capability)
			writeHelperSidecar(t, helper, ".shelltest-bootstrap", bootstrapValue)
			const epoch = "0123456789abcdef0123456789abcdef"
			writeHelperSidecar(t, helper, ".shelltest-bootstrap.arm", epoch)
			directory := t.TempDir()
			cwd := filepath.Join(directory, "café")
			if err := os.Mkdir(cwd, 0o700); err != nil {
				t.Fatal(err)
			}
			stdin := bytes.Repeat([]byte{0, 10, 0xff, 13}, length/4)
			args := []string{helper, "é\n", "", "a\xffb"}
			environ := []string{"A=one\nB", "EMPTY=", "UTF8=\u754c", "OPAQUE=a\xffb"}
			ctx, cancel := context.WithTimeout(parent, 30*time.Second)
			defer cancel()
			cmd := exec.Command(helper, args[1:]...) //nolint:gosec,noctx // The explicit test child owner controls release.
			cmd.Dir = cwd
			cmd.Env = environ
			cmd.Stdin = bytes.NewReader(stdin)
			capture, err := startCapturedProcess(ctx, cmd, separateOutput)
			defer func() {
				if err := capture.abandon(ctx); err != nil {
					t.Logf("abandon helper: %v", err)
				}
			}()
			if err != nil {
				t.Fatal(err)
			}
			tcp, ok := listener.(*net.TCPListener)
			if !ok {
				t.Fatal("expected TCP listener")
			}
			acceptNow := time.Now()
			deadline := acceptNow.Add(15 * time.Second)
			if err := tcp.SetDeadline(deadline); err != nil {
				t.Fatal(err)
			}
			conn, err := listener.Accept()
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = conn.Close() }()
			peerNow := time.Now()
			peerDeadline := peerNow.Add(15 * time.Second)
			if err := conn.SetDeadline(peerDeadline); err != nil {
				t.Fatal(err)
			}
			presented := make([]byte, 32)
			_, err = io.ReadFull(conn, presented)
			if err != nil {
				t.Fatalf("helper capability %x: %v", presented, err)
			}
			if !bytes.Equal(presented, capability) {
				t.Fatalf("helper capability %x: %v", presented, err)
			}
			want := []byte{1}
			for _, values := range [][]string{args, environ} {
				want = peerCount(want, len(values))
				for _, value := range values {
					want = peerString(want, value)
				}
			}
			want = peerString(want, cwd)
			want = peerString(want, epoch)
			stdinFrame := peerCount(want, len(stdin))
			want = append(stdinFrame, stdin...) //nolint:gocritic // peerCount stages the request prefix separately from the frame being assembled.
			got := readNativeHelperFrame(t, conn, 16<<20)
			if !bytes.Equal(got, want) {
				var mismatch int
				for mismatch < min(len(got), len(want)) && got[mismatch] == want[mismatch] {
					mismatch++
				}
				t.Fatalf("native request changed at offset %d: got length %d, want %d", mismatch, len(got), len(want))
			}
			response := []byte("wire\x00\xff\n\u754c")
			if tc.emptyResponse {
				response = nil
			}
			responseFrame := peerCount(nil, len(response))
			for _, b := range append(responseFrame, response...) {
				if _, err := conn.Write([]byte{b}); err != nil {
					t.Fatal(err)
				}
			}
			if ack := readNativeHelperFrame(t, conn, 1); !bytes.Equal(ack, []byte{1}) {
				t.Fatalf("wrong helper acknowledgement: %x", ack)
			}
			var tail [1]byte
			if n, err := conn.Read(tail[:]); n != 0 || !errors.Is(err, io.EOF) {
				t.Fatalf("helper did not close cleanly: %d %v", n, err)
			}
			result := capture.wait(ctx, time.Second)
			if result.exit != nil {
				t.Fatalf("native helper result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
			if result.transport != nil {
				t.Fatalf("native helper result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
			if !bytes.Equal(result.stdout, response) {
				t.Fatalf("native helper result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
			if len(result.stderr) != 0 {
				t.Fatalf("native helper result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
		})
	}
}

func copyNativeHelper(t *testing.T) string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	directory := t.TempDir()
	helper := filepath.Join(directory, "alienctl")
	// A hard link preserves the exact executable bytes and avoids duplicating
	// a large test binary for each native peer. Fall back to a private copy.
	if err := os.Link(executable, helper); err != nil {
		data, err := os.ReadFile(executable) //nolint:gosec // Exact current test executable.
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(helper, data, 0o700); err != nil { //nolint:gosec // Private native test executable.
			t.Fatal(err)
		}
	}
	return helper
}

func writeHelperSidecar(t *testing.T, helper, suffix, text string) {
	t.Helper()
	if err := os.WriteFile(helper+suffix, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func helperBootstrap(endpoint string, capability []byte) string {
	return "commandment-shelltest-bridge-v1\n" + endpoint + "\n" + hex.EncodeToString(capability) + "\n"
}

func readNativeHelperFrame(t *testing.T, conn net.Conn, limit uint32) []byte {
	t.Helper()
	var header [4]byte
	if _, err := io.ReadFull(conn, header[:]); err != nil {
		t.Fatal(err)
	}
	length := binary.BigEndian.Uint32(header[:])
	if length > limit {
		t.Fatalf("native helper frame %d exceeds %d", length, limit)
	}
	payload := make([]byte, int(length))
	if _, err := io.ReadFull(conn, payload); err != nil {
		t.Fatal(err)
	}
	return payload
}

func TestNativeHelperRejectsMalformedBootstrap(t *testing.T) {
	t.Parallel()
	data := bytes.Repeat([]byte{0x1a}, 32)
	valid := helperBootstrap("127.0.0.1:12345", data)
	for _, tc := range []struct{ name, bootstrap, subject string }{
		{
			name:      "empty",
			bootstrap: "",
			subject:   "invalid application bridge bootstrap",
		},
		{
			name:      "oversize",
			bootstrap: strings.Repeat("x", 257),
			subject:   "bootstrap exceeds limit",
		},
		{
			name:      "missing-newline",
			bootstrap: strings.TrimSuffix(valid, "\n"),
			subject:   "invalid application bridge bootstrap",
		},
		{
			name:      "extra",
			bootstrap: valid + "x",
			subject:   "invalid application bridge bootstrap",
		},
		{
			name:      "wrong-magic",
			bootstrap: strings.Replace(valid, "v1", "v2", 1),
			subject:   "invalid application bridge bootstrap",
		},
		{
			name:      "wrong-host",
			bootstrap: strings.Replace(valid, "127.0.0.1", "127.0.0.2", 1),
			subject:   "invalid application bridge endpoint",
		},
		{
			name:      "zero-port",
			bootstrap: strings.Replace(valid, "12345", "0", 1),
			subject:   "invalid application bridge endpoint",
		},
		{
			name:      "uppercase",
			bootstrap: strings.Replace(valid, "1a1a", "1A1a", 1),
			subject:   "invalid application bridge capability",
		},
		{
			name:      "illegal-hex",
			bootstrap: strings.Replace(valid, "1a1a", "1g1a", 1),
			subject:   "invalid application bridge capability",
		},
		{
			name:      "short-hex",
			bootstrap: strings.Replace(valid, "1a1a", "1a", 1),
			subject:   "invalid application bridge capability",
		},
		{
			name:      "long-hex",
			bootstrap: strings.Replace(valid, "1a1a", "1a1a1a", 1),
			subject:   "invalid application bridge capability",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parent := t.Context()
			helper := copyNativeHelper(t)
			writeHelperSidecar(t, helper, ".shelltest-bootstrap", tc.bootstrap)
			ctx, cancel := context.WithTimeout(parent, 15*time.Second)
			defer cancel()
			cmd := exec.Command(helper) //nolint:gosec,noctx // The isolated capture watchdog owns cancellation.
			result := captureHelperOutput(ctx, cmd)
			if !helperDiagnosticFailure(result, tc.subject) {
				t.Fatalf("bootstrap rejection: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
			if strings.Contains(string(result.stderr), "shelltest helper: connect") {
				t.Fatalf("bootstrap rejection: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
		})
	}
}

type helperResponseFixture struct {
	listener   *net.TCPListener
	capability []byte
	helper     string
	ctx        context.Context //nolint:containedctx // The fixture owns its bounded response context.
}

func startHelperResponseFixture(t *testing.T) *helperResponseFixture {
	t.Helper()
	parent := t.Context()
	networkListener, err := (&net.ListenConfig{}).Listen(parent, "tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = networkListener.Close() })
	listener, ok := networkListener.(*net.TCPListener)
	if !ok {
		t.Fatal("expected TCP listener")
	}
	capability := bytes.Repeat([]byte{0x1a}, 32)
	helper := copyNativeHelper(t)
	addressValue := listener.Addr()
	address := addressValue.String()
	bootstrapValue := helperBootstrap(address, capability)
	writeHelperSidecar(t, helper, ".shelltest-bootstrap", bootstrapValue)
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	t.Cleanup(cancel)
	return &helperResponseFixture{
		listener:   listener,
		capability: capability,
		helper:     helper,
		ctx:        ctx,
	}
}

func (f *helperResponseFixture) sendResponse(t *testing.T, response []byte) *net.TCPConn {
	t.Helper()
	acceptNow := time.Now()
	deadline := acceptNow.Add(15 * time.Second)
	if err := f.listener.SetDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	conn, err := f.listener.AcceptTCP()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	peerNow := time.Now()
	peerDeadline := peerNow.Add(15 * time.Second)
	if err := conn.SetDeadline(peerDeadline); err != nil {
		t.Fatal(err)
	}
	presented := make([]byte, 32)
	_, err = io.ReadFull(conn, presented)
	if err != nil {
		t.Fatalf("capability: %x %v", presented, err)
	}
	if !bytes.Equal(presented, f.capability) {
		t.Fatalf("capability: %x %v", presented, err)
	}
	request := readNativeHelperFrame(t, conn, 16<<20)
	if len(request) == 0 || request[0] != 1 {
		t.Fatal("missing helper request")
	}
	if _, err := conn.Write(response); err != nil {
		t.Fatal(err)
	}
	if err := conn.CloseWrite(); err != nil {
		t.Fatal(err)
	}
	return conn
}

// A helper must not acknowledge delivery of a malformed response or a
// response which could not be written to its native caller.
func TestNativeHelperRejectsMalformedResponse(t *testing.T) {
	t.Parallel()
	truncatedBody := peerCount(nil, 4)
	truncatedBody = append(truncatedBody, 'x')
	oversizeHeader := peerCount(nil, (8<<20)+1)
	for _, tc := range []struct {
		name     string
		response []byte
		subject  string
	}{
		{
			name:     "truncated-header",
			response: []byte{0, 0},
			subject:  "response: shelltest: read application bridge frame header",
		},
		{
			name:     "oversize",
			response: oversizeHeader,
			subject:  "frame exceeds limit",
		},
		{
			name:     "truncated-body",
			response: truncatedBody,
			subject:  "response: shelltest: read application bridge frame payload",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fixture := startHelperResponseFixture(t)
			cmd := exec.Command(fixture.helper) //nolint:gosec,noctx // The explicit test child owner controls release.
			capture, err := startCapturedProcess(fixture.ctx, cmd, separateOutput)
			defer func() {
				if err := capture.abandon(fixture.ctx); err != nil {
					t.Logf("abandon helper: %v", err)
				}
			}()
			if err != nil {
				t.Fatal(err)
			}
			conn := fixture.sendResponse(t, tc.response)
			var ack [1]byte
			if n, err := conn.Read(ack[:]); n != 0 || !errors.Is(err, io.EOF) {
				t.Fatalf("undelivered response acknowledged: %d %v", n, err)
			}
			result := capture.wait(fixture.ctx, time.Second)
			if result.transport != nil {
				t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
			exit, ok := errors.AsType[*exec.ExitError](result.exit)
			if !ok {
				t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
			if !helperDiagnosticExit(exit, string(result.stderr), tc.subject) {
				t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
			if len(result.stdout) != 0 {
				t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
		})
	}
}

func TestNativeHelperRejectsClosedOutput(t *testing.T) {
	t.Parallel()
	fixture := startHelperResponseFixture(t)
	closedResponse := peerCount(nil, 4)
	closedResponse = append(closedResponse, []byte("data")...)
	cmd := exec.Command(fixture.helper) //nolint:gosec,noctx // The explicit test child owner controls release.
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outputReader, outputWriter := reader, writer
	defer func() { _ = closeFile(outputReader); _ = closeFile(outputWriter) }()
	if err := closeFile(reader); err != nil {
		t.Fatal(err)
	}
	cmd.Stdout = writer
	capture, err := startCapturedProcess(fixture.ctx, cmd, separateOutput)
	defer func() {
		if err := capture.abandon(fixture.ctx); err != nil {
			t.Logf("abandon helper: %v", err)
		}
	}()
	if err != nil {
		t.Fatal(err)
	}
	if err := closeFile(outputWriter); err != nil {
		t.Fatal(err)
	}
	conn := fixture.sendResponse(t, closedResponse)
	var ack [1]byte
	if n, err := conn.Read(ack[:]); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("undelivered response acknowledged: %d %v", n, err)
	}
	result := capture.wait(fixture.ctx, time.Second)
	if result.transport != nil {
		t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
	}
	exit, ok := errors.AsType[*exec.ExitError](result.exit)
	if !ok {
		t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
	}
	if !helperClosedOutputExit(exit) {
		t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
	}
	if len(result.stdout) != 0 {
		t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
	}
}

func TestNativeHelperRejectsPartialOutput(t *testing.T) {
	t.Parallel()
	fixture := startHelperResponseFixture(t)
	partialResponse := peerCount(nil, 1<<20)
	partialBody := bytes.Repeat([]byte{'x'}, 1<<20)
	partialResponse = append(partialResponse, partialBody...)
	cmd := exec.Command(fixture.helper) //nolint:gosec,noctx // The explicit test child owner controls release.
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outputReader, outputWriter := reader, writer
	defer func() { _ = closeFile(outputReader); _ = closeFile(outputWriter) }()
	cmd.Stdout = writer
	capture, err := startCapturedProcess(fixture.ctx, cmd, separateOutput)
	defer func() {
		if err := capture.abandon(fixture.ctx); err != nil {
			t.Logf("abandon helper: %v", err)
		}
	}()
	if err != nil {
		t.Fatal(err)
	}
	if err := closeFile(outputWriter); err != nil {
		t.Fatal(err)
	}
	conn := fixture.sendResponse(t, partialResponse)
	// Observe actual response bytes before removing the reader. An
	// unrelated exit or even a self-generated SIGPIPE before delivery
	// cannot satisfy this premise.
	outputNow := time.Now()
	deadline := outputNow.Add(5 * time.Second)
	if err := outputReader.SetReadDeadline(deadline); err != nil {
		t.Fatal(err)
	}
	prefix := make([]byte, 1024)
	_, err = io.ReadFull(outputReader, prefix)
	if err != nil {
		t.Fatalf("native delivery did not begin: %q %v", prefix, err)
	}
	wantPrefix := bytes.Repeat([]byte{'x'}, len(prefix))
	if !bytes.Equal(prefix, wantPrefix) {
		t.Fatalf("native delivery did not begin: %q %v", prefix, err)
	}
	if err := closeFile(outputReader); err != nil {
		t.Fatal(err)
	}
	var ack [1]byte
	if n, err := conn.Read(ack[:]); n != 0 || !errors.Is(err, io.EOF) {
		t.Fatalf("undelivered response acknowledged: %d %v", n, err)
	}
	result := capture.wait(fixture.ctx, time.Second)
	if result.transport != nil {
		t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
	}
	exit, ok := errors.AsType[*exec.ExitError](result.exit)
	if !ok {
		t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
	}
	if !helperClosedOutputExit(exit) {
		t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
	}
	if len(result.stdout) != 0 {
		t.Fatalf("undelivered response result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
	}
}

func TestNativeHelperRejectsOversizeInputBeforeConnection(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, marker, subject string
		stdin                 int
	}{
		{
			name:    "stdin",
			marker:  "",
			subject: "stdin",
			stdin:   (8 << 20) + 1,
		},
		{
			name:    "arm-marker",
			marker:  strings.Repeat("x", 257),
			subject: "arm marker exceeds limit",
			stdin:   0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			parent := t.Context()
			listener, err := (&net.ListenConfig{}).Listen(parent, "tcp4", "127.0.0.1:0")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = listener.Close() }()
			helper := copyNativeHelper(t)
			addressValue := listener.Addr()
			address := addressValue.String()
			data := bytes.Repeat([]byte{0x1a}, 32)
			bootstrapValue := helperBootstrap(address, data)
			writeHelperSidecar(t, helper, ".shelltest-bootstrap", bootstrapValue)
			if tc.marker != "" {
				writeHelperSidecar(t, helper, ".shelltest-bootstrap.arm", tc.marker)
			}
			ctx, cancel := context.WithTimeout(parent, 15*time.Second)
			defer cancel()
			cmd := exec.Command(helper) //nolint:gosec,noctx // The isolated capture watchdog owns cancellation.
			cmd.Stdin = bytes.NewReader(make([]byte, tc.stdin))
			result := captureHelperOutput(ctx, cmd)
			if !helperDiagnosticFailure(result, tc.subject) {
				t.Fatalf("oversize input result: %v transport=%v stdout=%q stderr=%q", result.exit, result.transport, result.stdout, result.stderr)
			}
			tcp, ok := listener.(*net.TCPListener)
			if !ok {
				t.Fatal("not TCP")
			}
			now := time.Now()
			deadline := now.Add(100 * time.Millisecond)
			if err := tcp.SetDeadline(deadline); err != nil {
				t.Fatal(err)
			}
			conn, err := tcp.AcceptTCP()
			if err == nil {
				_ = conn.Close()
				t.Fatal("helper connected after rejecting input")
			}
			timeout, ok := errors.AsType[net.Error](err)
			if !ok || !timeout.Timeout() {
				t.Fatal(err)
			}
		})
	}
}

// The closed-reader case is a native stdout delivery failure, not a
// malformed frame or an arbitrary process exit. A closed pipe on stdout
// terminates the Go helper with SIGPIPE on Unix.
func helperClosedOutputExit(exit *exec.ExitError) bool {
	status, ok := exit.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGPIPE
}

func helperDiagnosticExit(exit *exec.ExitError, stderr, subject string) bool {
	return exit.ExitCode() == 2 && subject != "" && strings.Contains(stderr, subject)
}

// A direct helper has distinct protocol output and diagnostic streams. A
// diagnostic on stdout is itself an invalid native response.
func captureHelperOutput(ctx context.Context, cmd *exec.Cmd) capturedStreams {
	capture, err := startCapturedProcess(ctx, cmd, separateOutput)
	if capture == nil {
		result := capturedStreams{
			transport: err,
		}
		return result
	}
	result := capture.wait(ctx, time.Second)
	result.transport = errors.Join(err, result.transport)
	return result
}

func helperDiagnosticFailure(result capturedStreams, subject string) bool {
	if result.transport != nil {
		return false
	}
	if len(result.stdout) != 0 {
		return false
	}
	exit, ok := errors.AsType[*exec.ExitError](result.exit)
	if !ok {
		return false
	}
	stderr := string(result.stderr)
	return helperDiagnosticExit(exit, stderr, subject)
}
