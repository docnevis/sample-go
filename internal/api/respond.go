package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"example.com/notes/internal/notes"
)

const MaxRequestBodyBytes = 1 << 20

type errorResponse struct {
	Error string `json:"error"`
	Field string `json:"field,omitempty"`
}

type requestError struct {
	status  int
	message string
}

func (e *requestError) Error() string {
	return e.message
}

func badRequest(format string, args ...any) error {
	return &requestError{status: http.StatusBadRequest, message: fmt.Sprintf(format, args...)}
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	encoder := json.NewEncoder(w)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(value)
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	mediaType := strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0])
	if mediaType != "" && mediaType != "application/json" {
		return &requestError{status: http.StatusUnsupportedMediaType, message: "content type must be application/json"}
	}

	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, MaxRequestBodyBytes))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return describeDecodeError(err)
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return badRequest("request body must contain a single JSON object")
	}
	return nil
}

func describeDecodeError(err error) error {
	var syntaxError *json.SyntaxError
	var typeError *json.UnmarshalTypeError
	var sizeError *http.MaxBytesError

	switch {
	case errors.Is(err, io.EOF):
		return badRequest("request body must not be empty")
	case errors.Is(err, io.ErrUnexpectedEOF):
		return badRequest("request body contains malformed JSON")
	case errors.As(err, &syntaxError):
		return badRequest("request body contains malformed JSON at offset %d", syntaxError.Offset)
	case errors.As(err, &typeError):
		return badRequest("field %q has the wrong type", typeError.Field)
	case errors.As(err, &sizeError):
		return &requestError{status: http.StatusRequestEntityTooLarge, message: fmt.Sprintf("request body must not exceed %d bytes", sizeError.Limit)}
	case strings.HasPrefix(err.Error(), "json: unknown field "):
		return badRequest("request body contains unknown field %s", strings.TrimPrefix(err.Error(), "json: unknown field "))
	default:
		return badRequest("invalid request body")
	}
}

func (s *Server) writeError(w http.ResponseWriter, r *http.Request, err error) {
	var validation *note.ValidationError
	var request *requestError

	switch {
	case errors.As(err, &validation):
		writeJSON(w, http.StatusUnprocessableEntity, errorResponse{Error: validation.Message, Field: validation.Field})
	case errors.As(err, &request):
		writeJSON(w, request.status, errorResponse{Error: request.message})
	case errors.Is(err, note.ErrNotFound):
		writeJSON(w, http.StatusNotFound, errorResponse{Error: err.Error()})
	default:
		s.logger.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "error", err)
		writeJSON(w, http.StatusInternalServerError, errorResponse{Error: "internal server error"})
	}
}
