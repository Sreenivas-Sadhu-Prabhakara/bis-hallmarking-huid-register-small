package main

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/sreenivas-sadhu-prabhakara/bis-hallmarking-huid-register-small/internal/huid"
)

// Book is the whole data file: the register entries and the photos they
// point at by hash.
type Book struct {
	Entries []huid.Entry      `json:"entries"`
	Photos  map[string]string `json:"photos"` // sha256 hex -> base64 bytes
}

// Store keeps the book in memory and in one local JSON file. Writes go to a
// temporary file beside it and are renamed over it, so a crash leaves the
// previous good file. Memory changes only after the file is saved.
type Store struct {
	mu   sync.RWMutex
	path string
	book Book
	// chain is the result of verifying the file as it was opened; nil = intact.
	chain *huid.ChainBreak
}

// OpenStore loads the data file, or starts an empty register if there is none.
// An empty, cut-off or unreadable file is refused, never opened as empty.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, book: Book{Entries: []huid.Entry{}, Photos: map[string]string{}}}
	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return nil, fmt.Errorf("the data file %s is empty: put your backup copy in its place, or delete the file to start a new register", absolute)
	}
	var b Book
	if err := json.Unmarshal(raw, &b); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON (cut off or damaged?): %w. Put your backup copy in its place", absolute, err)
	}
	if b.Entries == nil {
		return nil, fmt.Errorf("the data file %s has no register in it: it is not this tool's file", absolute)
	}
	if b.Photos == nil {
		b.Photos = map[string]string{}
	}
	s.book = b
	s.chain = verifyBook(b)
	return s, nil
}

// verifyBook checks the hash chain and that every photo still matches the
// hash its piece recorded.
func verifyBook(b Book) *huid.ChainBreak {
	if br := huid.Verify(b.Entries); br != nil {
		return br
	}
	for i, e := range b.Entries {
		if e.Piece == nil || e.Piece.PhotoSHA == "" {
			continue
		}
		raw, err := base64.StdEncoding.DecodeString(b.Photos[e.Piece.PhotoSHA])
		if err != nil || len(raw) == 0 || huid.PhotoHash(raw) != e.Piece.PhotoSHA {
			return &huid.ChainBreak{Index: i, Seq: e.Seq, Why: "the photo this entry points at is missing or changed"}
		}
	}
	return nil
}

// VerifyFile re-reads the data file from disk and checks it, so a change made
// to the file while the tool runs is found too. Nil means intact.
func (s *Store) VerifyFile() *huid.ChainBreak {
	s.mu.RLock()
	defer s.mu.RUnlock()
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) && len(s.book.Entries) == 0 {
		return nil
	}
	var b Book
	if err != nil || json.Unmarshal(raw, &b) != nil {
		return &huid.ChainBreak{Index: 0, Why: "the data file on disk cannot be read as a register"}
	}
	if br := verifyBook(b); br != nil {
		return br
	}
	if len(b.Entries) != len(s.book.Entries) {
		return &huid.ChainBreak{Index: len(b.Entries), Why: fmt.Sprintf("the file on disk holds %d entries but this tool wrote %d", len(b.Entries), len(s.book.Entries))}
	}
	return nil
}

// Path is the data file's location.
func (s *Store) Path() string { return s.path }

// Read runs fn with the book under a read lock; fn must not keep or change it.
func (s *Store) Read(fn func(b *Book, chain *huid.ChainBreak)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(&s.book, s.chain)
}

// Append records one entry. Refused while the chain is broken: appending to a
// file that has been changed would bury the change under a fresh hash.
func (s *Store) Append(cand huid.Entry, now time.Time) (huid.Entry, []huid.Problem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chain != nil {
		return huid.Entry{}, nil, fmt.Errorf("the register's chain is broken at entry #%d (%s): nothing more is recorded until the file is restored from a backup", s.chain.Seq, s.chain.Why)
	}
	e, warn, err := huid.Append(s.book.Entries, cand, now)
	if err != nil {
		return huid.Entry{}, nil, err
	}
	next := Book{Entries: append(append([]huid.Entry{}, s.book.Entries...), e), Photos: s.book.Photos}
	if err := s.save(next); err != nil {
		return huid.Entry{}, nil, err
	}
	s.book = next
	return e, warn, nil
}

// PutPhoto stores photo bytes under their hash and returns it.
func (s *Store) PutPhoto(raw []byte) (string, error) {
	sha := huid.PhotoHash(raw)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.book.Photos[sha]; ok {
		return sha, nil
	}
	photos := make(map[string]string, len(s.book.Photos)+1)
	for k, v := range s.book.Photos {
		photos[k] = v
	}
	photos[sha] = base64.StdEncoding.EncodeToString(raw)
	next := Book{Entries: s.book.Entries, Photos: photos}
	if err := s.save(next); err != nil {
		return "", err
	}
	s.book = next
	return sha, nil
}

func (s *Store) save(b Book) error {
	raw, err := json.MarshalIndent(b, "", " ")
	if err != nil {
		return fmt.Errorf("could not encode the register: %w", err)
	}
	raw = append(raw, '\n')
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	// Stock, weights and bill numbers are the shop's business: owner-only.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
