// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package protocol

import (
	"errors"
	"testing"
	"time"
)

func TestParseMod(t *testing.T) {
	u, err := Parse("nxm://skyrimspecialedition/mods/123/files/456?key=abc&expires=1700000000&user_id=42")
	if err != nil {
		t.Fatal(err)
	}
	if u.Kind != KindMod || u.Game != "skyrimspecialedition" || u.ModID != 123 || u.FileID != 456 {
		t.Fatalf("mod = %+v", u)
	}
	if u.Key != "abc" || u.UserID != 42 || !u.ExpiresAt.Equal(time.Unix(1700000000, 0)) {
		t.Fatalf("query = %+v", u)
	}
}

func TestParseCollectionAndCallbacks(t *testing.T) {
	c, err := Parse("nxm://skyrimspecialedition/collections/abc123/revisions/7")
	if err != nil || c.Kind != KindCollection || c.Slug != "abc123" || c.Revision != 7 {
		t.Fatalf("collection = %+v, %v", c, err)
	}
	o, err := Parse("nxm://oauth/callback?code=the-code&state=the-state")
	if err != nil || o.Kind != KindOAuth || o.Code != "the-code" || o.State != "the-state" {
		t.Fatalf("oauth = %+v, %v", o, err)
	}
	g, err := Parse("nxm://gog-auth/?code=gog-code")
	if err != nil || g.Kind != KindGogAuth || g.Code != "gog-code" {
		t.Fatalf("gog = %+v, %v", g, err)
	}
	p, err := Parse("nxm://protocol-test/?id=test-id")
	if err != nil || p.Kind != KindProtocolTest || p.TestID != "test-id" {
		t.Fatalf("test = %+v, %v", p, err)
	}
}

func TestParseRejectsInvalid(t *testing.T) {
	for _, raw := range []string{
		"https://skyrimspecialedition/mods/1/files/2",
		"nxm://skyrimspecialedition/mods/notanumber/files/2",
		"nxm://skyrimspecialedition/mods/1/notfiles/2",
		"nxm://oauth/callback?code=only-code",
		"nxm://gog-auth/",
		"nxm://protocol-test/",
	} {
		if _, err := Parse(raw); !errors.Is(err, ErrInvalidURL) {
			t.Errorf("Parse(%q) = %v, want ErrInvalidURL", raw, err)
		}
	}
}
