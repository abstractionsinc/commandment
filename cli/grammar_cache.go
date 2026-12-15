package cli

import "sync"

type grammarMemo struct {
	mu                       sync.RWMutex
	commandLexicalNamespaces map[lexicalNamespaceKey]*commandLexicalNamespace
	flagLexicalNamespaces    map[lexicalNamespaceKey]*flagLexicalNamespace
	flagFrontiers            map[flagFrontierCacheKey]*flagFrontierSnapshot
}

func (m *grammarMemo) commandNamespace(key lexicalNamespaceKey, build func() *commandLexicalNamespace) *commandLexicalNamespace {
	if m == nil {
		panic("cli: nil analysis grammar cache")
	}
	m.mu.RLock()
	cached := m.commandLexicalNamespaces[key]
	m.mu.RUnlock()
	if cached != nil {
		return cached
	}
	built := build()
	m.mu.Lock()
	if m.commandLexicalNamespaces == nil {
		m.commandLexicalNamespaces = make(map[lexicalNamespaceKey]*commandLexicalNamespace)
	}
	if cached = m.commandLexicalNamespaces[key]; cached == nil {
		m.commandLexicalNamespaces[key] = built
		cached = built
	}
	m.mu.Unlock()
	return cached
}

func (m *grammarMemo) flagNamespace(key lexicalNamespaceKey, build func() *flagLexicalNamespace) *flagLexicalNamespace {
	if m == nil {
		panic("cli: nil analysis grammar cache")
	}
	m.mu.RLock()
	cached := m.flagLexicalNamespaces[key]
	m.mu.RUnlock()
	if cached != nil {
		return cached
	}
	built := build()
	m.mu.Lock()
	if m.flagLexicalNamespaces == nil {
		m.flagLexicalNamespaces = make(map[lexicalNamespaceKey]*flagLexicalNamespace)
	}
	if cached = m.flagLexicalNamespaces[key]; cached == nil {
		m.flagLexicalNamespaces[key] = built
		cached = built
	}
	m.mu.Unlock()
	return cached
}

func (m *grammarMemo) flagFrontier(key flagFrontierCacheKey, build func() *flagFrontierSnapshot) *flagFrontierSnapshot {
	m.mu.RLock()
	cached := m.flagFrontiers[key]
	m.mu.RUnlock()
	if cached != nil {
		return cached
	}
	built := build()
	m.mu.Lock()
	if m.flagFrontiers == nil {
		m.flagFrontiers = make(map[flagFrontierCacheKey]*flagFrontierSnapshot)
	}
	if cached = m.flagFrontiers[key]; cached == nil {
		m.flagFrontiers[key] = built
		cached = built
	}
	m.mu.Unlock()
	return cached
}
