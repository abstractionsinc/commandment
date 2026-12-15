package cli

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"sync"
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

func (e responseExpansionValidationError) Error() string {
	switch e.kind {
	case responseExpansionInvalidSource:
		return fmt.Sprintf("invocation: invalid response expansion source %d", e.index)
	case responseExpansionInvalidSourceIndex:
		return fmt.Sprintf("invocation: invalid response expansion source index %d", e.index)
	case responseExpansionInvalidSpan:
		return fmt.Sprintf("invocation: invalid response expansion span at entry %d", e.index)
	default:
		return "invocation: invalid response expansion"
	}
}

func validateResponseFileLimits(limits ResponseFileLimits) error {
	if limits.Depth < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.SourceBytes < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.TotalSourceBytes < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.TotalTokens < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.TokenBytes < 0 {
		return errInvalidResponseFileLimits
	}
	if limits.IncludeReferences < 0 {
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

func cloneResponseFileSnapshot(snapshot responseFileSnapshot) responseFileSnapshot {
	snapshot.Content = append([]byte(nil), snapshot.Content...)
	return snapshot
}

type analysisResponseFileLoad func(context.Context, string, string) (responseFileSnapshot, error)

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

	event responseFailureEvent
}

// responseFileFailureSource is detached diagnostic source context retained from
// an acquired response snapshot. It is not accepted lexical output and does not
// commit a failed include prefix into the operation.
type responseFileFailureSource struct {
	identity  provenanceKey
	Key       string
	Revision  string
	Location  string
	Content   []byte
	Sensitive bool
	Start     int
	End       int
}

// ownedResponseFileError follows only the response argument's own error carrier.
// Host causes never authorize a new frontend classification.
func ownedResponseFileError(err error) (*responseFileError, bool) {
	if expansion, ok := err.(*responseArgumentExpansionError); ok { //nolint:errorlint // Exact argument owner.
		err = expansion.err
	}
	failure, ok := err.(*responseFileError) //nolint:errorlint // Exact source owner.
	return failure, ok
}

func responseFileFailureSourceOf(err error) (responseFileFailureSource, bool) {
	responseErr, ok := ownedResponseFileError(err)
	if !ok || responseErr.source == nil {
		return responseFileFailureSource{}, false
	}
	result := *responseErr.source
	result.Content = append([]byte(nil), responseErr.source.Content...)
	return result, true
}

func (e *responseFileError) Error() string {
	if e == nil {
		return "response-file analysis failed"
	}
	switch e.Kind {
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

func (e *responseFileError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

type responseLexeme struct {
	coordinates      inputByteMap
	Text             string
	Start            int
	End              int
	escapedLeadingAt bool
}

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

func decodeResponseFile(content []byte) ([]responseLexeme, *responseFileError) {
	if !utf8.Valid(content) {
		failure := &responseFileError{
			Kind: responseFileErrorText,
			Err:  errResponseFileInvalidUTF8,
		}
		return nil, failure
	}
	var startOffset int
	if bytes.HasPrefix(content, []byte{0xef, 0xbb, 0xbf}) {
		startOffset = 3
	}

	var lexemes []responseLexeme
	var token []byte
	var coordinates inputByteMap
	appendBytes := func(start, end int) {
		coordinates.append(len(token), start, end-start)
		token = append(token, content[start:end]...)
	}
	tokenStart := -1
	var escapedLeadingAt bool
	quote := byte(0)
	lineOnlyWhitespace := true

	finish := func(end int) {
		if tokenStart < 0 {
			return
		}
		lexeme := responseLexeme{
			Text:             string(token),
			coordinates:      coordinates,
			Start:            tokenStart,
			End:              end,
			escapedLeadingAt: escapedLeadingAt,
		}
		lexemes = append(lexemes, lexeme)
		token = token[:0]
		coordinates = inputByteMap{}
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
			appendBytes(i, i+size)
			if r == '\n' || r == '\r' {
				if r == '\r' && i+size < len(content) && content[i+size] == '\n' {
					appendBytes(i+size, i+size+1)
					i++
				}
				lineOnlyWhitespace = true
			} else {
				lineOnlyWhitespace = false
			}
			i += size
			continue
		case r == '\\':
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
			if tokenStart < 0 {
				tokenStart = i
			}
			if len(token) == 0 && nextRune == '@' {
				escapedLeadingAt = true
			}
			appendBytes(next, next+nextSize)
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
			appendBytes(i, i+size)
			if r == '\n' || r == '\r' {
				if r == '\r' && i+size < len(content) && content[i+size] == '\n' {
					appendBytes(i+size, i+size+1)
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
				coordinates.emptyBoundary = i + size
				coordinates.hasEmptyBoundary = true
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
			appendBytes(i, i+size)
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
			appendBytes(i, i+size)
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

// responseSource contains immutable source data shared by every occurrence
// and continuation that accepts the same logical snapshot.
type responseSource struct {
	snapshot responseFileSnapshot
	revision string
	lexemes  []responseLexeme
	failure  *responseFileError
}

type responseExpansionSource struct {
	*responseSource

	identity provenanceKey
}

type responseExpansionEntry struct {
	occurrence    inputOccurrenceIdentity
	coordinates   inputByteMap
	decodedSkip   int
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
	session   *responseFileSession
	committed bool
}

// responseAcquisitionOccurrence identifies one authored response occurrence.
// The root form names an actual argv occurrence; the nested form names the
// containing acquisition and accepting entry range.
type responseAcquisitionOccurrence struct {
	root   inputOccurrenceIdentity
	parent *responseAcquisition
	start  int
	end    int
}

type responseAcquisitionKey struct {
	occurrence responseAcquisitionOccurrence
	path       string
	base       string
}

// responseAcquisition retains one host acquisition. The ledger protects the
// successful token charges; each continuation still owns recognition and
// provenance.
type responseAcquisition struct {
	snapshot      responseFileSnapshot
	err           error
	chargedTokens []uint64
}

// responseFailureEvent identifies one failed acquisition or lexical admission.
// A token index of -1 identifies frame admission, not a decoded token.
type responseFailureEvent struct {
	acquisition *responseAcquisition
	token       int
	kind        responseFileErrorKind
	limit       string
}

func responseEventFailure(err error, acquisition *responseAcquisition, token int) error {
	if failure, ok := err.(*responseFileError); ok { //nolint:errorlint // Exact response owner.
		failure.event = responseFailureEvent{
			acquisition: acquisition,
			token:       token,
			kind:        failure.Kind,
			limit:       failure.Limit,
		}
	}
	return err
}

// responseAcquisitionLedger owns operation-wide acquisition, snapshot equality,
// and successful budget charges. Forked sessions share this ledger, not their
// accepted provenance or interpretation.
type responseAcquisitionLedger struct {
	mu           sync.Mutex
	values       map[responseAcquisitionKey]*responseAcquisition
	sources      map[string]*responseSource
	uniqueBytes  int
	tokenCount   int
	includeCount int
}

func (l *responseAcquisitionLedger) tokenCountValue() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tokenCount
}

func (l *responseAcquisitionLedger) chargeToken(acquisition *responseAcquisition, index, count int, limits ResponseFileLimits, path string) (inputOccurrenceIdentity, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if acquisition.chargedTokens != nil && acquisition.chargedTokens[index] != 0 {
		occurrence := inputOccurrenceIdentity{
			serial:   acquisition.chargedTokens[index],
			response: true,
		}
		return occurrence, nil
	}
	if err := responseTokenCountError(limits, path, l.tokenCount); err != nil {
		return inputOccurrenceIdentity{}, err
	}
	if acquisition.chargedTokens == nil {
		acquisition.chargedTokens = make([]uint64, count)
	}
	l.tokenCount++
	if l.tokenCount <= 0 {
		panic("cli: response token identity exhausted")
	}
	serial := uint64(l.tokenCount)
	acquisition.chargedTokens[index] = serial
	occurrence := inputOccurrenceIdentity{
		serial:   serial,
		response: true,
	}
	return occurrence, nil
}

func (l *responseAcquisitionLedger) acquire(ctx context.Context, load analysisResponseFileLoad, key responseAcquisitionKey, limits ResponseFileLimits) *responseAcquisition {
	l.mu.Lock()
	defer l.mu.Unlock()
	if receipt := l.values[key]; receipt != nil {
		return receipt
	}
	receipt := &responseAcquisition{}
	l.values[key] = receipt
	switch {
	case limits.IncludeReferences > 0 && l.includeCount >= limits.IncludeReferences:
		receipt.err = responseLimitError(key.path, "include-references")
	case l.includeCount == math.MaxInt:
		receipt.err = responseUnrepresentable(key.path)
	default:
		l.includeCount++
		receipt.snapshot, receipt.err = load(ctx, key.path, key.base)
		if receipt.err == nil {
			if prior := l.sources[receipt.snapshot.Key]; prior != nil && sameResponseSnapshot(prior.snapshot, receipt.snapshot) {
				receipt.snapshot = prior.snapshot
			} else {
				receipt.snapshot = cloneResponseFileSnapshot(receipt.snapshot)
			}
		}
	}
	return receipt
}

// acceptSource checks operation-wide snapshot equality and unique bytes.
// Only a successful charge installs source data. Decoding is independent of
// grammar and can be retained once; failure context is attached by the branch.
func (l *responseAcquisitionLedger) acceptSource(snapshot responseFileSnapshot, limits ResponseFileLimits, path string) (*responseSource, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if accepted := l.sources[snapshot.Key]; accepted != nil {
		if !sameResponseSnapshot(accepted.snapshot, snapshot) {
			failure := &responseFileError{
				Kind: responseFileErrorSource,
				Path: path,
				Key:  snapshot.Key,
				Err:  errResponseFileContradictorySnapshot,
			}
			return nil, failure
		}
		return accepted, nil
	}
	content := len(snapshot.Content)
	limit := limits.TotalSourceBytes
	if limit > 0 && (l.uniqueBytes > limit || content > limit-l.uniqueBytes) {
		return nil, responseLimitError(path, "total-source-bytes")
	}
	if content > math.MaxInt-l.uniqueBytes {
		return nil, responseUnrepresentable(path)
	}
	revision := snapshot.Revision
	if revision == "" {
		revision = exactContentRevision(snapshot.Content)
	}
	lexemes, failure := decodeResponseFile(snapshot.Content)
	source := &responseSource{
		snapshot: snapshot,
		revision: revision,
		lexemes:  lexemes,
		failure:  failure,
	}
	if l.sources == nil {
		l.sources = make(map[string]*responseSource)
	}
	l.sources[snapshot.Key] = source
	l.uniqueBytes += content
	return source, nil
}

// responseFileSession couples the operation's physical response ledger to
// this branch's accepted source identities. Staged identities enter the
// branch only through commit.
type responseFileSession struct {
	limits ResponseFileLimits

	acquisitions *responseAcquisitionLedger
	provenance   map[string]provenanceKey
}

type responseExpansionState struct {
	load       analysisResponseFileLoad
	ledger     *responseAcquisitionLedger
	occurrence responseAcquisitionOccurrence
	session    *responseFileSession

	sources     []responseExpansionSource
	sourceByKey map[string]int
	active      map[string]struct{}
	entries     []responseExpansionEntry
}

// prepareResponseFileSession creates one empty operation-lifetime
// response-file accounting session.
func prepareResponseFileSession(limits ResponseFileLimits) *responseFileSession {
	session := &responseFileSession{
		limits: limits,
		acquisitions: &responseAcquisitionLedger{
			values: make(map[responseAcquisitionKey]*responseAcquisition),
		},
		provenance: make(map[string]provenanceKey),
	}
	return session
}

func (s *responseFileSession) prepareExpansion(ctx context.Context, load analysisResponseFileLoad, reference responseReference) (*responseExpansionState, error) {
	if s == nil {
		failure := &responseFileError{
			Kind: responseFileErrorInvalid,
			Err:  errResponseFileNilExpansionSession,
		}
		return nil, failure
	}
	if ctx == nil {
		failure := &responseFileError{
			Kind: responseFileErrorCancellation,
			Err:  context.Canceled,
		}
		return nil, failure
	}
	if reference.Path == "" {
		failure := &responseFileError{
			Kind: responseFileErrorInvalid,
			Err:  errResponseFileEmptyPath,
		}
		return nil, failure
	}
	if load == nil {
		failure := &responseFileError{
			Kind: responseFileErrorAccessUnavailable,
			Path: reference.Path,
		}
		return nil, failure
	}
	state := &responseExpansionState{
		load:        load,
		ledger:      s.acquisitions,
		session:     s,
		sourceByKey: make(map[string]int),
		active:      make(map[string]struct{}),
	}
	return state, nil
}

func (s *responseExpansionState) expansion() responseExpansion {
	result := responseExpansion{
		sources: append([]responseExpansionSource(nil), s.sources...),
		entries: append([]responseExpansionEntry(nil), s.entries...),
		commit: &responseExpansionSessionCommit{
			session: s.session,
		},
	}
	return result
}

// commit accepts one successfully staged response frame into the operation
// session. The caller must commit canonical operation argv/source/origin state
// before calling Commit; rejected frames are discarded by omitting this call.
func (s *responseFileSession) commit(expansion responseExpansion) {
	commit := expansion.commit
	if s == nil {
		panic("invocation: invalid response-file expansion session commit")
	}
	if commit == nil {
		panic("invocation: invalid response-file expansion session commit")
	}
	if commit.session != s {
		panic("invocation: invalid response-file expansion session commit")
	}
	if commit.committed {
		panic("invocation: invalid response-file expansion session commit")
	}
	for _, source := range expansion.sources {
		if source.identity.scope == nil || source.identity.id == 0 {
			panic("cli: response source lacks accepted provenance")
		}
		if accepted, ok := s.provenance[source.snapshot.Key]; ok {
			if accepted != source.identity {
				panic("cli: accepted response source identity changed")
			}
			continue
		}
		s.provenance[source.snapshot.Key] = source.identity
	}
	commit.committed = true
}

// responseExpansionFrame is one active response source and its next lexical entry.
// The explicit stack lets valid acyclic response inputs exceed Go call-stack depth
// without changing grammar recognition or include-order source acquisition.
type responseExpansionFrame struct {
	acquisition   *responseAcquisition
	path          string
	key           string
	sourceIndex   int
	parentInclude int
	lexemes       []responseLexeme
	next          int
}

// nextEntry performs response lexical recognition and budget acceptance. The
// consumer decides when to request the next entry, after advancing grammar.
func (s *responseExpansionState) nextEntry(ctx context.Context, frame *responseExpansionFrame, scanner *grammarScanner) (responseExpansionEntry, error) {
	if err := checkResponseCancellation(ctx, frame.path); err != nil {
		if frame.parentInclude >= 0 {
			entry := s.entries[frame.parentInclude]
			s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
		}
		return responseExpansionEntry{}, err
	}
	index := frame.next
	lexeme := frame.lexemes[index]
	frame.next++
	childPath, literal, include := scanner.recognizeResponseInput(lexeme.Text, true, lexeme.escapedLeadingAt)
	entry := responseExpansionEntry{
		sourceIndex:   frame.sourceIndex,
		start:         lexeme.Start,
		end:           lexeme.End,
		parentInclude: frame.parentInclude,
	}
	if err := responseEntryAdmissionError(s.session.limits, frame.path, literal, include, len(s.entries), 0); err != nil {
		s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
		failure := responseEventFailure(err, frame.acquisition, index)
		return responseExpansionEntry{}, failure
	}
	if include {
		entry.text = childPath
		entry.spelling = lexeme.Text
		entry.include = true
		return entry, nil
	}
	occurrence, err := s.ledger.chargeToken(frame.acquisition, index, len(frame.lexemes), s.session.limits, frame.path)
	if err != nil {
		s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
		failure := responseEventFailure(err, frame.acquisition, index)
		return responseExpansionEntry{}, failure
	}
	// Recognition either preserves the decoded text or removes one literal-at marker.
	skip := len(lexeme.Text) - len(literal)
	if skip < 0 || lexeme.Text[skip:] != literal {
		panic("cli: response recognition changed decoded byte ownership")
	}
	entry.occurrence = occurrence
	entry.text = literal
	entry.coordinates = lexeme.coordinates
	entry.decodedSkip = skip
	return entry, nil
}

// responseEntryAdmissionError is the pure admission policy shared by actual
// expansion and established-only shortcut Help recognition. Includes consume
// entry representation but not the decoded ordinary-token allowance.
func responseEntryAdmissionError(limits ResponseFileLimits, path, literal string, include bool, entries, tokens int) error {
	if entries == math.MaxInt {
		return responseUnrepresentable(path)
	}
	if include {
		return nil
	}
	if limits.TokenBytes > 0 && len(literal) > limits.TokenBytes {
		return responseLimitError(path, "token-bytes")
	}
	return responseTokenCountError(limits, path, tokens)
}

func responseTokenCountError(limits ResponseFileLimits, path string, tokens int) error {
	if limits.TotalTokens > 0 && tokens >= limits.TotalTokens {
		return responseLimitError(path, "total-tokens")
	}
	if tokens == math.MaxInt {
		return responseUnrepresentable(path)
	}
	return nil
}

func (s *responseExpansionState) openChild(ctx context.Context, frame responseExpansionFrame, entry responseExpansionEntry, depth, entryIndex int) (responseExpansionFrame, error) {
	if depth == math.MaxInt {
		err := responseUnrepresentable(frame.path)
		s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
		return responseExpansionFrame{}, err
	}
	s.occurrence = responseAcquisitionOccurrence{
		parent: frame.acquisition,
		start:  entry.start,
		end:    entry.end,
	}
	child, err := s.openFrame(ctx, entry.text, s.sources[frame.sourceIndex].snapshot.IncludeBase, depth+1, entryIndex)
	if err != nil {
		s.attachFailureSource(err, entry.sourceIndex, entry.start, entry.end)
	}
	return child, err
}

// openFrame revalidates every loader result, including an already seen key.
// Equal snapshots reuse accepted provenance and decoded lexemes, never a loader callback.
func (s *responseExpansionState) openFrame(ctx context.Context, path, base string, depth, parentInclude int) (responseExpansionFrame, error) {
	if err := checkResponseCancellation(ctx, path); err != nil {
		return responseExpansionFrame{}, err
	}
	limits := s.session.limits
	if limits.Depth > 0 && depth > limits.Depth {
		return responseExpansionFrame{}, responseLimitError(path, "depth")
	}
	key := responseAcquisitionKey{
		occurrence: s.occurrence,
		path:       path,
		base:       base,
	}
	if key.occurrence.parent == nil && !key.occurrence.root.valid() {
		panic("missing acquisition occurrence")
	}
	acquisition := s.ledger.acquire(ctx, s.load, key, limits)
	snapshot, err := acquisition.snapshot, acquisition.err
	mark := func(err error) error {
		return responseEventFailure(err, acquisition, -1)
	}
	if err != nil {
		if canceled, ok := err.(*responseFileError); ok { //nolint:errorlint // Exact acquisition-owned cancellation.
			failure := *canceled
			return responseExpansionFrame{}, mark(&failure)
		}
		if exactErrorIdentity(err, errResponseFileSourceBytesExceeded) {
			limit := "source-bytes"
			if limits.TotalSourceBytes > 0 &&
				(limits.SourceBytes == 0 || limits.TotalSourceBytes < limits.SourceBytes) {
				limit = "total-source-bytes"
			}
			limitFailure := responseLimitError(path, limit)
			return responseExpansionFrame{}, mark(limitFailure)
		}
		failure := &responseFileError{
			Kind: responseFileErrorLoad,
			Path: path,
			Err:  err,
		}
		return responseExpansionFrame{}, mark(failure)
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
		return responseExpansionFrame{}, mark(failure)
	}
	if limits.SourceBytes > 0 && len(snapshot.Content) > limits.SourceBytes {
		sourceBytesFailure := responseLimitError(path, "source-bytes")
		return responseExpansionFrame{}, mark(sourceBytesFailure)
	}
	if _, cycle := s.active[snapshot.Key]; cycle {
		failure := &responseFileError{
			Kind: responseFileErrorCycle,
			Path: path,
			Key:  snapshot.Key,
		}
		return responseExpansionFrame{}, mark(failure)
	}

	data, err := s.ledger.acceptSource(snapshot, limits, path)
	if err != nil {
		return responseExpansionFrame{}, mark(err)
	}
	sourceIndex, err := s.addSource(path, data)
	if err != nil {
		return responseExpansionFrame{}, mark(err)
	}
	if data.failure != nil {
		failure := *data.failure
		failure.Path = path
		failure.Key = snapshot.Key
		s.attachFailureSource(&failure, sourceIndex, 0, len(snapshot.Content))
		return responseExpansionFrame{}, mark(&failure)
	}
	s.active[snapshot.Key] = struct{}{}
	frame := responseExpansionFrame{
		acquisition:   acquisition,
		path:          path,
		key:           snapshot.Key,
		sourceIndex:   sourceIndex,
		parentInclude: parentInclude,
		lexemes:       data.lexemes,
	}
	return frame, nil
}

// addSource establishes the branch-local source index. The ledger has
// already established snapshot equality; no branch repeats that decision.
func (s *responseExpansionState) addSource(path string, source *responseSource) (int, error) {
	key := source.snapshot.Key
	if index, ok := s.sourceByKey[key]; ok {
		return index, nil
	}
	if len(s.sources) == math.MaxInt {
		return 0, responseUnrepresentable(path)
	}
	index := len(s.sources)
	s.sources = append(s.sources, responseExpansionSource{
		responseSource: source,
		identity:       s.session.provenance[key],
	})
	s.sourceByKey[key] = index
	return index, nil
}

func responseUnrepresentable(path string) error {
	failure := &responseFileError{
		Kind: responseFileErrorInvalid,
		Path: path,
		Err:  errResponseFileUnrepresentable,
	}
	return failure
}

func (s *responseExpansionState) attachFailureSource(err error, sourceIndex, start, end int) {
	responseErr, ok := err.(*responseFileError) //nolint:errorlint // Exact source error.
	if !ok {
		return
	}
	if responseErr.source != nil {
		return
	}
	if sourceIndex < 0 || sourceIndex >= len(s.sources) {
		return
	}
	source := s.sources[sourceIndex]
	if start < 0 || end < start || end > len(source.snapshot.Content) {
		return
	}
	responseErr.source = &responseFileFailureSource{
		identity:  source.identity,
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

func responseLimitError(path, limit string) error {
	result := &responseFileError{
		Kind:  responseFileErrorLimit,
		Path:  path,
		Limit: limit,
	}

	return result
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
	encoded := hex.EncodeToString(digest[:])
	return "sha256:" + encoded
}

func (e responseExpansion) Valid() bool {
	return len(e.sources) > 0
}

// TokenTexts returns the detached flattened token text produced by a staged
// expansion. It exposes no source/origin identity and does not commit the
// expansion session; Completion uses it only for speculative grammar branches.
func (e responseExpansion) TokenTexts() []string {
	if !e.Valid() {
		return nil
	}
	result := make([]string, 0, len(e.entries))
	for _, entry := range e.entries {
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
		if source.responseSource == nil || source.snapshot.Key == "" || source.revision == "" {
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

type responseArgumentExpansionError struct {
	argument  int
	prefix    grammarPrefixResult
	hasPrefix bool
	err       error
}

func (e *responseArgumentExpansionError) Error() string {
	if e == nil || e.err == nil {
		return "response argument expansion failed"
	}
	return e.err.Error()
}

func (e *responseArgumentExpansionError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.err
}

func responseExpansionFailureArgument(err error) (int, bool) {
	expansionErr, ok := err.(*responseArgumentExpansionError) //nolint:errorlint // Exact expansion-owned error.
	if !ok {
		return 0, false
	}
	return expansionErr.argument, true
}

func responseExpansionFailurePrefix(err error) (grammarPrefixResult, bool) {
	expansionErr, ok := err.(*responseArgumentExpansionError) //nolint:errorlint // Exact expansion-owned error.
	if !ok || !expansionErr.hasPrefix {
		return grammarPrefixResult{}, false
	}
	return expansionErr.prefix, true
}

// recognizeResponseInput asks the canonical scanner about response semantics
// only for input whose interpretation would change. Ordinary tokens advance
// the selector grammar without a preliminary dialect-settlement effect.
func (s *grammarScanner) recognizeResponseInput(text string, decoded, escaped bool) (string, string, bool) {
	var path, literal string
	var include bool
	if decoded {
		path, literal, include = recognizeResponseToken(text, escaped)
	} else {
		path, literal, include = recognizeResponseArgument(text)
	}
	if (include || literal != text) && s.responseRecognitionEnabled(text) {
		return path, literal, include
	}
	return "", text, false
}
