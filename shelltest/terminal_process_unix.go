//go:build !windows

package shelltest

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

type terminalProcess struct {
	*unixChild

	pty               *os.File
	boundarySlave     string
	boundarySlaveInfo os.FileInfo
}

const (
	sessionSweepTimeout       = 2 * time.Second
	terminalStartRetryTimeout = 2 * time.Second
	terminalStartRetryDelay   = 10 * time.Millisecond
)

func startTerminalProcess(parent context.Context, executable string, args []string, workspace string, environment []string) (*terminalProcess, error) {
	now := time.Now()
	deadline := now.Add(terminalStartRetryTimeout)
	for {
		if cause := context.Cause(parent); cause != nil {
			failure := ptyError{
				operation: startPTY,
				cause:     cause,
			}
			return nil, failure
		}
		//nolint:gosec,noctx // The verified runtime has explicit operation-owned native release, independent of proof cancellation.
		command := exec.Command(executable, args...)
		command.Dir = workspace
		command.Env = environment
		process, startReleaseErr, err := acquirePTY(parent, command)
		if err == nil {
			// Transfer the started process even if stream adoption fails.
			// Only the operation may order destructive teardown after its
			// local bridge closure.
			process.startObservation()
			terminal := process.pty
			adopted, adoptErr := adoptMaster(terminal)
			if adoptErr != nil {
				failure := ptyError{
					operation: adoptPTYMaster,
					cause:     adoptErr,
				}
				return process, errors.Join(failure, startReleaseErr)
			}
			process.pty = adopted
			var closeErr error
			if err := terminal.Close(); err != nil {
				closeErr = ptyError{
					operation: releaseTerminalMaster,
					cause:     err,
				}
			}
			return process, errors.Join(closeErr, startReleaseErr)
		}
		if startReleaseErr != nil {
			failure := ptyError{
				operation: startPTY,
				cause:     err,
			}
			return nil, errors.Join(failure, startReleaseErr)
		}
		// A concurrent fork can briefly inherit a write descriptor for a newly
		// materialized fixture, or the host can transiently refuse a fork/exec.
		// Retry only these bounded start conditions; persistent permission or
		// busy errors are reported unchanged.
		if retryableProcessStart(err) {
			now := time.Now()
			if now.Before(deadline) {
				time.Sleep(terminalStartRetryDelay)
				continue
			}
		}
		failure := ptyError{
			operation: startPTY,
			cause:     err,
		}
		return nil, failure
	}
}

// adoptMaster registers a nonblocking controller after PTY setup has
// finished using Fd. The original descriptor remains owned by the caller.
func adoptMaster(original *os.File) (*os.File, error) {
	originalFD := original.Fd()
	fd, err := unix.FcntlInt(originalFD, unix.F_DUPFD_CLOEXEC, 0)
	if err != nil {
		failure := ptyError{
			operation: duplicatePTYMaster,
			cause:     err,
		}
		return nil, failure
	}
	if err = unix.SetNonblock(fd, true); err != nil {
		failure := ptyError{
			operation: configurePTYMaster,
			cause:     err,
		}
		closeErr := releaseMasterDescriptor(fd)
		return nil, errors.Join(failure, closeErr)
	}
	file := os.NewFile(uintptr(fd), "shelltest-pty")
	if file == nil {
		closeErr := releaseMasterDescriptor(fd)
		return nil, errors.Join(errPTYMasterAdoption, closeErr)
	}
	if err = file.SetWriteDeadline(time.Time{}); err != nil {
		failure := ptyError{
			operation: establishPTYDeadline,
			cause:     err,
		}
		var closeErr error
		if err := file.Close(); err != nil {
			closeErr = ptyError{
				operation: releaseDuplicatedPTYMaster,
				cause:     err,
			}
		}
		return nil, errors.Join(failure, closeErr)
	}
	return file, nil
}

func releaseMasterDescriptor(fd int) error {
	if err := unix.Close(fd); err != nil {
		failure := ptyError{
			operation: releaseDuplicatedPTYMaster,
			cause:     err,
		}
		return failure
	}
	return nil
}

func (p *terminalProcess) inputFile() *os.File { return p.pty }

func (p *terminalProcess) Read(data []byte) (int, error) {
	count, err := p.pty.Read(data)
	if err != nil {
		failure := ptyError{
			operation: readPTYOutput,
			cause:     err,
		}
		return count, failure
	}
	return count, nil
}

// A completed release is not a successful settlement. Preserve every Wait failure
// except the indistinguishable matching status of a successful owned kill
// after a frontier at which the child had not yet exited.
func (p *terminalProcess) outcome() processOutcome {
	_, observationErr := p.observation()
	result := processOutcome{
		observation:         observationErr,
		exitedBeforeRelease: p.session.exitedFirst,
	}
	select {
	case <-p.settlementDone:
	default:
		return result
	}
	exit, ok := errors.AsType[*exec.ExitError](p.waitErr)
	if !ok {
		result.settlement = p.waitErr
		return result
	}
	native := exit.Sys()
	status, known := native.(syscall.WaitStatus)
	if p.session.exitedFirst {
		result.exit = p.waitErr
		return result
	}
	if p.session.err != nil {
		result.exit = p.waitErr
		return result
	}
	if !known {
		result.exit = p.waitErr
		return result
	}
	if !status.Signaled() || status.Signal() != syscall.SIGKILL {
		result.exit = p.waitErr
	}
	return result
}

func (p *terminalProcess) closeTerminal() error {
	if err := p.pty.Close(); err != nil {
		failure := ptyError{
			operation: closePTY,
			cause:     err,
		}
		return failure
	}
	return nil
}

var _ io.Reader = (*terminalProcess)(nil)

// Retain identity, not a live slave handle. The controller
// opens an independent nonblocking writer only while the editor gate is held.
// The returned errors distinguish release failure from startup failure.
func acquirePTY(parent context.Context, command *exec.Cmd) (*terminalProcess, error, error) {
	master, slave, err := pty.Open()
	if err != nil {
		failure := ptyError{
			operation: openTerminalPair,
			cause:     err,
		}
		return nil, nil, failure //nolint:nilnil // No acquired handle or release failure exists when the open fails.
	}
	info, err := slave.Stat()
	if err == nil {
		size := &pty.Winsize{
			Rows: terminalRows,
			Cols: terminalColumns,
		}
		err = pty.Setsize(master, size)
	}
	if err == nil {
		command.Stdin = slave
		command.Stdout = slave
		command.Stderr = slave
		command.SysProcAttr = &syscall.SysProcAttr{
			Setsid:  true,
			Setctty: true,
		}
		err = context.Cause(parent)
		if err == nil {
			err = command.Start()
		}
	}
	if err != nil {
		var slaveErr, masterErr error
		if closeErr := slave.Close(); closeErr != nil {
			slaveErr = ptyError{
				operation: releaseTerminalSlave,
				cause:     closeErr,
			}
		}
		if closeErr := master.Close(); closeErr != nil {
			masterErr = ptyError{
				operation: releaseTerminalMaster,
				cause:     closeErr,
			}
		}
		return nil, errors.Join(slaveErr, masterErr), err
	}
	child := ownUnixCommand(command)
	name := slave.Name()
	process := &terminalProcess{
		unixChild:         child,
		pty:               master,
		boundarySlave:     name,
		boundarySlaveInfo: info,
	}
	if err := slave.Close(); err != nil {
		failure := ptyError{
			operation: releaseTerminalSlave,
			cause:     err,
		}
		return process, failure, nil
	}
	return process, nil, nil
}

func (p *terminalProcess) captureHeld(ctx context.Context, frame string, authorize func(context.Context) error) ([]string, error) {
	if err := context.Cause(ctx); err != nil {
		failure := ptyError{
			operation: captureHeldTerminal,
			cause:     err,
		}
		return nil, failure
	}
	file, err := os.OpenFile(p.boundarySlave, os.O_WRONLY|unix.O_NOCTTY|unix.O_NONBLOCK, 0)
	if err != nil {
		failure := ptyError{
			operation: openCaptureSlave,
			cause:     err,
		}
		return nil, failure
	}
	info, err := file.Stat()
	if err != nil {
		failure := ptyError{
			operation: inspectCaptureSlave,
			cause:     err,
		}
		err = failure
	}
	if err == nil && !os.SameFile(info, p.boundarySlaveInfo) {
		err = errPTYSlaveChanged
	}
	if err == nil {
		writeCtx, cancel := context.WithTimeout(ctx, terminalWriteTimeout)
		defer cancel()
		data := []byte(frame)
		outcome := writeTerminal(writeCtx, file, data, "terminal capture", authorize)
		err = outcome.failure()
	}
	closeErr := file.Close()
	if closeErr != nil {
		closeErr = ptyError{
			operation: releaseTerminalSlave,
			cause:     closeErr,
		}
	}
	if err == nil {
		return nil, closeErr
	}
	if closeErr == nil {
		return nil, err
	}
	return nil, errors.Join(err, closeErr)
}

// isTerminalClosure identifies a native stream closure representation.
// The terminal proof owner decides when such closure is expected.
func isTerminalClosure(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, unix.EIO)
}

var (
	errPTYMasterAdoption = errors.New("shelltest: adopt PTY master")
	errPTYSlaveChanged   = errors.New("shelltest: PTY slave identity changed")
)

type ptyOperation string

const (
	startPTY                   ptyOperation = "start PTY shell process"
	adoptPTYMaster             ptyOperation = "adopt PTY shell master"
	releaseTerminalMaster      ptyOperation = "release terminal master"
	duplicatePTYMaster         ptyOperation = "duplicate PTY master"
	configurePTYMaster         ptyOperation = "configure nonblocking PTY master"
	establishPTYDeadline       ptyOperation = "establish PTY master write deadline"
	releaseDuplicatedPTYMaster ptyOperation = "release duplicated PTY master"
	readPTYOutput              ptyOperation = "read PTY shell output"
	closePTY                   ptyOperation = "close PTY terminal"
	openTerminalPair           ptyOperation = "open terminal pair"
	releaseTerminalSlave       ptyOperation = "release terminal slave"
	captureHeldTerminal        ptyOperation = "capture held terminal"
	openCaptureSlave           ptyOperation = "open terminal slave for capture"
	inspectCaptureSlave        ptyOperation = "inspect terminal slave for capture"
)

type ptyError struct {
	operation ptyOperation
	cause     error
}

func (e ptyError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e ptyError) Unwrap() error { return e.cause }
