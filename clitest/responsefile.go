package clitest

import (
	"context"
	"errors"
	"slices"
	"sync"

	"github.com/abstractionsinc/commandment/cli"
)

// ResponseFiles declares exact deterministic behavior for the public
// cli.ResponseFileAccess host protocol. Access validates and snapshots the
// declaration into isolated runtime callbacks. Requests optionally records
// observed host requests without becoming part of route declaration state.
// The zero value is valid and has no configured routes.
type ResponseFiles struct {
	Loads            map[cli.ResponseFileRequest]cli.ResponseFile
	LoadErrors       map[cli.ResponseFileRequest]error
	Completions      map[cli.ResponseFileCompletionRequest]cli.CompletionContribution
	CompletionErrors map[cli.ResponseFileCompletionRequest]error
	Requests         *ResponseFileRequests
}

// ResponseFileRequests records response-file host requests in invocation order.
// Its zero value is ready for use. A value must not be copied after first use.
type ResponseFileRequests struct {
	mu sync.Mutex

	loads       []cli.ResponseFileRequest
	completions []cli.ResponseFileCompletionRequest
}

// Access validates and snapshots the complete declaration into isolated public
// response-file host callbacks.
func (f ResponseFiles) Access() cli.ResponseFileAccess {
	state := f.snapshot()
	access := cli.ResponseFileAccess{
		Load:     state.load,
		Complete: state.complete,
	}
	return access
}

// Loads returns a detached snapshot of observed load requests in invocation order.
func (r *ResponseFileRequests) Loads() []cli.ResponseFileRequest {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.loads)
}

// Completions returns a detached snapshot of observed completion requests in invocation order.
func (r *ResponseFileRequests) Completions() []cli.ResponseFileCompletionRequest {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.completions)
}

func (r *ResponseFileRequests) recordLoad(request cli.ResponseFileRequest) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.loads = append(r.loads, request)
	r.mu.Unlock()
}

func (r *ResponseFileRequests) recordCompletion(request cli.ResponseFileCompletionRequest) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.completions = append(r.completions, request)
	r.mu.Unlock()
}

type responseContextError struct {
	operation string
	cause     error
}

var (
	errLoadRouteConflict       = errors.New("clitest: response-file request has both a response and an error")
	errLoadRouteMissing        = errors.New("clitest: response-file request has no configured route")
	errNilLoadFailure          = errors.New("clitest: response-file failure is nil")
	errCompletionRouteConflict = errors.New("clitest: response-file completion request has both a contribution and an error")
	errCompletionRouteMissing  = errors.New("clitest: response-file completion request has no configured route")
	errNilCompletionFailure    = errors.New("clitest: response-file completion failure is nil")
)

type responseLoadRoute struct {
	file cli.ResponseFile
	err  error
}

type responseCompletionRoute struct {
	contribution cli.CompletionContribution
	err          error
}

type responseFilesState struct {
	loads       map[cli.ResponseFileRequest]responseLoadRoute
	completions map[cli.ResponseFileCompletionRequest]responseCompletionRoute
	requests    *ResponseFileRequests
}

func (f ResponseFiles) snapshot() *responseFilesState {
	var loads map[cli.ResponseFileRequest]responseLoadRoute
	if count := len(f.Loads) + len(f.LoadErrors); count != 0 {
		loads = make(map[cli.ResponseFileRequest]responseLoadRoute, count)
	}
	for request, file := range f.Loads {
		if _, conflict := f.LoadErrors[request]; conflict {
			panic(errLoadRouteConflict)
		}
		retained := snapshotResponseFile(file)
		loads[request] = responseLoadRoute{
			file: retained,
		}
	}
	for request, err := range f.LoadErrors {
		if err == nil {
			panic(errNilLoadFailure)
		}
		loads[request] = responseLoadRoute{
			err: err,
		}
	}

	var completions map[cli.ResponseFileCompletionRequest]responseCompletionRoute
	if count := len(f.Completions) + len(f.CompletionErrors); count != 0 {
		completions = make(map[cli.ResponseFileCompletionRequest]responseCompletionRoute, count)
	}
	for request, contribution := range f.Completions {
		if _, conflict := f.CompletionErrors[request]; conflict {
			panic(errCompletionRouteConflict)
		}
		retained := snapshotCompletionContribution(contribution)
		completions[request] = responseCompletionRoute{
			contribution: retained,
		}
	}
	for request, err := range f.CompletionErrors {
		if err == nil {
			panic(errNilCompletionFailure)
		}
		completions[request] = responseCompletionRoute{
			err: err,
		}
	}

	state := &responseFilesState{
		loads:       loads,
		completions: completions,
		requests:    f.Requests,
	}
	return state
}

func (e responseContextError) Error() string {
	return "clitest: response-files " + e.operation + ": " + e.cause.Error()
}

func (e responseContextError) Unwrap() error { return e.cause }

func (s *responseFilesState) load(ctx context.Context, request cli.ResponseFileRequest) (cli.ResponseFile, error) {
	s.requests.recordLoad(request)
	if err := context.Cause(ctx); err != nil {
		failure := responseContextError{
			operation: "load",
			cause:     err,
		}
		return cli.ResponseFile{}, failure
	}
	route, ok := s.loads[request]
	if !ok {
		return cli.ResponseFile{}, errLoadRouteMissing
	}
	if route.err != nil {
		return cli.ResponseFile{}, route.err
	}
	file := snapshotResponseFile(route.file)
	return file, nil
}

func (s *responseFilesState) complete(ctx context.Context, request cli.ResponseFileCompletionRequest) (cli.CompletionContribution, error) {
	s.requests.recordCompletion(request)
	if err := context.Cause(ctx); err != nil {
		failure := responseContextError{
			operation: "complete",
			cause:     err,
		}
		return cli.CompletionContribution{}, failure
	}
	route, ok := s.completions[request]
	if !ok {
		return cli.CompletionContribution{}, errCompletionRouteMissing
	}
	if route.err != nil {
		return cli.CompletionContribution{}, route.err
	}
	contribution := snapshotCompletionContribution(route.contribution)
	return contribution, nil
}
