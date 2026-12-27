// Package index keeps the searchable copy of the user's mail in a SQLite database.
package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite" // the "sqlite" driver, which needs no C compiler
)

// Status says what is happening with a mailbox file.
type Status string

const (
	Locked   Status = "locked"   // needs its password
	Skipped  Status = "skipped"  // the user chose not to give the password
	Waiting  Status = "waiting"  // in the queue
	Indexing Status = "indexing" // being read now
	Ready    Status = "ready"    // searchable
	Failed   Status = "failed"   // could not be read; Error says why
	Missing  Status = "missing"  // the file or its drive is gone
	Changed  Status = "changed"  // searchable, but the file is newer than the index
	Removing Status = "removing" // taken out of the list; its emails are being deleted
)

// Source is a mailbox file the user added.
type Source struct {
	ID      int64  `json:"id"`
	Path    string `json:"path"`
	Name    string `json:"name"`
	Size    int64  `json:"size"`
	ModTime int64  `json:"-"`
	Key     string `json:"-"`
	Status  Status `json:"status"`
	Error   string `json:"error"`
	Total   int    `json:"total"`   // items in the file
	Done    int    `json:"done"`    // items read so far; indexing continues from here
	Emails  int    `json:"emails"`  // emails in the index
	Others  int    `json:"others"`  // contacts, events, tasks and notes in the index
	Damaged int    `json:"damaged"` // items with parts that could not be read

	Unlocked bool `json:"-"` // the user gave the password, or the file has none
}

// Kinds are the kinds of item in the index. Their place in the list is what the database holds.
var Kinds = []string{"email", "contact", "event", "task", "note"}

// Email is one row of the index.
type Email struct {
	ID          int64  `json:"id"`
	Source      int64  `json:"source"`
	Folder      int64  `json:"folder"`
	Node        uint32 `json:"-"`
	Kind        string `json:"kind"` // one of Kinds
	Subject     string `json:"subject"`
	Sender      string `json:"sender"`
	SenderEmail string `json:"senderEmail"`
	Recipients  string `json:"recipients"`
	Sent        int64  `json:"sent"` // Unix seconds, 0 when unknown
	Files       bool   `json:"files"`
	Damaged     bool   `json:"damaged"`
	Snippet     string `json:"snippet"`

	Body, FileNames string `json:"-"` // searchable, but not kept as readable text
}

// Folder is a mail folder with the number of emails indexed from it.
type Folder struct {
	ID     int64  `json:"id"`
	Source int64  `json:"source"`
	Node   uint32 `json:"-"`
	Path   string `json:"path"`
	Emails int    `json:"emails"`
}

const schemaVersion = 2

// Ids of sources are never used again, because settings refer to them.
const sourcesTable = `
CREATE TABLE sources (
	id INTEGER PRIMARY KEY AUTOINCREMENT, path TEXT NOT NULL UNIQUE, name TEXT NOT NULL, size INTEGER NOT NULL, mod_time INTEGER NOT NULL,
	key TEXT NOT NULL, status TEXT NOT NULL, error TEXT NOT NULL DEFAULT '', total INTEGER NOT NULL DEFAULT 0,
	done INTEGER NOT NULL DEFAULT 0, emails INTEGER NOT NULL DEFAULT 0, damaged INTEGER NOT NULL DEFAULT 0,
	others INTEGER NOT NULL DEFAULT 0, unlocked INTEGER NOT NULL DEFAULT 0
);
`

const emailsIndex = "CREATE INDEX emails_by_source ON emails (source, sent, folder, files, kind);\n"

const schema = sourcesTable + `
CREATE TABLE folders (
	id INTEGER PRIMARY KEY, source INTEGER NOT NULL, node INTEGER NOT NULL, path TEXT NOT NULL, UNIQUE (source, node)
);
CREATE TABLE emails (
	id INTEGER PRIMARY KEY, source INTEGER NOT NULL, folder INTEGER NOT NULL, node INTEGER NOT NULL, subject TEXT NOT NULL,
	sender TEXT NOT NULL, sender_email TEXT NOT NULL, recipients TEXT NOT NULL, sent INTEGER NOT NULL, files INTEGER NOT NULL,
	damaged INTEGER NOT NULL, snippet TEXT NOT NULL, kind INTEGER NOT NULL DEFAULT 0
);
` + emailsIndex + `
CREATE VIRTUAL TABLE words USING fts5(
	subject, body, files, sender, recipients, content='', contentless_delete=1, tokenize='unicode61 remove_diacritics 2'
);
INSERT INTO words (words, rank) VALUES ('automerge', 8);
`

// upgrade brings an index of version 1 up to date. What it holds stays searchable. Mailboxes are
// marked as changed, because they may also hold contacts and other items that were left out. Ones
// that were not finished start again, for the same reason.
const upgrade = `
ALTER TABLE sources RENAME TO old_sources;
` + sourcesTable + `
INSERT INTO sources (id, path, name, size, mod_time, key, status, error, total, done, emails, damaged, unlocked)
	SELECT id, path, name, size, mod_time, key, status, error, total, done, emails, damaged,
		status NOT IN ('locked', 'skipped') AND (total > 0 OR status <> 'missing') FROM old_sources;
DROP TABLE old_sources;
ALTER TABLE emails ADD COLUMN kind INTEGER NOT NULL DEFAULT 0;
DROP INDEX emails_by_source;
` + emailsIndex + `
UPDATE sources SET status = 'changed', error = 'Update this file to also find its contacts, calendar, tasks and notes.'
	WHERE status = 'ready' AND lower(path) LIKE '%.pst';
UPDATE sources SET mod_time = 0 WHERE done < total AND done > 0;
`

// FileName is the name of the database inside the index folder.
const FileName = "openpst-index.db"

// Index is an open index. It is safe for concurrent use.
type Index struct {
	dir   string
	write *sql.DB // one connection, because SQLite allows one writer
	read  *sql.DB
	mu    sync.Mutex // held for each write transaction

	columns columns
}

// ErrNewer means the index was made by a later version of the app.
var ErrNewer = errors.New("this index was made by a newer version of OpenPST")

// Open opens the index in dir, creating it if needed.
func Open(dir string) (*Index, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	// The path is part of an address, where these letters have a meaning of their own.
	path := strings.NewReplacer("%", "%25", "?", "%3f", "#", "%23").Replace(filepath.ToSlash(filepath.Join(dir, FileName)))
	dsn := "file:" + path +
		"?_pragma=busy_timeout(10000)&_pragma=auto_vacuum(incremental)&_pragma=journal_mode(wal)&_pragma=synchronous(normal)&_pragma=temp_store(memory)"
	x := &Index{dir: dir}
	var err error
	if x.write, err = sql.Open("sqlite", dsn+"&_pragma=cache_size(-32768)&_txlock=immediate"); err != nil {
		return nil, err
	}
	x.write.SetMaxOpenConns(1)
	if x.read, err = sql.Open("sqlite", dsn+"&_pragma=cache_size(-8192)&_pragma=query_only(1)"); err != nil {
		x.write.Close()
		return nil, err
	}
	x.read.SetMaxOpenConns(3)
	x.read.SetConnMaxIdleTime(time.Minute) // gives cache memory back when the app is idle
	if err := x.prepare(); err != nil {
		x.Close()
		return nil, err
	}
	return x, nil
}

// msgKinds in the application_id of an index means its MSG files were read together with their kind.
// Version 1.0.0 listed all of them as emails. This is not a new schema version, so that 1.0.0 can still
// open the index.
const msgKinds = 0x4F505354

// recheckMSG marks MSG files from an older index as changed, once. They stay searchable.
func (x *Index) recheckMSG() error {
	var id int64
	if err := x.write.QueryRow("PRAGMA application_id").Scan(&id); err != nil || id == msgKinds {
		return err
	}
	return x.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE sources SET status = ?, error = 'Update this file to find it as a contact, calendar item, task or note, if it is one.'
			WHERE status = ? AND lower(path) LIKE '%.msg'`, Changed, Ready); err != nil {
			return err
		}
		_, err := tx.Exec(fmt.Sprintf("PRAGMA application_id = %d", msgKinds))
		return err
	})
}

func (x *Index) prepare() error {
	var version int
	if err := x.write.QueryRow("PRAGMA user_version").Scan(&version); err != nil {
		return fmt.Errorf("the index can't be opened: %w", err)
	}
	if version > schemaVersion {
		return ErrNewer
	}
	if version < schemaVersion {
		change := schema
		if version == 1 {
			change = upgrade
		}
		if err := x.tx(func(tx *sql.Tx) error {
			_, err := tx.Exec(change + fmt.Sprintf("PRAGMA user_version = %d;", schemaVersion))
			return err
		}); err != nil {
			return err
		}
	}
	if err := x.recheckMSG(); err != nil {
		return err
	}
	// Whatever was being read when the app closed goes back in the queue.
	return x.tx(func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE sources SET status = ? WHERE status = ?", Waiting, Indexing)
		return err
	})
}

// Dir returns the folder the index is in.
func (x *Index) Dir() string { return x.dir }

func (x *Index) Close() error {
	_, _ = x.write.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	return errors.Join(x.read.Close(), x.write.Close())
}

func (x *Index) tx(fn func(*sql.Tx) error) error {
	x.mu.Lock()
	defer x.mu.Unlock()
	tx, err := x.write.Begin()
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

const sourceColumns = "id, path, name, size, mod_time, key, status, error, total, done, emails, others, damaged, unlocked"

func scanSource(row interface{ Scan(...any) error }) (Source, error) {
	var s Source
	err := row.Scan(&s.ID, &s.Path, &s.Name, &s.Size, &s.ModTime, &s.Key, &s.Status, &s.Error, &s.Total, &s.Done, &s.Emails, &s.Others, &s.Damaged, &s.Unlocked)
	return s, err
}

// Sources lists the added files in the order they were added.
func (x *Index) Sources() ([]Source, error) {
	rows, err := x.read.Query("SELECT " + sourceColumns + " FROM sources ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Source{}
	for rows.Next() {
		s, err := scanSource(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (x *Index) Source(id int64) (Source, error) {
	return scanSource(x.read.QueryRow("SELECT "+sourceColumns+" FROM sources WHERE id = ?", id))
}

// AddSource adds a file and returns its id.
func (x *Index) AddSource(s Source) (id int64, err error) {
	err = x.tx(func(tx *sql.Tx) error {
		r, err := tx.Exec("INSERT INTO sources (path, name, size, mod_time, key, status, error, unlocked) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
			s.Path, s.Name, s.Size, s.ModTime, s.Key, s.Status, s.Error, s.Unlocked)
		if err != nil {
			return err
		}
		id, err = r.LastInsertId()
		return err
	})
	return id, err
}

// SetStatus records what is happening with a file.
func (x *Index) SetStatus(id int64, status Status, message string) error {
	return x.tx(func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE sources SET status = ?, error = ? WHERE id = ?", status, message, id)
		return err
	})
}

// Reset shows a file as being read from the start, before its old emails are cleared.
func (x *Index) Reset(id int64) error {
	return x.tx(func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE sources SET status = ?, error = '', total = 0, done = 0, emails = 0, others = 0, damaged = 0 WHERE id = ?", Indexing, id)
		return err
	})
}

// Unlock records that the user gave a file's password.
func (x *Index) Unlock(id int64) error {
	return x.tx(func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE sources SET unlocked = 1 WHERE id = ?", id)
		return err
	})
}

// SetFile records where a file is and which version of it was seen.
func (x *Index) SetFile(id int64, path, name string, size, modTime int64) error {
	return x.tx(func(tx *sql.Tx) error {
		_, err := tx.Exec("UPDATE sources SET path = ?, name = ?, size = ?, mod_time = ? WHERE id = ?", path, name, size, modTime, id)
		return err
	})
}

// Start stores a file's folders and total before its emails are added. It returns the folder ids
// by node.
func (x *Index) Start(id int64, total int, folders []Folder) (map[uint32]int64, error) {
	ids := make(map[uint32]int64, len(folders))
	err := x.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("UPDATE sources SET status = ?, error = '', total = ? WHERE id = ?", Indexing, total, id); err != nil {
			return err
		}
		for _, f := range folders {
			var folder int64
			err := tx.QueryRow("INSERT INTO folders (source, node, path) VALUES (?, ?, ?) ON CONFLICT DO UPDATE SET path = excluded.path RETURNING id",
				id, f.Node, f.Path).Scan(&folder)
			if err != nil {
				return err
			}
			ids[f.Node] = folder
		}
		return nil
	})
	return ids, err
}

// Add stores a batch of emails, the number that could not be read at all, and how far the file has
// been read, in one transaction. After a crash or power cut, the index holds either all of the batch or none of it.
func (x *Index) Add(source int64, emails []Email, unreadable, done int) error {
	return x.tx(func(tx *sql.Tx) error {
		row, err := tx.Prepare(`INSERT INTO emails (source, folder, node, subject, sender, sender_email, recipients, sent, files, damaged, snippet, kind)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`)
		if err != nil {
			return err
		}
		defer row.Close()
		words, err := tx.Prepare("INSERT INTO words (rowid, subject, body, files, sender, recipients) VALUES (?, ?, ?, ?, ?, ?)")
		if err != nil {
			return err
		}
		defer words.Close()
		damaged, others := unreadable, 0
		for _, e := range emails {
			kind := max(0, slices.Index(Kinds, e.Kind))
			if kind > 0 {
				others++
			}
			r, err := row.Exec(source, e.Folder, e.Node, e.Subject, e.Sender, e.SenderEmail, e.Recipients, e.Sent, e.Files, e.Damaged, e.Snippet, kind)
			if err != nil {
				return err
			}
			id, err := r.LastInsertId()
			if err != nil {
				return err
			}
			if _, err := words.Exec(id, e.Subject, e.Body, e.FileNames, e.Sender+" "+e.SenderEmail, e.Recipients); err != nil {
				return err
			}
			if e.Damaged {
				damaged++
			}
		}
		_, err = tx.Exec("UPDATE sources SET done = ?, emails = emails + ?, others = others + ?, damaged = damaged + ? WHERE id = ?",
			done, len(emails)-others, others, damaged, source)
		return err
	})
}

// Finish makes a file searchable.
func (x *Index) Finish(id int64) error {
	if err := x.SetStatus(id, Ready, ""); err != nil {
		return err
	}
	return x.columns.load(x.read, id)
}

// Clear removes a file's emails, in small steps so that other work can continue. With remove, the
// file itself is forgotten too.
func (x *Index) Clear(ctx context.Context, id int64, remove bool) error {
	x.columns.drop(id)
	if err := x.clearEmails(ctx, id); err != nil {
		return err
	}
	err := x.tx(func(tx *sql.Tx) error {
		if _, err := tx.Exec("DELETE FROM folders WHERE source = ?", id); err != nil {
			return err
		}
		if remove {
			_, err := tx.Exec("DELETE FROM sources WHERE id = ?", id)
			return err
		}
		_, err := tx.Exec("UPDATE sources SET total = 0, done = 0, emails = 0, others = 0, damaged = 0, error = '' WHERE id = ?", id)
		return err
	})
	if err == nil && remove {
		x.mu.Lock()
		defer x.mu.Unlock()
		// Give the space back, also that of the log file. The log is emptied later if a search is
		// reading at this moment.
		_, err = x.write.Exec("PRAGMA incremental_vacuum")
		_, _ = x.write.Exec("PRAGMA wal_checkpoint(TRUNCATE)")
	}
	return err
}

// ClearLeftovers removes emails and folders of files that are no longer in the list. Versions up to
// 1.1.0 could leave them behind when a file was removed while it was being indexed.
func (x *Index) ClearLeftovers(ctx context.Context) error {
	rows, err := x.read.QueryContext(ctx, `SELECT source FROM emails WHERE source NOT IN (SELECT id FROM sources)
		UNION SELECT source FROM folders WHERE source NOT IN (SELECT id FROM sources)`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, id := range ids {
		if err := x.Clear(ctx, id, true); err != nil {
			return err
		}
	}
	return nil
}

// clearEmails removes the emails of a file. A million take a few seconds when the index holds
// nothing else, and otherwise up to a minute.
func (x *Index) clearEmails(ctx context.Context, id int64) error {
	alone := false
	err := x.tx(func(tx *sql.Tx) error {
		if err := tx.QueryRow("SELECT NOT EXISTS (SELECT 1 FROM emails WHERE source < ?1 UNION ALL SELECT 1 FROM emails WHERE source > ?1)", id).Scan(&alone); err != nil || !alone {
			return err
		}
		if _, err := tx.Exec("INSERT INTO words (words) VALUES ('delete-all')"); err != nil {
			return err
		}
		_, err := tx.Exec("DELETE FROM emails")
		return err
	})
	if err != nil || alone {
		return err
	}
	// SQLite tidies the words after every few deletions, which takes far longer than the deletions
	// themselves. So this is put off until the end.
	tidy := func(percent int) error {
		return x.tx(func(tx *sql.Tx) error {
			_, err := tx.Exec("INSERT INTO words (words, rank) VALUES ('deletemerge', ?)", percent)
			return err
		})
	}
	if err := tidy(0); err != nil {
		return err
	}
	defer tidy(10)
	for {
		var n int64
		err := x.tx(func(tx *sql.Tx) error {
			if _, err := tx.Exec("DELETE FROM words WHERE rowid IN (SELECT id FROM emails WHERE source = ? ORDER BY sent, id LIMIT 10000)", id); err != nil {
				return err
			}
			r, err := tx.Exec("DELETE FROM emails WHERE id IN (SELECT id FROM emails WHERE source = ? ORDER BY sent, id LIMIT 10000)", id)
			if err != nil {
				return err
			}
			n, err = r.RowsAffected()
			return err
		})
		if err != nil {
			return err
		}
		if n == 0 {
			break
		}
		if err := ctx.Err(); err != nil {
			return err
		}
	}
	if err := tidy(10); err != nil {
		return err
	}
	for ctx.Err() == nil {
		// SQLite says there is nothing left to tidy when a step changes fewer than 2 rows.
		var before, after int64
		err := x.tx(func(tx *sql.Tx) error {
			if err := tx.QueryRow("SELECT total_changes()").Scan(&before); err != nil {
				return err
			}
			if _, err := tx.Exec("INSERT INTO words (words, rank) VALUES ('merge', 2000)"); err != nil {
				return err
			}
			return tx.QueryRow("SELECT total_changes()").Scan(&after)
		})
		if err != nil {
			return err
		}
		if after-before < 2 {
			break
		}
	}
	return ctx.Err()
}

// Folders lists every folder that holds emails.
func (x *Index) Folders() ([]Folder, error) {
	counts, err := x.counts()
	if err != nil {
		return nil, err
	}
	rows, err := x.read.Query("SELECT id, source, node, path FROM folders ORDER BY source, path COLLATE NOCASE")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Folder{}
	for rows.Next() {
		var f Folder
		if err := rows.Scan(&f.ID, &f.Source, &f.Node, &f.Path); err != nil {
			return nil, err
		}
		if f.Emails = counts[f.ID]; f.Emails > 0 {
			out = append(out, f)
		}
	}
	return out, rows.Err()
}

const emailColumns = "id, source, folder, node, subject, sender, sender_email, recipients, sent, files, damaged, snippet, kind"

func scanEmail(row interface{ Scan(...any) error }) (Email, error) {
	var e Email
	kind := 0
	err := row.Scan(&e.ID, &e.Source, &e.Folder, &e.Node, &e.Subject, &e.Sender, &e.SenderEmail, &e.Recipients, &e.Sent, &e.Files, &e.Damaged, &e.Snippet, &kind)
	if e.Kind = Kinds[0]; kind > 0 && kind < len(Kinds) {
		e.Kind = Kinds[kind]
	}
	return e, err
}

// Email returns one indexed email.
func (x *Index) Email(id int64) (Email, error) {
	return scanEmail(x.read.QueryRow("SELECT "+emailColumns+" FROM emails WHERE id = ?", id))
}
