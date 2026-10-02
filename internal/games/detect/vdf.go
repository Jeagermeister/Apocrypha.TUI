// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package detect discovers installed games from local store data — no network,
// no SteamKit equivalent (D10: local-first).
//
// Steam discovery mirrors the C# chain SteamLocator → GameFinder:
// find the Steam root (GameFinder SteamLocationFinder.GetDefaultSteamInstallationPaths
// order), parse config/libraryfolders.vdf for library roots, enumerate
// steamapps/appmanifest_*.acf non-recursively, skip installs Steam does not
// consider FullyInstalled (spec: SteamLocator.cs:52-59 — "managing such a ghost
// folder deploys mods into nothing and the game can't launch"), and capture the
// global <steam root>/depotcache for the Phase-5.5 local version recognizer
// (spec: SteamLocator.cs:72-74).
//
// The VDF parser is hand-rolled (backlog 1.1) because the C# side's
// ValveKeyValue dependency is known-broken for uint/ulong/string values
// (AppManifestParser.cs in-file NOTE, GameFinder upstream) — golden-file tests
// against harvested fixtures in testdata/steam/ are the safety net
// (spec: Analysis 07 — parser golden discipline).
package detect

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// Node is one KeyValues node: a leaf (Key + Value) or an object
// (Key + Children in file order; possibly empty — Steam writes `{}` blocks,
// e.g. empty UserConfig). The parse root is always an object node whose Key
// is the file's root object name ("libraryfolders", "AppState", …).
type Node struct {
	Key      string
	Value    string
	Object   bool
	Children []*Node
}

// IsObject reports whether the node is an object block rather than a leaf value.
func (n *Node) IsObject() bool { return n != nil && n.Object }

// Get returns the first child with the given key (case-sensitive — Steam's
// own keys are consistently cased; UserConfig-style case-insensitive lookups
// are the caller's job, spec: AppManifestParser UserConfig remark).
func (n *Node) Get(key string) *Node {
	if n == nil {
		return nil
	}
	for _, c := range n.Children {
		if c.Key == key {
			return c
		}
	}
	return nil
}

// Str returns a child's leaf value, or def when missing/empty.
func (n *Node) Str(key, def string) string {
	if c := n.Get(key); c != nil && c.Value != "" {
		return c.Value
	}
	return def
}

// Uint returns a child's leaf value parsed as uint64, or 0 when missing or
// not a number (Steam writes all numerics as quoted decimal strings).
func (n *Node) Uint(key string) uint64 {
	c := n.Get(key)
	if c == nil {
		return 0
	}
	v, err := strconv.ParseUint(c.Value, 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// ParseError is a syntax error with the offending 1-based line.
type ParseError struct {
	Line int
	Msg  string
}

func (e *ParseError) Error() string {
	return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
}

// ParseFile reads and parses a KeyValues1 text file.
func ParseFile(path string) (*Node, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }() // read-only handle
	return Parse(f)
}

// Parse reads one root pair (name + object) in Valve KeyValues1 text format.
// It accepts quoted and unquoted strings, `//` line comments, and the standard
// C escapes inside quoted strings. Trailing content after the root pair is an
// error (spec: ValveKeyValue KVSerializationFormat.KeyValues1Text behavior as
// used by GameFinder's LibraryFoldersManifestParser/AppManifestParser).
func Parse(r io.Reader) (*Node, error) {
	data, err := io.ReadAll(r)
	if err != nil {
		return nil, err
	}
	p := &parser{data: data}
	root, err := p.parsePair()
	if err != nil {
		return nil, err
	}
	if !root.IsObject() {
		return nil, p.errf("root %q must be an object block", root.Key)
	}
	p.skipSpace()
	if p.pos != len(p.data) {
		return nil, p.errf("unexpected trailing content after root object")
	}
	return root, nil
}

type parser struct {
	data []byte
	pos  int
	line int
}

func (p *parser) errf(format string, args ...any) error {
	return &ParseError{Line: p.line, Msg: fmt.Sprintf(format, args...)}
}

func (p *parser) skipSpace() {
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		switch {
		case c == '\n':
			p.line++
			p.pos++
		case c == ' ' || c == '\t' || c == '\r' || c == '\v' || c == '\f':
			p.pos++
		case c == '/' && p.pos+1 < len(p.data) && p.data[p.pos+1] == '/':
			for p.pos < len(p.data) && p.data[p.pos] != '\n' {
				p.pos++
			}
		default:
			return
		}
	}
}

// parseToken reads one quoted or unquoted string token.
func (p *parser) parseToken() (string, error) {
	p.skipSpace()
	if p.pos >= len(p.data) {
		return "", p.errf("unexpected end of file")
	}
	if p.data[p.pos] == '"' {
		return p.parseQuoted()
	}
	return p.parseUnquoted()
}

func (p *parser) parseQuoted() (string, error) {
	p.pos++ // opening quote
	var sb strings.Builder
	for {
		if p.pos >= len(p.data) {
			return "", p.errf("unterminated quoted string")
		}
		c := p.data[p.pos]
		switch c {
		case '\n':
			// ValveKeyValue tolerates newlines inside quoted strings; track and keep.
			p.line++
			sb.WriteByte(c)
			p.pos++
		case '"':
			p.pos++
			return sb.String(), nil
		case '\\':
			p.pos++
			if p.pos >= len(p.data) {
				return "", p.errf("unterminated escape in quoted string")
			}
			e := p.data[p.pos]
			p.pos++
			switch e {
			case 'n':
				sb.WriteByte('\n')
			case 't':
				sb.WriteByte('\t')
			case 'r':
				sb.WriteByte('\r')
			case 'v':
				sb.WriteByte('\v')
			case 'f':
				sb.WriteByte('\f')
			case 'a':
				sb.WriteByte('\a')
			case 'b':
				sb.WriteByte('\b')
			default:
				// \" \\ \/ and unknown escapes: keep the literal byte
				// (Steam writes \\ for path separators in InstallScripts).
				sb.WriteByte(e)
			}
		default:
			sb.WriteByte(c)
			p.pos++
		}
	}
}

func (p *parser) parseUnquoted() (string, error) {
	start := p.pos
	for p.pos < len(p.data) {
		c := p.data[p.pos]
		if c == ' ' || c == '\t' || c == '\r' || c == '\n' || c == '{' || c == '}' || c == '"' {
			break
		}
		if c == '/' && p.pos+1 < len(p.data) && p.data[p.pos+1] == '/' {
			break
		}
		p.pos++
	}
	if p.pos == start {
		return "", p.errf("expected key or value, found %q", string(p.data[p.pos]))
	}
	return string(p.data[start:p.pos]), nil
}

// parsePair reads `key value` where value is a string or an object block.
func (p *parser) parsePair() (*Node, error) {
	key, err := p.parseToken()
	if err != nil {
		return nil, err
	}
	p.skipSpace()
	if p.pos >= len(p.data) {
		return nil, p.errf("key %q has no value", key)
	}
	if p.data[p.pos] == '{' {
		p.pos++
		obj := &Node{Key: key, Object: true}
		for {
			p.skipSpace()
			if p.pos >= len(p.data) {
				return nil, p.errf("unterminated object block for %q", key)
			}
			if p.data[p.pos] == '}' {
				p.pos++
				return obj, nil
			}
			child, err := p.parsePair()
			if err != nil {
				return nil, err
			}
			obj.Children = append(obj.Children, child)
		}
	}
	val, err := p.parseToken()
	if err != nil {
		return nil, err
	}
	return &Node{Key: key, Value: val}, nil
}
