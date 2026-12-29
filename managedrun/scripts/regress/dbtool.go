//go:build ignore

// dbtool reads and prepares AO databases for the db part (db.go). It needs
// AO's SQLite driver, so db.go builds it by its file name inside the patched
// work tree; this module itself stays on the standard library.
//
//	dbtool rewrite <db> <old folder> <new folder>
//	dbtool compare <db before> <db after>
package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	_ "modernc.org/sqlite"
)

func main() {
	var out any
	var err error
	switch {
	case len(os.Args) == 5 && os.Args[1] == "rewrite":
		out, err = rewrite(os.Args[2], os.Args[3], os.Args[4])
	case len(os.Args) == 4 && os.Args[1] == "compare":
		out, err = compare(os.Args[2], os.Args[3])
	default:
		err = fmt.Errorf("unknown call %q", os.Args[1:])
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	_ = json.NewEncoder(os.Stdout).Encode(out)
}

func open(path string) (*sql.DB, error) {
	if _, err := os.Stat(path); err != nil {
		return nil, err
	}
	path, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	p := filepath.ToSlash(path)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p}
	db, err := sql.Open("sqlite", u.String()+"?_pragma=busy_timeout(5000)&_pragma=foreign_keys(0)")
	if err == nil {
		db.SetMaxOpenConns(1)
	}
	return db, err
}

func quote(name string) string { return `"` + strings.ReplaceAll(name, `"`, `""`) + `"` }

// ledger names the tables of the managed runs. Their rows never change once
// written (a trigger refuses it), so neither does this tool change them.
func ledger(table string) bool { return strings.HasPrefix(table, "managedrun_") }

type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
}

// indexed lists the text indexes over a table of their own.
func indexed(db querier) ([]string, error) {
	return names(db, `SELECT name FROM sqlite_master WHERE type='table' AND sql LIKE 'CREATE VIRTUAL%fts5%'
		AND replace(sql, ' ', '') LIKE '%content=''_%'`)
}

func names(db querier, query string, args ...any) ([]string, error) {
	rows, err := db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// tables lists the ordinary tables of a schema: no virtual ones, none of the
// tables a search index keeps for itself, none of SQLite's.
func tables(db *sql.DB, schema string) ([]string, error) {
	return names(db, `SELECT name FROM `+schema+`.sqlite_master t WHERE type='table' AND name NOT LIKE 'sqlite_%'
		AND sql NOT LIKE 'CREATE VIRTUAL%' AND NOT EXISTS (SELECT 1 FROM `+schema+`.sqlite_master v
			WHERE v.sql LIKE 'CREATE VIRTUAL%' AND substr(t.name, 1, length(v.name)+1) = v.name || '_') ORDER BY name`)
}

type column struct {
	name, kind string
	pk         int
}

func columns(db *sql.DB, schema, table string) ([]column, error) {
	rows, err := db.Query(`SELECT name, upper(type), pk FROM pragma_table_xinfo(?, ?) WHERE hidden = 0`, table, schema)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []column
	for rows.Next() {
		var c column
		if err := rows.Scan(&c.name, &c.kind, &c.pk); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

type rewritten struct {
	Moved     int64    // values that named the old folder
	Elsewhere int64    // folders outside it, now named in the new one, where nothing is
	Left      []string // table.column that still names the old folder
	Ledger    int64    // ledger rows that name it: left as they are
	Runs      []string // managed runs with facts
	Sessions  int64
	Live      int64 // sessions that were not ended
}

var placeColumn = regexp.MustCompile(`(?i)(path|dir|directory|root|cwd|workspace)$`)

// rewrite makes a copied database speak of the copied folder, so a daemon on
// the copy cannot reach the original through it. Triggers are away meanwhile:
// this is not a change of a session to be told to anyone.
func rewrite(path, from, to string) (out rewritten, err error) {
	db, err := open(path)
	if err != nil {
		return out, err
	}
	defer db.Close()
	type trigger struct{ name, sql string }
	var triggers []trigger
	rows, err := db.Query(`SELECT name, sql FROM sqlite_master WHERE type='trigger'`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var t trigger
		if err := rows.Scan(&t.name, &t.sql); err != nil {
			rows.Close()
			return out, err
		}
		triggers = append(triggers, t)
	}
	if err := rows.Close(); err != nil {
		return out, err
	}
	all, err := tables(db, "main")
	if err != nil {
		return out, err
	}
	cols := map[string][]column{}
	for _, t := range all {
		if cols[t], err = columns(db, "main", t); err != nil {
			return out, err
		}
	}
	tx, err := db.Begin()
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	for _, t := range triggers {
		if _, err := tx.Exec(`DROP TRIGGER ` + quote(t.name)); err != nil {
			return out, err
		}
	}
	olds, news := spell(from), spell(to)
	leaf := from[strings.LastIndexAny(from, `/\`)+1:]
	for _, t := range all {
		for _, c := range cols[t] {
			q := quote(c.name)
			names := `typeof(` + q + `) IN ('text','blob') AND instr(lower(CAST(` + q + ` AS TEXT)), lower(?))`
			// Every spelling ends in the folder's own name: one pass tells
			// whether the column has any.
			var some bool
			if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM `+quote(t)+` WHERE `+names+`)`, leaf).Scan(&some); err != nil {
				return out, err
			}
			if ledger(t) {
				var n int64
				if err := tx.QueryRow(`SELECT count(*) FROM `+quote(t)+` WHERE `+names, olds[1]).Scan(&n); err != nil {
					return out, err
				}
				out.Ledger += n
				continue
			}
			for i, old := range when(some, olds) {
				res, err := tx.Exec(`UPDATE `+quote(t)+` SET `+q+`=CASE typeof(`+q+`) WHEN 'blob' THEN CAST(replace(CAST(`+q+` AS TEXT), ?1, ?2) AS BLOB)
					ELSE replace(`+q+`, ?1, ?2) END WHERE typeof(`+q+`) IN ('text','blob') AND instr(CAST(`+q+` AS TEXT), ?1)`, old, news[i])
				if err != nil {
					return out, fmt.Errorf("%s.%s: %w", t, c.name, err)
				}
				n, _ := res.RowsAffected()
				out.Moved += n
			}
			for i, old := range when(some, olds) {
				n, err := otherCase(tx, t, q, names, old, news[i])
				if err != nil {
					return out, fmt.Errorf("%s.%s: %w", t, c.name, err)
				}
				out.Moved += n
				if err := tx.QueryRow(`SELECT count(*) FROM `+quote(t)+` WHERE `+names, old).Scan(&n); err != nil {
					return out, err
				}
				if n > 0 {
					out.Left = append(out.Left, t+"."+c.name)
					break
				}
			}
			if !placeColumn.MatchString(c.name) {
				continue
			}
			places, err := func() ([]string, error) {
				rows, err := tx.Query(`SELECT DISTINCT ` + q + ` FROM ` + quote(t) + ` WHERE typeof(` + q + `)='text'`)
				if err != nil {
					return nil, err
				}
				defer rows.Close()
				var out []string
				for rows.Next() {
					var s string
					if err := rows.Scan(&s); err != nil {
						return nil, err
					}
					out = append(out, s)
				}
				return out, rows.Err()
			}()
			if err != nil {
				return out, err
			}
			for _, p := range places {
				if !filepath.IsAbs(p) || inside(p, to) {
					continue
				}
				h := fnv.New64a()
				_, _ = h.Write([]byte(p))
				res, err := tx.Exec(`UPDATE `+quote(t)+` SET `+q+`=? WHERE `+q+`=?`, filepath.Join(to, "elsewhere", fmt.Sprintf("%x", h.Sum64())), p)
				if err != nil {
					return out, fmt.Errorf("%s.%s: %w", t, c.name, err)
				}
				n, _ := res.RowsAffected()
				out.Elsewhere += n
			}
		}
	}
	// The triggers that keep a text index in step with its table were away.
	indexes, err := indexed(tx)
	if err != nil {
		return out, err
	}
	for _, t := range indexes {
		if _, err := tx.Exec(`INSERT INTO ` + quote(t) + `(` + quote(t) + `) VALUES('rebuild')`); err != nil {
			return out, fmt.Errorf("index %s: %w", t, err)
		}
	}
	for _, t := range triggers {
		if _, err := tx.Exec(t.sql); err != nil {
			return out, fmt.Errorf("trigger %s: %w", t.name, err)
		}
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	if out.Runs, err = names(db, `SELECT DISTINCT run_id FROM managedrun_facts ORDER BY run_id`); err != nil {
		return out, err
	}
	if err := db.QueryRow(`SELECT count(*), coalesce(sum(NOT is_terminated), 0) FROM sessions`).Scan(&out.Sessions, &out.Live); err != nil {
		return out, err
	}
	var a, b, c int
	return out, db.QueryRow(`PRAGMA wal_checkpoint(TRUNCATE)`).Scan(&a, &b, &c)
}

// spell is a folder as it stands in a database: inside JSON that is a string
// of JSON, inside JSON, as a path, and with forward slashes.
func spell(p string) []string {
	twice := strings.ReplaceAll(p, `\`, `\\`)
	return []string{strings.ReplaceAll(twice, `\`, `\\`), p, twice, strings.ReplaceAll(p, `\`, `/`)}
}

func when(yes bool, list []string) []string {
	if yes {
		return list
	}
	return nil
}

// otherCase moves the values that name the folder in other letters than the
// replacement looked for: Windows does not tell them apart.
func otherCase(tx *sql.Tx, table, q, names, old, new string) (int64, error) {
	rows, err := tx.Query(`SELECT DISTINCT `+q+` FROM `+quote(table)+` WHERE `+names, old)
	if err != nil {
		return 0, err
	}
	var found []any // string or []byte, as it is stored
	for rows.Next() {
		var s any
		if err := rows.Scan(&s); err != nil {
			rows.Close()
			return 0, err
		}
		found = append(found, s)
	}
	if err := rows.Close(); err != nil {
		return 0, err
	}
	letters, moved := regexp.MustCompile(`(?i)`+regexp.QuoteMeta(old)), int64(0)
	for _, was := range found {
		var is any
		switch v := was.(type) {
		case string:
			is = letters.ReplaceAllLiteralString(v, new)
		case []byte:
			is = letters.ReplaceAllLiteral(v, []byte(new))
		default:
			return moved, fmt.Errorf("a value of type %T", was)
		}
		res, err := tx.Exec(`UPDATE `+quote(table)+` SET `+q+`=? WHERE `+q+`=?`, is, was)
		if err != nil {
			return moved, err
		}
		n, _ := res.RowsAffected()
		moved += n
	}
	return moved, nil
}

func inside(p, dir string) bool {
	rel, err := filepath.Rel(dir, p)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

type tableDiff struct {
	Table         string
	Ledger        bool
	Gone          bool // the table is not there after
	Before, After int64
	Lost          int64            // rows whose key is not there after
	Changed       map[string]int64 // rows whose value differs, by column; times apart
	Times         int64            // values of time columns written otherwise
	NoKey         bool
}

type comparison struct {
	Integrity                   string
	BrokenBefore, BrokenAfter   int64 // rows that point to a row that is not there
	VersionBefore, VersionAfter int64
	NewTables                   int
	Tables                      []tableDiff
}

func compare(before, after string) (out comparison, err error) {
	db, err := open(after)
	if err != nil {
		return out, err
	}
	defer db.Close()
	if _, err := db.Exec(`ATTACH ? AS b`, before); err != nil {
		return out, err
	}
	one := func(q string, into any) {
		if err == nil {
			if err = db.QueryRow(q).Scan(into); err != nil {
				err = fmt.Errorf("%s: %w", q, err)
			}
		}
	}
	one(`PRAGMA main.integrity_check(3)`, &out.Integrity)
	one(`SELECT count(*) FROM pragma_foreign_key_check(NULL, 'b')`, &out.BrokenBefore)
	one(`SELECT count(*) FROM pragma_foreign_key_check(NULL, 'main')`, &out.BrokenAfter)
	one(`SELECT max(version_id) FROM b.goose_db_version`, &out.VersionBefore)
	one(`SELECT max(version_id) FROM main.goose_db_version`, &out.VersionAfter)
	if err != nil {
		return out, err
	}
	old, err := tables(db, "b")
	if err != nil {
		return out, err
	}
	now, err := tables(db, "main")
	if err != nil {
		return out, err
	}
	have := map[string]bool{}
	for _, t := range now {
		have[t] = true
	}
	out.NewTables = len(now)
	for _, t := range old {
		if have[t] {
			out.NewTables--
		}
		if t == "goose_db_version" {
			continue
		}
		d := tableDiff{Table: t, Ledger: ledger(t), Gone: !have[t], Changed: map[string]int64{}}
		q := quote(t)
		one(`SELECT count(*) FROM b.`+q, &d.Before)
		if !d.Gone {
			one(`SELECT count(*) FROM main.`+q, &d.After)
		}
		if err != nil {
			return out, err
		}
		if d.Before == 0 || d.Gone {
			if d.Before > 0 || d.Ledger {
				out.Tables = append(out.Tables, d)
			}
			continue
		}
		oldCols, err := columns(db, "b", t)
		if err != nil {
			return out, err
		}
		newCols, err := columns(db, "main", t)
		if err != nil {
			return out, err
		}
		still := map[string]bool{}
		for _, c := range newCols {
			still[c.name] = true
		}
		var on []string
		for _, c := range oldCols {
			if c.pk > 0 {
				if !still[c.name] {
					on = nil
					break
				}
				on = append(on, `x.`+quote(c.name)+`=y.`+quote(c.name))
			}
		}
		if len(on) == 0 {
			d.NoKey = true
			out.Tables = append(out.Tables, d)
			continue
		}
		join := strings.Join(on, " AND ")
		one(`SELECT count(*) FROM b.`+q+` x WHERE NOT EXISTS (SELECT 1 FROM main.`+q+` y WHERE `+join+`)`, &d.Lost)
		for _, c := range oldCols {
			if c.pk > 0 {
				continue
			}
			var n int64
			if !still[c.name] {
				d.Changed[c.name+" (column gone)"] = d.Before
				continue
			}
			one(`SELECT count(*) FROM b.`+q+` x JOIN main.`+q+` y ON `+join+` WHERE quote(x.`+quote(c.name)+`) IS NOT quote(y.`+quote(c.name)+`)`, &n)
			switch {
			case n == 0:
			case !d.Ledger && (strings.Contains(c.kind, "TIME") || strings.HasSuffix(c.name, "_at")):
				d.Times += n
			default:
				d.Changed[c.name] = n
			}
		}
		if err != nil {
			return out, err
		}
		if d.Lost > 0 || len(d.Changed) > 0 || d.Times > 0 || d.Ledger {
			out.Tables = append(out.Tables, d)
		}
	}
	return out, err
}
