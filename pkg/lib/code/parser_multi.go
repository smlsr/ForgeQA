package code

import "fmt"

// multi routes a file to the parser that owns its language.
type multi struct {
	byLang map[Language]Parser
	names  string
}

func newMulti(goP, other Parser) Parser {
	m := &multi{byLang: map[Language]Parser{Go: goP}}
	for _, l := range []Language{TypeScript, JavaScript, Python, Java} {
		m.byLang[l] = other
	}
	m.names = goP.Name() + "+" + other.Name()
	return m
}

func (m *multi) Name() string { return m.names }

func (m *multi) Version() string {
	return m.byLang[Go].Version() + "+" + m.byLang[Java].Version()
}

func (m *multi) Parse(lang Language, path string, src []byte) (FileIndex, error) {
	p, ok := m.byLang[lang]
	if !ok {
		return FileIndex{}, fmt.Errorf("code: no parser for %s", lang)
	}
	return p.Parse(lang, path, src)
}
