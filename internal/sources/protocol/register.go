// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package protocol

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// ErrNotInstalled means the desktop entry (or its executable) is absent.
var ErrNotInstalled = errors.New("protocol: Apocrypha desktop entry is not installed")

// Runner executes the desktop/MIME helper commands; tests inject a fake.
type Runner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

// ExecRunner runs the real commands.
type ExecRunner struct{}

// Run implements Runner.
func (ExecRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		msg := strings.TrimSpace(string(out))
		if msg != "" {
			return msg, fmt.Errorf("%s: %w: %s", name, err, msg)
		}
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return string(out), nil
}

// RegisterOptions selects the scheme and the desktop entry.
type RegisterOptions struct {
	Scheme      string // nxm | ror2mm
	DesktopFile string // basename, default apocrypha.desktop
	// DataHome overrides $XDG_DATA_HOME (tests).
	DataHome string
	// DataDirs overrides $XDG_DATA_DIRS (tests); defaults to /usr/local/share:/usr/share.
	DataDirs []string
	// AllowTemporary bypasses the go-run/temp-build guard (tests only).
	AllowTemporary bool
}

// RegisterResult describes what changed.
type RegisterResult struct {
	Scheme      string
	DesktopFile string
	DesktopPath string
	Wrapper     string // non-empty when the escaping wrapper was installed
}

// Register makes scheme the default handler for the installed desktop entry.
//
// This is the hardened path (Analysis 05 §6 / LinuxInterop.Protocol.cs):
//   - refuses a temporary/go-run executable (the reference's "no apphost"
//     guard, translated to an installed-path check);
//   - requires the entry to declare MimeType=x-scheme-handler/<scheme>;
//   - creates a wrapper script when the executable path needs desktop-file
//     escaping (the xdg-utils path-escaping workaround);
//   - refreshes the desktop database and sets the default via xdg-settings.
func Register(ctx context.Context, opts RegisterOptions, runner Runner) (RegisterResult, error) {
	var res RegisterResult
	if runner == nil {
		runner = ExecRunner{}
	}
	if opts.Scheme != "nxm" && opts.Scheme != "ror2mm" {
		return res, fmt.Errorf("protocol: unsupported scheme %q", opts.Scheme)
	}
	name := opts.DesktopFile
	if name == "" {
		name = "apocrypha.desktop"
	}
	if !strings.HasSuffix(name, ".desktop") {
		name += ".desktop"
	}
	res.Scheme, res.DesktopFile = opts.Scheme, name

	dataHome := opts.DataHome
	if dataHome == "" {
		if v := os.Getenv("XDG_DATA_HOME"); v != "" && filepath.IsAbs(v) {
			dataHome = v
		} else if home, err := os.UserHomeDir(); err == nil {
			dataHome = filepath.Join(home, ".local", "share")
		}
	}
	if dataHome == "" {
		return res, errors.New("protocol: cannot resolve XDG_DATA_HOME")
	}
	appsDir := filepath.Join(dataHome, "applications")

	path, err := findDesktopEntry(name, appsDir, opts.DataDirs)
	if err != nil {
		return res, err
	}
	res.DesktopPath = path
	entry, err := os.ReadFile(path)
	if err != nil {
		return res, fmt.Errorf("protocol: read %s: %w", path, err)
	}
	text := string(entry)
	if !hasMimeType(text, opts.Scheme) {
		return res, fmt.Errorf("protocol: %s does not declare x-scheme-handler/%s — reinstall Apocrypha", path, opts.Scheme)
	}

	execLine, err := execValue(text)
	if err != nil {
		return res, fmt.Errorf("protocol: %s: %w", path, err)
	}
	program := execProgram(execLine)
	if program == "" {
		return res, fmt.Errorf("protocol: %s has an empty Exec line", path)
	}
	if !filepath.IsAbs(program) {
		p, err := exec.LookPath(program)
		if err != nil {
			return res, fmt.Errorf("protocol: %s: %w", program, err)
		}
		program = p
	}
	if !opts.AllowTemporary {
		if err := installedExecutable(program); err != nil {
			return res, err
		}
	}

	// xdg-utils chokes on Exec paths containing spaces/quotes (the reference's
	// wrapper-script workaround). Use a wrapper whenever the path needs it.
	// A quoted Exec token also trips xdg-settings' naive first-word parser;
	// force the wrapper in that case even when the path is otherwise simple.
	forceWrapper := strings.HasPrefix(strings.TrimSpace(execLine), "\"")
	if needsDesktopEscape(program) || forceWrapper {
		if err := os.MkdirAll(appsDir, 0o755); err != nil {
			return res, fmt.Errorf("protocol: create applications dir: %w", err)
		}
		wrapper := filepath.Join(appsDir, strings.TrimSuffix(name, ".desktop")+"-handler.sh")
		script := "#!/bin/sh\nexec " + shellQuote(program) + " \"$@\"\n"
		if err := os.WriteFile(wrapper, []byte(script), 0o755); err != nil {
			return res, fmt.Errorf("protocol: write wrapper: %w", err)
		}
		res.Wrapper = wrapper
		// A system/foreign entry cannot be edited in place; write a user copy.
		if filepath.Dir(path) != appsDir {
			path = filepath.Join(appsDir, name)
		}
		text = replaceExec(text, wrapper+" %u")
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return res, fmt.Errorf("protocol: update %s: %w", path, err)
		}
		res.DesktopPath = path
	}

	if _, err := runner.Run(ctx, "update-desktop-database", appsDir); err != nil {
		// Desktop-database tools are absent on some minimal systems; the
		// explicit xdg-settings step can still work. Report it as a warning
		// only when the default registration itself succeeds.
		_ = err
	}
	if _, err := runner.Run(ctx, "xdg-settings", "set", "default-url-scheme-handler", opts.Scheme, name); err != nil {
		return res, fmt.Errorf("protocol: set default %s handler: %w", opts.Scheme, err)
	}
	if out, err := runner.Run(ctx, "xdg-mime", "query", "default", "x-scheme-handler/"+opts.Scheme); err == nil {
		if got := strings.TrimSpace(out); got != "" && got != name {
			return res, fmt.Errorf("protocol: default handler is %q, want %q", got, name)
		}
	}
	return res, nil
}

func findDesktopEntry(name, userApps string, dataDirs []string) (string, error) {
	candidates := []string{filepath.Join(userApps, name)}
	if len(dataDirs) == 0 {
		dataDirs = filepath.SplitList(os.Getenv("XDG_DATA_DIRS"))
		if len(dataDirs) == 0 {
			dataDirs = []string{"/usr/local/share", "/usr/share"}
		}
	}
	for _, d := range dataDirs {
		if d == "" {
			continue
		}
		candidates = append(candidates, filepath.Join(d, "applications", name))
	}
	for _, p := range candidates {
		if st, err := os.Stat(p); err == nil && st.Mode().IsRegular() {
			return p, nil
		}
	}
	return "", fmt.Errorf("%w: %s (looked in %s)", ErrNotInstalled, name, strings.Join(candidates, ", "))
}

func hasMimeType(entry, scheme string) bool {
	want := "x-scheme-handler/" + scheme
	for _, line := range strings.Split(entry, "\n") {
		if strings.HasPrefix(line, "MimeType=") {
			for _, v := range strings.Split(strings.TrimPrefix(line, "MimeType="), ";") {
				if strings.EqualFold(strings.TrimSpace(v), want) {
					return true
				}
			}
		}
	}
	return false
}

func execValue(entry string) (string, error) {
	for _, line := range strings.Split(entry, "\n") {
		if strings.HasPrefix(line, "Exec=") {
			return strings.TrimSpace(strings.TrimPrefix(line, "Exec=")), nil
		}
	}
	return "", errors.New("no Exec= line")
}

func replaceExec(entry, exec string) string {
	lines := strings.Split(entry, "\n")
	for i, line := range lines {
		if strings.HasPrefix(line, "Exec=") {
			lines[i] = "Exec=" + exec
			break
		}
	}
	return strings.Join(lines, "\n")
}

// execProgram extracts the executable token, honoring a leading quote.
func execProgram(execLine string) string {
	execLine = strings.TrimSpace(execLine)
	if execLine == "" {
		return ""
	}
	if execLine[0] == '"' {
		var b strings.Builder
		escaped := false
		for i := 1; i < len(execLine); i++ {
			c := execLine[i]
			if escaped {
				b.WriteByte(c)
				escaped = false
				continue
			}
			if c == '\\' {
				escaped = true
				continue
			}
			if c == '"' {
				break
			}
			b.WriteByte(c)
		}
		return b.String()
	}
	if i := strings.IndexAny(execLine, " \t"); i >= 0 {
		return execLine[:i]
	}
	return execLine
}

func needsDesktopEscape(path string) bool {
	return strings.ContainsAny(path, " \t\n\"'`$\\%")
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// installedExecutable rejects an ephemeral `go run`/temp build. Registering
// such a path would clobber a working install (the reference's apphost guard).
func installedExecutable(path string) error {
	clean := filepath.Clean(path)
	tmp := filepath.Clean(os.TempDir())
	if clean == tmp || strings.HasPrefix(clean, tmp+string(filepath.Separator)) ||
		strings.Contains(clean, string(filepath.Separator)+"go-build") {
		return fmt.Errorf("protocol: refusing to register a temporary build (%s) — install Apocrypha first", path)
	}
	st, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("protocol: executable %s: %w", path, err)
	}
	if !st.Mode().IsRegular() {
		return fmt.Errorf("protocol: executable %s is not a regular file", path)
	}
	return nil
}
