// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestCLIDiagnosticsWorkspace — the headless health check runs the workspace
// emitters and keeps the JSON contract.
func TestCLIDiagnosticsWorkspace(t *testing.T) {
	isolateXDG(t)

	out, err := runVerb(t, "diagnostics", "--json")
	if err != nil {
		t.Fatalf("diagnostics --json: %v\n%s", err, out)
	}
	var rep diagnosticsReportJSON
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("json: %v\n%s", err, out)
	}
	if len(rep.Entries) == 0 {
		t.Fatal("empty report")
	}
	sources := map[string]bool{}
	for _, e := range rep.Entries {
		sources[e.Source] = true
		if e.Severity != "error" && e.Severity != "warn" && e.Severity != "info" {
			t.Errorf("bad severity %q", e.Severity)
		}
	}
	for _, want := range []string{"storage", "database", "journal", "nexus"} {
		if !sources[want] {
			t.Errorf("missing %q source", want)
		}
	}

	// Human output carries the counts line and severity labels.
	text, err := runVerb(t, "diagnostics")
	if err != nil {
		t.Fatalf("diagnostics: %v\n%s", err, text)
	}
	if !strings.Contains(text, "error ·") || !strings.Contains(text, "[storage]") {
		t.Fatalf("text output:\n%s", text)
	}
}
