package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"math"
	"unicode/utf8"
)

var (
	errResponseFileInvalidUTF8           = errors.New("invalid UTF-8")
	errResponseFileBOMOutsideStart       = errors.New("BOM outside byte offset zero")
	errResponseFileNUL                   = errors.New("NUL in response file")
	errResponseFileTerminalBackslash     = errors.New("terminal unpaired backslash")
	errResponseFileUnterminatedQuote     = errors.New("unterminated quote")
	errResponseFileNilExpansionSession   = errors.New("nil response-file expansion session")
	errResponseFileEmptyPath             = errors.New("empty response-file path")
	errResponseFileEmptyLogicalSourceKey = errors.New("empty logical source key")
	errResponseFileContradictorySnapshot = errors.New("contradictory snapshot for logical source key")
	errInvalidResponseExpansion          = errors.New("invocation: invalid response expansion")
	errInvalidResponseIncludeAncestry    = errors.New("invocation: invalid response include ancestry")
	errInvalidResponseExpansionParent    = errors.New("invocation: invalid response expansion parent")
	errInvalidResponseExpansionCommit    = errors.New("invocation: invalid response expansion commit")
	errResponseExpansionParentOwnership  = errors.New("invocation: response expansion parent does not own argument")
	errResponseExpansionSessionOwnership = errors.New("invocation: response expansion does not belong to session")
)

var errResponseFileUnrepresentable = errors.New("response-file expansion exceeds representable size")

var errInvalidResponseFileLimits = errors.New("invocation: invalid response-file limits")

type responseExpansionValidationKind uint8

const (
	responseExpansionInvalidSource responseExpansionValidationKind = iota
	responseExpansionInvalidSourceIndex
	responseExpansionInvalidSpan
)

type responseExpansionValidationError struct {
	kind  responseExpansionValidationKind
	index int
}

func (err responseExpansionValidationError) Error() string {
	switch err.kind {
	case responseExpansionInvalidSource:
		return fmt.Sprintf("invocation: invalid response expansion source %d", err.index)
	case responseExpansionInvalidSourceIndex:
		return fmt.Sprintf("invocation: invalid response expansion source index %d", err.index)
	case responseExpansionInvalidSpan:
		return fmt.Sprintf("invocation: invalid response expansion span at entry %d", err.index)
	default:
		return "invocation: invalid response expansion"
	}
}

func validateResponseFileLimits(limits ResponseFileLimits) error {
	if limits.Depth < 0 || limits.SourceBytes < 0 || limits.TotalSourceBytes < 0 ||
		limits.TotalTokens < 0 || limits.TokenBytes < 0 || limits.IncludeReferences < 0 {
		return errInvalidResponseFileLimits
	}
	return nil
}

type responseFileSnapshot struct {
	Key         string
	Revision    string
	Location    string
	IncludeBase string
	Content     []byte
	Sensitive   bool
}

type analysisResponseFileLoad func(context.Context, string, string) (responseFileSnapshot, error)

// responseStreamRecognition is the no-prefix-copy counterpart used when the
// caller owns an incremental canonical grammar cursor. The callback observes
// the same lexical entry boundary as ResponseRecognition; it owns advancement
// of any caller-local semantic cursor only after deciding that the lexeme is a
// literal rather than an include.
type responseStreamRecognition func(lexeme responseLexeme) (path, literal string, include bool, err error)

type responseFileErrorKind uint8

const (
	responseFileErrorInvalid responseFileErrorKind = iota
	responseFileErrorAccessUnavailable
	responseFileErrorLoad
	responseFileErrorText
	responseFileErrorSource
	responseFileErrorCycle
	responseFileErrorLimit
	responseFileErrorCancellation
)

type responseFileError struct {
	Kind  responseFileErrorKind
	Path  string
	Key   string
	Limit string
	Err   error

	source *responseFileFailureSource
}

// responseFileFailureSource is detached diagnostic source context retained from
// an acquired response snapshot. It is not accepted lexical output and does not
// commit a failed include prefix into the operation.
type responseFileFailureSource struct {
	Key       string
	Revision  string
	Location  string
	Content   []byte
	Sensitive bool
	Start     int
	End       int
}

func responseFileFailureSourceOf(err error) (responseFileFailureSource, bool) {
	responseErr, ok := errors.AsType[*responseFileError](err)
	if !ok || responseErr.source == nil {
		return responseFileFailureSource{}, false
	}
	result := *responseErr.source
	result.Content = append([]byte(nil), responseErr.source.Content...)
	return result, true
}

func (err *responseFileError) Error() string {
	if err == nil {
		return "response-file analysis failed"
	}
	switch err.Kind {
	case responseFileErrorAccessUnavailable:
		return "response-file access unavailable"
	case responseFileErrorLoad:
		return "response-file load failed"
	case responseFileErrorText:
		return "invalid response-file text"
	case responseFileErrorSource:
		return "invalid response-file source"
	case responseFileErrorCycle:
		return "response-file cycle"
	case responseFileErrorLimit:
		return "response-file limit exceeded"
	case responseFileErrorCancellation:
		return "response-file expansion canceled"
	default:
		return "response-file analysis failed"
	}
}

func (err *responseFileError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.Err
}

type responseLexeme struct {
	Text             string
	Start            int
	End              int
	escapedLeadingAt bool
}

func (lexeme responseLexeme) EscapedLeadingAt() bool { return lexeme.escapedLeadingAt }

type responseReference struct {
	Path string
	Base string
}

// recognizeResponseToken applies include-marker semantics after token decoding.
// escapedLeadingAt records private lexical escape intent from the response-file
// decoder. The returned literal is meaningful only when include is false.
func recognizeResponseToken(text string, escapedLeadingAt bool) (string, string, bool) {
	if escapedLeadingAt {
		return "", text, false
	}
	if len(text) < 2 || text[0] != '@' {
		return "", text, false
	}
	if text[1] == '@' {
		return "", text[1:], false
	}
	return text[1:], "", true
}

// recognizeResponseArgument applies the same marker semantics to a prepared
// argv token. A leading backslash is the explicit literal-at escape at this
// boundary because argv has no retained lexer escape metadata.
func recognizeResponseArgument(text string) (string, string, bool) {
	if len(text) >= 2 && text[0] == '\\' && text[1] == '@' {
		return "", text[1:], false
	}
	return recognizeResponseToken(text, false)
}

func decodeResponseFile(content []byte) ([]responseLexeme, error) {
	if !utf8.Valid(content) {
		failure := &responseFileError{
			Kind: responseFileErrorText,
			Err:  errResponseFileInvalidUTF8,
		}
		return nil, failure
	}
	startOffset := 0
	if bytes.HasPrefix(content, []byte{0xef, 0xbb, 0xbf}) {
		startOffset = 3
	}

	var lexemes []responseLexeme
	var token []byte
	tokenStart := -1
	escapedLeadingAt := false
	quote := byte(0)
	lineOnlyWhitespace := true

	finish := func(end int) {
		if tokenStart < 0 {
			return
		}
		responseLexemeValue := responseLexeme{
			Text:             string(token),
			Start:            tokenStart,
			End:              end,
			escapedLeadingAt: escapedLeadingAt,
		}
		lexemes = append(lexemes, responseLexemeValue)
		token = token[:0]
		tokenStart = -1
		escapedLeadingAt = false
	}

	for i := startOffset; i < len(content); {
		if i != 0 && i+3 <= len(content) && bytes.Equal(content[i:i+3], []byte{0xef, 0xbb, 0xbf}) {
			failure := &responseFileError{
				Kind: responseFileErrorText,
				Err:  errResponseFileBOMOutsideStart,
			}
			return nil, failure
		}
		r, size := utf8.DecodeRune(content[i:])
		if r == 0 {
			failure := &responseFileError{
				Kind: responseFileErrorText,
				Err:  errResponseFileNUL,
			}
			return nil, failure
		}

		switch {
		case quote == '\'':
			if r == '\'' {
				quote = 0
				lineOnlyWhitespace = false
				i += size
				continue
			}
			if tokenStart < 0 {
				tokenStart = i
			}
			token = append(token, content[i:i+size]...)
			if r == '\n' || r == '\r' {
				if r == '\r' && i+size < len(content) && content[i+size] == '\n' {
					token = append(token, '\n')
					i++
				}
				lineOnlyWhitespace = true
			} else {
				lineOnlyWhitespace = false
			}
			i += size
			continue
		case r == '\\':
			if tokenStart < 0 {
				tokenStart = i
			}
			next := i + size
			if next >= len(content) {
				failure := &responseFileError{
					Kind: responseFileErrorText,
					Err:  errResponseFileTerminalBackslash,
				}
				return nil, failure
			}
			nextRune, nextSize := utf8.DecodeRune(content[next:])
			if nextRune == '\r' || nextRune == '\n' {
				if nextRune == '\r' && next+nextSize < len(content) && content[next+nextSize] == '\n' {
					nextSize++
				}
				i = next + nextSize
				lineOnlyWhitespace = true
				continue
			}
			if len(token) == 0 && nextRune == '@' {
				escapedLeadingAt = true
			}
			token = append(token, content[next:next+nextSize]...)
			lineOnlyWhitespace = false
			i = next + nextSize
			continue
		case quote == '"':
			if r == '"' {
				quote = 0
				lineOnlyWhitespace = false
				i += size
				continue
			}
			if tokenStart < 0 {
				tokenStart = i
			}
			token = append(token, content[i:i+size]...)
			if r == '\n' || r == '\r' {
				if r == '\r' && i+size < len(content) && content[i+size] == '\n' {
					token = append(token, '\n')
					i++
				}
				lineOnlyWhitespace = true
			} else {
				lineOnlyWhitespace = false
			}
			i += size
			continue
		}

		switch r {
		case '\'', '"':
			if tokenStart < 0 {
				tokenStart = i
			}
			quote = content[i]
			lineOnlyWhitespace = false
			i += size
		case '#':
			if lineOnlyWhitespace {
				finish(i)
				for i < len(content) {
					r, size = utf8.DecodeRune(content[i:])
					if r == '\n' {
						i += size
						break
					}
					if r == '\r' {
						i += size
						if i < len(content) && content[i] == '\n' {
							i++
						}
						break
					}
					i += size
				}
				lineOnlyWhitespace = true
				continue
			}
			if tokenStart < 0 {
				tokenStart = i
			}
			token = append(token, '#')
			lineOnlyWhitespace = false
			i += size
		case ' ', '\t':
			finish(i)
			i += size
		case '\n', '\r':
			finish(i)
			if r == '\r' && i+size < len(content) && content[i+size] == '\n' {
				i++
			}
			i += size
			lineOnlyWhitespace = true
		default:
			if tokenStart < 0 {
				tokenStart = i
			}
			token = append(token, content[i:i+size]...)
			lineOnlyWhitespace = false
			i += size
		}
	}
	if quote != 0 {
		failure := &responseFileError{
			Kind: responseFileErrorText,
			Err:  errResponseFileUnterminatedQuote,
		}
		return nil, failure
	}
	finish(len(content))
	return lexemes, nil
}

type responseExpansionSource struct {
	snapshot responseFileSnapshot
	revision string
	lexemes  []responseLexeme
}

type responseExpansionEntry struct {
	sourceIndex   int
	start         int
	end           int
	text          string
	spelling      string
	include       bool
	parentInclude int
}

type responseExpansion struct {
	sources []responseExpansionSource
	entries []responseExpansionEntry
	commit  *responseExpansionSessionCommit
}

type responseExpansionSessionCommit struct {
	session *responseFileSession

	sourceByKey  map[string]responseFileSnapshot
	uniqueBytes  int
	tokenCount   int
	includeCount int
	committed    bool
}

type responseExpandedToken struct {
	Text   string
	Origin originRef
}

type responseInclude struct {
	Path     string
	Spelling string
	Origin   originRef
	Role     tokenRole
}

type committedResponseEntry struct {
	Spelling string
	Origin   originRef
	Include  bool
}

type committedResponseExpansion struct {
	Tokens   []responseExpandedToken
	Includes []responseInclude
	Entries  []committedResponseEntry
}

// responseFileSession owns response-file snapshot identity and
// aggregate budgets across the accepted frames of one frontend operation.
// Frames are staged independently and enter this state only through Commit.
type responseFileSession struct {
	limits ResponseFileLimits

	sourceByKey  map[string]responseFileSnapshot
	lexemesByKey map[string][]responseLexeme
	uniqueBytes  int
	tokenCount   int
	includeCount int
}

type responseExpansionState struct {
	load            analysisResponseFileLoad
	session         *responseFileSession
	streamRecognize responseStreamRecognition

	sources     []responseExpansionSource
	sourceByKey map[string]int
	active      map[string]struct{}
	entries     []responseExpansionEntry

	pendingByKey map[string]responseFileSnapshot
	uniqueBytes  int
	tokenCount   int
	includeCount int
}

// prepareResponseFileSession creates one empty operation-lifetime
// response-file accounting session.
func prepareResponseFileSession(limits ResponseFileLimits) (*responseFileSession, error) {
	if err := validateResponseFileLimits(limits); err != nil {
		return nil, err
	}
	session := &responseFileSession{
		limits:       limits,
		sourceByKey:  make(map[string]responseFileSnapshot),
		lexemesByKey: make(map[string][]responseLexeme),
	}
	return session, nil
}

// StageWithStreamRecognition stages one speculative response frame with an
// incremental grammar cursor. Only Commit makes the staged result authoritative.
func (session *responseFileSession) StageWithStreamRecognition(ctx context.Context, load analysisResponseFileLoad, reference responseReference, recognize responseStreamRecognition) (responseExpansion, error) {
	if session == nil {
		failure := &responseFileError{
			Kind: responseFileErrorInvalid,
			Err:  errResponseFileNilExpansionSession,
		}
		return responseExpansion{}, failure
	}
	if ctx == nil {
		failure := &responseFileError{
			Kind: responseFileErrorCancellation,
			Err:  context.Canceled,
		}
		return responseExpansion{}, failure
	}
	if reference.Path == "" {
		failure := &responseFileError{
			Kind: responseFileErrorInvalid,
			Err:  errResponseFileEmptyPath,
		}
		return responseExpansion{}, failure
	}
	if load == nil {
		failure := &responseFileError{
			Kind: responseFileErrorAccessUnavailable,
			Path: reference.Path,
		}
		return responseExpansion{}, failure
	}
	state := &responseExpansionState{
		load:            load,
		session:         session,
		streamRecognize: recognize,
		sourceByKey:     make(map[string]int),
		active:          make(map[string]struct{}),
		pendingByKey:    make(map[string]responseFileSnapshot),
		uniqueBytes:     session.uniqueBytes,
		tokenCount:      session.tokenCount,
		includeCount:    session.includeCount,
	}
	if err := state.expand(ctx, reference.Path, reference.Base); err != nil {
		return responseExpansion{}, err
	}
	result := responseExpansion{
		sources: append([]responseExpansionSource(nil), state.sources...),
		entries: append([]responseExpansionEntry(nil), state.entries...),
		commit: &responseExpansionSessionCommit{
			session:      session,
			sourceByKey:  state.pendingByKey,
			uniqueBytes:  state.uniqueBytes,
			tokenCount:   state.tokenCount,
			includeCount: state.includeCount,
		},
	}
	return result, nil
}

// commit accepts one successfully staged response frame into the operation
// session. The caller must commit canonical operation argv/source/origin state
// before calling Commit; rejected frames are discarded by omitting this call.
func (session *responseFileSession) commit(expansion responseExpansion) {
	commit := expansion.commit
	if session == nil || commit == nil || commit.session != session || commit.committed {
		panic("invocation: invalid response-file expansion session commit")
	}
	maps.Copy(session.sourceByKey, commit.sourceByKey)
	if session.lexemesByKey == nil {
		session.lexemesByKey = make(map[string][]responseLexeme)
	}
	for _, source := range expansion.sources {
		if _, cached := session.lexemesByKey[source.snapshot.Key]; !cached {
			session.lexemesByKey[source.snapshot.Key] = source.lexemes
		}
	}
	session.uniqueBytes = commit.uniqueBytes
	session.tokenCount = commit.tokenCount
	session.includeCount = commit.includeCount
	commit.committed = true
}

// responseExpansionFrame is one active response source and its next lexical entry.
// The explicit stack lets valid acyclic response inputs exceed Go call-stack depth
// without changing grammar recognition or include-order source acquisition.
type responseExpansionFrame struct {
	path          string
	key           string
	sourceIndex   int
	parentInclude int
	lexemes       []responseLexeme
	next          int
}

func (state *responseExpansionState) expand(ctx context.Context, path, base string) error {
	root, err := state.openFrame(ctx, path, base, 1, -1)
	if err != nil {
		return err
	}
	stack := []responseExpansionFrame{root}
	for len(stack) != 0 {
		frame := &stack[len(stack)-1]
		if frame.next == len(frame.lexemes) {
			delete(state.active, frame.key)
			stack = stack[:len(stack)-1]
			continue
		}
		if err := checkResponseCancellation(ctx, frame.path); err != nil {
			if frame.parentInclude >= 0 {
				entry := state.entries[frame.parentInclude]
				state.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
			}
			return err
		}
		lexeme := frame.lexemes[frame.next]
		frame.next++
		childPath, literal, include, err := state.recognizeLexeme(lexeme)
		if err != nil {
			state.attachFailureSource(err, frame.sourceIndex, lexeme.Start, lexeme.End)
			return err
		}
		if include {
			if len(state.entries) == math.MaxInt || len(stack) == math.MaxInt {
				err := responseUnrepresentable(frame.path)
				state.attachFailureSource(err, frame.sourceIndex, lexeme.Start, lexeme.End)
				return err
			}
			entryIndex := len(state.entries)
			state.entries = append(state.entries, responseExpansionEntry{
				sourceIndex:   frame.sourceIndex,
				start:         lexeme.Start,
				end:           lexeme.End,
				text:          childPath,
				spelling:      lexeme.Text,
				include:       true,
				parentInclude: frame.parentInclude,
			})
			child, err := state.openFrame(ctx, childPath, state.sources[frame.sourceIndex].snapshot.IncludeBase, len(stack)+1, entryIndex)
			if err != nil {
				state.attachFailureSource(err, frame.sourceIndex, lexeme.Start, lexeme.End)
				return err
			}
			stack = append(stack, child)
			continue
		}
		if state.session.limits.TokenBytes > 0 && len(literal) > state.session.limits.TokenBytes {
			err := responseLimitError(frame.path, "token-bytes")
			state.attachFailureSource(err, frame.sourceIndex, lexeme.Start, lexeme.End)
			return err
		}
		if state.session.limits.TotalTokens > 0 && state.tokenCount >= state.session.limits.TotalTokens {
			err := responseLimitError(frame.path, "total-tokens")
			state.attachFailureSource(err, frame.sourceIndex, lexeme.Start, lexeme.End)
			return err
		}
		if state.tokenCount == math.MaxInt || len(state.entries) == math.MaxInt {
			err := responseUnrepresentable(frame.path)
			state.attachFailureSource(err, frame.sourceIndex, lexeme.Start, lexeme.End)
			return err
		}
		state.tokenCount++
		state.entries = append(state.entries, responseExpansionEntry{
			sourceIndex:   frame.sourceIndex,
			start:         lexeme.Start,
			end:           lexeme.End,
			text:          literal,
			parentInclude: frame.parentInclude,
		})
	}
	return nil
}

// openFrame revalidates every loader result, including an already seen key.
// Equal snapshots reuse only the decoded lexemes, never a loader callback.
func (state *responseExpansionState) openFrame(ctx context.Context, path, base string, depth, parentInclude int) (responseExpansionFrame, error) {
	if err := checkResponseCancellation(ctx, path); err != nil {
		return responseExpansionFrame{}, err
	}
	limits := state.session.limits
	if limits.IncludeReferences > 0 && state.includeCount >= limits.IncludeReferences {
		return responseExpansionFrame{}, responseLimitError(path, "include-references")
	}
	if state.includeCount == math.MaxInt {
		return responseExpansionFrame{}, responseUnrepresentable(path)
	}
	state.includeCount++
	if limits.Depth > 0 && depth > limits.Depth {
		return responseExpansionFrame{}, responseLimitError(path, "depth")
	}

	snapshot, err := state.load(ctx, path, base)
	if err != nil {
		if cancellation := responseCancellationError(ctx, path); cancellation != nil {
			return responseExpansionFrame{}, cancellation
		}
		if errors.Is(err, errResponseFileSourceBytesExceeded) {
			limit := "source-bytes"
			if limits.TotalSourceBytes > 0 &&
				(limits.SourceBytes == 0 || limits.TotalSourceBytes < limits.SourceBytes) {
				limit = "total-source-bytes"
			}
			return responseExpansionFrame{}, responseLimitError(path, limit)
		}
		failure := &responseFileError{
			Kind: responseFileErrorLoad,
			Path: path,
			Err:  err,
		}
		return responseExpansionFrame{}, failure
	}
	if err := checkResponseCancellation(ctx, path); err != nil {
		return responseExpansionFrame{}, err
	}
	if snapshot.Key == "" {
		failure := &responseFileError{
			Kind: responseFileErrorSource,
			Path: path,
			Err:  errResponseFileEmptyLogicalSourceKey,
		}
		return responseExpansionFrame{}, failure
	}
	if limits.SourceBytes > 0 && len(snapshot.Content) > limits.SourceBytes {
		return responseExpansionFrame{}, responseLimitError(path, "source-bytes")
	}
	if _, cycle := state.active[snapshot.Key]; cycle {
		failure := &responseFileError{
			Kind: responseFileErrorCycle,
			Path: path,
			Key:  snapshot.Key,
		}
		return responseExpansionFrame{}, failure
	}

	sourceIndex, err := state.acceptSnapshot(path, snapshot)
	if err != nil {
		return responseExpansionFrame{}, err
	}

	state.active[snapshot.Key] = struct{}{}
	source := &state.sources[sourceIndex]
	if source.lexemes == nil {
		lexemes, err := decodeResponseFile(snapshot.Content)
		if err != nil {
			if responseErr, ok := errors.AsType[*responseFileError](err); ok {
				responseErr.Path = path
				responseErr.Key = snapshot.Key
			}
			state.attachFailureSource(err, sourceIndex, 0, len(snapshot.Content))
			return responseExpansionFrame{}, err
		}
		// A valid empty source is also a decoded source. Preserve that state
		// without forcing repeat decoding for later equal-key includes.
		source.lexemes = lexemes
		if lexemes == nil {
			source.lexemes = []responseLexeme{}
		}
	}
	frame := responseExpansionFrame{
		path:          path,
		key:           snapshot.Key,
		sourceIndex:   sourceIndex,
		parentInclude: parentInclude,
		lexemes:       source.lexemes,
	}
	return frame, nil
}

// acceptSnapshot owns operation-local key equality, unique-byte accounting and
// the first defensive copy. Loader calls always occur before this operation;
// only equal decoded content is reused between required acquisitions.
func (state *responseExpansionState) acceptSnapshot(path string, snapshot responseFileSnapshot) (int, error) {
	if sourceIndex, existing := state.sourceByKey[snapshot.Key]; existing {
		if !sameResponseSnapshot(state.sources[sourceIndex].snapshot, snapshot) {
			failure := &responseFileError{
				Kind: responseFileErrorSource,
				Path: path,
				Key:  snapshot.Key,
				Err:  errResponseFileContradictorySnapshot,
			}
			return 0, failure
		}
		return sourceIndex, nil
	}

	accepted, acceptedBeforeFrame := state.session.sourceByKey[snapshot.Key]
	if acceptedBeforeFrame && !sameResponseSnapshot(accepted, snapshot) {
		failure := &responseFileError{
			Kind: responseFileErrorSource,
			Path: path,
			Key:  snapshot.Key,
			Err:  errResponseFileContradictorySnapshot,
		}
		return 0, failure
	}
	if !acceptedBeforeFrame {
		limit := state.session.limits.TotalSourceBytes
		if limit > 0 && (state.uniqueBytes > limit || len(snapshot.Content) > limit-state.uniqueBytes) {
			return 0, responseLimitError(path, "total-source-bytes")
		}
		if len(snapshot.Content) > math.MaxInt-state.uniqueBytes {
			return 0, responseUnrepresentable(path)
		}
		state.uniqueBytes += len(snapshot.Content)
		// Clone only newly accepted mutable callback content.
		snapshot = cloneResponseSnapshot(snapshot)
		state.pendingByKey[snapshot.Key] = snapshot
	} else {
		// A prior committed source is already immutable and detached.
		snapshot = accepted
	}
	if len(state.sources) == math.MaxInt {
		return 0, responseUnrepresentable(path)
	}
	revision := snapshot.Revision
	if revision == "" {
		revision = exactContentRevision(snapshot.Content)
	}
	sourceIndex := len(state.sources)
	state.sources = append(state.sources, responseExpansionSource{
		snapshot: snapshot,
		revision: revision,
		lexemes:  state.session.lexemesByKey[snapshot.Key],
	})
	state.sourceByKey[snapshot.Key] = sourceIndex
	return sourceIndex, nil
}

func responseUnrepresentable(path string) error {
	failure := &responseFileError{
		Kind: responseFileErrorInvalid,
		Path: path,
		Err:  errResponseFileUnrepresentable,
	}
	return failure
}

func (state *responseExpansionState) recognizeLexeme(lexeme responseLexeme) (string, string, bool, error) {
	if state.streamRecognize != nil {
		return state.streamRecognize(lexeme)
	}
	path, literal, include := recognizeResponseToken(lexeme.Text, lexeme.escapedLeadingAt)
	return path, literal, include, nil
}

func (state *responseExpansionState) attachFailureSource(err error, sourceIndex, start, end int) {
	responseErr, ok := errors.AsType[*responseFileError](err)
	if !ok || responseErr.source != nil || sourceIndex < 0 ||
		sourceIndex >= len(state.sources) {
		return
	}
	source := state.sources[sourceIndex]
	if start < 0 || end < start || end > len(source.snapshot.Content) {
		return
	}
	responseErr.source = &responseFileFailureSource{
		Key:       source.snapshot.Key,
		Revision:  source.revision,
		Location:  source.snapshot.Location,
		Content:   append([]byte(nil), source.snapshot.Content...),
		Sensitive: source.snapshot.Sensitive,
		Start:     start,
		End:       end,
	}
}

func checkResponseCancellation(ctx context.Context, path string) error {
	select {
	case <-ctx.Done():
		cause := context.Cause(ctx)
		if cause == nil {
			cause = ctx.Err()
		}
		result := &responseFileError{
			Kind: responseFileErrorCancellation,
			Path: path,
			Err:  cause,
		}

		return result
	default:
		return nil
	}
}

func responseCancellationError(ctx context.Context, path string) error {
	if ctx.Err() == nil {
		return nil
	}
	cause := context.Cause(ctx)
	if cause == nil {
		cause = ctx.Err()
	}
	result := &responseFileError{
		Kind: responseFileErrorCancellation,
		Path: path,
		Err:  cause,
	}

	return result
}

func responseLimitError(path, limit string) error {
	result := &responseFileError{
		Kind:  responseFileErrorLimit,
		Path:  path,
		Limit: limit,
	}

	return result
}

func cloneResponseSnapshot(snapshot responseFileSnapshot) responseFileSnapshot {
	clone := snapshot
	clone.Content = append([]byte(nil), snapshot.Content...)
	return clone
}

func sameResponseSnapshot(left, right responseFileSnapshot) bool {
	return left.Key == right.Key &&
		left.Revision == right.Revision &&
		left.Location == right.Location &&
		left.IncludeBase == right.IncludeBase &&
		left.Sensitive == right.Sensitive &&
		bytes.Equal(left.Content, right.Content)
}

func exactContentRevision(content []byte) string {
	digest := sha256.Sum256(content)
	return "sha256:" + hex.EncodeToString(digest[:])
}

func (expansion responseExpansion) Valid() bool {
	return len(expansion.sources) > 0
}

// TokenTexts returns the detached flattened token text produced by a staged
// expansion. It exposes no source/origin identity and does not commit the
// expansion session; Completion uses it only for speculative grammar branches.
func (expansion responseExpansion) TokenTexts() []string {
	if !expansion.Valid() {
		return nil
	}
	result := make([]string, 0, len(expansion.entries))
	for _, entry := range expansion.entries {
		if entry.include {
			continue
		}
		result = append(result, entry.text)
	}
	return result
}

func validateResponseExpansion(expansion responseExpansion) error {
	if !expansion.Valid() {
		return errInvalidResponseExpansion
	}
	for index, source := range expansion.sources {
		if source.snapshot.Key == "" || source.revision == "" {
			failure := responseExpansionValidationError{
				kind:  responseExpansionInvalidSource,
				index: index,
			}
			return failure
		}
	}
	for index, entry := range expansion.entries {
		if entry.sourceIndex < 0 || entry.sourceIndex >= len(expansion.sources) {
			failure := responseExpansionValidationError{
				kind:  responseExpansionInvalidSourceIndex,
				index: entry.sourceIndex,
			}
			return failure
		}
		if entry.start < 0 || entry.end < entry.start ||
			entry.end > len(expansion.sources[entry.sourceIndex].snapshot.Content) {
			failure := responseExpansionValidationError{
				kind:  responseExpansionInvalidSpan,
				index: index,
			}
			return failure
		}
		if entry.parentInclude >= 0 {
			if entry.parentInclude >= index || !expansion.entries[entry.parentInclude].include {
				return errInvalidResponseIncludeAncestry
			}
		}
	}
	return nil
}

func (analysis *analysisState) commitResponseExpansionProvenance(operation *invocation, expansion responseExpansion, parent originRef) (committedResponseExpansion, error) {
	if operation == nil || !expansion.Valid() {
		return committedResponseExpansion{}, errInvalidResponseExpansion
	}
	if parent.operation != operation || !parent.id.present() || !analysis.hasOrigin(parent.id) {
		return committedResponseExpansion{}, errInvalidResponseExpansionParent
	}

	if err := validateResponseExpansion(expansion); err != nil {
		return committedResponseExpansion{}, err
	}

	sourceRefs := make([]sourceRef, len(expansion.sources))
	for index, source := range expansion.sources {
		sourceRefs[index] = analysis.addResponseSource(operation, source)
	}

	includeOrigins := make(map[int]originRef)
	committed := committedResponseExpansion{}
	for index, entry := range expansion.entries {
		parents := []originRef{parent}
		if entry.parentInclude >= 0 {
			includeParent, ok := includeOrigins[entry.parentInclude]
			if !ok {
				return committedResponseExpansion{}, errInvalidResponseIncludeAncestry
			}
			parents = []originRef{includeParent}
		}
		sensitive := expansion.sources[entry.sourceIndex].snapshot.Sensitive || analysis.originSensitive(parents[0].id)
		span := spanRef{
			Source: sourceRefs[entry.sourceIndex],
			Entry:  -1,
			Start:  entry.start,
			End:    entry.end,
		}
		origin := analysis.addOrigin(operation, span, parents, sensitive)
		entry2 := committedResponseEntry{
			Spelling: entry.spelling,
			Origin:   origin,
			Include:  entry.include,
		}
		committed.Entries = append(committed.Entries, entry2)
		if entry.include {
			includeOrigins[index] = origin
			responseIncludeValue := responseInclude{
				Path:     entry.text,
				Spelling: entry.spelling,
				Origin:   origin,
				Role:     tokenRoleResponseFile,
			}
			committed.Includes = append(committed.Includes, responseIncludeValue)
			continue
		}
		committed.Tokens = append(committed.Tokens, responseExpandedToken{
			Text:   entry.text,
			Origin: origin,
		})
	}
	return committed, nil
}

// CommitResponseExpansion commits a staged response-file frame as one
// operation-owned transition. Provenance, argv, include observations, and the
// operation-lifetime response budget/session advance together or not at all.
func (operation *invocation) CommitResponseExpansion(index int, spelling string, expansion responseExpansion, parent originRef, session *responseFileSession) (int, error) {
	return operation.analysis.commitResponseExpansion(operation, index, spelling, expansion, parent, session)
}

func (analysis *analysisState) commitResponseExpansion(operation *invocation, index int, spelling string, expansion responseExpansion, parent originRef, session *responseFileSession) (int, error) {
	if operation == nil || index < 0 || index >= len(analysis.args) || spelling == "" || session == nil {
		return 0, errInvalidResponseExpansionCommit
	}
	if parent.operation != operation || !parent.id.present() || analysis.provenance.argumentOrigins[index].id != parent.id {
		return 0, errResponseExpansionParentOwnership
	}
	if expansion.commit == nil || expansion.commit.session != session || expansion.commit.committed {
		return 0, errResponseExpansionSessionOwnership
	}
	if err := validateResponseExpansion(expansion); err != nil {
		return 0, err
	}

	// After the complete preflight above, the remaining helpers operate only on
	// identities created from this operation and on a session proven to own the
	// staged frame. They therefore cannot reject independently.
	committed, err := analysis.commitResponseExpansionProvenance(operation, expansion, parent)
	if err != nil {
		return 0, err
	}
	if err := analysis.spliceResponseExpansion(operation, index, spelling, committed); err != nil {
		panic("invocation: response commit preflight invariant: " + err.Error())
	}
	session.commit(expansion)
	return len(committed.Tokens), nil
}

type responseArgumentExpansionError struct {
	argument  int
	prefix    grammarPrefixResult
	hasPrefix bool
	err       error
}

func (err *responseArgumentExpansionError) Error() string {
	if err == nil || err.err == nil {
		return "response argument expansion failed"
	}
	return err.err.Error()
}

func (err *responseArgumentExpansionError) Unwrap() error {
	if err == nil {
		return nil
	}
	return err.err
}

func responseExpansionFailureArgument(err error) (int, bool) {
	expansionErr, ok := errors.AsType[*responseArgumentExpansionError](err)
	if !ok {
		return 0, false
	}
	return expansionErr.argument, true
}

func responseExpansionFailurePrefix(err error) (grammarPrefixResult, bool) {
	expansionErr, ok := errors.AsType[*responseArgumentExpansionError](err)
	if !ok || !expansionErr.hasPrefix {
		return grammarPrefixResult{}, false
	}
	return expansionErr.prefix, true
}

// settleResponseRange consumes complete response inclusions through the same
// operation-local grammar frontier that recognizes ordinary committed input.
// It mutates only the supplied analysis snapshot; an authoritative include is
// first applied to a full child snapshot and then published atomically.
func settleResponseRange(ctx context.Context, operation *invocation, analysis *analysisState, start, stopBefore int, skipArgument grammarTokenIndex) (int, error) {
	cursor := stopBefore
	if operation == nil || analysis == nil || analysis.responses == nil {
		panic("cli: response settlement requires active analysis")
	}
	if start < 0 || start > len(analysis.args) || start > cursor {
		panic("cli: response settlement range is invalid")
	}

	grammarCursor := prepareOperationGrammarPrefixCursorAt(ctx, operation, analysis, start, skipArgument)

	for index := start; ; {
		if index >= cursor {
			return cursor, nil
		}
		if !grammarCursor.Ready() {
			return cursor, nil
		}

		dialect, ok := grammarCursor.Dialect()
		if index < 0 || index >= len(analysis.args) {
			panic("cli: response settlement index escaped analysis input")
		}
		argument := analysis.args[index]
		if !ok || !dialect.ResponseFiles() {
			grammarCursor.Append(argument)
			index++
			continue
		}

		path, literal, include := recognizeResponseArgument(argument)
		if !include {
			if literal != argument {
				if err := analysis.rewriteArgument(index, literal); err != nil {
					failure := &responseArgumentExpansionError{
						argument: index,
						err:      err,
					}
					return cursor, failure
				}
			}
			grammarCursor.Append(literal)
			index++
			continue
		}

		parent, ok := analysis.argumentOrigin(index)
		if !ok {
			panic("cli: response include has no committed input origin")
		}

		authoritative := operation.analysis == analysis
		if !authoritative {
			expansion, err := stageResponseExpansion(ctx, operation, analysis, grammarCursor, path)
			if err != nil {
				failure := &responseArgumentExpansionError{
					argument: index,
					err:      err,
				}
				return cursor, failure
			}
			produced, err := analysis.commitResponseExpansion(operation, index, argument, expansion, parent, analysis.responses)
			if err != nil {
				failure := &responseArgumentExpansionError{
					argument: index,
					err:      err,
				}
				return cursor, failure
			}
			grammarCursor.RefreshCommittedOrigins()
			cursor += produced - 1
			index += produced
			continue
		}

		prefix := grammarCursor.Prefix()
		child := analysis.forkResponse(operation)
		childCursor := prepareOperationGrammarPrefixCursorAt(ctx, operation, child, index, skipArgument)
		expansion, err := stageResponseExpansion(ctx, operation, child, childCursor, path)
		if err != nil {
			failure := &responseArgumentExpansionError{
				argument:  index,
				prefix:    prefix,
				hasPrefix: true,
				err:       err,
			}
			return cursor, failure
		}
		childParent, ok := child.argumentOrigin(index)
		if !ok {
			panic("cli: response child include has no committed input origin")
		}
		produced, err := child.commitResponseExpansion(operation, index, argument, expansion, childParent, child.responses)
		if err != nil {
			failure := &responseArgumentExpansionError{
				argument:  index,
				prefix:    prefix,
				hasPrefix: true,
				err:       err,
			}
			return cursor, failure
		}
		operation.publishResponse(prepareResponseCommit(analysis, child))

		analysis = child
		cursor += produced - 1
		index += produced
		grammarCursor = prepareOperationGrammarPrefixCursorAt(ctx, operation, child, index, skipArgument)
	}
}

func grammarResponseStreamRecognition(grammarCursor *grammarPrefixCursor) responseStreamRecognition {
	return func(lexeme responseLexeme) (string, string, bool, error) {
		if !grammarCursor.Ready() {
			grammarCursor.Append(lexeme.Text)
			return "", lexeme.Text, false, nil
		}
		selectedDialect, dialectOK := grammarCursor.Dialect()
		if !dialectOK || !selectedDialect.ResponseFiles() {
			grammarCursor.Append(lexeme.Text)
			return "", lexeme.Text, false, nil
		}
		childPath, childLiteral, childInclude := recognizeResponseToken(lexeme.Text, lexeme.EscapedLeadingAt())
		if !childInclude {
			grammarCursor.Append(childLiteral)
		}
		return childPath, childLiteral, childInclude, nil
	}
}

func stageResponseExpansion(ctx context.Context, operation *invocation, analysis *analysisState, grammarCursor *grammarPrefixCursor, path string) (responseExpansion, error) {
	reference := responseReference{
		Path: path,
		Base: operation.input.workingDirectory,
	}
	recognition := grammarResponseStreamRecognition(grammarCursor)
	return analysis.responses.StageWithStreamRecognition(ctx, responseFileLoad(operation.input.responseFiles, responseFileAcquisitionLimit(operation.input.limits.ResponseFiles)), reference, recognition)
}
