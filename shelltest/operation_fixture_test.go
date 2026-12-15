package shelltest_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"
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
