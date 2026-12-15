package cli

import (
	"encoding/binary"
	"slices"
)

// The allocation scope and original dense ID identify an input record, not
// its current branch, contents, revision, or detached report number.
type provenanceKey struct {
	scope *inputCounters
	id    uint32
}

// sourceRef is an operation-local capability reference to one accepted input source.
type sourceRef struct {
	operation *invocation
	id        InputSourceID
}

// originRef is an operation-local capability reference to one accepted input origin.
type originRef struct {
	operation  *invocation
	id         InputOriginID
	occurrence inputOccurrenceIdentity
}

// spanRef keeps mutable-operation origin validation separate from the detached
// semantic ID stored after acceptance.
type spanRef struct {
	Source sourceRef
	Entry  int
	Start  int
	End    int
}

type clusterOriginKey struct {
	parent InputOriginID
	span   semanticInputSpan
}

type invocationProvenance struct {
	clusterOrigins       map[clusterOriginKey]originRef
	sources              []inputSourceRecord
	origins              []inputOriginRecord
	argumentSource       sourceRef
	environmentSource    sourceRef
	argumentBindings     []scannerInputBinding
	environmentOrigins   []originRef
	responseIncludes     []responseIncludeObservation
	shortcutInputEntries map[InputSourceID][]string
}

func (op *invocation) initializeInputSources() {
	argumentRevision := exactInputEntriesRevision(op.analysis.args)
	op.analysis.provenance.argumentSource = op.addSource(InputKindArguments, argumentRevision, false)
	op.analysis.provenance.argumentBindings = make([]scannerInputBinding, len(op.analysis.args))
	for index, argument := range op.analysis.args {
		span := spanRef{
			Source: op.analysis.provenance.argumentSource,
			Entry:  index,
			Start:  0,
			End:    len(argument),
		}
		origin := op.addOrigin(span, nil, false)
		op.analysis.provenance.argumentBindings[index] = admittedScannerBinding(origin)
	}

	environmentEntries := make([]string, len(op.input.environment))
	for index, entry := range op.input.environment {
		environmentEntries[index] = entry.Name + "=" + entry.Value
	}
	environmentRevision := exactInputEntriesRevision(environmentEntries)
	op.analysis.provenance.environmentSource = op.addSource(InputKindEnvironment, environmentRevision, false)
	op.analysis.provenance.environmentOrigins = make([]originRef, len(op.input.environment))
	for index, entry := range op.input.environment {
		// The prepared Env shape has structured Name/Value fields rather than
		// caller-owned raw NAME=VALUE storage. The full prepared element extent
		// is represented deterministically as len(name)+1+len(value).
		span := spanRef{
			Source: op.analysis.provenance.environmentSource,
			Entry:  index,
			Start:  0,
			End:    len(entry.Name) + 1 + len(entry.Value),
		}
		op.analysis.provenance.environmentOrigins[index] = op.addOrigin(span, nil, false)
	}
}

func (b *branch) addSource(operation *invocation, kind InputKind, revision string, sensitive bool) sourceRef {
	if b == nil || operation == nil {
		panic("invocation: invalid input source owner")
	}
	id := b.ids.allocateSource()
	record := acceptInputSourceRecord(b.ids.inputs, id, kind, revision, sensitive)
	b.provenance.sources = append(b.provenance.sources, record)
	ref := sourceRef{
		operation: operation,
		id:        id,
	}
	return ref
}

func (op *invocation) addSource(kind InputKind, revision string, sensitive bool) sourceRef {
	if op == nil {
		panic("invocation: nil operation")
	}
	return op.analysis.addSource(op, kind, revision, sensitive)
}

func (b *branch) addShortcutSource(operation *invocation, entry CommandEntryID, tokens []string, sensitive bool) sourceRef {
	if b == nil || operation == nil {
		panic("invocation: invalid shortcut source owner")
	}
	id := b.ids.allocateSource()
	record := acceptShortcutInputSourceRecord(b.ids.inputs, id, entry, sensitive)
	b.provenance.sources = append(b.provenance.sources, record)
	if b.provenance.shortcutInputEntries == nil {
		b.provenance.shortcutInputEntries = make(map[InputSourceID][]string)
	}
	b.provenance.shortcutInputEntries[id] = append([]string(nil), tokens...)
	ref := sourceRef{
		operation: operation,
		id:        id,
	}
	return ref
}

func (b *branch) addResponseSource(source responseExpansionSource) provenanceKey {
	if b == nil || source.identity != (provenanceKey{}) {
		panic("invocation: invalid response source owner")
	}
	id := b.ids.allocateSource()
	if !id.present() {
		panic("semantic: invalid response input source record")
	}
	if source.snapshot.Key == "" {
		panic("semantic: invalid response input source record")
	}
	if source.revision == "" {
		panic("semantic: invalid response input source record")
	}
	payload := responseInputSource{
		revision:    source.revision,
		key:         source.snapshot.Key,
		location:    source.snapshot.Location,
		includeBase: source.snapshot.IncludeBase,
		flatText:    string(source.snapshot.Content),
	}
	record := inputSourceRecord{
		id:        id,
		scope:     b.ids.inputs,
		payload:   payload,
		sensitive: source.snapshot.Sensitive,
	}
	b.provenance.sources = append(b.provenance.sources, record)
	key := provenanceKey{
		scope: record.scope,
		id:    id.value,
	}
	return key
}

func (b *branch) addOrigin(operation *invocation, span spanRef, parents []originRef, sensitive bool) originRef {
	return b.addOriginForOccurrence(operation, span, parents, sensitive, inputOccurrenceIdentity{})
}

func (b *branch) addOriginForOccurrence(operation *invocation, span spanRef, parents []originRef, sensitive bool, occurrence inputOccurrenceIdentity) originRef {
	if b == nil {
		panic("invocation: foreign or unknown input source")
	}
	if operation == nil {
		panic("invocation: foreign or unknown input source")
	}
	if span.Source.operation != operation {
		panic("invocation: foreign or unknown input source")
	}
	if !span.Source.id.present() {
		panic("invocation: foreign or unknown input source")
	}
	semanticParents := make([]InputOriginID, len(parents))
	for index, parent := range parents {
		if parent.operation != operation {
			panic("invocation: foreign or unknown input origin parent")
		}
		if !parent.id.present() {
			panic("invocation: foreign or unknown input origin parent")
		}
		if !b.hasOrigin(parent.id) {
			panic("invocation: foreign or unknown input origin parent")
		}
		semanticParents[index] = parent.id
	}
	id := b.ids.allocateOrigin()
	semanticSpan := semanticInputSpan{
		Source: span.Source.id,
		Entry:  span.Entry,
		Start:  span.Start,
		End:    span.End,
	}
	if !occurrence.valid() {
		occurrence = operation.allocateInputOccurrence()
	}
	record := acceptInputOriginRecord(b.ids.inputs, id, semanticSpan, semanticParents, sensitive)
	record.occurrence = occurrence
	b.provenance.origins = append(b.provenance.origins, record)
	ref := originRef{
		operation:  operation,
		id:         id,
		occurrence: occurrence,
	}
	return ref
}

func (op *invocation) addOrigin(span spanRef, parents []originRef, sensitive bool) originRef {
	if op == nil {
		panic("invocation: nil operation")
	}
	return op.analysis.addOrigin(op, span, parents, sensitive)
}

func (b *branch) sourceRecord(id InputSourceID) (inputSourceRecord, bool) {
	if b == nil || !id.present() {
		return inputSourceRecord{}, false
	}
	position := int(id.value) - 1
	if position < 0 || position >= len(b.provenance.sources) {
		return inputSourceRecord{}, false
	}
	record := b.provenance.sources[position]
	return record, record.id == id
}

func (b *branch) originRecord(id InputOriginID) (inputOriginRecord, bool) {
	if b == nil || !id.present() {
		return inputOriginRecord{}, false
	}
	position := int(id.value) - 1
	if position < 0 || position >= len(b.provenance.origins) {
		return inputOriginRecord{}, false
	}
	record := b.provenance.origins[position]
	if record.id != id {
		return inputOriginRecord{}, false
	}
	return record, true
}

func (op *invocation) originRecord(id InputOriginID) (inputOriginRecord, bool) {
	if op == nil {
		return inputOriginRecord{}, false
	}
	return op.analysis.originRecord(id)
}

func (b *branch) hasOrigin(id InputOriginID) bool {
	_, ok := b.originRecord(id)
	return ok
}

func (b *branch) originSensitive(id InputOriginID) bool {
	record, ok := b.originRecord(id)
	return ok && record.sensitive
}

func (op *invocation) originSensitive(id InputOriginID) bool {
	if op == nil {
		return false
	}
	return op.analysis.originSensitive(id)
}

func (b *branch) originsSensitive(ids []InputOriginID) bool {
	return slices.ContainsFunc(ids, b.originSensitive)
}

func (b *branch) commonOriginSource(ids []InputOriginID) InputSourceID {
	var source InputSourceID
	for _, id := range ids {
		record, ok := b.originRecord(id)
		if !ok {
			return InputSourceID{}
		}
		if !source.present() {
			source = record.span.Source
			continue
		}
		if source != record.span.Source {
			return InputSourceID{}
		}
	}
	return source
}

func (b *branch) sourcesSnapshot() []inputSourceRecord {
	if b == nil {
		return nil
	}
	return append([]inputSourceRecord(nil), b.provenance.sources...)
}

func (op *invocation) Sources() []inputSourceRecord {
	if op == nil {
		return nil
	}
	return op.analysis.sourcesSnapshot()
}

func (b *branch) originsSnapshot() []inputOriginRecord {
	if b == nil {
		return nil
	}
	return append([]inputOriginRecord(nil), b.provenance.origins...)
}

func (op *invocation) Origins() []inputOriginRecord {
	if op == nil {
		return nil
	}
	return op.analysis.originsSnapshot()
}

func (op *invocation) ArgumentSource() sourceRef {
	return op.analysis.provenance.argumentSource
}

func (op *invocation) EnvironmentSource() sourceRef {
	return op.analysis.provenance.environmentSource
}

func (b *branch) argumentOrigin(index int) (originRef, bool) {
	if b == nil || index < 0 || index >= len(b.provenance.argumentBindings) {
		return originRef{}, false
	}
	return b.provenance.argumentBindings[index].origin, true
}

func (op *invocation) ArgumentOrigin(index int) (originRef, bool) {
	if op == nil {
		return originRef{}, false
	}
	return op.analysis.argumentOrigin(index)
}

func (b *branch) environmentOrigin(index int) (originRef, bool) {
	if b == nil || index < 0 || index >= len(b.provenance.environmentOrigins) {
		return originRef{}, false
	}
	return b.provenance.environmentOrigins[index], true
}

func (op *invocation) Origin(id InputOriginID) (originRef, bool) {
	record, ok := op.originRecord(id)
	if !ok {
		return originRef{}, false
	}
	ref := originRef{
		operation:  op,
		id:         id,
		occurrence: record.occurrence,
	}
	return ref, true
}

// InputSourceKind classifies one operation-local input container. This is
// private semantic vocabulary; public projection is owned downstream.

// inputSourceRecord carries exactly the kind-specific provenance of one
// immutable source. Normal, shortcut and response sources have different
// lifetimes and identities; their inactive payloads cannot coexist.
type inputSourcePayload interface{ inputSourcePayload() }

type ordinaryInputSource struct {
	kind     InputKind
	revision string
}
type (
	shortcutInputSource struct{ entry CommandEntryID }
	responseInputSource struct {
		revision    string
		key         string
		location    string
		includeBase string
		flatText    string
	}
)

func (ordinaryInputSource) inputSourcePayload() {}
func (shortcutInputSource) inputSourcePayload() {}
func (responseInputSource) inputSourcePayload() {}

type inputSourceRecord struct {
	scope     *inputCounters
	id        InputSourceID
	payload   inputSourcePayload
	sensitive bool
}

func acceptInputSourceRecord(scope *inputCounters, id InputSourceID, kind InputKind, revision string, sensitive bool) inputSourceRecord {
	if scope == nil {
		panic("semantic: invalid input source record")
	}
	if !id.present() {
		panic("semantic: invalid input source record")
	}
	if kind == InputKindUnknown || kind == InputKindShortcut || kind == InputKindResponseFile {
		panic("semantic: invalid input source record")
	}
	payload := ordinaryInputSource{
		kind:     kind,
		revision: revision,
	}
	record := inputSourceRecord{
		scope:     scope,
		id:        id,
		payload:   payload,
		sensitive: sensitive,
	}
	return record
}

func acceptShortcutInputSourceRecord(scope *inputCounters, id InputSourceID, shortcut CommandEntryID, sensitive bool) inputSourceRecord {
	if scope == nil {
		panic("semantic: invalid shortcut input source record")
	}
	if !id.present() {
		panic("semantic: invalid shortcut input source record")
	}
	if !shortcut.present() {
		panic("semantic: invalid shortcut input source record")
	}
	payload := shortcutInputSource{
		entry: shortcut,
	}
	record := inputSourceRecord{
		scope:     scope,
		id:        id,
		payload:   payload,
		sensitive: sensitive,
	}
	return record
}

func (r inputSourceRecord) Kind() InputKind {
	switch payload := r.payload.(type) {
	case ordinaryInputSource:
		return payload.kind
	case shortcutInputSource:
		return InputKindShortcut
	case responseInputSource:
		return InputKindResponseFile
	default:
		return InputKindUnknown
	}
}

func (r inputSourceRecord) Revision() string {
	switch payload := r.payload.(type) {
	case ordinaryInputSource:
		return payload.revision
	case responseInputSource:
		return payload.revision
	default:
		return ""
	}
}

func (r inputSourceRecord) Key() string {
	payload, _ := r.payload.(responseInputSource)
	return payload.key
}

func (r inputSourceRecord) Location() string {
	payload, _ := r.payload.(responseInputSource)
	return payload.location
}

func (r inputSourceRecord) IncludeBase() string {
	payload, _ := r.payload.(responseInputSource)
	return payload.includeBase
}

func (r inputSourceRecord) FlatText() (string, bool) {
	payload, ok := r.payload.(responseInputSource)
	return payload.flatText, ok
}

func (r inputSourceRecord) CommandShortcut() CommandEntryID {
	payload, _ := r.payload.(shortcutInputSource)
	return payload.entry
}

func exactInputEntriesRevision(entries []string) string {
	var encoded []byte
	var size [8]byte
	for _, entry := range entries {
		binary.BigEndian.PutUint64(size[:], uint64(len(entry)))
		encoded = append(encoded, size[:]...)
		encoded = append(encoded, entry...)
	}
	return exactContentRevision(encoded)
}

// semanticInputSpan identifies one half-open byte range in one operation-local input
// source. Entry -1 denotes a flat textual source; nonnegative entries identify
// one element in an element-oriented source.
type semanticInputSpan struct {
	Source InputSourceID
	Entry  int
	Start  int
	End    int
}

func (s semanticInputSpan) Valid() bool {
	return s.Source.present() && s.Entry >= -1 && s.Start >= 0 && s.End >= s.Start
}

// inputOriginRecord is one immutable provenance fragment. Parent order is
// semantic generator order and is snapshotted on construction.
type inputOriginRecord struct {
	occurrence inputOccurrenceIdentity
	scope      *inputCounters
	decoded    *decodedInputOrigin
	id         InputOriginID
	span       semanticInputSpan
	parents    []InputOriginID
	sensitive  bool
}

func acceptInputOriginRecord(scope *inputCounters, id InputOriginID, span semanticInputSpan, parents []InputOriginID, sensitive bool) inputOriginRecord {
	if scope == nil {
		panic("semantic: invalid input origin record")
	}
	if !id.present() {
		panic("semantic: invalid input origin record")
	}
	if !span.Valid() {
		panic("semantic: invalid input origin record")
	}
	seen := make(map[InputOriginID]struct{}, len(parents))
	for _, parent := range parents {
		if !parent.present() || parent == id {
			panic("semantic: invalid input origin parent")
		}
		if _, exists := seen[parent]; exists {
			panic("semantic: duplicate input origin parent")
		}
		seen[parent] = struct{}{}
	}
	record := inputOriginRecord{
		scope:     scope,
		id:        id,
		span:      span,
		parents:   append([]InputOriginID(nil), parents...),
		sensitive: sensitive,
	}

	return record
}
