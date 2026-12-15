package cli

// SourceOption annotates the semantic provenance of a value producer without changing producer
// precedence or destination identity.
type SourceOption interface{ sourceOption() }

func (sourceAnnotation) sourceOption() {}

type sourceSensitiveOption struct{}

func (sourceSensitiveOption) sourceOption() {}

// sourceConstructors is the stateless namespace behind Source.
type sourceConstructors struct{}

// Source provides source-annotation options for value, fact, completion, and related producers.
var Source sourceConstructors

// Key attaches a stable source key annotation to the producer.
func (sourceConstructors) Key(key string) SourceOption {
	option := sourceAnnotation{
		kind:  sourceAnnotationKindKey,
		value: key,
	}
	return option
}

// Location attaches source-location text to the producer.
func (sourceConstructors) Location(location string) SourceOption {
	option := sourceAnnotation{
		kind:  sourceAnnotationKindLocation,
		value: location,
	}
	return option
}

// Text attaches descriptive source text to the producer.
func (sourceConstructors) Text(text string) SourceOption {
	option := sourceAnnotation{
		kind:  sourceAnnotationKindText,
		value: text,
	}
	return option
}

// Sensitive marks produced semantic values and provenance as sensitive so public projections
// preserve sensitivity while redacting representable protected value text where required.
func (sourceConstructors) Sensitive() sourceSensitiveOption { return sourceSensitiveOption{} }

func sourceOptionsSensitive(sourceOptions []SourceOption) bool {
	for _, option := range sourceOptions {
		if _, ok := option.(sourceSensitiveOption); ok {
			return true
		}
	}
	return false
}

func producerSensitivity(sourceOptions []SourceOption) (bool, bool) {
	var sensitive bool
	for _, option := range sourceOptions {
		switch option := option.(type) {
		case sourceAnnotation:
			if !option.kind.valid() {
				return false, false
			}
		case sourceSensitiveOption:
			sensitive = true
		default:
			return false, false
		}
	}
	return sensitive, true
}

func producerSource(sourceOptions []SourceOption) (semanticProducerSource, bool) {
	var annotations []sourceAnnotation
	var sensitive bool
	for _, option := range sourceOptions {
		switch option := option.(type) {
		case sourceAnnotation:
			if !option.kind.valid() {
				return semanticProducerSource{}, false
			}
			annotations = append(annotations, option)
		case sourceSensitiveOption:
			sensitive = true
		default:
			return semanticProducerSource{}, false
		}
	}
	source := semanticProducerSource{
		annotations: annotations,
		sensitive:   sensitive,
	}
	return source, true
}
