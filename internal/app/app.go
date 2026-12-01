package app

import (
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"net/url"
	"strings"

	"uri-shortener/internal/auth"
	"uri-shortener/internal/config"
	"uri-shortener/internal/storage"
)

const maxRequestBody = 1 << 20 // 1 MiB

type App struct {
	baseURL string
	store   *storage.Memory
	auth    *auth.Auth
}

type userURL struct {
	ShortURL    string `json:"short_url"`
	OriginalURL string `json:"original_url"`
}

func New(cfg config.Config) http.Handler {
	a := &App{
		baseURL: cfg.BaseURL,
		store:   storage.NewMemory(),
		auth:    auth.New(cfg.CookieSecret, strings.HasPrefix(cfg.BaseURL, "https://")),
	}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/shorten", a.shorten)
	mux.HandleFunc("GET /api/user/urls", a.userURLs)
	mux.HandleFunc("GET /{id}", a.redirect)
	return mux
}

func (a *App) shorten(w http.ResponseWriter, r *http.Request) {
	var request struct {
		URL string `json:"url"`
	}

	r.Body = http.MaxBytesReader(w, r.Body, maxRequestBody)
	decoder := json.NewDecoder(r.Body)
	err := decoder.Decode(&request)
	if err == nil {
		var extra any
		err = decoder.Decode(&extra)
		if errors.Is(err, io.EOF) {
			err = nil
		} else if err == nil {
			err = errors.New("multiple JSON values")
		}
	}
	if err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			http.Error(w, "request body is too large", http.StatusRequestEntityTooLarge)
		} else {
			http.Error(w, "expected one JSON object with a url field", http.StatusBadRequest)
		}
		return
	}

	original, err := url.Parse(request.URL)
	if err != nil || (original.Scheme != "http" && original.Scheme != "https") || original.Hostname() == "" {
		http.Error(w, "url must be an absolute http(s) URL", http.StatusBadRequest)
		return
	}

	userID, err := a.auth.UserID(r)
	if err != nil {
		userID, err = a.auth.Issue(w)
		if err != nil {
			serverError(w, err)
			return
		}
	}

	link := a.store.Save(userID, request.URL)
	writeJSON(w, http.StatusCreated, struct {
		Result string `json:"result"`
	}{Result: a.baseURL + "/" + link.ID})
}

func (a *App) redirect(w http.ResponseWriter, r *http.Request) {
	originalURL, ok := a.store.Get(r.PathValue("id"))
	if !ok {
		http.NotFound(w, r)
		return
	}
	http.Redirect(w, r, originalURL, http.StatusTemporaryRedirect)
}

func (a *App) userURLs(w http.ResponseWriter, r *http.Request) {
	userID, err := a.auth.UserID(r)
	if errors.Is(err, auth.ErrMalformed) {
		http.Error(w, "invalid user cookie format", http.StatusUnauthorized)
		return
	}
	if err != nil {
		userID, err = a.auth.Issue(w)
		if err != nil {
			serverError(w, err)
			return
		}
	}

	links := a.store.List(userID)
	if len(links) == 0 {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	result := make([]userURL, 0, len(links))
	for _, link := range links {
		result = append(result, userURL{
			ShortURL:    a.baseURL + "/" + link.ID,
			OriginalURL: link.OriginalURL,
		})
	}
	writeJSON(w, http.StatusOK, result)
}

func writeJSON(w http.ResponseWriter, status int, value any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(value); err != nil {
		log.Printf("write JSON response: %v", err)
	}
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("request failed: %v", err)
	http.Error(w, "internal server error", http.StatusInternalServerError)
}
