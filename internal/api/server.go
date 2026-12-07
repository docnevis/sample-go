package api

import (
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"example.com/notes/internal/notes"
	"example.com/notes/internal/store"
)

// Version is the service version reported by GET /version; release builds set it with
// -ldflags "-X example.com/notes/internal/api.Version=v1.2.3".
var Version = "dev"

type Server struct {
	store   store.Store
	logger  *slog.Logger
	handler http.Handler
}

func New(notes store.Store, logger *slog.Logger) *Server {
	if logger == nil {
		logger = slog.New(slog.DiscardHandler)
	}
	s := &Server{store: notes, logger: logger}

	mux := http.NewServeMux()
	// A liveness probe: answers 200 while the process can serve requests.
	mux.HandleFunc("GET /healthz", s.handleHealth)
	mux.HandleFunc("GET /version", s.handleVersion)
	mux.HandleFunc("GET /notes", s.handleListNotes)
	mux.HandleFunc("POST /notes", s.handleCreateNote)
	mux.HandleFunc("GET /notes/pinned", s.handlePinnedNotes)
	mux.HandleFunc("GET /notes/count", s.handleCountNotes)
	mux.HandleFunc("GET /notes/{id}", s.handleGetNote)
	mux.HandleFunc("GET /notes/{id}/tags", s.handleNoteTags)
	mux.HandleFunc("PATCH /notes/{id}", s.handleUpdateNote)
	mux.HandleFunc("DELETE /notes/{id}", s.handleDeleteNote)
	mux.HandleFunc("GET /labels", s.handleListTags)

	s.handler = s.recoverPanics(s.logRequests(mux))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.handler.ServeHTTP(w, r)
}

func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *Server) handleVersion(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"version": Version})
}

func (s *Server) handleListNotes(w http.ResponseWriter, r *http.Request) {
	query, err := parseListQuery(r.URL.Query())
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	page, err := s.store.List(r.Context(), query)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

func (s *Server) handlePinnedNotes(w http.ResponseWriter, r *http.Request) {
	pinned := true
	page, err := s.store.List(r.Context(), store.Query{Pinned: &pinned})
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, page)
}

// handleCountNotes answers {"count": n}: how many notes match the same filters as GET /notes
// (tag, q, pinned), whatever the page size.
func (s *Server) handleCountNotes(w http.ResponseWriter, r *http.Request) {
	query, err := parseListQuery(r.URL.Query())
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	page, err := s.store.List(r.Context(), query)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"count": page.Total})
}

func (s *Server) handleCreateNote(w http.ResponseWriter, r *http.Request) {
	var draft note.Draft
	if err := decodeJSON(w, r, &draft); err != nil {
		s.writeError(w, r, err)
		return
	}
	created, err := s.store.Create(r.Context(), draft)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	w.Header().Set("Location", "/notes/"+created.ID)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetNote(w http.ResponseWriter, r *http.Request) {
	found, err := s.store.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, found)
}

func (s *Server) handleNoteTags(w http.ResponseWriter, r *http.Request) {
	found, err := s.store.Get(r.Context(), r.PathValue("id"))
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string][]string{"tags": found.Tags})
}

func (s *Server) handleUpdateNote(w http.ResponseWriter, r *http.Request) {
	var patch note.Patch
	if err := decodeJSON(w, r, &patch); err != nil {
		s.writeError(w, r, err)
		return
	}
	if patch.IsEmpty() {
		s.writeError(w, r, badRequest("request body must change at least one field"))
		return
	}
	updated, err := s.store.Update(r.Context(), r.PathValue("id"), patch)
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteNote(w http.ResponseWriter, r *http.Request) {
	if err := s.store.Delete(r.Context(), r.PathValue("id")); err != nil {
		s.writeError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleListTags(w http.ResponseWriter, r *http.Request) {
	tags, err := s.store.Tags(r.Context())
	if err != nil {
		s.writeError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags})
}

func parseListQuery(values url.Values) (store.Query, error) {
	query := store.Query{
		Tag:    values.Get("tag"),
		Search: values.Get("q"),
		Sort:   store.SortOrder(strings.ToLower(values.Get("sort"))),
	}

	var err error
	if query.Offset, err = parseIntParameter(values, "offset"); err != nil {
		return store.Query{}, err
	}
	if query.Limit, err = parseIntParameter(values, "limit"); err != nil {
		return store.Query{}, err
	}
	if raw := values.Get("pinned"); raw != "" {
		pinned, parseErr := strconv.ParseBool(raw)
		if parseErr != nil {
			return store.Query{}, badRequest("query parameter %q must be true or false", "pinned")
		}
		query.Pinned = &pinned
	}
	return query, nil
}

func parseIntParameter(values url.Values, name string) (int, error) {
	raw := values.Get(name)
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil {
		return 0, badRequest("query parameter %q must be an integer", name)
	}
	return value, nil
}
