// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package protocol parses Nexus nxm:// links and (on Linux) owns the explicit
// xdg handler registration.
//
// Behavior port: Analysis 05 §1.1/§6 — NXMUrl.cs:19-116 and
// LinuxInterop.Protocol.cs:17-236. The parser accepts the same link families:
// oauth callbacks, GOG-auth callbacks, protocol-test probes, mod files and
// collection revisions. The callback is an nxm:// invocation, not a localhost
// listener; the TUI receives it through the single-instance socket.
package protocol

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Kind is the NXMUrlType union.
type Kind int

const (
	KindUnknown Kind = iota
	KindMod
	KindCollection
	KindOAuth
	KindGogAuth
	KindProtocolTest
)

func (k Kind) String() string {
	switch k {
	case KindMod:
		return "mod"
	case KindCollection:
		return "collection"
	case KindOAuth:
		return "oauth"
	case KindGogAuth:
		return "gog-auth"
	case KindProtocolTest:
		return "protocol-test"
	default:
		return "unknown"
	}
}

// ErrInvalidURL is returned for malformed/unsupported nxm links.
var ErrInvalidURL = errors.New("protocol: invalid nxm URL")

// URL is one parsed nxm:// link.
type URL struct {
	Kind Kind
	Raw  string

	// Mod links.
	Game   string // Nexus game domain, e.g. "skyrimspecialedition"
	ModID  uint64
	FileID uint64

	// Collection links.
	Slug     string
	Revision uint64

	// OAuth / GOG callbacks.
	Code  string
	State string

	// Free-user download credentials / link metadata.
	Key       string
	UserID    uint64
	ExpiresAt time.Time

	// protocol-test.
	TestID string
}

// Parse parses an nxm:// link. It mirrors NXMUrl.Parse: the scheme must be
// "nxm", the host selects the family, and mod/collection paths must have the
// exact five-segment shape (leading slash included) the site emits.
func Parse(raw string) (URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return URL{}, fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if !strings.EqualFold(u.Scheme, "nxm") {
		return URL{}, fmt.Errorf("%w: scheme %q is not nxm", ErrInvalidURL, u.Scheme)
	}
	out := URL{Raw: raw, Game: strings.ToLower(u.Host)}
	host := strings.ToLower(u.Host)
	q := u.Query()

	switch host {
	case "oauth":
		if strings.TrimRight(u.Path, "/") != "/callback" {
			return URL{}, fmt.Errorf("%w: oauth callback path %q", ErrInvalidURL, u.Path)
		}
		out.Kind, out.Code, out.State = KindOAuth, q.Get("code"), q.Get("state")
		if out.Code == "" || out.State == "" {
			return URL{}, fmt.Errorf("%w: oauth callback needs code and state", ErrInvalidURL)
		}
	case "gog-auth":
		out.Kind, out.Code = KindGogAuth, q.Get("code")
		if out.Code == "" {
			return URL{}, fmt.Errorf("%w: gog-auth callback needs code", ErrInvalidURL)
		}
	case "protocol-test":
		out.Kind, out.TestID = KindProtocolTest, q.Get("id")
		if out.TestID == "" {
			return URL{}, fmt.Errorf("%w: protocol-test needs id", ErrInvalidURL)
		}
	default:
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		switch {
		case len(parts) == 4 && parts[0] == "mods" && parts[2] == "files":
			out.Kind = KindMod
			out.ModID, err = parseUint(parts[1])
			if err != nil {
				return URL{}, fmt.Errorf("%w: mod id: %v", ErrInvalidURL, err)
			}
			out.FileID, err = parseUint(parts[3])
			if err != nil {
				return URL{}, fmt.Errorf("%w: file id: %v", ErrInvalidURL, err)
			}
		case len(parts) == 4 && parts[0] == "collections" && parts[2] == "revisions":
			out.Kind, out.Slug = KindCollection, parts[1]
			out.Revision, err = parseUint(parts[3])
			if err != nil {
				return URL{}, fmt.Errorf("%w: collection revision: %v", ErrInvalidURL, err)
			}
			if out.Slug == "" {
				return URL{}, fmt.Errorf("%w: empty collection slug", ErrInvalidURL)
			}
		default:
			return URL{}, fmt.Errorf("%w: unsupported nxm host/path %q %q", ErrInvalidURL, host, u.Path)
		}
	}

	out.Key = q.Get("key")
	if s := q.Get("user_id"); s != "" {
		out.UserID, err = parseUint(s)
		if err != nil {
			return URL{}, fmt.Errorf("%w: user_id: %v", ErrInvalidURL, err)
		}
	}
	if s := q.Get("expires"); s != "" {
		secs, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return URL{}, fmt.Errorf("%w: expires: %v", ErrInvalidURL, err)
		}
		out.ExpiresAt = time.Unix(secs, 0).UTC()
	}
	return out, nil
}

func parseUint(s string) (uint64, error) {
	return strconv.ParseUint(s, 10, 64)
}
