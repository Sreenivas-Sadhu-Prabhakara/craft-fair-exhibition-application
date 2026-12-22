package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strconv"

	"github.com/sreenivas-sadhu-prabhakara/craft-fair-exhibition-application/internal/fairs"
)

const maxBodyBytes = 1 << 20 // 1 MiB: far more than one fair with 60 documents

// Server is the local web interface and its JSON API over one Store.
type Server struct {
	store *Store
	mux   *http.ServeMux
	next  http.Handler
	local bool
}

// NewServer builds the router. local means the tool listens on loopback, so a
// request that names any other host comes from a web page playing DNS tricks.
func NewServer(store *Store, ui fs.FS, local bool) *Server {
	s := &Server{store: store, mux: http.NewServeMux(), local: local}
	s.mux.Handle("GET /", http.FileServerFS(ui))
	s.mux.HandleFunc("GET /api/state", s.handleState)
	s.mux.HandleFunc("GET /api/craft-fairs.csv", s.handleCSV)
	s.mux.HandleFunc("PUT /api/fair", s.handlePutFair)
	s.mux.HandleFunc("DELETE /api/fair", s.handleDeleteFair)
	s.mux.HandleFunc("PUT /api/currency", s.handleCurrency)
	s.next = http.NewCrossOriginProtection().Handler(s.mux)
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("Cache-Control", "no-store")
	if s.local && !loopbackHost(r.Host) {
		writeError(w, http.StatusForbidden, errors.New("this tool answers only on this computer"))
		return
	}
	s.next.ServeHTTP(w, r)
}

func loopbackHost(host string) bool {
	if name, _, err := net.SplitHostPort(host); err == nil {
		host = name
	}
	ip := net.ParseIP(host)
	return host == "localhost" || (ip != nil && ip.IsLoopback())
}

type stateResponse struct {
	Today          fairs.Date     `json:"today"`
	DataFile       string         `json:"dataFile"`
	Currency       string         `json:"currency"`
	CurrencyLocked bool           `json:"currencyLocked"`
	SoonDays       int            `json:"soonDays"`
	Statuses       [][2]string    `json:"statuses"`
	Fairs          []fairs.Fair   `json:"fairs"`
	Actions        []fairs.Action `json:"actions"`
	Clashes        []fairs.Clash  `json:"clashes"`
	Unchecked      []string       `json:"unchecked"`
	Ranking        fairs.Ranking  `json:"ranking"`
}

func (s *Server) handleState(w http.ResponseWriter, _ *http.Request) {
	today := fairs.Today()
	s.store.Read(func(b *fairs.Book) {
		out := stateResponse{Today: today, DataFile: s.store.Path(), Currency: b.Currency, CurrencyLocked: b.HasMoney(),
			SoonDays: fairs.SoonDays, Statuses: fairs.Statuses(), Fairs: b.Fairs, Actions: b.Actions(today), Ranking: b.Rank(today)}
		out.Clashes, out.Unchecked = b.Clashes(today)
		writeJSON(w, http.StatusOK, out)
	})
}

func (s *Server) handleCSV(w http.ResponseWriter, _ *http.Request) {
	var file bytes.Buffer
	var err error
	s.store.Read(func(b *fairs.Book) { err = b.WriteCSV(&file, fairs.Today()) })
	if err != nil {
		writeError(w, http.StatusInternalServerError, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="craft-fairs.csv"`)
	_, _ = w.Write(file.Bytes())
}

func (s *Server) handlePutFair(w http.ResponseWriter, r *http.Request) {
	var in, saved fairs.Fair
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(b *fairs.Book) (err error) {
		saved, err = b.Put(in, fairs.Today())
		return err
	}); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleDeleteFair(w http.ResponseWriter, r *http.Request) {
	id, err1 := strconv.Atoi(r.URL.Query().Get("id"))
	rev, err2 := strconv.Atoi(r.URL.Query().Get("rev"))
	if err1 != nil || err2 != nil {
		writeError(w, http.StatusBadRequest, errors.New("which fair to delete was not given"))
		return
	}
	if err := s.store.Write(func(b *fairs.Book) error { return b.Remove(id, rev) }); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"removed": id})
}

func (s *Server) handleCurrency(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Currency string `json:"currency"`
	}
	if err := decodeBody(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err)
		return
	}
	if err := s.store.Write(func(b *fairs.Book) error { return b.SetCurrency(in.Currency) }); err != nil {
		writeError(w, statusFor(err), err)
		return
	}
	writeJSON(w, http.StatusOK, in)
}

func statusFor(err error) int {
	if errors.Is(err, fairs.ErrChanged) {
		return http.StatusConflict
	}
	return http.StatusBadRequest
}

func decodeBody(w http.ResponseWriter, r *http.Request, target any) error {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return fmt.Errorf("could not read the request: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, err error) {
	writeJSON(w, status, map[string]string{"error": err.Error()})
}
