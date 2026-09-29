// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"testing"
)

// zipTestEntry describes one entry of a crafted test zip.
type zipTestEntry struct {
	name    string
	content string
	// unix, when true, writes the entry with unix creator attributes and
	// mode (0644 if mode is zero); otherwise the entry carries DOS
	// attributes like a Windows-authored zip.
	unix bool
	mode fs.FileMode
	// symlink marks the entry as a symlink whose content is the target.
	symlink bool
}

// writeTestZip builds a zip file exactly as specified (no name sanitization,
// so malicious names pass through like a hostile archive would).
func writeTestZip(t *testing.T, path string, entries []zipTestEntry) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		if e.symlink {
			hdr := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
			hdr.SetMode(fs.ModeSymlink | 0o777)
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				t.Fatalf("zip CreateHeader(%q): %v", e.name, err)
			}
			if _, err := io.WriteString(w, e.content); err != nil {
				t.Fatalf("zip write %q: %v", e.name, err)
			}
			continue
		}
		if e.unix {
			hdr := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
			mode := e.mode
			if mode == 0 {
				mode = 0o644
			}
			hdr.SetMode(mode) // sets creatorUnix + external attrs
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				t.Fatalf("zip CreateHeader(%q): %v", e.name, err)
			}
			if _, err := io.WriteString(w, e.content); err != nil {
				t.Fatalf("zip write %q: %v", e.name, err)
			}
			continue
		}
		w, err := zw.Create(e.name) // DOS-flavored entry
		if err != nil {
			t.Fatalf("zip Create(%q): %v", e.name, err)
		}
		if _, err := io.WriteString(w, e.content); err != nil {
			t.Fatalf("zip write %q: %v", e.name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// tarTestEntry describes one entry of a crafted test tar.
type tarTestEntry struct {
	name     string
	content  string
	mode     int64 // 0 → header without mode bits
	dir      bool
	symlink  string // non-empty → TypeSymlink with this target
	hardlink string // non-empty → TypeLink with this target
}

// writeTestTar builds a tar (optionally gzip-wrapped) at path.
func writeTestTar(t *testing.T, path string, gz bool, entries []tarTestEntry) {
	t.Helper()
	var raw bytes.Buffer
	tw := tar.NewWriter(&raw)
	for _, e := range entries {
		hdr := tar.Header{Name: e.name, Mode: e.mode}
		switch {
		case e.dir:
			hdr.Typeflag = tar.TypeDir
		case e.symlink != "":
			hdr.Typeflag = tar.TypeSymlink
			hdr.Linkname = e.symlink
		case e.hardlink != "":
			hdr.Typeflag = tar.TypeLink
			hdr.Linkname = e.hardlink
		default:
			hdr.Typeflag = tar.TypeReg
			hdr.Size = int64(len(e.content))
		}
		if err := tw.WriteHeader(&hdr); err != nil {
			t.Fatalf("tar header %q: %v", e.name, err)
		}
		if hdr.Typeflag == tar.TypeReg {
			if _, err := io.WriteString(tw, e.content); err != nil {
				t.Fatalf("tar write %q: %v", e.name, err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatalf("tar close: %v", err)
	}

	var out bytes.Buffer
	var w io.Writer = &out
	var gzw *gzip.Writer
	if gz {
		gzw = gzip.NewWriter(&out)
		w = gzw
	}
	if _, err := w.Write(raw.Bytes()); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	if gzw != nil {
		if err := gzw.Close(); err != nil {
			t.Fatalf("gzip close: %v", err)
		}
	}
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// writeTestFile writes content and returns the path.
func writeTestFile(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir for %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
	return p
}

// diskFile mirrors one extracted regular file for comparison.
type diskFile struct {
	path    string // slash-separated, relative to the walked root
	content string
	perm    fs.FileMode
	size    int64
}

// readTree walks root and returns all regular files (dirs excluded),
// sorted by path. Symlinks fail the walk — tests never expect them.
func readTree(t *testing.T, root string) []diskFile {
	t.Helper()
	var out []diskFile
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			t.Errorf("unexpected non-regular file on disk: %s (%v)", p, info.Mode())
			return nil
		}
		content, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		out = append(out, diskFile{
			path:    filepath.ToSlash(rel),
			content: string(content),
			perm:    info.Mode().Perm(),
			size:    info.Size(),
		})
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].path < out[j].path })
	return out
}

// fsTree walks an fs.FS and returns all regular files sorted by path.
func fsTree(t *testing.T, fsys fs.FS) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || p == "." {
			return nil
		}
		if !d.Type().IsRegular() {
			t.Errorf("unexpected non-regular entry in fs.FS: %s (%v)", p, d.Type())
			return nil
		}
		b, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		out[p] = string(b)
		return nil
	})
	if err != nil {
		t.Fatalf("walk fs: %v", err)
	}
	return out
}

func sha256hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
