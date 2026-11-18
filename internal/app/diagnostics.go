// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

package app

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/diagnosis"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/domain/game"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/games/bannerlord"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/games/bethesda"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/platform/linux"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/sync/executor"
)

// Diagnose runs the health-check emitters (wireframe 11) and returns the
// severity-sorted report. All checks are read-only; slow probes (the
// executable-in-use /proc scan, xdg-mime) are expected to run off the UI
// goroutine. Errors inside one emitter never abort the report — a broken check
// becomes an error entry, not a broken screen.
func (s *Services) Diagnose(ctx context.Context, installationID, loadoutID int64) diagnosis.Report {
	started := time.Now()
	var out []diagnosis.Diagnostic
	out = append(out, s.diagnoseStorage()...)
	out = append(out, s.diagnoseDatabase(ctx)...)
	out = append(out, s.diagnoseInstallation(ctx, installationID)...)
	out = append(out, s.diagnoseLoadout(ctx, installationID, loadoutID)...)
	out = append(out, s.diagnoseNexus(ctx)...)
	out = append(out, s.diagnoseProtocol(ctx)...)
	out = append(out, s.diagnoseProtontricks()...)
	out = append(out, s.diagnoseDownloads()...)
	out = append(out, s.diagnoseGame(ctx, installationID, loadoutID)...)
	diagnosis.Sort(out)
	return diagnosis.Report{Entries: out, GeneratedAt: started, Duration: time.Since(started)}
}

// diagnoseGame runs the Creation Engine emitters (backlog 4.5): missing and
// disabled masters, the save-breaking load-order change, and the engine
// archive limit. The emitters are pure (internal/games/bethesda/emitters.go);
// this gathers their facts. A broken check becomes an error entry, never a
// broken report (the Diagnose contract).
func (s *Services) diagnoseGame(ctx context.Context, installationID, loadoutID int64) []diagnosis.Diagnostic {
	const src = "games"
	if loadoutID == 0 {
		return nil
	}
	inst, g, err := s.installationGame(ctx, installationID)
	if err != nil {
		return []diagnosis.Diagnostic{gameDiagErr(src, "Game diagnostics unavailable",
			"The installation lookup failed:\n  "+err.Error())}
	}
	if g.ModuleRoots != nil {
		// Module-folder game: the module dependency emitters.
		return s.diagnoseBannerlord(ctx, inst, loadoutID)
	}
	if g.PluginsFile == "" {
		return nil // not a Creation Engine game — no plugin diagnostics
	}
	desired, err := s.DesiredProvider()(ctx, loadoutID)
	if err != nil {
		return []diagnosis.Diagnostic{gameDiagErr(src, "Game diagnostics unavailable",
			"The loadout's desired files could not be listed:\n  "+err.Error())}
	}

	var out []diagnosis.Diagnostic
	facts, warns := s.gamePluginFacts(ctx, inst, loadoutID, desired)
	out = append(out, warns...)

	if ds, err := bethesda.DiagnoseMasters(facts); err != nil {
		out = append(out, gameDiagErr(src, "Master check failed", err.Error()))
	} else {
		out = append(out, ds...)
	}
	if ds, err := s.diagnoseSaveBreaking(ctx, loadoutID, inst, g); err != nil {
		out = append(out, gameDiagErr(src, "Save check failed", err.Error()))
	} else {
		out = append(out, ds...)
	}
	stems, archives := gameArchiveFacts(desired)
	if ds, err := bethesda.DiagnoseArchives(stems, archives, g.MaxGeneralArchives,
		s.gameBuffoutState(ctx, inst, desired)); err != nil {
		out = append(out, gameDiagErr(src, "Archive-limit check failed", err.Error()))
	} else {
		out = append(out, ds...)
	}
	return out
}

// gameDiagErr builds the "broken check" error entry.
func gameDiagErr(src, title, detail string) diagnosis.Diagnostic {
	return diagnosis.Diagnostic{Severity: diagnosis.Error, Source: src, Title: title, Detail: detail}
}

// diagnoseBannerlord runs the module dependency emitters over the loadout,
// the game folder and the Steam Workshop content (spec:
// BannerlordDiagnosticEmitter.cs). A broken check becomes an error entry,
// never a broken report.
func (s *Services) diagnoseBannerlord(ctx context.Context, inst game.InstallationRecord, loadoutID int64) []diagnosis.Diagnostic {
	const src = "games"
	cands, order, err := s.bannerlordCandidates(ctx, inst, loadoutID)
	if err != nil {
		return []diagnosis.Diagnostic{gameDiagErr(src, "Module manifests unreadable",
			"The module manifests could not be read:\n  "+err.Error())}
	}
	ds, err := bannerlord.Diagnose(cands, order, bannerlordGameVersion(inst.Path))
	if err != nil {
		return []diagnosis.Diagnostic{gameDiagErr(src, "Module check failed", err.Error())}
	}
	return ds
}

// gamePluginFacts gathers the loadout's Data/-level plugins (every item, with
// the deployed winners marked) and parses each deployed header for its master
// references. An unreadable header becomes an info entry — never silent.
func (s *Services) gamePluginFacts(ctx context.Context, inst game.InstallationRecord, loadoutID int64, desired []executor.DesiredFile) ([]bethesda.PluginFact, []diagnosis.Diagnostic) {
	byName := map[string]int{}
	var facts []bethesda.PluginFact
	add := func(name, group string) int {
		key := strings.ToLower(name)
		if i, ok := byName[key]; ok {
			if facts[i].Group == "" {
				facts[i].Group = group
			}
			return i
		}
		byName[key] = len(facts)
		facts = append(facts, bethesda.PluginFact{Name: name, Group: group})
		return len(facts) - 1
	}

	var warns []diagnosis.Diagnostic
	// Every loadout item file at Data/<plugin> (the C# pluginsInLoadout,
	// MissingMasterEmitter.cs:46-58) — enabled or not.
	groups, err := s.Loadouts.Groups(ctx, loadoutID)
	if err != nil {
		warns = append(warns, gameDiagErr("games", "Loadout items unavailable", err.Error()))
	}
	for _, grp := range groups {
		items, err := s.Loadouts.Items(ctx, grp.ID)
		if err != nil {
			continue
		}
		for _, it := range items {
			files, err := s.Loadouts.ItemFiles(ctx, it.ID)
			if err != nil {
				continue
			}
			for _, f := range files {
				if name, ok := bethesda.PluginEntryName(f.TargetPath); ok {
					add(name, grp.Name)
				}
			}
		}
	}

	// Deployed winners (the sync-tree view): parse their headers.
	for _, f := range desired {
		name, ok := bethesda.PluginEntryName(f.Path)
		if !ok || f.Deleted {
			continue
		}
		i := add(name, "")
		facts[i].Deployed = true
		r, err := s.pluginContent(ctx, inst, f)
		if err != nil {
			warns = append(warns, diagnosis.Diagnostic{Severity: diagnosis.Info, Source: "games",
				Title:  "Plugin header unreadable: " + name,
				Detail: "No content for " + f.Path + ":\n  " + err.Error() + "\n\nThe master check skipped this plugin."})
			continue
		}
		hdr, err := bethesda.ParsePluginHeader(name, r)
		_ = r.Close()
		if err != nil {
			warns = append(warns, diagnosis.Diagnostic{Severity: diagnosis.Info, Source: "games",
				Title:  "Plugin header unreadable: " + name,
				Detail: err.Error() + "\n\nThe master check skipped this plugin."})
			continue
		}
		masters := make([]string, 0, len(hdr.Masters))
		for _, m := range hdr.Masters {
			masters = append(masters, m.Name)
		}
		facts[i].Masters = masters
	}
	return facts, warns
}

// diagnoseSaveBreaking reports the appear/disappear plugin change against
// the saves on disk (SaveBreakingChangeEmitter.cs:37-73). The diff supplies
// the change sets: Added/Removed only — a content change keeps the position.
func (s *Services) diagnoseSaveBreaking(ctx context.Context, loadoutID int64, inst game.InstallationRecord, g *game.Game) ([]diagnosis.Diagnostic, error) {
	saves := countSaves(gameSavesPath(inst, g))
	if saves == 0 {
		return nil, nil // no saves to break
	}
	diff, err := s.DiffLoadout(ctx, loadoutID)
	if err != nil {
		return nil, err
	}
	var added, removed []string
	for _, e := range diff {
		name, ok := bethesda.PluginEntryName(e.Path)
		if !ok {
			continue
		}
		switch e.Change {
		case executor.ChangeAdded:
			added = append(added, name)
		case executor.ChangeRemoved:
			removed = append(removed, name)
		}
	}
	return bethesda.DiagnoseSaveBreaking(added, removed, saves)
}

// gameSavesPath resolves the game's saves directory (Preferences/Saves,
// SaveBreakingChangeEmitter.cs:28) through the Proton-aware resolver.
func gameSavesPath(inst game.InstallationRecord, g *game.Game) string {
	home, _ := os.UserHomeDir()
	gog := strings.EqualFold(string(inst.Store), "gog") // detection yields Steam only today
	return filepath.Join(bethesda.PreferencesLocation("", home, inst.ProtonPrefix, g.PreferencesDir, gog), "Saves")
}

// countSaves counts save files (non-recursive). A missing or unreadable
// folder counts as 0 — the check must never break the report
// (SaveBreakingChangeEmitter.cs:96-103).
func countSaves(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			n++
		}
	}
	return n
}

// gameArchiveFacts collects the deployed Data/-level plugin stems and archive
// names (EngineLimitsEmitter.cs:67-83 — the same winning-file view
// PluginsFile writes from, so the count matches what the engine loads).
func gameArchiveFacts(desired []executor.DesiredFile) (stems, archives []string) {
	for _, f := range desired {
		if f.Deleted {
			continue
		}
		if name, ok := bethesda.PluginEntryName(f.Path); ok {
			stems = append(stems, strings.TrimSuffix(name, path.Ext(name)))
			continue
		}
		i := strings.LastIndexByte(f.Path, '/')
		if i < 0 || !strings.EqualFold(f.Path[:i], "Data") {
			continue
		}
		switch strings.ToLower(path.Ext(f.Path)) {
		case ".bsa", ".ba2":
			archives = append(archives, path.Base(f.Path))
		}
	}
	return stems, archives
}

// gameBuffoutState reads the deployed Buffout 4 config
// (EngineLimitsEmitter.cs:123-158: an unreadable config counts as absent).
func (s *Services) gameBuffoutState(ctx context.Context, inst game.InstallationRecord, desired []executor.DesiredFile) bethesda.BuffoutState {
	const buffoutPath = "Data/F4SE/Plugins/Buffout4/config.toml"
	for _, f := range desired {
		if f.Deleted || !strings.EqualFold(f.Path, buffoutPath) {
			continue
		}
		r, err := s.pluginContent(ctx, inst, f)
		if err != nil {
			return bethesda.BuffoutState{}
		}
		content, err := io.ReadAll(r)
		_ = r.Close()
		if err != nil {
			return bethesda.BuffoutState{}
		}
		return bethesda.ParseBuffoutConfig(string(content))
	}
	return bethesda.BuffoutState{}
}

// diagnoseStorage checks the data/config locations and free space.
func (s *Services) diagnoseStorage() []diagnosis.Diagnostic {
	paths := s.app.Config.Paths
	src := "storage"
	var out []diagnosis.Diagnostic

	if info, err := os.Stat(paths.DataDir); err != nil || !info.IsDir() {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Error, Source: src,
			Title:  "Data directory is missing",
			Detail: "The datastore, CAS blobs and archives live at:\n  " + paths.DataDir + "\n\nStart the app once to recreate it, or fix data_dir in the config.",
		})
	} else {
		// Write probe: the app needs to create the DB/WAL and CAS blobs here.
		if f, err := os.CreateTemp(paths.DataDir, ".diag-*"); err != nil {
			out = append(out, diagnosis.Diagnostic{
				Severity: diagnosis.Error, Source: src,
				Title:  "Data directory is not writable",
				Detail: fmt.Sprintf("Could not create a file in %s:\n  %v\n\nCheck ownership/permissions; the datastore cannot commit without write access.", paths.DataDir, err),
			})
		} else {
			name := f.Name()
			_ = f.Close()
			_ = os.Remove(name)
		}

		var st syscall.Statfs_t
		if err := syscall.Statfs(paths.DataDir, &st); err == nil {
			free := uint64(st.Bavail) * uint64(st.Bsize)
			switch {
			case free < 128<<20:
				out = append(out, diagnosis.Diagnostic{
					Severity: diagnosis.Error, Source: src,
					Title:  "Very little free disk space",
					Detail: fmt.Sprintf("%s has %s free. Sync needs room for CAS backups and archives (delete items from the Library, or free space).", paths.DataDir, humanBytes(int64(free))),
				})
			case free < 1<<30:
				out = append(out, diagnosis.Diagnostic{
					Severity: diagnosis.Warn, Source: src,
					Title:  "Low free disk space",
					Detail: fmt.Sprintf("%s has %s free; keep at least 1 GB for backups and archives.", paths.DataDir, humanBytes(int64(free))),
				})
			default:
				out = append(out, diagnosis.Diagnostic{
					Severity: diagnosis.Info, Source: src,
					Title:  fmt.Sprintf("Storage healthy — %s free", humanBytes(int64(free))),
					Detail: "Data: " + paths.DataDir + "\nConfig: " + paths.ConfigDir + "\nState: " + paths.StateDir,
				})
			}
		}
	}

	cfgFile := filepath.Join(paths.ConfigDir, "config.toml")
	if _, err := os.Stat(cfgFile); err != nil {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: "config",
			Title:  "No config file — defaults active",
			Detail: "Settings are running on built-in defaults.\nChange one in Settings to create\n  " + cfgFile,
		})
	} else {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: "config",
			Title:  "Config loaded",
			Detail: cfgFile,
		})
	}
	return out
}

// diagnoseDatabase checks the schema, journal and CAS bookkeeping.
func (s *Services) diagnoseDatabase(ctx context.Context) []diagnosis.Diagnostic {
	var out []diagnosis.Diagnostic
	db := s.app.DB.SQL()

	var migrations int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM schema_migrations`).Scan(&migrations); err != nil {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Error, Source: "database",
			Title:  "Schema bookkeeping unreadable",
			Detail: fmt.Sprintf("schema_migrations query failed:\n  %v", err),
		})
	} else {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: "database",
			Title:  fmt.Sprintf("Schema current — %d migrations applied", migrations),
			Detail: "SQLite datastore: " + filepath.Join(s.app.Config.Paths.DataDir, "apocrypha.db"),
		})
	}

	var refs, blobs int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*), COUNT(DISTINCT sha256) FROM cas_refs`).Scan(&refs, &blobs); err != nil {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Error, Source: "cas",
			Title:  "CAS reference table unreadable",
			Detail: fmt.Sprintf("cas_refs query failed:\n  %v", err),
		})
	} else {
		sev, title := diagnosis.Info, fmt.Sprintf("CAS healthy — %d refs across %d blobs", refs, blobs)
		detail := "Blob store: " + s.app.CAS.Root()
		if info, err := os.Stat(s.app.CAS.Root()); err != nil || !info.IsDir() {
			sev, title = diagnosis.Error, "CAS blob store is missing"
			detail += "\n\nThe reference table exists but the blob directory does not; backups/restores will fail."
		}
		out = append(out, diagnosis.Diagnostic{Severity: sev, Source: "cas", Title: title, Detail: detail})
	}

	revs, err := s.Revisions(ctx)
	if err != nil {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Error, Source: "journal",
			Title:  "Journal unreadable",
			Detail: fmt.Sprintf("ListRevisions failed:\n  %v", err),
		})
	} else if len(revs) > 0 {
		head := revs[len(revs)-1]
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: "journal",
			Title:  fmt.Sprintf("Journal healthy — %d revisions", len(revs)),
			Detail: fmt.Sprintf("Newest: r%d %q\nCreated: %s", head.ID, head.Label, head.CreatedAt.Local().Format("2006-01-02 15:04")),
		})
	} else {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: "journal",
			Title:  "Journal empty",
			Detail: "No revisions yet — manage a game or create a loadout to start history.",
		})
	}
	return out
}

// diagnoseInstallation checks the game folder, Proton prefix and BepInEx
// loader layout, plus the executable-in-use probe.
func (s *Services) diagnoseInstallation(ctx context.Context, installationID int64) []diagnosis.Diagnostic {
	if installationID == 0 {
		return []diagnosis.Diagnostic{{
			Severity: diagnosis.Info, Source: "installation",
			Title:  "No installation context",
			Detail: "Open a game or loadout first (F5 on Game/Mods/Revisions) for installation checks.",
		}}
	}
	rec, ok, err := s.Games.Get(ctx, installationID)
	if err != nil {
		return []diagnosis.Diagnostic{{Severity: diagnosis.Error, Source: "installation", Title: "Installation record unreadable", Detail: err.Error()}}
	}
	if !ok {
		return []diagnosis.Diagnostic{{Severity: diagnosis.Error, Source: "installation", Title: "Installation no longer exists", Detail: fmt.Sprintf("Installation %d is not in the datastore (was it unmanaged?).", installationID)}}
	}
	src := rec.Name
	var out []diagnosis.Diagnostic

	if info, err := os.Stat(rec.Path); err != nil || !info.IsDir() {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Error, Source: src,
			Title:  "Game folder is missing",
			Detail: "Expected installation at:\n  " + rec.Path + "\n\nReinstall the game, or unmanage this installation from the Game screen.",
		})
	}

	switch rec.TargetOS {
	case game.OSWindows:
		detail := "Windows depot running under Proton."
		if rec.ProtonPrefix == "" {
			out = append(out, diagnosis.Diagnostic{
				Severity: diagnosis.Warn, Source: src,
				Title:  "No Proton prefix recorded",
				Detail: detail + "\n\nWithout a prefix, registry patches and BepInEx injection cannot be verified.",
			})
		} else {
			if info, err := os.Stat(rec.ProtonPrefix); err != nil || !info.IsDir() {
				out = append(out, diagnosis.Diagnostic{
					Severity: diagnosis.Warn, Source: src,
					Title:  "Proton prefix directory is missing",
					Detail: "Recorded prefix:\n  " + rec.ProtonPrefix + "\n\nLaunch the game once so Steam recreates it.",
				})
			} else {
				out = append(out, diagnosis.Diagnostic{
					Severity: diagnosis.Info, Source: src,
					Title:  "Proton prefix present",
					Detail: rec.ProtonPrefix,
				})
			}
		}
	default:
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: src,
			Title:  "Native Linux install",
			Detail: "Target OS: linux",
		})
	}

	if g := game.ByGameID(rec.GameID); g != nil {
		if g.Module == game.ModuleBepInEx {
			out = append(out, s.diagnoseBepInEx(rec)...)
		}
		if g.PrimaryFile != "" && rec.Path != "" {
			exe := filepath.Join(rec.Path, g.PrimaryFile)
			inUse, probeErr := executor.ProbeExecutableInUse(exe)
			switch {
			case probeErr != nil:
				out = append(out, diagnosis.Diagnostic{
					Severity: diagnosis.Info, Source: src,
					Title:  "Could not probe the game executable",
					Detail: fmt.Sprintf("probe %s: %v", exe, probeErr),
				})
			case inUse:
				out = append(out, diagnosis.Diagnostic{
					Severity: diagnosis.Warn, Source: src,
					Title:  "Game is running — apply is blocked",
					Detail: "The main executable is mapped by a running process:\n  " + exe + "\n\nClose the game before applying so the sync can replace files safely.",
				})
			}
		}
	}
	return out
}

// diagnoseBepInEx verifies the root loader layout and the Proton DLL override.
func (s *Services) diagnoseBepInEx(rec game.InstallationRecord) []diagnosis.Diagnostic {
	src := rec.Name
	required := []string{
		"winhttp.dll",
		"doorstop_config.ini",
		filepath.Join("BepInEx", "core", "BepInEx.Preloader.dll"),
	}
	var missing []string
	for _, rel := range required {
		if _, err := os.Stat(filepath.Join(rec.Path, rel)); err != nil {
			missing = append(missing, rel)
		}
	}
	var out []diagnosis.Diagnostic
	if len(missing) > 0 {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Error, Source: src,
			Title: "BepInEx loader is not installed at the game root",
			Detail: "Missing:\n  " + strings.Join(missing, "\n  ") +
				"\n\nInstall the BepInEx pack, or repair it with:\n  apocrypha library reinstall <item> --loadout <loadout> --apply",
		})
	} else {
		plugins := countFiles(filepath.Join(rec.Path, "BepInEx", "plugins"))
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: src,
			Title:  fmt.Sprintf("BepInEx loader present — %d plugin file(s)", plugins),
			Detail: "Root layout: winhttp.dll, doorstop_config.ini, BepInEx/core/BepInEx.Preloader.dll",
		})
	}
	if rec.ProtonPrefix != "" {
		set, err := linux.HasWinhttpOverride(rec.ProtonPrefix)
		switch {
		case err != nil:
			out = append(out, diagnosis.Diagnostic{
				Severity: diagnosis.Info, Source: src,
				Title:  "winhttp override unverified",
				Detail: fmt.Sprintf("Could not read the prefix user.reg:\n  %v", err),
			})
		case !set:
			out = append(out, diagnosis.Diagnostic{
				Severity: diagnosis.Warn, Source: src,
				Title:  "winhttp DLL override is not set",
				Detail: "BepInEx needs \"winhttp\"=\"native,builtin\" in the Proton prefix. It is set automatically on the next managed launch; or run a dry-run launch now.",
			})
		default:
			out = append(out, diagnosis.Diagnostic{
				Severity: diagnosis.Info, Source: src,
				Title:  "winhttp DLL override set",
				Detail: "user.reg has \"winhttp\"=\"native,builtin\".",
			})
		}
	}
	return out
}

// diagnoseLoadout reports loadout shape, pending changes and sync markers.
func (s *Services) diagnoseLoadout(ctx context.Context, installationID, loadoutID int64) []diagnosis.Diagnostic {
	if loadoutID == 0 {
		return []diagnosis.Diagnostic{{
			Severity: diagnosis.Info, Source: "loadout",
			Title:  "No loadout context",
			Detail: "Open a loadout for item counts, pending changes and applied-state checks.",
		}}
	}
	lo, ok, err := s.Loadouts.Get(ctx, loadoutID)
	if err != nil {
		return []diagnosis.Diagnostic{{Severity: diagnosis.Error, Source: "loadout", Title: "Loadout unreadable", Detail: err.Error()}}
	}
	if !ok {
		return []diagnosis.Diagnostic{{Severity: diagnosis.Error, Source: "loadout", Title: "Loadout no longer exists", Detail: fmt.Sprintf("Loadout %d is gone (deleted or unmanaged).", loadoutID)}}
	}
	src := lo.Name
	var out []diagnosis.Diagnostic

	groups, _ := s.Loadouts.Groups(ctx, lo.ID)
	items := 0
	for _, grp := range groups {
		if list, err := s.Loadouts.Items(ctx, grp.ID); err == nil {
			items += len(list)
		}
	}

	pending, pendingKnown := 0, true
	if diff, err := s.DiffLoadout(ctx, lo.ID); err != nil {
		pendingKnown = false
	} else {
		for _, e := range diff {
			if e.Change != executor.ChangeNone {
				pending++
			}
		}
	}
	switch {
	case !pendingKnown:
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Warn, Source: src,
			Title:  "Pending changes could not be computed",
			Detail: "The diff projection failed; the loadout's on-disk state is unknown. Re-open the loadout or re-apply to recompute.",
		})
	case pending > 0:
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: src,
			Title:  fmt.Sprintf("%d pending change(s) — apply from Mods", pending),
			Detail: fmt.Sprintf("%d group(s), %d item(s).\nPress a on the Mods screen (or F9) to write the loadout to disk.", len(groups), items),
		})
	default:
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: src,
			Title:  fmt.Sprintf("In sync — %d group(s), %d item(s)", len(groups), items),
			Detail: "No pending changes; the game folder matches the applied state.",
		})
	}

	if installationID != 0 {
		st, err := s.SyncState.Get(ctx, installationID)
		if err == nil {
			if st.SwitchInProgressLoadoutID != nil {
				out = append(out, diagnosis.Diagnostic{
					Severity: diagnosis.Warn, Source: src,
					Title:  "Interrupted apply marker present",
					Detail: "A previous switch did not finish. The next apply recovers the game folder automatically; do not edit it by hand.",
				})
			}
			if st.LastSyncedTx > 0 {
				out = append(out, diagnosis.Diagnostic{
					Severity: diagnosis.Info, Source: src,
					Title:  fmt.Sprintf("Applied at r%d", st.LastSyncedTx),
					Detail: "sync_state.last_synced_tx for this installation.",
				})
			}
		}
	}
	return out
}

// diagnoseNexus reports session and rate-budget state.
func (s *Services) diagnoseNexus(ctx context.Context) []diagnosis.Diagnostic {
	var out []diagnosis.Diagnostic
	src := "nexus"
	st, err := s.NexusAuth.Status(ctx)
	switch {
	case err != nil:
		out = append(out, diagnosis.Diagnostic{Severity: diagnosis.Warn, Source: src, Title: "Nexus session unreadable", Detail: err.Error()})
	case st.Expired:
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Warn, Source: src,
			Title:  "Nexus session expired",
			Detail: "Log in again from the palette (Nexus: Log in…) to keep premium/free downloads working.",
		})
	case st.LoggedIn:
		detail := "OAuth session active."
		if !st.ExpiresAt.IsZero() {
			detail += "\nAccess token expires: " + st.ExpiresAt.Local().Format("2006-01-02 15:04")
		}
		out = append(out, diagnosis.Diagnostic{Severity: diagnosis.Info, Source: src, Title: "Nexus logged in", Detail: detail})
	case st.APIKeySet:
		out = append(out, diagnosis.Diagnostic{Severity: diagnosis.Info, Source: src, Title: "Nexus API key configured",
			Detail: "API-key mode: downloads use the free NXM lane."})
	default:
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: src,
			Title:  "Nexus not logged in",
			Detail: "Browsing Nexus links will prompt for login. An API key or OAuth session is needed to download mods.",
		})
	}
	if rate := s.NexusAPI.Traffic.Snapshot(); rate.Seen {
		if rate.HourlyRemaining >= 0 && rate.HourlyRemaining < 25 {
			out = append(out, diagnosis.Diagnostic{
				Severity: diagnosis.Warn, Source: src,
				Title:  fmt.Sprintf("Nexus rate budget low — %d/%d this hour", rate.HourlyRemaining, rate.HourlyLimit),
				Detail: "Wait for the hourly window to reset before bulk downloads/updates.",
			})
		} else if rate.HourlyRemaining >= 0 {
			out = append(out, diagnosis.Diagnostic{
				Severity: diagnosis.Info, Source: src,
				Title:  fmt.Sprintf("Nexus rate budget %d/%d this hour", rate.HourlyRemaining, rate.HourlyLimit),
				Detail: "Tracked from x-rl-* response headers.",
			})
		}
	}
	return out
}

// diagnoseProtocol checks which desktop entry owns nxm://.
func (s *Services) diagnoseProtocol(ctx context.Context) []diagnosis.Diagnostic {
	src := "protocol"
	path, err := exec.LookPath("xdg-mime")
	if err != nil {
		return []diagnosis.Diagnostic{{Severity: diagnosis.Info, Source: src, Title: "xdg-mime not found",
			Detail: "nxm:// association needs xdg-utils; browser handoff is unavailable without it."}}
	}
	out, err := exec.CommandContext(ctx, path, "query", "default", "x-scheme-handler/nxm").Output()
	if err != nil {
		return []diagnosis.Diagnostic{{Severity: diagnosis.Warn, Source: src, Title: "nxm:// handler unknown",
			Detail: fmt.Sprintf("xdg-mime query failed:\n  %v\n\nRun `apocrypha associate-nxm` to (re)register.", err)}}
	}
	handler := strings.TrimSpace(string(out))
	switch {
	case handler == "":
		return []diagnosis.Diagnostic{{Severity: diagnosis.Warn, Source: src, Title: "No nxm:// handler registered",
			Detail: "Browsers cannot hand Nexus downloads to Apocrypha.\nRun:\n  apocrypha associate-nxm"}}
	case !strings.Contains(strings.ToLower(handler), "apocrypha"):
		return []diagnosis.Diagnostic{{Severity: diagnosis.Warn, Source: src, Title: "nxm:// is handled by " + handler,
			Detail: "Another application owns the scheme (possibly the old .NET app).\nRun `apocrypha associate-nxm` to claim it explicitly."}}
	default:
		return []diagnosis.Diagnostic{{Severity: diagnosis.Info, Source: src, Title: "nxm:// → " + handler,
			Detail: "Browser → single-instance handoff is registered."}}
	}
}

// diagnoseProtontricks reports the optional protontricks tool. The app does
// not require it today: the only Proton mutation (BepInEx's winhttp override)
// is a direct user.reg patch, so no winetricks-style wrapping is needed.
func (s *Services) diagnoseProtontricks() []diagnosis.Diagnostic {
	src := "protontricks"
	pt, ok := linux.FindProtontricks()
	if !ok {
		return []diagnosis.Diagnostic{{
			Severity: diagnosis.Info, Source: src,
			Title:  "protontricks not installed (not required)",
			Detail: "Current Proton fixes are direct (BepInEx winhttp is patched in user.reg).\nInstall protontricks only if you use it for other game tools.",
		}}
	}
	kind := "native"
	if pt.Flatpak {
		kind = "flatpak"
	}
	return []diagnosis.Diagnostic{{
		Severity: diagnosis.Info, Source: src,
		Title:  "protontricks available — " + kind,
		Detail: pt.Path + "\nDetected for support/advanced tooling; Apocrypha does not wrap it for the current flows.",
	}}
}

// diagnoseDownloads summarizes transfer state.
func (s *Services) diagnoseDownloads() []diagnosis.Diagnostic {
	rows := s.Downloads.List()
	active, failed := 0, 0
	var failedNames []string
	for _, d := range rows {
		switch d.Status {
		case "running", "queued", "paused", "resolving":
			active++
		case "failed":
			failed++
			if len(failedNames) < 5 {
				failedNames = append(failedNames, d.Name)
			}
		}
	}
	var out []diagnosis.Diagnostic
	if failed > 0 {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Warn, Source: "downloads",
			Title:  fmt.Sprintf("%d failed download(s)", failed),
			Detail: "Failed: " + strings.Join(failedNames, ", ") + "\n\nResume or retry them from the Downloads screen.",
		})
	}
	if active > 0 {
		out = append(out, diagnosis.Diagnostic{
			Severity: diagnosis.Info, Source: "downloads",
			Title:  fmt.Sprintf("%d active download(s)", active),
			Detail: "Transfers continue in the background; progress is on ctrl+J and the status line.",
		})
	}
	if len(out) == 0 {
		out = append(out, diagnosis.Diagnostic{Severity: diagnosis.Info, Source: "downloads", Title: "No active or failed downloads"})
	}
	return out
}

// humanBytes renders a byte count with one decimal from MB up.
func humanBytes(n int64) string {
	switch {
	case n < 1024:
		return fmt.Sprintf("%d B", n)
	case n < 1024*1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	case n < 1024*1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	default:
		return fmt.Sprintf("%.1f GB", float64(n)/(1024*1024*1024))
	}
}

// countFiles counts regular files under dir (recursively); missing dirs are 0.
func countFiles(dir string) int {
	n := 0
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			n++
		}
		return nil
	})
	return n
}
