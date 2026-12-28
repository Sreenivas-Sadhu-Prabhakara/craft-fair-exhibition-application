package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/craft-fair-exhibition-application/internal/fairs"
)

// Store keeps the book in memory and on disk in one plain JSON file.
type Store struct {
	mu   sync.RWMutex
	path string
	book *fairs.Book
	raw  []byte // the file as last read or written; nil when there is none yet
}

// OpenStore loads the data file, or starts an empty book if there is none. A
// file it cannot read stops the program: starting empty would hide the maker's
// fairs and then overwrite them.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, book: fairs.New()}
	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if s.book, err = decodeBook(raw); err != nil {
		return nil, fmt.Errorf("the data file %s cannot be used, and was left as it is: %w", absolute, err)
	}
	s.raw = raw
	return s, nil
}

func decodeBook(raw []byte) (*fairs.Book, error) {
	book := fairs.New()
	book.Version = 0
	if err := json.Unmarshal(raw, book); err != nil {
		return nil, err
	}
	if book.Version != 1 {
		return nil, fmt.Errorf("it is not a version 1 file of this tool (found version %d)", book.Version)
	}
	if err := book.Check(); err != nil {
		return nil, err
	}
	return book, nil
}

// Path is where the data file lives.
func (s *Store) Path() string { return s.path }

// Read runs fn against the book under a read lock. fn must not change it.
func (s *Store) Read(fn func(b *fairs.Book)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.book)
}

// Write runs fn on a copy of the book, saves the copy, and only then makes it
// current. If fn or the save fails, memory and disk both keep the old book.
func (s *Store) Write(fn func(b *fairs.Book) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	before, err := json.Marshal(s.book)
	if err != nil {
		return fmt.Errorf("could not copy the book: %w", err)
	}
	next, err := decodeBook(before)
	if err != nil {
		return fmt.Errorf("could not copy the book: %w", err)
	}
	if err := fn(next); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the book: %w", err)
	}
	if err := s.save(append(raw, '\n')); err != nil {
		return fmt.Errorf("NOT SAVED: %w", err)
	}
	s.book, s.raw = next, append(raw, '\n')
	return nil
}

// save writes a temporary file beside the data file and renames it into place,
// so a crash or a full disk leaves the previous file whole.
func (s *Store) save(raw []byte) error {
	onDisk, err := os.ReadFile(s.path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("could not read %s: %w", s.path, err)
	}
	if !bytes.Equal(onDisk, s.raw) {
		return fmt.Errorf("%s was changed or removed by something else, perhaps a second copy of this tool. Restart the tool to load what is there now", s.path)
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*") // created readable by its owner only
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	defer os.Remove(tmp.Name()) // harmless once the rename has happened
	_, err = tmp.Write(raw)
	if err == nil {
		err = tmp.Sync()
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("could not write %s: %w", tmp.Name(), err)
	}
	if err := os.Rename(tmp.Name(), s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
