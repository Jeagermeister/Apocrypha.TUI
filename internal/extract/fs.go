// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path"
	"slices"
	"strings"
	"time"
)

// SkippedEntry records an archive entry that was deliberately not extracted.
type SkippedEntry struct {
	Path   string `json:"path"`   // raw entry name, as spelled in the archive
	Reason string `json:"reason"` // why it was skipped
}

// candidate is one raw entry contributed by a format backend before
// normalization. Backends apply the mode policy (preserve unix permissions
// when the format carries them, else 0) and listFS applies the final
// defaults (0644 files / 0755 directories).
type candidate struct {
	raw     string
	size    int64
	perm    fs.FileMode // permission bits only; 0 → default
	isDir   bool
	modTime time.Time
	open    func() (io.ReadCloser, error)
}

// entry is a normalized regular file in the tree.
type entry struct {
	path    string // cleaned slash path (fs.ValidPath, != ".")
	size    int64
	perm    fs.FileMode
	modTime time.Time
	open    func() (io.ReadCloser, error)
}

// fsNode is one node of the synthesized directory tree. Invariant: a node is
// either a directory (dir == true, ent == nil) or a regular file.
type fsNode struct {
	path     string // "." for root, else cleaned slash path
	name     string // base name; "" for root
	dir      bool
	dirPerm  fs.FileMode        // directories only
	ent      *entry             // files only
	children map[string]*fsNode // directories only
}

// listFS is the unified read-only fs.FS over all supported formats. It
// exposes only regular files and directories with slash-separated relative
// paths (the fs.FS contract); symlinks and irregular entries are filtered by
// the backends, and names failing normalizeEntryPath are hidden from the
// tree but preserved verbatim in unsafe so ExtractAll can refuse the archive.
//
// It implements [fs.ReadDirFS] and [fs.StatFS] in addition to [fs.FS], and
// io.Closer when it holds an open file handle (zip, 7z).
type listFS struct {
	root    *fsNode
	nodes   map[string]*fsNode // every path except "."
	unsafe  []string           // raw names rejected by normalizeEntryPath
	skipped []SkippedEntry     // links/irregular/conflicting entries
	closer  io.Closer          // underlying handle, may be nil
}

// newListFS normalizes candidates (in archive order) into the tree.
func newListFS(cands []candidate, skipped []SkippedEntry, closer io.Closer) *listFS {
	l := &listFS{
		root:    &fsNode{path: ".", dir: true, dirPerm: 0o755, children: map[string]*fsNode{}},
		nodes:   map[string]*fsNode{},
		skipped: skipped,
		closer:  closer,
	}
	for i := range cands {
		c := &cands[i]
		if c.isDir {
			l.addDir(c)
		} else {
			l.addFile(c)
		}
	}
	return l
}

func (l *listFS) addFile(c *candidate) {
	cleaned, err := normalizeEntryPath(c.raw)
	switch {
	case errors.Is(err, ErrUnsafePath):
		l.unsafe = append(l.unsafe, c.raw)
		return
	case err != nil: // errRootEntry: "./" style markers carry no file
		return
	}
	parent, perr := l.mkdirAll(path.Dir(cleaned))
	if perr != nil {
		l.skipped = append(l.skipped, SkippedEntry{Path: c.raw, Reason: perr.Error()})
		return
	}
	base := path.Base(cleaned)
	if existing, ok := parent.children[base]; ok && existing.dir && len(existing.children) > 0 {
		l.skipped = append(l.skipped, SkippedEntry{Path: c.raw, Reason: "file entry conflicts with a non-empty directory entry"})
		return
	}
	perm := c.perm
	if perm.Perm() == 0 {
		perm = 0o644
	}
	ent := &entry{path: cleaned, size: c.size, perm: perm.Perm(), modTime: c.modTime, open: c.open}
	node := &fsNode{path: cleaned, name: base, ent: ent}
	parent.children[base] = node
	l.nodes[cleaned] = node // duplicate paths: last entry wins (zip semantics)
}

func (l *listFS) addDir(c *candidate) {
	cleaned, err := normalizeEntryPath(c.raw)
	switch {
	case errors.Is(err, ErrUnsafePath):
		l.unsafe = append(l.unsafe, c.raw)
		return
	case err != nil: // "." / "" — the root itself
		return
	}
	node, perr := l.mkdirAll(cleaned)
	if perr != nil {
		l.skipped = append(l.skipped, SkippedEntry{Path: c.raw, Reason: perr.Error()})
		return
	}
	if node.ent != nil {
		l.skipped = append(l.skipped, SkippedEntry{Path: c.raw, Reason: "directory entry conflicts with a file entry"})
		return
	}
	if c.perm.Perm() != 0 {
		node.dirPerm = c.perm.Perm()
	}
}

// mkdirAll creates (or looks up) the directory chain p ("." or a cleaned
// slash path) and returns its leaf node. It fails when a path component is
// occupied by a regular file.
func (l *listFS) mkdirAll(p string) (*fsNode, error) {
	if p == "." {
		return l.root, nil
	}
	node := l.root
	cur := ""
	for _, comp := range strings.Split(p, "/") {
		if cur == "" {
			cur = comp
		} else {
			cur += "/" + comp
		}
		child, ok := node.children[comp]
		if !ok {
			child = &fsNode{path: cur, name: comp, dir: true, dirPerm: 0o755, children: map[string]*fsNode{}}
			node.children[comp] = child
			l.nodes[cur] = child
		} else if !child.dir {
			return nil, fmt.Errorf("directory %q conflicts with a file entry", comp)
		}
		node = child
	}
	return node, nil
}

// lookup resolves an fs path to a node ("." is the root).
func (l *listFS) lookup(name string) (*fsNode, bool) {
	if name == "." {
		return l.root, true
	}
	n, ok := l.nodes[name]
	return n, ok
}

// Open implements [fs.FS].
func (l *listFS) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	n, ok := l.lookup(name)
	if !ok {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
	}
	if n.dir {
		return &dirFile{n: n}, nil
	}
	if n.ent.open == nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: errors.New("entry cannot be materialized")}
	}
	rc, err := n.ent.open()
	if err != nil {
		return nil, &fs.PathError{Op: "open", Path: name, Err: err}
	}
	return &listFile{rc: rc, info: nodeInfo{n}}, nil
}

// Stat implements [fs.StatFS].
func (l *listFS) Stat(name string) (fs.FileInfo, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrInvalid}
	}
	n, ok := l.lookup(name)
	if !ok {
		return nil, &fs.PathError{Op: "stat", Path: name, Err: fs.ErrNotExist}
	}
	return nodeInfo{n}, nil
}

// ReadDir implements [fs.ReadDirFS]; entries are sorted by name.
func (l *listFS) ReadDir(name string) ([]fs.DirEntry, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrInvalid}
	}
	n, ok := l.lookup(name)
	if !ok {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: fs.ErrNotExist}
	}
	if !n.dir {
		return nil, &fs.PathError{Op: "readdir", Path: name, Err: errors.New("not a directory")}
	}
	return sortedChildren(n), nil
}

// Close releases the underlying file handle, if the backend holds one.
// Files opened from the FS must not be used afterwards.
func (l *listFS) Close() error {
	if l.closer != nil {
		c := l.closer
		l.closer = nil
		return c.Close()
	}
	return nil
}

// archiveAudit is the internal contract between Open and ExtractAll: it
// reports raw entry names that failed normalization (so extraction can be
// refused before anything touches the disk) and entries filtered at the FS
// layer (so they land in the Report).
type archiveAudit interface {
	unsafeEntries() []string
	skippedEntries() []SkippedEntry
}

func (l *listFS) unsafeEntries() []string        { return l.unsafe }
func (l *listFS) skippedEntries() []SkippedEntry { return l.skipped }

// sortedChildren returns directory children sorted by name.
func sortedChildren(n *fsNode) []fs.DirEntry {
	out := make([]fs.DirEntry, 0, len(n.children))
	for _, child := range n.children {
		out = append(out, nodeEntry{child})
	}
	slices.SortFunc(out, func(a, b fs.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
	return out
}

// nodeInfo adapts an fsNode to [fs.FileInfo].
type nodeInfo struct{ n *fsNode }

func (i nodeInfo) Name() string {
	if i.n.path == "." {
		return "."
	}
	return i.n.name
}
func (i nodeInfo) Size() int64 {
	if i.n.ent != nil {
		return i.n.ent.size
	}
	return 0
}
func (i nodeInfo) Mode() fs.FileMode {
	if i.n.dir {
		return fs.ModeDir | i.n.dirPerm
	}
	return i.n.ent.perm
}
func (i nodeInfo) ModTime() time.Time {
	if i.n.ent != nil {
		return i.n.ent.modTime
	}
	return time.Time{}
}
func (i nodeInfo) IsDir() bool { return i.n.dir }
func (i nodeInfo) Sys() any    { return nil }

// nodeEntry adapts an fsNode to [fs.DirEntry].
type nodeEntry struct{ n *fsNode }

func (d nodeEntry) Name() string      { return d.n.name }
func (d nodeEntry) IsDir() bool       { return d.n.dir }
func (d nodeEntry) Type() fs.FileMode { return nodeInfo(d).Mode().Type() }
func (d nodeEntry) Info() (fs.FileInfo, error) {
	return nodeInfo(d), nil
}

// listFile is an open regular file.
type listFile struct {
	rc   io.ReadCloser
	info fs.FileInfo
}

func (f *listFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *listFile) Read(p []byte) (int, error) {
	if len(p) == 0 {
		// io.Reader permits (0, nil) for empty buffers, and some sequential
		// backends (rardecode's volume reader) spin forever on them — e.g.
		// fstest.TestFS probes exactly that via iotest.TestReader.
		return 0, nil
	}
	return f.rc.Read(p)
}
func (f *listFile) Close() error { return f.rc.Close() }

// dirFile is an open directory implementing [fs.ReadDirFile].
type dirFile struct {
	n       *fsNode
	entries []fs.DirEntry
	off     int
}

func (d *dirFile) Stat() (fs.FileInfo, error) { return nodeInfo{d.n}, nil }
func (d *dirFile) Read([]byte) (int, error) {
	return 0, &fs.PathError{Op: "read", Path: d.n.path, Err: errors.New("is a directory")}
}
func (d *dirFile) Close() error { return nil }

func (d *dirFile) ReadDir(n int) ([]fs.DirEntry, error) {
	if d.entries == nil {
		d.entries = sortedChildren(d.n)
	}
	rem := d.entries[d.off:]
	if n <= 0 {
		d.off = len(d.entries)
		return rem, nil
	}
	if len(rem) == 0 {
		return nil, io.EOF
	}
	if n < len(rem) {
		rem = rem[:n]
	}
	d.off += len(rem)
	return rem, nil
}
