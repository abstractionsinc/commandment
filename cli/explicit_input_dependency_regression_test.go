package cli

import "testing"

// Independent callback State authorization cannot be inferred from Get.
// Equal numeric IDs across applications or invocations are not identities.
func TestDependenciesStateRejectsForeignAndUnboundDestinations(t *testing.T) {
	t.Parallel()
	application := &applicationIdentity{}
	operation := &operationIdentity{}
	scope := identityScope{application: application, operation: operation}
	id := ValueID(1)
	state := ValueState{snapshot: &valueStateSnapshot{}}
	view := Dependencies{values: &dependencyValues{
		scope:  scope,
		states: map[ValueID]ValueState{id: state},
	}}
	accepted := Destination[struct{}, string]{handle: &destinationHandle{
		identity: acceptedDestinationIdentity{scope: scope, id: id},
	}}
	if _, ok := view.State(accepted); !ok {
		t.Fatal("exact accepted destination is not authorized")
	}
	if _, ok := view.Get(accepted); ok {
		t.Fatal("State permission leaked resolved-value Get authority")
	}
	foreign := Destination[struct{}, string]{handle: &destinationHandle{
		identity: acceptedDestinationIdentity{
			scope: identityScope{application: &applicationIdentity{}, operation: operation},
			id:    id,
		},
	}}
	if _, ok := view.State(foreign); ok {
		t.Fatal("foreign application with colliding numeric ID was authorized")
	}
	otherOperation := Destination[struct{}, string]{handle: &destinationHandle{
		identity: acceptedDestinationIdentity{
			scope: identityScope{application: application, operation: &operationIdentity{}},
			id:    id,
		},
	}}
	if _, ok := view.State(otherOperation); ok {
		t.Fatal("foreign operation with colliding numeric ID was authorized")
	}
	ref := destinationRef{draft: &draftIdentity{}, index: 1, generation: 1}
	staged := Destination[struct{}, string]{handle: &destinationHandle{
		identity: stagedDestinationIdentity{ref: ref},
	}}
	if _, ok := view.State(staged); ok {
		t.Fatal("unbound staged destination was authorized")
	}
	bound := view.withStateAliases(map[destinationRef]ValueID{ref: id})
	if _, ok := bound.State(staged); !ok {
		t.Fatal("exactly bound staged destination is not authorized")
	}
	unknown := destinationRef{draft: &draftIdentity{}, index: 1, generation: 1}
	unrelated := Destination[struct{}, string]{handle: &destinationHandle{
		identity: stagedDestinationIdentity{ref: unknown},
	}}
	if _, ok := bound.State(unrelated); ok {
		t.Fatal("unrelated staged alias was authorized by numeric ID")
	}
	if _, ok := bound.Get(staged); ok {
		t.Fatal("staged alias acquired Get capability")
	}
}
