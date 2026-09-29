// SPDX-License-Identifier: GPL-3.0-only
// Copyright (C) 2026 Apocrypha.TUI contributors

// Package deps pins the third-party dependencies required by Phase 0 packages while
// they are developed in parallel, so that `go mod tidy` cannot drop them before real
// imports exist. Each blank import is removed as its consuming package lands; delete
// this package entirely when the last one goes.
package deps

import (
	_ "github.com/bodgit/sevenzip"
	_ "github.com/klauspost/compress/zstd"
	_ "github.com/nwaples/rardecode/v2"
	_ "github.com/pelletier/go-toml/v2"
	_ "modernc.org/sqlite"
)
