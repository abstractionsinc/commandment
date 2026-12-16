package shelltest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/shelltest"
)

type isolatedOutput struct {
	output    []byte
	exit      error
	transport error
}

// captureBoundedOutput captures the chronological combined stream. The same
// native test owner can capture separate streams for direct helper tests.
func captureBoundedOutput(ctx context.Context, cmd *exec.Cmd, drainAllowance time.Duration) isolatedOutput {
	capture, err := startCapturedProcess(ctx, cmd, combinedOutput)
	if capture == nil {
		result := isolatedOutput{
			transport: err,
		}
		return result
	}
	result := capture.wait(ctx, drainAllowance)
	failure := errors.Join(err, result.transport)
	output := isolatedOutput{
		output:    result.stdout,
		exit:      result.exit,
		transport: failure,
	}
	return output
}

// testChild owns one status consumer. Waiting deadlines belong to the caller,
// not the actual Wait. A denied kill leaves eventual reap with this owner.
// This test implementation deliberately does not use shelltest's native owner.
type testChild struct {
	process *os.Process
	done    chan struct{}
	exit    error
}

func observeChild(cmd *exec.Cmd) *testChild {
	child := &testChild{
		process: cmd.Process,
		done:    make(chan struct{}),
	}
	go func() {
		child.exit = cmd.Wait()
		close(child.done)
	}()
	return child
}

func (c *testChild) settle(ctx context.Context, allowance time.Duration) (error, error) {
	select {
	case <-c.done:
		return c.exit, nil
	case <-ctx.Done():
	}
	select {
	case <-c.done:
		return c.exit, nil
	default:
	}
	killErr := c.process.Kill()
	if errors.Is(killErr, os.ErrProcessDone) {
		killErr = nil
	}
	cause := context.Cause(ctx)
	transport := errors.Join(cause, killErr)
	timer := time.NewTimer(allowance)
	defer timer.Stop()
	select {
	case <-c.done:
		return c.exit, transport
	case <-timer.C:
		select {
		case <-c.done:
			return c.exit, transport
		default:
			// Retain the caller's admission slot while the actual Wait
			// remains outstanding. The allowance records a failure; it
			// cannot discharge acquired native ownership.
			cause := errors.New("isolated operation reap exceeded allowance")
			transport = errors.Join(transport, cause)
			<-c.done
			return c.exit, transport
		}
	}
}

// testStream retains the read endpoint and its independently published result.
// Parent writer close and read drainage cannot be hidden by the child's exit.
type testStream struct {
	reader, writer *os.File
	done           chan capturedStreamRead
}

// The largest permitted helper frame is 8 MiB. Allow additional transcript
// diagnostics while bounding every captured stream independently. Continue
// draining after overflow, so the native exit remains separately observable.
const testStreamLimit = 16 << 20

type capturedStreamRead struct {
	data     []byte
	err      error
	overflow bool
}

func readTestStream(reader io.Reader) capturedStreamRead {
	limited := io.LimitReader(reader, testStreamLimit+1)
	data, err := io.ReadAll(limited)
	result := capturedStreamRead{
		data: data,
		err:  err,
	}
	if len(data) > testStreamLimit {
		result.data = data[:testStreamLimit]
		result.overflow = true
		if result.err == nil {
			_, result.err = io.Copy(io.Discard, reader)
		}
	}
	return result
}

func acquireTestStream() (*testStream, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("acquire test output pipe: %w", err)
	}
	result := &testStream{
		reader: reader,
		writer: writer,
		done:   make(chan capturedStreamRead, 1),
	}
	return result, nil
}

func (s *testStream) startReader() error {
	if s == nil {
		return nil
	}
	go func() {
		s.done <- readTestStream(s.reader)
	}()
	return closeFile(s.writer)
}

func (s *testStream) closeUnstarted() error {
	if s == nil {
		return nil
	}
	readErr := closeFile(s.reader)
	writeErr := closeFile(s.writer)
	return errors.Join(readErr, writeErr)
}

func (s *testStream) drain(ctx context.Context, subject string) ([]byte, error) {
	if s == nil {
		return nil, nil
	}
	var result capturedStreamRead
	var closeErr error
	select {
	case result = <-s.done:
	case <-ctx.Done():
		select {
		case result = <-s.done:
		default:
			closeErr = closeFile(s.reader)
			result = <-s.done
			if errors.Is(result.err, os.ErrClosed) {
				result.err = nil
			}
			cause := context.Cause(ctx)
			drainErr := fmt.Errorf("drain %s: %w", subject, cause)
			result.err = errors.Join(result.err, drainErr)
		}
	}
	var overflowErr error
	if result.overflow {
		overflowErr = fmt.Errorf("%s: test output exceeds limit %d", subject, testStreamLimit)
	}
	finalCloseErr := closeFile(s.reader)
	err := errors.Join(result.err, overflowErr, closeErr, finalCloseErr)
	return result.data, err
}

// Finite literal input has a separate native pipe owner. Passing a reader
// directly to Cmd would make Cmd.Wait join os/exec's implicit input copier
// before publishing the actual native status. Existing file inputs remain
// caller-owned. Arbitrary blocking readers are not an admitted fixture input.
type testInput struct {
	reader, writer *os.File
	data           []byte
	done           chan struct{}
	err            error
}

func acquireTestInput(cmd *exec.Cmd) (*testInput, error) {
	if cmd.Stdin == nil {
		return &testInput{}, nil
	}
	switch cmd.Stdin.(type) {
	case *os.File:
		return &testInput{}, nil
	case *bytes.Reader, *strings.Reader:
	default:
		return nil, errors.New("test input must be a file or finite literal reader")
	}
	limited := io.LimitReader(cmd.Stdin, testStreamLimit+1)
	data, err := io.ReadAll(limited)
	if err != nil {
		return nil, fmt.Errorf("read finite test input: %w", err)
	}
	if len(data) > testStreamLimit {
		return nil, errors.New("finite test input exceeds limit")
	}
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, fmt.Errorf("acquire test input pipe: %w", err)
	}
	cmd.Stdin = reader
	result := &testInput{
		reader: reader,
		writer: writer,
		data:   data,
		done:   make(chan struct{}),
	}
	return result, nil
}

func (i *testInput) startWriter() error {
	if i == nil || i.writer == nil {
		return nil
	}
	go func() {
		n, err := i.writer.Write(i.data)
		if err == nil && n != len(i.data) {
			err = io.ErrShortWrite
		}
		closeErr := closeFile(i.writer)
		i.err = errors.Join(err, closeErr)
		close(i.done)
	}()
	return closeFile(i.reader)
}

func (i *testInput) closeUnstarted() error {
	if i == nil || i.writer == nil {
		return nil
	}
	readErr := closeFile(i.reader)
	writeErr := closeFile(i.writer)
	return errors.Join(readErr, writeErr)
}

func (i *testInput) settle(ctx context.Context) error {
	if i == nil || i.writer == nil {
		return nil
	}
	var err error
	select {
	case <-i.done:
		err = i.err
	case <-ctx.Done():
		select {
		case <-i.done:
			err = i.err
		default:
			closeErr := closeFile(i.writer)
			<-i.done
			cause := context.Cause(ctx)
			err = errors.Join(i.err, closeErr, cause)
		}
	}
	if err != nil {
		return fmt.Errorf("settle test input delivery: %w", err)
	}
	return nil
}

type capturedProcess struct {
	child          *testChild
	stdin          *testInput
	stdout, stderr *testStream
	finished       bool
	settled        bool
	result         capturedStreams
}

type capturedStreams struct {
	stdout, stderr  []byte
	exit, transport error
}

type captureMode uint8

const (
	combinedOutput captureMode = iota
	separateOutput
)

// Only the chronological combined capture or the independently bound stream
// destinations are selectable. A caller can prebind one separate stream for
// a deliberate native transport failure control.
func startCapturedProcess(ctx context.Context, cmd *exec.Cmd, mode captureMode) (*capturedProcess, error) {
	if cause := context.Cause(ctx); cause != nil {
		return nil, fmt.Errorf("start isolated child: %w", cause)
	}
	capture := &capturedProcess{}
	var err error
	capture.stdin, err = acquireTestInput(cmd)
	if err != nil {
		return nil, err
	}
	if mode == combinedOutput || cmd.Stdout == nil {
		capture.stdout, err = acquireTestStream()
		if err != nil {
			stdinErrValue := capture.stdin.closeUnstarted()
			return nil, errors.Join(err, stdinErrValue)
		}
		cmd.Stdout = capture.stdout.writer
	}
	if mode == combinedOutput {
		cmd.Stderr = cmd.Stdout
	} else if cmd.Stderr == nil {
		capture.stderr, err = acquireTestStream()
		if err != nil {
			stdinErrValue := capture.stdin.closeUnstarted()
			stdoutErrValue := capture.stdout.closeUnstarted()
			return nil, errors.Join(err, stdinErrValue, stdoutErrValue)
		}
		cmd.Stderr = capture.stderr.writer
	}
	if cause := context.Cause(ctx); cause != nil {
		stdinErrValue := capture.stdin.closeUnstarted()
		stdoutErrValue := capture.stdout.closeUnstarted()
		stderrErrValue := capture.stderr.closeUnstarted()
		return nil, errors.Join(cause, stdinErrValue, stdoutErrValue, stderrErrValue)
	}
	if err := cmd.Start(); err != nil {
		stdinErrValue := capture.stdin.closeUnstarted()
		stdoutErrValue := capture.stdout.closeUnstarted()
		stderrErrValue := capture.stderr.closeUnstarted()
		return nil, errors.Join(err, stdinErrValue, stdoutErrValue, stderrErrValue)
	}
	capture.child = observeChild(cmd)
	stdinErr := capture.stdin.startWriter()
	stdoutErr := capture.stdout.startReader()
	stderrErr := capture.stderr.startReader()
	err = errors.Join(stdinErr, stdoutErr, stderrErr)
	return capture, err
}

func (c *capturedProcess) wait(ctx context.Context, drainAllowance time.Duration) capturedStreams {
	exit, transport := c.child.settle(ctx, drainAllowance)
	return c.finish(ctx, drainAllowance, exit, transport)
}

func (c *capturedProcess) finish(ctx context.Context, drainAllowance time.Duration, exit, transport error) capturedStreams {
	// Input and output have independent endpoint results. Draining them
	// must not relabel an incomplete native Wait as settled, and a later
	// rescue must not consume the same stream result twice.
	if !c.finished {
		detached := context.WithoutCancel(ctx)
		drain, cancel := context.WithTimeout(detached, drainAllowance)
		defer cancel()
		stdinErr := c.stdin.settle(drain)
		stdout, stdoutErr := c.stdout.drain(drain, "isolated operation output")
		stderr, stderrErr := c.stderr.drain(drain, "isolated operation stderr")
		failure := errors.Join(stdinErr, stdoutErr, stderrErr)
		c.result = capturedStreams{
			stdout:    stdout,
			stderr:    stderr,
			transport: failure,
		}
		c.finished = true
	}
	c.result.transport = errors.Join(c.result.transport, transport)
	select {
	case <-c.child.done:
		c.result.exit = c.child.exit
		c.settled = true
	default:
		c.result.exit = exit
		cause := errors.New("test child native settlement incomplete")
		c.result.transport = errors.Join(c.result.transport, cause)
	}
	return c.result
}

func (c *capturedProcess) abandon(ctx context.Context) error {
	if c == nil || c.settled {
		return nil
	}
	cancelled, cancel := context.WithCancel(ctx)
	cancel()
	result := c.wait(cancelled, time.Second)
	return result.transport
}

func closeFile(file *os.File) error {
	if file == nil {
		return nil
	}
	if err := file.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
		return fmt.Errorf("close test pipe: %w", err)
	}
	return nil
}

func elvishTarget(t *testing.T, executable string) shelltest.Target[string] {
	t.Helper()
	socket, database := elvishDaemon(t, executable)
	return elvishTargetWithDaemon(t, executable, socket, database)
}

func elvishTargetWithDaemon(t *testing.T, executable, socket, database string) shelltest.Target[string] {
	t.Helper()
	parseVersion := func(output string) (string, error) {
		trimmed := strings.TrimSpace(output)
		fields := strings.FieldsSeq(trimmed)
		for field := range fields {
			candidate := strings.TrimPrefix(field, "v")
			if len(candidate) > 0 && candidate[0] >= '0' && candidate[0] <= '9' && strings.Count(candidate, ".") >= 2 {
				return candidate, nil
			}
		}
		return "", errors.New("Elvish semantic version missing")
	}
	runtimeSpec := shelltest.Runtime{
		Executable:   executable,
		VersionArgs:  []string{"-version"},
		ParseVersion: parseVersion,
	}
	prepare := func(setup shelltest.Setup) error {
		setup.IntegrationFile("home/.elvish/lib/completion.elv")
		gate := setup.CompletionBoundary("\x1b[24~")
		command := "'" + strings.ReplaceAll(gate, "'", "''") + "'"
		setup.File("home/.elvish/rc.elv", "use completion\nedit:insert:binding[F12] = { "+command+" }\nedit:completion:binding[F12] = { "+command+" }\n")
		setup.Env("SHELL", "/bin/sh")
		setup.Args("-sock", socket, "-db", database)
		return nil
	}
	interpret := func(observation shelltest.Observation) (string, error) {
		if observation.Version() == "" {
			return "", errors.New("missing verified Elvish runtime version")
		}
		lines := observation.ScreenLines()
		if lines == nil {
			return "", errors.New("settled Elvish screen unavailable")
		}
		screen := strings.Join(lines, "\n")
		return screen, nil
	}
	target := shelltest.Target[string]{
		Provider:  cli.Shell.Elvish,
		Runtime:   runtimeSpec,
		Prepare:   prepare,
		Interpret: interpret,
	}
	return target
}

// A configured managed runtime root is a supplied qualification premise.
// Missing executables there are fixture failures, not optional host skips.
func managedShellExecutable(t *testing.T, relative string) string {
	t.Helper()
	root := os.Getenv("COMMANDMENT_SHELL_RUNTIME_ROOT")
	supplied := root != ""
	if !supplied {
		root = ".."
	}
	path := filepath.Join(root, relative)
	executable, err := filepath.Abs(path)
	if err != nil {
		t.Fatal(err)
	}
	path, err = exec.LookPath(executable)
	if err != nil {
		if supplied {
			t.Fatalf("configured managed runtime unavailable: %v", err)
		}
		t.Skipf("repository-managed runtime unavailable: %v", err)
	}
	return path
}

func bashRuntime(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("portable package-external shell adapter proof requires Bash")
	}
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skipf("bash unavailable: %v", err)
	}
	return bash
}

func completionApplication(t *testing.T) cli.Application {
	t.Helper()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "remote",
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	return app
}

func bashTarget(t *testing.T, executable string, provider cli.ShellCompletionProvider) shelltest.Target[string] {
	t.Helper()
	parseVersion := func(output string) (string, error) {
		_, suffix, ok := strings.Cut(output, "version ")
		if !ok {
			return "", errors.New("Bash version marker missing")
		}
		for version := range strings.FieldsSeq(suffix) {
			return version, nil
		}
		return "", errors.New("Bash version token missing")
	}
	runtimeSpec := shelltest.Runtime{
		Executable:   executable,
		VersionArgs:  []string{"--version"},
		ParseVersion: parseVersion,
	}
	prepare := func(setup shelltest.Setup) error {
		integration := setup.IntegrationFile("completion.bash")
		path := shellQuote(integration)
		boundary := bashBoundary(t)
		script := "source " + path + "\n" + boundary
		rc := setup.File("bashrc", script)
		setup.Env("SHELL", "/bin/sh")
		helper := setup.CompletionBoundary("\x1d")
		setup.Env("SHELLTEST_BOUNDARY_HELPER", helper)
		setup.Args("--noprofile", "--rcfile", rc, "-i")
		return nil
	}
	interpret := func(observation shelltest.Observation) (string, error) {
		if observation.Version() == "" {
			return "", errors.New("missing verified Bash runtime version")
		}
		lines := observation.ScreenLines()
		if lines == nil {
			return "", errors.New("settled Bash screen unavailable")
		}
		screen := strings.Join(lines, "\n")
		return screen, nil
	}
	target := shelltest.Target[string]{
		Provider:  provider,
		Runtime:   runtimeSpec,
		Prepare:   prepare,
		Interpret: interpret,
	}
	return target
}

func shellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "'\\''") + "'"
}

// elvishDaemon owns the actual daemon of one managed shell invocation.
// These releases normally start a detached daemon on a shared socket. The
// fixture waits for its native result; the editor uses the private socket.
func elvishDaemon(t *testing.T, executable string) (string, string) {
	t.Helper()
	const (
		daemonAllowance   = 5 * time.Second
		readinessInterval = 10 * time.Millisecond
	)
	// Use a short absolute path: the Unix socket has a native length limit.
	directory, err := os.MkdirTemp("", "cm-elvish-") //nolint:usetesting // The full test name can exceed the native Unix socket path limit.
	if err != nil {
		t.Fatal(err)
	}
	removeDirectory := func() {
		if err := os.RemoveAll(directory); err != nil {
			t.Error(err)
		}
	}
	t.Cleanup(removeDirectory)
	socket := filepath.Join(directory, "socket")
	database := filepath.Join(directory, "db")
	log := filepath.Join(directory, "log")
	cmd := exec.Command(executable, "-daemon", "-sock", socket, "-db", database, "-logprefix", log) //nolint:gosec,noctx // The selected managed fixture owns the daemon and its actual wait.
	environment := os.Environ()
	environment = append(environment, "HOME="+directory)
	cmd.Env = environment
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	var exit error
	wait := func() {
		exit = cmd.Wait()
		close(done)
	}
	go wait()
	settle := func() {
		timer := time.NewTimer(daemonAllowance)
		defer timer.Stop()
		select {
		case <-done:
			if exit != nil {
				t.Errorf("managed Elvish daemon exit: %v", exit)
			}
		case <-timer.C:
			t.Error("managed Elvish daemon did not exit after the editor closed")
			if err := cmd.Process.Kill(); err != nil {
				if !errors.Is(err, os.ErrProcessDone) {
					t.Error(err)
				}
			}
			<-done
		}
	}
	t.Cleanup(settle)
	timer := time.NewTimer(daemonAllowance)
	defer timer.Stop()
	ticker := time.NewTicker(readinessInterval)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			t.Fatalf("managed Elvish daemon exited before readiness: %v", exit)
		case <-timer.C:
			t.Fatal("managed Elvish daemon socket did not become ready")
		case <-ticker.C:
			info, err := os.Lstat(socket)
			if err != nil {
				continue
			}
			mode := info.Mode()
			if mode&os.ModeSocket != 0 {
				return socket, database
			}
		}
	}
}
