// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

func TestAssociateNxm(t *testing.T) {
	old := associateRunner
	defer func() { associateRunner = old }()
	var gotScheme, gotDesktop string
	associateRunner = func(_ context.Context, scheme, desktop string) error {
		gotScheme, gotDesktop = scheme, desktop
		return nil
	}
	out, err := runVerb(t, "associate-nxm", "--json")
	if err != nil {
		t.Fatalf("associate-nxm: %v\n%s", err, out)
	}
	if gotScheme != "nxm" || gotDesktop != "apocrypha.desktop" {
		t.Fatalf("runner got (%q, %q)", gotScheme, gotDesktop)
	}
	var res map[string]any
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatalf("JSON: %v\n%s", err, out)
	}
	if res["scheme"] != "nxm" || res["associated"] != true {
		t.Fatalf("result = %+v", res)
	}
}

func TestAssociateRor2mmCustomDesktop(t *testing.T) {
	old := associateRunner
	defer func() { associateRunner = old }()
	var gotScheme, gotDesktop string
	associateRunner = func(_ context.Context, scheme, desktop string) error {
		gotScheme, gotDesktop = scheme, desktop
		return nil
	}
	out, err := runVerb(t, "associate-ror2mm", "--desktop-file", "custom.desktop")
	if err != nil {
		t.Fatalf("associate-ror2mm: %v\n%s", err, out)
	}
	if gotScheme != "ror2mm" || gotDesktop != "custom.desktop" {
		t.Fatalf("runner got (%q, %q)", gotScheme, gotDesktop)
	}
	if !strings.Contains(out, "ror2mm://") {
		t.Fatalf("output = %q", out)
	}
}

func TestAssociateFailureIsWrapped(t *testing.T) {
	old := associateRunner
	defer func() { associateRunner = old }()
	associateRunner = func(context.Context, string, string) error { return errors.New("no desktop environment") }
	_, err := runVerb(t, "associate-nxm")
	if err == nil || !strings.Contains(err.Error(), "is \"apocrypha.desktop\" installed") {
		t.Fatalf("error = %v", err)
	}
}
