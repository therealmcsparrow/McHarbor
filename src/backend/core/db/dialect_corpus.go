// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package db

import (
	"strings"
	"sync"
)

// noted extends the embedded corpus with migration sets that live outside it, so
// a plugin's `CREATE INDEX` on a TEXT column declared in an earlier statement or
// file widens that column exactly as a core one is widened.
var noted = struct {
	sync.RWMutex
	keyed   map[string]bool
	indexes map[string]string
	renames map[string]string
}{keyed: map[string]bool{}, indexes: map[string]string{}, renames: map[string]string{}}

// NoteMigrationCorpus adds an external migration set to what the translator knows
// about keyed columns, index tables and table renames, before any file of it runs.
func NoteMigrationCorpus(sqlTexts ...string) {
	noted.Lock()
	defer noted.Unlock()
	for _, body := range sqlTexts {
		collectKeyedColumns(body, noted.keyed)
		for _, m := range indexNameRE.FindAllStringSubmatch(body, -1) {
			noted.indexes[strings.ToLower(m[1])] = strings.ToLower(m[2])
		}
		for _, m := range renameToRE.FindAllStringSubmatch(body, -1) {
			from, to := strings.ToLower(m[1]), strings.ToLower(m[2])
			if strings.HasPrefix(to, from) {
				continue
			}
			noted.renames[from] = to
		}
	}
}

// isKeyedColumn reports whether "table.column" is keyed anywhere in the embedded
// corpus or a noted one.
func isKeyedColumn(key string) bool {
	if keyedColumnIndex()[key] {
		return true
	}
	noted.RLock()
	defer noted.RUnlock()
	return noted.keyed[key]
}

// indexTable returns the table an index was created on.
func indexTable(index string) (string, bool) {
	if table, ok := indexTableIndex()[index]; ok {
		return table, true
	}
	noted.RLock()
	defer noted.RUnlock()
	table, ok := noted.indexes[index]
	return table, ok
}

// renamedTable returns the name a rebuild's scratch table is renamed to.
func renamedTable(table string) (string, bool) {
	if final, ok := tableRenameIndex()[table]; ok {
		return final, true
	}
	noted.RLock()
	defer noted.RUnlock()
	final, ok := noted.renames[table]
	return final, ok
}
