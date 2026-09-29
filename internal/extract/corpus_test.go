// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package extract

// Corpus golden gate (backlog 0.6 exit criterion): every harvested
// testdata/fomod/packed/*.fomod fixture is sniffed, opened with the pure-Go
// readers and extracted to a scratch dir; the resulting file manifest
// (path, sha256, size, mode) is compared against packed.golden.json.
//
// Before anything is enshrined in the golden, every fixture is ALSO extracted
// with the system 7-Zip binary (`7z x`) and the two file lists are compared
// (path + sha256 + size; modes are extractor-policy, not content, and are
// exempt). A mismatch fails the test — the golden must be verified against an
// independent implementation, never self-certified. The golden's metadata
// block records which archives were cross-validated and which could not be.
//
// Regenerate the golden ONLY after investigating diffs (and never while
// cross-validation reports mismatches):
//
//	export PATH="$HOME/.local/go/bin:$PATH"
//	GOLDEN_UPDATE=1 go test ./internal/extract/ -run TestCorpusExtraction -count=1
//
// See testdata/fomod/README-golden.md.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const (
	corpusRelDir  = "../../testdata/fomod/packed"
	goldenRelPath = "../../testdata/fomod/packed.golden.json"
	goldenSchema  = 1
	goldenHowTo   = "GOLDEN_UPDATE=1 go test ./internal/extract/ -run TestCorpusExtraction -count=1"
)

// goldenFile is one extracted regular file in the manifest.
type goldenFile struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
	Size   int64  `json:"size"`
	Mode   string `json:"mode"` // octal permission bits on disk, e.g. "0644"
}

// goldenExpectedError records a fixture that is *expected* to fail a stage
// ("sniff" | "open" | "extract"). None of the current corpus fixtures use it —
// Broken-*.fomod are valid archives with broken FOMOD XML *inside* (the FOMOD
// engine's problem, Phase 4.2), and NotAFomod.fomod is a valid zip that simply
// contains no ModuleConfig.xml.
type goldenExpectedError struct {
	Stage string `json:"stage"`
	Type  string `json:"type"` // "ErrUnknownFormat", "ErrUnsafePath" or a Go type name
}

type goldenArchive struct {
	Archive       string               `json:"archive"`
	Format        string               `json:"format"`
	Files         []goldenFile         `json:"files"`
	ExpectedError *goldenExpectedError `json:"expected_error,omitempty"`
}

type goldenNotCrossValidated struct {
	Archive string `json:"archive"`
	Reason  string `json:"reason"`
}

// goldenMetadata is recorded at generation time and is informational: it is
// NOT compared in check mode, because cross-validation availability varies by
// machine (CI images without 7-Zip still get the full golden gate).
type goldenMetadata struct {
	Schema            int                       `json:"schema"`
	Generator         string                    `json:"generator"`
	CrossValidator    string                    `json:"cross_validator,omitempty"`
	CrossValidated    []string                  `json:"cross_validated"`
	NotCrossValidated []goldenNotCrossValidated `json:"not_cross_validated"`
}

type goldenManifest struct {
	Metadata goldenMetadata  `json:"metadata"`
	Archives []goldenArchive `json:"archives"`
}

func TestCorpusExtraction(t *testing.T) {
	fixtures := corpusFixtures(t)
	update := os.Getenv("GOLDEN_UPDATE") == "1"

	// 1. Pure-Go pipeline over the whole corpus.
	archives := make([]goldenArchive, 0, len(fixtures))
	oursByFixture := make(map[string][]diskFile, len(fixtures))
	for _, fx := range fixtures {
		arc, disk := extractFixture(t, fx)
		archives = append(archives, arc)
		oursByFixture[fx] = disk

		// Corpus invariant: every fixture is a VALID archive and must extract
		// cleanly. The Broken-* set carries broken FOMOD XML inside (engine
		// concern, Phase 4.2), and NotAFomod.fomod is a valid zip containing a
		// PNG instead of a ModuleConfig.xml.
		if arc.ExpectedError != nil {
			t.Errorf("%s: extraction must succeed, got %s-stage error %q",
				fx, arc.ExpectedError.Stage, arc.ExpectedError.Type)
		}
		if len(arc.Files) == 0 {
			t.Errorf("%s: no files extracted", fx)
		}
	}

	// The corpus must keep exercising all three primary container formats.
	byName := map[string]goldenArchive{}
	for _, a := range archives {
		byName[a.Archive] = a
	}
	for fx, wantFormat := range map[string]string{
		"SimpleInstaller.fomod":      "zip",
		"NotAFomod.fomod":            "zip", // inspected: valid zip, fomod/notAFomod.png only
		"SimpleInstaller-7z.fomod":   "7z",
		"SimpleInstaller-rar.fomod":  "rar",
		"NestedWithImages.zip.fomod": "zip",
	} {
		if got := byName[fx].Format; got != wantFormat {
			t.Errorf("%s: format = %q, want %q", fx, got, wantFormat)
		}
	}

	// 2. Cross-validation against the independent system implementation.
	cv := crossValidateCorpus(t, fixtures, oursByFixture)

	manifest := goldenManifest{
		Metadata: goldenMetadata{
			Schema:            goldenSchema,
			Generator:         goldenHowTo,
			CrossValidator:    cv.validator,
			CrossValidated:    cv.validated,
			NotCrossValidated: cv.notValidated,
		},
		Archives: archives,
	}

	// 3. Golden update / comparison.
	if update {
		if cv.mismatch {
			t.Fatal("refusing to write the golden while cross-validation reports mismatches — fix the pure-Go path first")
		}
		buf, err := json.MarshalIndent(manifest, "", "  ")
		if err != nil {
			t.Fatalf("marshal golden: %v", err)
		}
		buf = append(buf, '\n')
		if err := os.WriteFile(goldenRelPath, buf, 0o644); err != nil {
			t.Fatalf("write %s: %v", goldenRelPath, err)
		}
		t.Logf("golden written to %s (%d archives; cross-validated %d, not cross-validated %d)\nregenerate with: %s",
			goldenRelPath, len(archives), len(cv.validated), len(cv.notValidated), goldenHowTo)
		return
	}

	raw, err := os.ReadFile(goldenRelPath)
	if err != nil {
		t.Fatalf("read golden %s: %v\ncreate it with: %s", goldenRelPath, err, goldenHowTo)
	}
	var golden goldenManifest
	if err := json.Unmarshal(raw, &golden); err != nil {
		t.Fatalf("parse golden: %v", err)
	}
	if golden.Metadata.Schema != goldenSchema {
		t.Fatalf("golden schema = %d, want %d", golden.Metadata.Schema, goldenSchema)
	}
	t.Logf("golden records cross-validation by %q: %d validated, %d not validated",
		golden.Metadata.CrossValidator, len(golden.Metadata.CrossValidated), len(golden.Metadata.NotCrossValidated))

	if reflect.DeepEqual(golden.Archives, archives) {
		return
	}
	reportGoldenDiff(t, golden.Archives, archives)
}

// corpusFixtures returns the sorted .fomod file names of the packed corpus.
func corpusFixtures(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir(corpusRelDir)
	if err != nil {
		t.Fatalf("read corpus dir %s: %v", corpusRelDir, err)
	}
	var fixtures []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".fomod") {
			fixtures = append(fixtures, e.Name())
		}
	}
	sort.Strings(fixtures) // deterministic golden order
	if len(fixtures) == 0 {
		t.Fatalf("no .fomod fixtures found under %s", corpusRelDir)
	}
	return fixtures
}

// extractFixture runs Sniff → Open → ExtractAll for one fixture and builds its
// golden entry plus the on-disk file list (for cross-validation).
func extractFixture(t *testing.T, fixture string) (goldenArchive, []diskFile) {
	t.Helper()
	archivePath := filepath.Join(corpusRelDir, fixture)
	arc := goldenArchive{Archive: fixture, Format: FormatUnknown.String(), Files: []goldenFile{}}

	f, err := os.Open(archivePath)
	if err != nil {
		t.Fatalf("%s: open: %v", fixture, err)
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		t.Fatalf("%s: stat: %v", fixture, err)
	}
	format, err := Sniff(f, st.Size())
	f.Close()
	if err != nil {
		arc.ExpectedError = &goldenExpectedError{Stage: "sniff", Type: classifyExtractErr(err)}
		return arc, nil
	}
	arc.Format = format.String()

	fsys, _, err := Open(archivePath)
	if err != nil {
		arc.ExpectedError = &goldenExpectedError{Stage: "open", Type: classifyExtractErr(err)}
		return arc, nil
	}
	defer CloseFS(fsys)

	dest := t.TempDir()
	report, err := ExtractAll(context.Background(), fsys, dest)
	if err != nil {
		arc.ExpectedError = &goldenExpectedError{Stage: "extract", Type: classifyExtractErr(err)}
		return arc, partialDisk(t, dest)
	}
	for _, s := range report.Skipped {
		t.Errorf("%s: unexpected skipped entry %q (%s) — corpus fixtures carry plain files only", fixture, s.Path, s.Reason)
	}
	disk := readTree(t, dest)
	for _, df := range disk {
		arc.Files = append(arc.Files, goldenFile{
			Path:   df.path,
			SHA256: sha256hex([]byte(df.content)),
			Size:   df.size,
			Mode:   fmt.Sprintf("%04o", df.perm),
		})
	}
	return arc, disk
}

// partialDisk tolerates readTree's strictness on a half-written destination.
func partialDisk(t *testing.T, dest string) []diskFile {
	t.Helper()
	files, err := os.ReadDir(dest)
	if err != nil || len(files) == 0 {
		return nil
	}
	return readTree(t, dest)
}

func classifyExtractErr(err error) string {
	switch {
	case errors.Is(err, ErrUnknownFormat):
		return "ErrUnknownFormat"
	case errors.Is(err, ErrUnsafePath):
		return "ErrUnsafePath"
	case errors.Is(err, context.Canceled):
		return "context.Canceled"
	}
	return fmt.Sprintf("%T", err)
}

// crossValidation summarizes the independent-implementation check.
type crossValidation struct {
	validator    string
	validated    []string
	notValidated []goldenNotCrossValidated
	mismatch     bool
}

// crossValidateCorpus extracts every fixture with the system 7-Zip binary and
// compares path+sha256+size against the pure-Go result. Archives the system
// binary cannot open are recorded honestly as not cross-validated.
func crossValidateCorpus(t *testing.T, fixtures []string, oursByFixture map[string][]diskFile) crossValidation {
	t.Helper()
	cv := crossValidation{validated: []string{}, notValidated: []goldenNotCrossValidated{}}

	bin := findSevenZip()
	if bin == "" {
		t.Log("no system 7z/7zz binary — skipping cross-validation on this run; " +
			"the golden keeps the validation record from generation time")
		for _, fx := range fixtures {
			cv.notValidated = append(cv.notValidated, goldenNotCrossValidated{
				Archive: fx,
				Reason:  "no system 7z/7zz binary available on this machine",
			})
		}
		return cv
	}
	cv.validator = describeSevenZip(t, bin)

	for _, fx := range fixtures {
		archivePath, err := filepath.Abs(filepath.Join(corpusRelDir, fx))
		if err != nil {
			t.Fatalf("%s: abs path: %v", fx, err)
		}
		dir := t.TempDir()
		cmd := exec.Command(bin, "x", "-y", "-o"+dir, archivePath)
		if out, err := cmd.CombinedOutput(); err != nil {
			cv.notValidated = append(cv.notValidated, goldenNotCrossValidated{
				Archive: fx,
				Reason:  fmt.Sprintf("system 7z could not extract: %v: %s", err, strings.TrimSpace(string(out))),
			})
			continue
		}
		ref := readTree(t, dir)
		if diffs := compareTrees(oursByFixture[fx], ref); len(diffs) > 0 {
			cv.mismatch = true
			t.Errorf("%s: CROSS-VALIDATION MISMATCH against %s — bug in the pure-Go path:\n  %s",
				fx, cv.validator, strings.Join(diffs, "\n  "))
			continue
		}
		cv.validated = append(cv.validated, fx)
	}
	return cv
}

// compareTrees diffs two extractions by path, sha256 and size (modes are
// extractor policy and exempt).
func compareTrees(ours, ref []diskFile) []string {
	type id struct {
		sha  string
		size int64
	}
	oursByID := map[string]id{}
	for _, f := range ours {
		oursByID[f.path] = id{sha256hex([]byte(f.content)), f.size}
	}
	refByID := map[string]id{}
	for _, f := range ref {
		refByID[f.path] = id{sha256hex([]byte(f.content)), f.size}
	}

	var diffs []string
	for p, r := range refByID {
		o, ok := oursByID[p]
		switch {
		case !ok:
			diffs = append(diffs, fmt.Sprintf("missing in pure-Go output: %s (size %d)", p, r.size))
		case o.sha != r.sha:
			diffs = append(diffs, fmt.Sprintf("sha256 mismatch for %s: ours %s, 7z %s", p, o.sha, r.sha))
		case o.size != r.size:
			diffs = append(diffs, fmt.Sprintf("size mismatch for %s: ours %d, 7z %d", p, o.size, r.size))
		}
	}
	for p := range oursByID {
		if _, ok := refByID[p]; !ok {
			diffs = append(diffs, fmt.Sprintf("extra file in pure-Go output: %s", p))
		}
	}
	sort.Strings(diffs)
	return diffs
}

// describeSevenZip renders "<path> (<version banner>)" for the golden record.
func describeSevenZip(t *testing.T, bin string) string {
	t.Helper()
	out, _ := exec.Command(bin).CombinedOutput() // no args → banner + usage, any exit code
	for _, line := range strings.Split(string(out), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "7-Zip") {
			continue // 7z emits a leading blank line when stdout is a pipe
		}
		if v, _, ok := strings.Cut(line, " : "); ok {
			return fmt.Sprintf("%s (%s)", bin, v)
		}
		return fmt.Sprintf("%s (%s)", bin, line)
	}
	return bin
}

// reportGoldenDiff prints a per-archive diff so failures point at the exact
// fixture that drifted.
func reportGoldenDiff(t *testing.T, golden, actual []goldenArchive) {
	t.Helper()
	t.Errorf("golden mismatch (investigate, then regenerate with: %s)", goldenHowTo)
	goldenByName := map[string]goldenArchive{}
	for _, a := range golden {
		goldenByName[a.Archive] = a
	}
	actualByName := map[string]goldenArchive{}
	for _, a := range actual {
		actualByName[a.Archive] = a
	}
	for name := range goldenByName {
		if _, ok := actualByName[name]; !ok {
			t.Errorf("  archive %s: present in golden, missing from corpus run", name)
		}
	}
	for name := range actualByName {
		if _, ok := goldenByName[name]; !ok {
			t.Errorf("  archive %s: new in corpus run, absent from golden", name)
		}
	}
	for _, a := range actual {
		g, ok := goldenByName[a.Archive]
		if !ok || reflect.DeepEqual(g, a) {
			continue
		}
		t.Errorf("  archive %s drifted:", a.Archive)
		if g.Format != a.Format {
			t.Errorf("    format: golden %q, actual %q", g.Format, a.Format)
		}
		if !reflect.DeepEqual(g.ExpectedError, a.ExpectedError) {
			t.Errorf("    expected_error: golden %+v, actual %+v", g.ExpectedError, a.ExpectedError)
		}
		gf := map[string]goldenFile{}
		for _, f := range g.Files {
			gf[f.Path] = f
		}
		af := map[string]goldenFile{}
		for _, f := range a.Files {
			af[f.Path] = f
		}
		for p, want := range gf {
			got, ok := af[p]
			if !ok {
				t.Errorf("    file %s: in golden, missing from actual", p)
				continue
			}
			if !reflect.DeepEqual(want, got) {
				t.Errorf("    file %s: golden %s, actual %s", p, compactJSON(want), compactJSON(got))
			}
		}
		for p := range af {
			if _, ok := gf[p]; !ok {
				t.Errorf("    file %s: new in actual, absent from golden", p)
			}
		}
	}
}

func compactJSON(v any) string {
	var buf bytes.Buffer
	if err := json.Compact(&buf, mustJSON(v)); err != nil {
		return fmt.Sprint(v)
	}
	return buf.String()
}

func mustJSON(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return b
}
