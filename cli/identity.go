package cli

type applicationIdentity struct {
	_ byte
}

type operationIdentity struct {
	_ byte
}

type identityScope struct {
	application *applicationIdentity
	operation   *operationIdentity
}

func (s identityScope) valid() bool {
	return s.application != nil
}

func (s identityScope) includes(other identityScope) bool {
	if !s.valid() || !other.valid() || other.application != s.application {
		return false
	}
	if other.operation == nil {
		return true
	}
	return s.operation == other.operation
}
