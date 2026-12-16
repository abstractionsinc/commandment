//go:build linux

package shelltest

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"
)

type sessionMemberID struct {
	pid       int
	startTime uint64
}

type sessionMember struct {
	sessionMemberID

	state   byte
	session int
}

func (m sessionMember) stopped() bool {
	return m.state == 'T' || m.state == 't'
}

type retainedMember struct {
	sessionMemberID

	fd       int
	killSent bool
}

const (
	sessionSweepInterval      = 10 * time.Millisecond
	invalidSessionStatSubject = "invalid terminal session stat"
)

func observeUnreapedExit(pid int, mode exitObservationMode) (bool, error) {
	flags := unix.WEXITED | unix.WNOWAIT
	if mode == checkExit {
		flags |= unix.WNOHANG
	}
	for {
		var info unix.Siginfo
		err := unix.Waitid(unix.P_PID, pid, &info, flags, nil)
		if !errors.Is(err, unix.EINTR) {
			return info.Signo != 0, err //nolint:wrapcheck // The session owner retains observation failure.
		}
	}
}

func finishSessionRelease(leader int, deadline time.Time, leaderErr, groupErr error) error {
	// An actual complete sweep can discharge alternative direct/group
	// termination requests. A failed sweep cannot discharge either.
	if err := sweepSession(leader, deadline); err != nil {
		return errors.Join(leaderErr, groupErr, err)
	}
	return nil
}

// sweepSession establishes a closed membership frontier before reporting
// release. Every observed live member is stopped through its identity-bound
// pidfd, the session is re-enumerated until an enumeration observes only
// stopped members, and only then are the retained members killed. A final
// enumeration must also observe no live member.
func sweepSession(leader int, deadline time.Time) error {
	self := os.Getpid()
	closeHandles := func(retained []retainedMember) error {
		var closeFailures []error
		for _, member := range retained {
			if err := unix.Close(member.fd); err != nil {
				failure := sessionMemberError{
					operation: releaseMemberHandle,
					pid:       member.pid,
					cause:     err,
				}
				closeFailures = append(closeFailures, failure)
			}
		}
		return errors.Join(closeFailures...)
	}

	for {
		var failures []error
		var retained []retainedMember
		for {
			members, scanErr := sessionMembers(leader)
			// A partial enumeration can retain known members even when the
			// frontier cannot be proved. Release those members before failing.
			var pending int
			var stopFailures []error
			for _, member := range members {
				if member.state == 'Z' {
					continue
				}
				if member.pid == self {
					continue
				}
				sameMember := func(candidate retainedMember) bool {
					return candidate.sessionMemberID == member.sessionMemberID
				}
				index := slices.IndexFunc(retained, sameMember)
				if index >= 0 {
					if member.stopped() {
						continue
					}
					pending++
					if err := retained[index].stop(leader, deadline); err != nil {
						stopFailures = append(stopFailures, err)
					}
					continue
				}
				pending++
				owned, acquired, err := member.retain(leader)
				if err != nil {
					stopFailures = append(stopFailures, err)
				}
				if acquired {
					retained = append(retained, owned)
					if err := owned.stop(leader, deadline); err != nil {
						stopFailures = append(stopFailures, err)
					}
				}
			}
			if scanErr != nil || len(stopFailures) != 0 {
				failures = append(failures, scanErr)
				failures = append(failures, stopFailures...)
				break
			}
			if pending == 0 {
				break
			}
			now := time.Now()
			if now.After(deadline) {
				failure := sessionSweepError{
					operation: stopSession,
					leader:    leader,
					remaining: pending,
				}
				failures = append(failures, failure)
				break
			}
		}

		// The stop loop ended with either no pending member, a scan/stop
		// failure, or the deadline. Always kill validated members so a failed
		// release does not abandon owned processes.
		var killFailures []error
		for index := range retained {
			member := &retained[index]
			if err := unix.PidfdSendSignal(member.fd, unix.SIGKILL, nil, 0); err != nil && !errors.Is(err, unix.ESRCH) {
				failure := sessionMemberError{
					operation: releaseOwnedMember,
					pid:       member.pid,
					cause:     err,
				}
				killFailures = append(killFailures, failure)
				continue
			}
			member.killSent = true
		}
		for _, member := range retained {
			if !member.killSent {
				continue
			}
			if err := waitMemberExit(member.fd, deadline); err != nil {
				failure := sessionMemberError{
					operation: awaitMemberExit,
					pid:       member.pid,
					cause:     err,
				}
				killFailures = append(killFailures, failure)
			}
		}
		closeErr := closeHandles(retained)
		failures = append(failures, killFailures...)
		failures = append(failures, closeErr)
		if err := errors.Join(failures...); err != nil {
			return err
		}

		members, scanErr := sessionMembers(leader)
		if scanErr != nil {
			return scanErr
		}
		var live int
		for _, member := range members {
			if member.state == 'Z' {
				continue
			}
			if member.pid == self {
				continue
			}
			live++
		}
		if live == 0 {
			return nil
		}
		now := time.Now()
		if now.After(deadline) {
			failure := sessionSweepError{
				operation: sweepLiveSession,
				leader:    leader,
				remaining: live,
			}
			return failure
		}
		// A member forked after an earlier directory snapshot becomes visible
		// here; repeat the stop/kill cycle before declaring release.
	}
}

// retain transfers a validated member identity and its pidfd together.
// A rejected descriptor is closed before returning; no signal is sent here.
func (m sessionMember) retain(leader int) (_ retainedMember, _ bool, result error) {
	fd, err := unix.PidfdOpen(m.pid, 0)
	if errors.Is(err, unix.ESRCH) {
		return retainedMember{}, false, nil
	}
	if err != nil {
		failure := sessionMemberError{
			operation: openMemberHandle,
			pid:       m.pid,
			cause:     err,
		}
		return retainedMember{}, false, failure
	}
	var acquired bool
	defer func() {
		if acquired {
			return
		}
		closeErr := unix.Close(fd)
		if closeErr == nil {
			return
		}
		failure := sessionMemberError{
			operation: releaseMemberHandle,
			pid:       m.pid,
			cause:     closeErr,
		}
		if result == nil {
			result = failure
			return
		}
		result = errors.Join(result, failure)
	}()
	current, present, err := readSessionMember(m.pid)
	if err != nil {
		return retainedMember{}, false, err
	}
	if !present {
		return retainedMember{}, false, nil
	}
	if !current.liveIn(leader, m.sessionMemberID) {
		return retainedMember{}, false, nil
	}
	owned := retainedMember{
		sessionMemberID: m.sessionMemberID,
		fd:              fd,
	}
	acquired = true
	return owned, true, nil
}

func (m sessionMember) liveIn(leader int, id sessionMemberID) bool {
	if m.session != leader {
		return false
	}
	if m.sessionMemberID != id {
		return false
	}
	return m.state != 'Z'
}

func (m retainedMember) stop(leader int, deadline time.Time) error {
	if err := unix.PidfdSendSignal(m.fd, unix.SIGSTOP, nil, 0); err != nil {
		if errors.Is(err, unix.ESRCH) {
			return nil
		}
		failure := sessionMemberError{
			operation: stopOwnedMember,
			pid:       m.pid,
			cause:     err,
		}
		return failure
	}
	return waitMemberStopped(m.sessionMemberID, leader, deadline)
}

func waitMemberStopped(id sessionMemberID, leader int, deadline time.Time) error {
	for {
		current, present, err := readSessionMember(id.pid)
		if err != nil {
			return err
		}
		if !present {
			return nil
		}
		if !current.liveIn(leader, id) {
			return nil
		}
		if current.stopped() {
			return nil
		}
		now := time.Now()
		if now.After(deadline) {
			failure := sessionMemberError{
				operation: confirmMemberStopped,
				pid:       id.pid,
			}
			return failure
		}
		time.Sleep(sessionSweepInterval)
	}
}

func waitMemberExit(fd int, deadline time.Time) error {
	fds := [1]unix.PollFd{{
		Fd:     int32(fd), //nolint:gosec // fd is a native C int returned by pidfd_open.
		Events: unix.POLLIN,
	}}
	for {
		remaining := time.Until(deadline)
		var wait int
		if remaining > 0 {
			milliseconds := remaining.Milliseconds()
			wait = max(1, int(milliseconds))
		}
		count, err := unix.Poll(fds[:], wait)
		if errors.Is(err, unix.EINTR) {
			continue
		}
		if err != nil {
			return err //nolint:wrapcheck // Native poll status is classified by the session owner.
		}
		if count == 1 && fds[0].Revents&unix.POLLIN != 0 {
			return nil
		}
		if remaining <= 0 {
			return errSessionMemberExit
		}
	}
}

func sessionMembers(leader int) ([]sessionMember, error) {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		failure := sessionEnumerationError{
			cause: err,
		}
		return nil, failure
	}
	var members []sessionMember
	var scanFailures []error
	for _, entry := range entries {
		name := entry.Name()
		pid, err := strconv.Atoi(name)
		if err != nil {
			continue
		}
		member, ok, err := readSessionMember(pid)
		if err != nil {
			scanFailures = append(scanFailures, err)
			continue
		}
		if !ok {
			continue
		}
		if member.session != leader {
			continue
		}
		members = append(members, member)
	}
	return members, errors.Join(scanFailures...)
}

func readSessionMember(pid int) (sessionMember, bool, error) {
	path := fmt.Sprintf("/proc/%d/stat", pid)
	data, err := os.ReadFile(path) //nolint:gosec // Path is derived from the native numeric process ID.
	if errors.Is(err, os.ErrNotExist) || errors.Is(err, unix.ESRCH) {
		return sessionMember{}, false, nil
	}
	if err != nil {
		failure := sessionMemberError{
			operation: inspectMember,
			pid:       pid,
			cause:     err,
		}
		return sessionMember{}, false, failure
	}
	member, ok := decodeMemberStat(pid, data)
	if !ok {
		failure := sessionMemberError{
			operation: invalidMemberStat,
			pid:       pid,
		}
		return sessionMember{}, false, failure
	}
	return member, true, nil
}

func decodeMemberStat(pid int, data []byte) (sessionMember, bool) {
	_, tail, ok := bytes.CutLast(data, []byte{')'})
	if !ok {
		return sessionMember{}, false
	}
	const (
		minStatTailBytes = 2
		minStatFields    = 20
	)
	if len(tail) < minStatTailBytes {
		return sessionMember{}, false
	}
	text := string(tail[1:])
	fields := strings.Fields(text)
	if len(fields) < minStatFields {
		return sessionMember{}, false
	}
	if len(fields[0]) != 1 {
		return sessionMember{}, false
	}
	session, err := strconv.Atoi(fields[3])
	if err != nil {
		return sessionMember{}, false
	}
	startTime, err := strconv.ParseUint(fields[19], 10, 64)
	if err != nil {
		return sessionMember{}, false
	}
	id := sessionMemberID{
		pid:       pid,
		startTime: startTime,
	}
	result := sessionMember{
		sessionMemberID: id,
		state:           fields[0][0],
		session:         session,
	}
	return result, true
}

var errSessionMemberExit = errors.New("shelltest: await terminal session member exit")

type sessionMemberOperation string

const (
	releaseMemberHandle sessionMemberOperation = "release terminal session member handle"
	stopOwnedMember     sessionMemberOperation = "stop owned terminal session member"
	releaseOwnedMember  sessionMemberOperation = "release owned terminal session member"
	awaitMemberExit     sessionMemberOperation = "await terminal session member exit"
	openMemberHandle    sessionMemberOperation = "open terminal session member identity handle"

	confirmMemberStopped sessionMemberOperation = "confirm terminal session member stopped"
	inspectMember        sessionMemberOperation = "inspect terminal session member"
	invalidMemberStat    sessionMemberOperation = invalidSessionStatSubject
)

type sessionMemberError struct {
	operation sessionMemberOperation
	pid       int
	cause     error
}

func (e sessionMemberError) Error() string {
	detail := strconv.Itoa(e.pid)
	return failureText(string(e.operation), detail, e.cause)
}

func (e sessionMemberError) Unwrap() error { return e.cause }

type sessionSweepOperation string

const (
	stopSession      sessionSweepOperation = "stop terminal session"
	sweepLiveSession sessionSweepOperation = "sweep terminal session"
)

type sessionSweepError struct {
	operation sessionSweepOperation
	leader    int
	remaining int
}

func (e sessionSweepError) Error() string {
	activity := "live"
	if e.operation == stopSession {
		activity = "running"
	}
	detail := fmt.Sprintf("session %d still has %d %s processes", e.leader, e.remaining, activity)
	return failureText(string(e.operation), detail, nil)
}

type sessionEnumerationError struct {
	cause error
}

func (e sessionEnumerationError) Error() string {
	return failureText("read process table for terminal session", "", e.cause)
}

func (e sessionEnumerationError) Unwrap() error { return e.cause }
