//go:build windows

package shelltest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type terminalProcess struct {
	*windowsChild

	workspace            string
	input, output        *os.File
	console, job, thread windows.Handle
}

const terminalReleaseExitCode = 0xe0099555

//nolint:nonamedreturns // Deferred failed-start cleanup preserves both launch and release failures.
func startTerminalProcess(parent context.Context, executable string, args []string, workspace string, environment []string) (started *terminalProcess, startErr error) {
	if err := context.Cause(parent); err != nil {
		failure := conPTYError{
			operation: startConPTY,
			cause:     err,
		}
		return nil, failure
	}
	var cleanupFailures []error
	defer func() {
		if len(cleanupFailures) != 0 {
			causes := make([]error, 1+len(cleanupFailures))
			causes[0] = startErr
			copy(causes[1:], cleanupFailures)
			startErr = errors.Join(causes...)
		}
	}()
	inputRead, inputWrite, err := createInputPipe()
	if err != nil {
		failure := conPTYError{
			operation: createConPTYInputPipe,
			cause:     err,
		}
		return nil, failure
	}
	defer func() {
		if inputRead != 0 {
			if err := windows.CloseHandle(inputRead); err != nil {
				failure := conPTYError{
					operation: releaseConPTYInput,
					cause:     err,
				}
				cleanupFailures = append(cleanupFailures, failure)
			}
		}
		if inputWrite != 0 {
			if err := windows.CloseHandle(inputWrite); err != nil {
				failure := conPTYError{
					operation: releaseConPTYInputController,
					cause:     err,
				}
				cleanupFailures = append(cleanupFailures, failure)
			}
		}
	}()

	var outputRead windows.Handle
	var outputWrite windows.Handle
	if err := windows.CreatePipe(&outputRead, &outputWrite, nil, 0); err != nil {
		failure := conPTYError{
			operation: createConPTYOutputPipe,
			cause:     err,
		}
		return nil, failure
	}
	defer func() {
		if outputRead != 0 {
			if err := windows.CloseHandle(outputRead); err != nil {
				failure := conPTYError{
					operation: releaseConPTYOutputController,
					cause:     err,
				}
				cleanupFailures = append(cleanupFailures, failure)
			}
		}
		if outputWrite != 0 {
			if err := windows.CloseHandle(outputWrite); err != nil {
				failure := conPTYError{
					operation: releaseConPTYOutput,
					cause:     err,
				}
				cleanupFailures = append(cleanupFailures, failure)
			}
		}
	}()

	var console windows.Handle
	size := windows.Coord{
		X: int16(terminalColumns),
		Y: int16(terminalRows),
	}
	if err := windows.CreatePseudoConsole(size, inputRead, outputWrite, 0, &console); err != nil {
		failure := conPTYError{
			operation: createConPTY,
			cause:     err,
		}
		return nil, failure
	}
	defer func() {
		if console != 0 {
			// Before process acquisition, no output reader owns this endpoint.
			// Close it before console disposal can wait on output drainage.
			if outputRead != 0 {
				closeErr := windows.CloseHandle(outputRead)
				outputRead = 0
				if closeErr != nil {
					failure := conPTYError{
						operation: releaseConPTYOutputController,
						cause:     closeErr,
					}
					cleanupFailures = append(cleanupFailures, failure)
				}
			}
			windows.ClosePseudoConsole(console)
		}
	}()

	closeErr := windows.CloseHandle(inputRead)
	inputRead = 0
	if closeErr != nil {
		failure := conPTYError{
			operation: releaseConPTYInput,
			cause:     closeErr,
		}
		return nil, failure
	}
	closeErr = windows.CloseHandle(outputWrite)
	outputWrite = 0
	if closeErr != nil {
		failure := conPTYError{
			operation: releaseConPTYOutput,
			cause:     closeErr,
		}
		return nil, failure
	}

	attributes, err := windows.NewProcThreadAttributeList(1)
	if err != nil {
		failure := conPTYError{
			operation: allocateConPTYAttributes,
			cause:     err,
		}
		return nil, failure
	}
	defer attributes.Delete()
	// #nosec G103 -- Win32 requires the address and size of this typed ConPTY handle.
	if err := attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, unsafe.Pointer(&console), unsafe.Sizeof(console)); err != nil {
		failure := conPTYError{
			operation: attachConPTYAttribute,
			cause:     err,
		}
		return nil, failure
	}

	job, err := createKillOnCloseJob()
	if err != nil {
		return nil, err
	}
	defer func() {
		if job != 0 {
			if err := windows.CloseHandle(job); err != nil {
				failure := conPTYError{
					operation: releaseShellJob,
					cause:     err,
				}
				cleanupFailures = append(cleanupFailures, failure)
			}
		}
	}()

	application, err := windows.UTF16PtrFromString(executable)
	if err != nil {
		failure := conPTYError{
			operation: encodeShellExecutable,
			cause:     err,
		}
		return nil, failure
	}
	argv := make([]string, len(args)+1)
	argv[0] = executable
	copy(argv[1:], args)
	commandLine := windows.ComposeCommandLine(argv)
	commandLineUTF16, err := windows.UTF16FromString(commandLine)
	if err != nil {
		failure := conPTYError{
			operation: encodeShellCommandLine,
			cause:     err,
		}
		return nil, failure
	}
	directory, err := windows.UTF16PtrFromString(workspace)
	if err != nil {
		failure := conPTYError{
			operation: encodeShellDirectory,
			cause:     err,
		}
		return nil, failure
	}
	envBlock, err := environmentBlock(environment)
	if err != nil {
		return nil, err
	}

	attributeList := attributes.List()
	infoSize := uint32(unsafe.Sizeof(windows.StartupInfoEx{}))
	startupInfo := windows.StartupInfo{
		Cb: infoSize,
	}
	startup := windows.StartupInfoEx{
		StartupInfo:             startupInfo,
		ProcThreadAttributeList: attributeList,
	}
	// Adopt both streams before acquiring a native process. From successful
	// CreateProcess onward, all resources transfer to the common controller,
	// even if job assignment, resume or thread-handle release fails.
	input := os.NewFile(uintptr(inputWrite), "shelltest-conpty-input")
	if input != nil {
		inputWrite = 0
	}
	output := os.NewFile(uintptr(outputRead), "shelltest-conpty-output")
	if output != nil {
		outputRead = 0
	}
	defer func() {
		if input != nil {
			closeErr := input.Close()
			if closeErr != nil {
				cleanupFailures = append(cleanupFailures, closeErr)
			}
		}
		if output != nil {
			closeErr := output.Close()
			if closeErr != nil {
				cleanupFailures = append(cleanupFailures, closeErr)
			}
		}
	}()
	if input == nil {
		return nil, errConPTYStreamHandles
	}
	if output == nil {
		return nil, errConPTYStreamHandles
	}
	if err := input.SetWriteDeadline(time.Time{}); err != nil {
		failure := conPTYError{
			operation: boundConPTYInput,
			cause:     err,
		}
		return nil, failure
	}
	if err := context.Cause(parent); err != nil {
		failure := conPTYError{
			operation: startConPTY,
			cause:     err,
		}
		return nil, failure
	}
	var processInfo windows.ProcessInformation
	flags := uint32(windows.EXTENDED_STARTUPINFO_PRESENT | windows.CREATE_SUSPENDED | windows.CREATE_UNICODE_ENVIRONMENT)
	if err := windows.CreateProcess(application, &commandLineUTF16[0], nil, nil, false, flags, &envBlock[0], directory, &startup.StartupInfo, &processInfo); err != nil {
		failure := conPTYError{
			operation: startConPTY,
			cause:     err,
		}
		return nil, failure
	}
	child := ownWindowsProcess(processInfo.Process)
	process := &terminalProcess{
		workspace:    workspace,
		input:        input,
		output:       output,
		console:      console,
		windowsChild: child,
		job:          job,
		thread:       processInfo.Thread,
	}
	input, output = nil, nil
	console, job = 0, 0
	process.startObservation()
	if err := windows.AssignProcessToJobObject(process.job, processInfo.Process); err != nil {
		failure := conPTYError{
			operation: assignShellJob,
			cause:     err,
		}
		return process, failure
	}
	if err := context.Cause(parent); err != nil {
		failure := conPTYError{
			operation: resumeShellProcess,
			cause:     err,
		}
		return process, failure
	}
	if _, err := windows.ResumeThread(process.thread); err != nil {
		failure := conPTYError{
			operation: resumeShellProcess,
			cause:     err,
		}
		return process, failure
	}
	closeErr = windows.CloseHandle(process.thread)
	process.thread = 0
	if closeErr != nil {
		failure := conPTYError{
			operation: closeShellThread,
			cause:     closeErr,
		}
		return process, failure
	}
	return process, nil
}

// The console reads synchronously; only the controller write end is overlapped.
func createInputPipe() (windows.Handle, windows.Handle, error) {
	var nonce [16]byte
	rand.Read(nonce[:])
	identity := hex.EncodeToString(nonce[:])
	name, _ := windows.UTF16PtrFromString(`\\.\pipe\commandment-shelltest-` + identity)
	const inputPipeBuffer = 64 << 10
	server, err := windows.CreateNamedPipe(name, windows.PIPE_ACCESS_INBOUND|windows.FILE_FLAG_FIRST_PIPE_INSTANCE, windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 0, inputPipeBuffer, 0, nil)
	if err != nil {
		failure := conPTYError{
			operation: createInputServer,
			cause:     err,
		}
		return 0, 0, failure
	}
	client, err := windows.CreateFile(name, windows.GENERIC_WRITE, 0, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OVERLAPPED, 0)
	if err != nil {
		closeErr := windows.CloseHandle(server)
		failure := conPTYError{
			operation: openInputClient,
			cause:     err,
		}
		if closeErr != nil {
			closeErr = conPTYError{
				operation: releaseConPTYInput,
				cause:     closeErr,
			}
		}
		return 0, 0, errors.Join(failure, closeErr)
	}
	if err := windows.ConnectNamedPipe(server, nil); err != nil && !errors.Is(err, windows.ERROR_PIPE_CONNECTED) {
		clientErr := windows.CloseHandle(client)
		serverErr := windows.CloseHandle(server)
		failure := conPTYError{
			operation: connectInputServer,
			cause:     err,
		}
		if clientErr != nil {
			clientErr = conPTYError{
				operation: releaseConPTYInputController,
				cause:     clientErr,
			}
		}
		if serverErr != nil {
			serverErr = conPTYError{
				operation: releaseConPTYInput,
				cause:     serverErr,
			}
		}
		return 0, 0, errors.Join(failure, clientErr, serverErr)
	}
	return server, client, nil
}

func (p *terminalProcess) inputFile() *os.File { return p.input }

func createKillOnCloseJob() (windows.Handle, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		failure := conPTYError{
			operation: createShellJob,
			cause:     err,
		}
		return 0, failure
	}
	var limits windows.JOBOBJECT_EXTENDED_LIMIT_INFORMATION
	limits.BasicLimitInformation.LimitFlags = windows.JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE
	// #nosec G103 -- Win32 consumes the typed job-limit structure through this pointer.
	if _, err := windows.SetInformationJobObject(job, windows.JobObjectExtendedLimitInformation, uintptr(unsafe.Pointer(&limits)), uint32(unsafe.Sizeof(limits))); err != nil {
		closeErr := windows.CloseHandle(job)
		failure := conPTYError{
			operation: configureShellJob,
			cause:     err,
		}
		if closeErr == nil {
			return 0, failure
		}
		closeFailure := conPTYError{
			operation: releaseShellJob,
			cause:     closeErr,
		}
		return 0, errors.Join(failure, closeFailure)
	}
	return job, nil
}

func environmentBlock(environment []string) ([]uint16, error) {
	type environmentEntry struct {
		value string
		key   string
	}

	ordered := make([]environmentEntry, len(environment))
	for index, entry := range environment {
		key := strings.ToUpper(entry)
		ordered[index] = environmentEntry{
			value: entry,
			key:   key,
		}
	}
	compare := func(left, right environmentEntry) int {
		return strings.Compare(left.key, right.key)
	}
	slices.SortStableFunc(ordered, compare)

	var block []uint16
	for _, orderedEntry := range ordered {
		entry := orderedEntry.value
		if strings.IndexByte(entry, 0) >= 0 {
			return nil, errInvalidShellEnvironment
		}
		for _, r := range entry {
			block = utf16.AppendRune(block, r)
		}
		block = append(block, 0)
	}
	block = append(block, 0)
	if len(block) == 1 {
		block = append(block, 0)
	}
	return block, nil
}

func (p *terminalProcess) Read(data []byte) (int, error) {
	//nolint:wrapcheck // The terminal session owns read failure classification.
	return p.output.Read(data)
}

func (p *terminalProcess) outcome() processOutcome {
	_, observationErr := p.observation()
	result := processOutcome{
		observation:         observationErr,
		exitedBeforeRelease: p.exitedFirst,
	}
	select {
	case <-p.settlementDone:
	default:
		return result
	}
	result.settlement = errors.Join(p.settlementErr, p.statusErr)
	result.exit = p.independentExit(terminalReleaseExitCode, shellChildExit)
	return result
}

func (p *terminalProcess) terminate() error {
	defer p.finishRelease()
	releaseErr := p.requestTermination(terminalReleaseExitCode)
	// A partial suspended child might not belong to the job yet. Direct
	// child release and job containment remain separate actual outcomes.
	var jobErr, jobCloseErr error
	if p.job != 0 {
		jobErr = windows.TerminateJobObject(p.job, terminalReleaseExitCode)
		jobCloseErr = windows.CloseHandle(p.job)
		p.job = 0
		if jobErr != nil {
			jobErr = conPTYError{
				operation: terminateShellJob,
				cause:     jobErr,
			}
		}
		if jobCloseErr != nil {
			jobCloseErr = conPTYError{
				operation: releaseShellJob,
				cause:     jobCloseErr,
			}
		}
	}
	var threadCloseErr error
	if p.thread != 0 {
		threadCloseErr = windows.CloseHandle(p.thread)
		p.thread = 0
		if threadCloseErr != nil {
			threadCloseErr = conPTYError{
				operation: closeShellThread,
				cause:     threadCloseErr,
			}
		}
	}
	inputErr := p.input.Close()
	return errors.Join(releaseErr, jobErr, jobCloseErr, threadCloseErr, inputErr)
}

func (p *terminalProcess) closeTerminal() error {
	windows.ClosePseudoConsole(p.console)
	return p.output.Close()
}

var _ io.Reader = (*terminalProcess)(nil)

func isTerminalClosure(err error) bool {
	return errors.Is(err, io.EOF) || errors.Is(err, windows.ERROR_BROKEN_PIPE)
}

var (
	errConPTYStreamHandles     = errors.New("shelltest: construct ConPTY stream handles")
	errInvalidShellEnvironment = errors.New("shelltest: invalid shell environment entry")
)

type conPTYOperation string

const (
	startConPTY              conPTYOperation = "start ConPTY shell process"
	createConPTYInputPipe    conPTYOperation = "create ConPTY input pipe"
	createConPTYOutputPipe   conPTYOperation = "create ConPTY output pipe"
	createConPTY             conPTYOperation = "create ConPTY"
	releaseConPTYInput       conPTYOperation = "release ConPTY input endpoint"
	releaseConPTYOutput      conPTYOperation = "release ConPTY output endpoint"
	allocateConPTYAttributes conPTYOperation = "allocate ConPTY process attributes"
	attachConPTYAttribute    conPTYOperation = "attach ConPTY process attribute"
	encodeShellExecutable    conPTYOperation = "encode shell executable"
	encodeShellCommandLine   conPTYOperation = "encode shell command line"
	encodeShellDirectory     conPTYOperation = "encode shell working directory"
	boundConPTYInput         conPTYOperation = "bound ConPTY input"
	assignShellJob           conPTYOperation = "assign shell process tree to job"
	resumeShellProcess       conPTYOperation = "resume shell process"
	closeShellThread         conPTYOperation = "close shell primary thread handle"

	createInputServer             conPTYOperation = "create terminal input server"
	createShellJob                conPTYOperation = "create shell process job"
	configureShellJob             conPTYOperation = "configure shell process job"
	releaseConPTYInputController  conPTYOperation = "release ConPTY input controller endpoint"
	releaseConPTYOutputController conPTYOperation = "release ConPTY output controller endpoint"
	terminateShellJob             conPTYOperation = "terminate shell process job"
	releaseShellJob               conPTYOperation = "release shell process job"
	openInputClient               conPTYOperation = "open terminal input client"
	connectInputServer            conPTYOperation = "connect terminal input server"
)

type conPTYError struct {
	operation conPTYOperation
	cause     error
}

func (e conPTYError) Error() string {
	return failureText(string(e.operation), "", e.cause)
}

func (e conPTYError) Unwrap() error { return e.cause }
