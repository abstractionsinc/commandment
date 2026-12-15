package cli

import (
	"maps"
	"slices"
)

type valueProducerKey struct {
	destination ValueID
	index       int
}

type completionCallbacks struct {
	flags     map[FlagID]completionCallback
	arguments map[ArgumentTermID]completionCallback
}

type declarationCallbacks struct {
	valueProducers   map[valueProducerKey]valueProducer
	completions      completionCallbacks
	valueDomains     []dynamicDomainEvaluator
	commandProviders map[CommandProviderID]commandProviderFunc
}

func cloneDeclarationCallbacks(callbacks declarationCallbacks) declarationCallbacks {
	valueProducers := maps.Clone(callbacks.valueProducers)
	flagCallbacks := maps.Clone(callbacks.completions.flags)
	argumentCallbacks := maps.Clone(callbacks.completions.arguments)
	valueDomains := slices.Clone(callbacks.valueDomains)
	commandProviders := maps.Clone(callbacks.commandProviders)
	result := declarationCallbacks{
		valueProducers: valueProducers,
		completions: completionCallbacks{
			flags:     flagCallbacks,
			arguments: argumentCallbacks,
		},
		valueDomains:     valueDomains,
		commandProviders: commandProviders,
	}

	return result
}

func (c *declarationCallbacks) valueProducer(destination ValueID, index int) (valueProducer, bool) {
	if !destination.present() || index < 0 {
		return nil, false
	}
	producer, ok := c.valueProducers[valueProducerKey{
		destination: destination,
		index:       index,
	}]
	return producer, ok && producer != nil
}

func (c *declarationCallbacks) flagCompletion(id FlagID) (completionCallback, bool) {
	callback, ok := c.completions.flags[id]
	return callback, ok && callback.present()
}

func (c *declarationCallbacks) argumentCompletion(id ArgumentTermID) (completionCallback, bool) {
	callback, ok := c.completions.arguments[id]
	return callback, ok && callback.present()
}

func (c *declarationCallbacks) valueDomain(index int) (dynamicDomainEvaluator, bool) {
	if index < 0 || index >= len(c.valueDomains) {
		return nil, false
	}
	provider := c.valueDomains[index]
	return provider, provider != nil
}

func (c *declarationCallbacks) commandProvider(id CommandProviderID) (commandProviderFunc, bool) {
	provider, ok := c.commandProviders[id]
	return provider, ok && provider != nil
}

func (c *declarationCallbacks) merge(contribution declarationCallbacks) {
	if c == nil {
		panic("cli: nil operation callback custody")
	}
	if len(contribution.valueProducers) != 0 {
		if c.valueProducers == nil {
			c.valueProducers = make(map[valueProducerKey]valueProducer, len(contribution.valueProducers))
		}
		for key, callback := range contribution.valueProducers {
			if _, exists := c.valueProducers[key]; exists {
				panic("cli: duplicate value producer callback custody")
			}
			c.valueProducers[key] = callback
		}
	}
	if len(contribution.completions.flags) != 0 {
		if c.completions.flags == nil {
			c.completions.flags = make(map[FlagID]completionCallback, len(contribution.completions.flags))
		}
		for id, callback := range contribution.completions.flags {
			if _, exists := c.completions.flags[id]; exists {
				panic("cli: duplicate flag completion callback custody")
			}
			c.completions.flags[id] = callback
		}
	}
	if len(contribution.completions.arguments) != 0 {
		if c.completions.arguments == nil {
			c.completions.arguments = make(map[ArgumentTermID]completionCallback, len(contribution.completions.arguments))
		}
		for id, callback := range contribution.completions.arguments {
			if _, exists := c.completions.arguments[id]; exists {
				panic("cli: duplicate argument completion callback custody")
			}
			c.completions.arguments[id] = callback
		}
	}
	c.valueDomains = append(c.valueDomains, contribution.valueDomains...)
	if len(contribution.commandProviders) != 0 {
		if c.commandProviders == nil {
			c.commandProviders = make(map[CommandProviderID]commandProviderFunc, len(contribution.commandProviders))
		}
		for id, callback := range contribution.commandProviders {
			if _, exists := c.commandProviders[id]; exists {
				panic("cli: duplicate command provider callback custody")
			}
			c.commandProviders[id] = callback
		}
	}
}

func staticCallbacksValid(acceptance *declarationCandidate) bool {
	if acceptance == nil || acceptance.callbacks == nil {
		return false
	}
	callbacks := acceptance.callbacks

	var producerCount int
	for _, destination := range acceptance.input.Destinations {
		for index, producer := range destination.producers {
			if producer.kind == declaredProducerKindDefault {
				continue
			}
			producerCount++
			callback, ok := callbacks.valueProducer(destination.meta.id, index)
			if !ok || callback == nil {
				return false
			}
		}
	}
	if len(callbacks.valueProducers) != producerCount {
		return false
	}

	var flagCompletionCount int
	for _, flag := range acceptance.input.Flags {
		completion, ok := flag.Completion()
		if !ok || completion.kind == completionDeclarationKindNative {
			continue
		}
		flagCompletionCount++
		callback, ok := callbacks.flagCompletion(flag.meta.id)
		if !ok {
			return false
		}
		if !callback.validFor(completion.kind) {
			return false
		}
	}
	if len(callbacks.completions.flags) != flagCompletionCount {
		return false
	}

	var argumentCompletionCount int
	for _, term := range acceptance.input.ArgumentTerms {
		completion, ok := term.Completion()
		if !ok || completion.kind == completionDeclarationKindNative {
			continue
		}
		argumentCompletionCount++
		callback, ok := callbacks.argumentCompletion(term.meta.id)
		if !ok {
			return false
		}
		if !callback.validFor(completion.kind) {
			return false
		}
	}
	if len(callbacks.completions.arguments) != argumentCompletionCount {
		return false
	}

	if len(callbacks.valueDomains) != len(acceptance.input.ValueDomains) {
		return false
	}
	for index, domain := range acceptance.input.ValueDomains {
		_, dynamic := domain.DynamicDefinition()
		callback, present := callbacks.valueDomain(index)
		if dynamic != present {
			return false
		}
		if dynamic && callback == nil {
			return false
		}
	}

	if len(callbacks.commandProviders) != len(acceptance.input.Providers) {
		return false
	}
	for _, provider := range acceptance.input.Providers {
		callback, ok := callbacks.commandProvider(provider.meta.id)
		if !ok || callback == nil {
			return false
		}
	}

	return true
}
