// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package library is the content library: added archives/loose files, their
// extracted entry trees, and the delete-safety queries the UI needs.
//
// It ports the behavior of Apocrypha.Library/AddLibraryFileJob.cs and the
// LibraryItem/LibraryFile/LibraryArchive/LibraryArchiveFileEntry model
// (Analysis 02 §2, Analysis 03 §b6): adding a file content-addresses it,
// detects archives by CONTENT (extract.Sniff), stores every entry in CAS, and
// records the archive hierarchy so installers can pattern-match a tree.
//
// Unlike loadouts, library rows are not journaled: the journal is loadout
// history (D5). Deleting a library item releases its cas_refs pins and the
// normal CAS GC reclaims unreferenced blobs (D6).
package library

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/Jeagermeister/Apocrypha.TUI/internal/extract"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/jobs"
	"github.com/Jeagermeister/Apocrypha.TUI/internal/store/cas"
)

// Source values for Item.Source (C# LibraryItem subclasses collapse into a
// string). Only local exists in v1; Nexus/Thunderstore/mod.io arrive with
// their download clients.
const (
	SourceLocal        = "local"
	SourceNexus        = "nexus"
	SourceThunderstore = "thunderstore"
	SourceModIO        = "modio"
)

// ErrNotFound is returned when a library item does not exist.
var ErrNotFound = errors.New("library: item not found")

// Item is one library entry (the C# LibraryItem + LibraryFile + optional
// LibraryArchive marker).
type Item struct {
	ID           int64  `json:"id"`
	Name         string `json:"name"`
	Version      string `json:"version,omitempty"`
	Source       string `json:"source"`
	OriginalPath string `json:"original_path,omitempty"`
	// Nexus source identity (3.6). Empty/zero for local items.
	SourceGame      string    `json:"source_game,omitempty"`
	SourceModID     int64     `json:"source_mod_id,omitempty"`
	SourceFileID    int64     `json:"source_file_id,omitempty"`
	SourcePageURL   string    `json:"source_page_url,omitempty"`
	SourceUpdatedAt int64     `json:"source_updated_at,omitempty"`
	UpdateAvailable bool      `json:"update_available,omitempty"`
	UpdateHidden    bool      `json:"update_hidden,omitempty"`
	SHA256          string    `json:"sha256"`
	Size            int64     `json:"size"`
	IsArchive       bool      `json:"is_archive"`
	CreatedAt       time.Time `json:"created_at"`
}

// UpdateVisible reports whether the update badge should be shown: the site
// has a newer file and the user has not hidden it for this item (the C#
// IModUpdateFilterService semantic, Analysis 03 §b11).
func (it Item) UpdateVisible() bool { return it.UpdateAvailable && !it.UpdateHidden }

// File is one LibraryFile row inside an item. ParentID is nil for the
// top-level file; archive entries point at their containing archive.
type File struct {
	ID        int64  `json:"id"`
	ItemID    int64  `json:"item_id"`
	ParentID  *int64 `json:"parent_id,omitempty"`
	Path      string `json:"path"`
	SHA256    string `json:"sha256"`
	Size      int64  `json:"size"`
	IsArchive bool   `json:"is_archive"`
}

// Usage is one loadout group linked to a library item (the
// LibraryLinkedLoadoutItem analog).
type Usage struct {
	ItemID             int64
	GroupID            int64
	LoadoutID          int64
	LoadoutName        string
	InstallationID     int64
	GameName           string
	OnlyLoadoutForGame bool
}

// Warning is the delete-safety analysis for one item — the
// LibraryItemDeleteWarningDetector categories (Analysis 03 §b15).
type Warning struct {
	Item          Item
	NonPermanent  bool // not guaranteed redownloadable (local / unknown source)
	ManuallyAdded bool // added from the filesystem
	InLoadouts    bool
	Usages        []Usage
}

// TreeNode mirrors the C# LibraryArchiveTree. A file node has File != nil.
type TreeNode struct {
	Path     string // slash path relative to the item root ("" for the root)
	Name     string
	File     *File
	Children []*TreeNode
}

// Store is the library repository over SQLite + CAS.
type Store struct {
	db  *sql.DB
	cas *cas.Store
	tmp *extract.TempManager
}

// New opens the library store. tmpBase is the extraction scratch root (see
// extract.DefaultBaseDir); it must be absolute and writable.
func New(db *sql.DB, c *cas.Store, tmpBase string) (*Store, error) {
	if db == nil || c == nil {
		return nil, errors.New("library: nil db or cas")
	}
	tmp, err := extract.NewTempManager(tmpBase)
	if err != nil {
		return nil, fmt.Errorf("library: temp manager: %w", err)
	}
	return &Store{db: db, cas: c, tmp: tmp}, nil
}

// AddOptions names an added file. Zero values yield the C# defaults:
// Name = the file's base name, Source = local, Version = "".
type AddOptions struct {
	Name    string
	Version string
	Source  string
	// Nexus source identity (3.6).
	SourceGame      string
	SourceModID     int64
	SourceFileID    int64
	SourcePageURL   string
	SourceUpdatedAt int64
	// OriginalPath overrides the filesystem source path (e.g. a Nexus page URL).
	OriginalPath string
}

const maxNestedArchiveDepth = 3

// defaultItemName makes local adds read like mods, not filenames: the
// reference stores the raw file name (AddLibraryFileJob CreateLibraryFile);
// the UI then shows "SkyUI.zip". We trim recognized archive extensions.
func defaultItemName(p string) string {
	base := filepath.Base(p)
	lower := strings.ToLower(base)
	for _, suf := range []string{".tar.gz", ".tar.bz2", ".tar.xz", ".tgz", ".fomod", ".zip", ".7z", ".7zip", ".rar", ".tar", ".gz"} {
		if strings.HasSuffix(lower, suf) {
			return base[:len(base)-len(suf)]
		}
	}
	return base
}

// nestedArchiveExtensions is AddLibraryFileJob.NestedArchiveExtensions
// (:24-30): only these are expanded when found inside an archive. Other
// archive-like content (e.g. a game's own .zip assets) stays a plain file.
var nestedArchiveExtensions = map[string]bool{
	".7z": true, ".rar": true, ".zip": true, ".7zip": true, ".dat": true,
}

// AddFromPath ingests a file (an archive or a loose file) into the library.
// It is the Go port of AddLibraryFileJob.StartAsync + AnalyzeFile
// (:47-137): hash the top file, detect an archive by content, recursively
// hash every entry, and pin every blob with a library cas_ref.
//
// Content work happens before the transaction opens: SQLite has a single
// writer, so walking (and hashing, and zstd-writing) every archive entry
// inside the transaction holds the write lock for the whole walk. A
// multi-thousand-entry modpack can hold it for tens of seconds, and every
// concurrent DB write — another download's ingest, a Nexus metadata upsert —
// then fails with SQLITE_BUSY once busy_timeout (5 s) expires. Staging first
// keeps the transaction to inserts only; a failed stage leaves nothing to
// roll back, and its CAS blobs are unreferenced until the normal GC reclaims
// them (D6).
func (s *Store) AddFromPath(ctx context.Context, filePath string, opts AddOptions) (Item, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	st, err := os.Stat(filePath)
	if err != nil {
		return Item{}, fmt.Errorf("library: %s: %w", filePath, err)
	}
	if !st.Mode().IsRegular() {
		return Item{}, fmt.Errorf("library: %s: not a regular file", filePath)
	}
	if opts.Name == "" {
		opts.Name = defaultItemName(filePath)
	}
	if opts.Source == "" {
		opts.Source = SourceLocal
	}
	jobs.Report(ctx, 0, "hashing "+filepath.Base(filePath))

	topHash, topSize, err := s.cas.IngestFile(ctx, filePath)
	if err != nil {
		return Item{}, err
	}

	// Classify by content before creating rows (C# CheckIfArchiveAsync).
	fsys, format, openErr := extract.Open(filePath)
	isArchive := openErr == nil
	if openErr != nil && !errors.Is(openErr, extract.ErrUnknownFormat) {
		return Item{}, fmt.Errorf("library: inspect %s: %w", filePath, openErr)
	}
	if isArchive {
		defer func() { _ = extract.CloseFS(fsys) }()
	}
	_ = format

	// Stage every archive entry (ingest + nested extraction) OUTSIDE the
	// transaction — see the AddFromPath doc comment.
	var staged []stagedFile
	if isArchive {
		if err := s.stageArchive(ctx, fsys, "", "", 1, &staged); err != nil {
			return Item{}, err
		}
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Item{}, fmt.Errorf("library: begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	original := opts.OriginalPath
	if original == "" {
		original = filePath
	}
	item := Item{
		Name: opts.Name, Version: opts.Version, Source: opts.Source,
		OriginalPath: original, SHA256: topHash.String(), Size: topSize,
		IsArchive: isArchive, CreatedAt: time.Now().UTC(),
		SourceGame: opts.SourceGame, SourceModID: opts.SourceModID,
		SourceFileID: opts.SourceFileID, SourcePageURL: opts.SourcePageURL,
		SourceUpdatedAt: opts.SourceUpdatedAt,
	}
	res, err := tx.ExecContext(ctx,
		`INSERT INTO library_items
		   (name, version, source, original_path, sha256, size, is_archive, created_at,
		    source_game, source_mod_id, source_file_id, source_page_url, source_updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		item.Name, item.Version, item.Source, item.OriginalPath, item.SHA256, item.Size,
		btoi(item.IsArchive), item.CreatedAt.Format(time.RFC3339Nano),
		opts.SourceGame, opts.SourceModID, opts.SourceFileID, opts.SourcePageURL, opts.SourceUpdatedAt)
	if err != nil {
		return Item{}, fmt.Errorf("library: insert item: %w", err)
	}
	item.ID, err = res.LastInsertId()
	if err != nil {
		return Item{}, fmt.Errorf("library: item id: %w", err)
	}
	topID, err := s.insertFileReturningID(ctx, tx, item.ID, nil, filepath.Base(filePath), topHash, topSize, isArchive)
	if err != nil {
		return Item{}, err
	}
	if err := s.cas.AddRefTx(ctx, tx, topHash, "library", strconv.FormatInt(item.ID, 10)); err != nil {
		return Item{}, err
	}
	if err := s.insertStaged(ctx, tx, item.ID, topID, staged); err != nil {
		return Item{}, err
	}
	if err := tx.Commit(); err != nil {
		return Item{}, fmt.Errorf("library: commit: %w", err)
	}
	jobs.Report(ctx, 1, "added "+item.Name)
	return item, nil
}

// stagedFile is one file row whose content is already durable in CAS. Rel is
// item-root-relative; Parent is the staged entry that owns it ("" = the
// item's top-level row).
type stagedFile struct {
	Rel       string
	Parent    string
	Hash      cas.Hash
	Size      int64
	IsArchive bool // nested container, decided by content sniffing
}

// stageArchive ingests every regular file of fsys into CAS and collects the
// rows the transaction will insert. relPrefix is the item-root path of the
// directory fsys represents, parent the staged entry its files belong to
// ("" = the top-level row). Entries come out in walk order, so a parent is
// always staged before its children.
func (s *Store) stageArchive(ctx context.Context, fsys fs.FS, relPrefix, parent string, depth int, out *[]stagedFile) error {
	return fs.WalkDir(fsys, ".", func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if p == "." || d.IsDir() {
			return nil
		}
		if err := jobs.WaitIfPaused(ctx); err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return nil // extract already filters links; belt and braces
		}
		f, err := fsys.Open(p)
		if err != nil {
			return err
		}
		h, size, ingErr := s.cas.Ingest(ctx, f)
		closeErr := f.Close()
		if ingErr != nil {
			return fmt.Errorf("library: ingest %s: %w", p, ingErr)
		}
		if closeErr != nil {
			return fmt.Errorf("library: close %s: %w", p, closeErr)
		}
		rel := path.Join(relPrefix, p)
		idx := len(*out)
		*out = append(*out, stagedFile{Rel: rel, Parent: parent, Hash: h, Size: size})
		if depth >= maxNestedArchiveDepth || !nestedArchiveExtensions[strings.ToLower(path.Ext(p))] {
			return nil
		}
		// The extension only suggests a container; content decides. The
		// reference writes an optimistic is_archive=1 and corrects it after
		// a failed sniff — staged here, the row simply never says archive.
		child, isArchive, cleanup, err := s.openNestedArchive(ctx, h)
		if cleanup != nil {
			defer cleanup()
		}
		if err != nil {
			return fmt.Errorf("library: nested open %s: %w", rel, err)
		}
		if !isArchive {
			return nil
		}
		(*out)[idx].IsArchive = true
		return s.stageArchive(ctx, child, rel, rel, depth+1, out)
	})
}

// openNestedArchive materializes one staged blob to scratch and opens it by
// content. isArchive is false when the content sniffs as no known container
// (the extension lied); cleanup is nil in that case.
func (s *Store) openNestedArchive(ctx context.Context, h cas.Hash) (fs.FS, bool, func(), error) {
	dir, cleanup, err := s.tmp.New()
	if err != nil {
		return nil, false, nil, err
	}
	fail := func(err error) (fs.FS, bool, func(), error) {
		cleanup()
		return nil, false, nil, err
	}
	tmpPath := filepath.Join(dir, "nested")
	out, err := os.Create(tmpPath)
	if err != nil {
		return fail(fmt.Errorf("library: nested temp: %w", err))
	}
	rc, err := s.cas.OpenBlob(ctx, h)
	if err != nil {
		_ = out.Close()
		return fail(err)
	}
	_, copyErr := io.Copy(out, rc)
	_ = rc.Close()
	closeErr := out.Close()
	if copyErr != nil {
		return fail(fmt.Errorf("library: nested copy: %w", copyErr))
	}
	if closeErr != nil {
		return fail(fmt.Errorf("library: nested close: %w", closeErr))
	}
	fsys, _, err := extract.Open(tmpPath)
	if err != nil {
		if errors.Is(err, extract.ErrUnknownFormat) {
			cleanup()
			return nil, false, nil, nil
		}
		return fail(err)
	}
	return fsys, true, func() { _ = extract.CloseFS(fsys); cleanup() }, nil
}

// insertStaged writes the staged rows and their cas refs in walk order, so a
// parent's row id is known before its children need it.
func (s *Store) insertStaged(ctx context.Context, tx *sql.Tx, itemID, topID int64, staged []stagedFile) error {
	if len(staged) == 0 {
		return nil
	}
	ids := map[string]int64{"": topID}
	for _, e := range staged {
		parentID, ok := ids[e.Parent]
		if !ok {
			return fmt.Errorf("library: staged %s: unknown parent %q", e.Rel, e.Parent)
		}
		pid := parentID
		id, err := s.insertFileReturningID(ctx, tx, itemID, &pid, e.Rel, e.Hash, e.Size, e.IsArchive)
		if err != nil {
			return err
		}
		ids[e.Rel] = id
		if err := s.cas.AddRefTx(ctx, tx, e.Hash, "library", strconv.FormatInt(itemID, 10)); err != nil {
			return err
		}
	}
	return nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

func (s *Store) insertFileReturningID(ctx context.Context, tx *sql.Tx, itemID int64, parentID *int64, rel string, h cas.Hash, size int64, isArchive bool) (int64, error) {
	res, err := tx.ExecContext(ctx,
		`INSERT INTO library_files (item_id, parent_id, path, sha256, size, is_archive)
		 VALUES (?, ?, ?, ?, ?, ?)`,
		itemID, parentID, rel, h.String(), size, btoi(isArchive))
	if err != nil {
		return 0, fmt.Errorf("library: insert file %s: %w", rel, err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, fmt.Errorf("library: file id %s: %w", rel, err)
	}
	return id, nil
}

// List returns every item, newest first.
func (s *Store) List(ctx context.Context) ([]Item, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, version, source, original_path, sha256, size, is_archive, created_at,
		        source_game, source_mod_id, source_file_id, source_page_url, source_updated_at, update_available, update_hidden
		 FROM library_items ORDER BY id DESC`)
	if err != nil {
		return nil, fmt.Errorf("library: list: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []Item
	for rows.Next() {
		it, err := scanItem(rows.Scan)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// Get loads one item.
func (s *Store) Get(ctx context.Context, id int64) (Item, error) {
	it, err := scanItem(s.db.QueryRowContext(ctx,
		`SELECT id, name, version, source, original_path, sha256, size, is_archive, created_at,
		        source_game, source_mod_id, source_file_id, source_page_url, source_updated_at, update_available, update_hidden
		 FROM library_items WHERE id = ?`, id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, fmt.Errorf("%w: %d", ErrNotFound, id)
	}
	return it, err
}

func scanItem(scan func(...any) error) (Item, error) {
	var (
		it        Item
		isArchive int
		created   string
	)
	var update int
	var updateHidden int
	if err := scan(&it.ID, &it.Name, &it.Version, &it.Source, &it.OriginalPath,
		&it.SHA256, &it.Size, &isArchive, &created,
		&it.SourceGame, &it.SourceModID, &it.SourceFileID, &it.SourcePageURL,
		&it.SourceUpdatedAt, &update, &updateHidden); err != nil {
		return Item{}, err
	}
	it.IsArchive = isArchive != 0
	it.UpdateAvailable = update != 0
	it.UpdateHidden = updateHidden != 0
	if t, err := time.Parse(time.RFC3339Nano, created); err == nil {
		it.CreatedAt = t
	} else if t, err := time.Parse(time.RFC3339, created); err == nil {
		it.CreatedAt = t
	}
	return it, nil
}

// Files returns every row of one item ordered by path.
func (s *Store) Files(ctx context.Context, itemID int64) ([]File, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, item_id, parent_id, path, sha256, size, is_archive
		 FROM library_files WHERE item_id = ?
		 ORDER BY (parent_id IS NOT NULL), path`, itemID)
	if err != nil {
		return nil, fmt.Errorf("library: files: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []File
	for rows.Next() {
		var (
			f         File
			parent    sql.NullInt64
			isArchive int
		)
		if err := rows.Scan(&f.ID, &f.ItemID, &parent, &f.Path, &f.SHA256, &f.Size, &isArchive); err != nil {
			return nil, fmt.Errorf("library: file row: %w", err)
		}
		if parent.Valid {
			f.ParentID = &parent.Int64
		}
		f.IsArchive = isArchive != 0
		out = append(out, f)
	}
	return out, rows.Err()
}

// Tree builds the item's archive tree (the C# LibraryArchiveTree). The root
// is the top-level file; directory nodes are synthesized from path segments
// (the generic installer matches on directory names, e.g. "Textures"), and
// nested archives are file nodes with their own children.
func (s *Store) Tree(ctx context.Context, itemID int64) (*TreeNode, error) {
	files, err := s.Files(ctx, itemID)
	if err != nil {
		return nil, err
	}
	byID := make(map[int64]*TreeNode, len(files))
	var root *TreeNode
	for i := range files {
		f := &files[i]
		n := &TreeNode{Path: f.Path, Name: path.Base(f.Path), File: f}
		byID[f.ID] = n
		if f.ParentID == nil {
			root = n
		}
	}
	if root == nil {
		return nil, fmt.Errorf("library: item %d has no top file", itemID)
	}
	for i := range files {
		f := &files[i]
		if f.ParentID == nil {
			continue
		}
		parent, ok := byID[*f.ParentID]
		if !ok {
			continue
		}
		rel := f.Path
		if prefix := parent.Path + "/"; strings.HasPrefix(rel, prefix) {
			rel = strings.TrimPrefix(rel, prefix)
		}
		attachPath(parent, rel, byID[f.ID])
	}
	sortTree(root)
	return root, nil
}

// attachPath adds node under parent, synthesizing directory nodes for the
// intermediate segments (dir/file.txt → dir → file.txt).
func attachPath(parent *TreeNode, rel string, node *TreeNode) {
	parts := strings.Split(rel, "/")
	cur := parent
	prefix := parent.Path
	for i, seg := range parts {
		if i == len(parts)-1 {
			node.Name = seg
			cur.Children = append(cur.Children, node)
			return
		}
		if prefix == "" {
			prefix = seg
		} else {
			prefix += "/" + seg
		}
		var dir *TreeNode
		for _, c := range cur.Children {
			if c.File == nil && c.Name == seg {
				dir = c
				break
			}
		}
		if dir == nil {
			dir = &TreeNode{Path: prefix, Name: seg}
			cur.Children = append(cur.Children, dir)
		}
		cur = dir
	}
}

func sortTree(n *TreeNode) {
	sort.Slice(n.Children, func(i, j int) bool { return n.Children[i].Path < n.Children[j].Path })
	for _, c := range n.Children {
		sortTree(c)
	}
}

// Usages lists the loadout groups linked to any of ids (kind=default
// loadouts only — the C# LoadoutsWithLibraryItem visible set).
func (s *Store) Usages(ctx context.Context, ids []int64) ([]Usage, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	placeholders, args := inArgs(ids)
	q := `SELECT g.library_item_id, g.id, l.id, l.name, l.installation_id, gm.display_name
	      FROM groups g
	      JOIN loadouts l ON l.id = g.loadout_id
	      JOIN installations i ON i.id = l.installation_id
	      JOIN games gm ON gm.id = i.game_id
	      WHERE g.library_item_id IN (` + placeholders + `) AND l.kind = 'default'
	      ORDER BY l.id, g.id`
	rows, err := s.db.QueryContext(ctx, q, args...)
	if err != nil {
		return nil, fmt.Errorf("library: usages: %w", err)
	}
	defer func() { _ = rows.Close() }()

	// Count visible loadouts per installation so the UI can say "last
	// loadout for this game" (LibraryItemDeleteWarningDetector's
	// IsOnlyLoadoutForGame).
	counts := map[int64]int{}
	crows, err := s.db.QueryContext(ctx,
		`SELECT installation_id, COUNT(*) FROM loadouts WHERE kind = 'default' GROUP BY installation_id`)
	if err != nil {
		return nil, fmt.Errorf("library: loadout counts: %w", err)
	}
	for crows.Next() {
		var inst int64
		var n int
		if err := crows.Scan(&inst, &n); err != nil {
			_ = crows.Close()
			return nil, err
		}
		counts[inst] = n
	}
	if err := crows.Err(); err != nil {
		_ = crows.Close()
		return nil, fmt.Errorf("library: loadout counts: %w", err)
	}
	_ = crows.Close()

	var out []Usage
	for rows.Next() {
		var u Usage
		if err := rows.Scan(&u.ItemID, &u.GroupID, &u.LoadoutID, &u.LoadoutName, &u.InstallationID, &u.GameName); err != nil {
			return nil, fmt.Errorf("library: usage row: %w", err)
		}
		u.OnlyLoadoutForGame = counts[u.InstallationID] <= 1
		out = append(out, u)
	}
	return out, rows.Err()
}

// Warnings runs the delete-safety analysis for ids (the
// LibraryItemDeleteWarningDetector categories).
func (s *Store) Warnings(ctx context.Context, ids []int64) ([]Warning, error) {
	items := make([]Item, 0, len(ids))
	for _, id := range ids {
		it, err := s.Get(ctx, id)
		if err != nil {
			return nil, err
		}
		items = append(items, it)
	}
	usages, err := s.Usages(ctx, ids)
	if err != nil {
		return nil, err
	}
	byItem := map[int64][]Usage{}
	for _, u := range usages {
		byItem[u.ItemID] = append(byItem[u.ItemID], u)
	}
	out := make([]Warning, 0, len(items))
	for _, it := range items {
		w := Warning{Item: it, Usages: byItem[it.ID]}
		switch it.Source {
		case SourceNexus, SourceThunderstore, SourceModIO:
			// redownloadable
		default:
			w.NonPermanent = true
		}
		w.ManuallyAdded = it.Source == SourceLocal
		w.InLoadouts = len(w.Usages) > 0
		out = append(out, w)
	}
	return out, nil
}

// FindNexus returns the existing item for a Nexus (domain, mod, file) triple.
func (s *Store) FindNexus(ctx context.Context, domain string, modID, fileID int64) (Item, bool, error) {
	it, err := scanItem(s.db.QueryRowContext(ctx,
		`SELECT id, name, version, source, original_path, sha256, size, is_archive, created_at,
		        source_game, source_mod_id, source_file_id, source_page_url, source_updated_at, update_available, update_hidden
		   FROM library_items
		  WHERE source = ? AND source_game = ? AND source_mod_id = ? AND source_file_id = ?`,
		SourceNexus, domain, modID, fileID).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return Item{}, false, nil
	}
	if err != nil {
		return Item{}, false, err
	}
	return it, true, nil
}

// SetUpdateAvailable refreshes the update badge for an item. latest is the
// site's latest_file_update Unix timestamp; an item is outdated when the
// recorded source version predates it.
func (s *Store) SetUpdateAvailable(ctx context.Context, itemID int64, latest int64) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE library_items
		    SET update_available = CASE WHEN source_updated_at > 0 AND source_updated_at < ? THEN 1 ELSE 0 END,
		        update_checked_at = ?
		  WHERE id = ?`,
		latest, time.Now().UTC().Format(time.RFC3339), itemID)
	if err != nil {
		return fmt.Errorf("library: update badge %d: %w", itemID, err)
	}
	return nil
}

// SetUpdateHidden hides or shows the update badge for one item (the C#
// per-mod hide/show updates action). The last comparison timestamp is kept, so
// showing the badge again needs no network check.
func (s *Store) SetUpdateHidden(ctx context.Context, itemID int64, hidden bool) error {
	v := 0
	if hidden {
		v = 1
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE library_items SET update_hidden = ? WHERE id = ?`, v, itemID)
	if err != nil {
		return fmt.Errorf("library: update hidden %d: %w", itemID, err)
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return fmt.Errorf("%w: %d", ErrNotFound, itemID)
	}
	return nil
}

// Remove deletes library rows for ids and releases their CAS pins. The caller
// must remove linked loadout groups first (DeleteLibraryItems does that in
// the app layer) — Remove itself never touches the loadout model.
func (s *Store) Remove(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("library: remove begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	for _, id := range ids {
		if _, err := tx.ExecContext(ctx, `DELETE FROM library_files WHERE item_id = ?`, id); err != nil {
			return fmt.Errorf("library: remove files %d: %w", id, err)
		}
		if _, err := s.cas.ReleaseAllRefsTx(ctx, tx, "library", strconv.FormatInt(id, 10)); err != nil {
			return fmt.Errorf("library: release pins %d: %w", id, err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM library_items WHERE id = ?`, id); err != nil {
			return fmt.Errorf("library: remove item %d: %w", id, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("library: remove commit: %w", err)
	}
	return nil
}

// CleanupTemp removes any live extraction scratch directories.
func (s *Store) CleanupTemp() error { return s.tmp.CleanupAll() }

func inArgs(ids []int64) (string, []any) {
	parts := make([]string, len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		parts[i] = "?"
		args[i] = id
	}
	return strings.Join(parts, ","), args
}

// CopyBlobTo writes a blob to w (installer/test convenience; also used by the
// nested-archive pass when we need a seekable file).
func (s *Store) CopyBlobTo(ctx context.Context, h cas.Hash, w io.Writer) error {
	rc, err := s.cas.OpenBlob(ctx, h)
	if err != nil {
		return err
	}
	defer func() { _ = rc.Close() }()
	_, err = io.Copy(w, rc)
	return err
}
