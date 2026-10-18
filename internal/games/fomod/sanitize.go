// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package fomod

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnsafePath is returned for a FOMOD source/destination that could escape
// the archive or game root. The wizard must never pass an unsafe instruction to
// the installer.
var ErrUnsafePath = errors.New("fomod: unsafe path")

// SanitizePath normalizes a FOMOD path and rejects traversal/absolute/drive
// forms. It also strips empty and dot segments and trailing dots/spaces from
// each segment (the FomodXmlInstaller sanitizer's observable behavior).
func SanitizePath(p string) (string, error) {
	p = strings.TrimSpace(strings.ReplaceAll(p, "\\", "/"))
	if p == "" {
		return "", fmt.Errorf("%w: empty path", ErrUnsafePath)
	}
	if strings.HasPrefix(p, "/") {
		return "", fmt.Errorf("%w: absolute path %q", ErrUnsafePath, p)
	}
	if len(p) >= 2 && p[1] == ':' {
		return "", fmt.Errorf("%w: drive path %q", ErrUnsafePath, p)
	}
	var out []string
	for _, seg := range strings.Split(p, "/") {
		seg = strings.TrimSpace(seg)
		if seg == "" || seg == "." {
			continue
		}
		if seg == ".." {
			return "", fmt.Errorf("%w: traversal segment in %q", ErrUnsafePath, p)
		}
		seg = strings.TrimRight(seg, " .")
		if seg == "" {
			continue
		}
		out = append(out, seg)
	}
	if len(out) == 0 {
		return "", fmt.Errorf("%w: no usable path segments in %q", ErrUnsafePath, p)
	}
	return strings.Join(out, "/"), nil
}

// InstallPath resolves the destination instruction: an empty destination means
// "install at the source path"; both sides are sanitized.
func InstallPath(source, destination string) (string, error) {
	src, err := SanitizePath(source)
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(destination) == "" {
		return src, nil
	}
	return SanitizePath(destination)
}
