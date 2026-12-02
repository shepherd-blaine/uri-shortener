package app_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"uri-shortener/internal/app"
	"uri-shortener/internal/config"
)

const baseURL = "http://localhost:8080"

func newHandler() http.Handler {
	return app.New(config.Config{BaseURL: baseURL, CookieSecret: "test-secret"})
}

func request(t *testing.T, handler http.Handler, method, path, body string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	if w.Code != status {
		t.Fatalf("%s %s: got status %d, want %d; body: %s", method, path, w.Code, status, w.Body.String())
	}
	return w
}

func shorten(t *testing.T, handler http.Handler, original string, cookie *http.Cookie) (string, *httptest.ResponseRecorder) {
	t.Helper()
	body, err := json.Marshal(map[string]string{"url": original})
	if err != nil {
		t.Fatal(err)
	}
	w := request(t, handler, http.MethodPost, "/api/shorten", string(body), cookie, http.StatusCreated)
	if w.Header().Get("Content-Type") != "application/json" {
		t.Fatal("shorten response is not JSON")
	}
	var result struct {
		URL string `json:"result"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(result.URL, baseURL+"/") || strings.TrimPrefix(result.URL, baseURL+"/") == "" {
		t.Fatalf("invalid short URL: %q", result.URL)
	}
	return result.URL, w
}

func TestUserLinks(t *testing.T) {
	handler := newHandler()
	originals := []string{"https://example.com/long/path?q=one&lang=ru#part", "http://example.org/another"}
	first, created := shorten(t, handler, originals[0], nil)
	cookies := created.Result().Cookies()
	if len(cookies) != 1 {
		t.Fatalf("expected one new cookie, got %d", len(cookies))
	}
	cookie := cookies[0]
	if cookie.Name != "user_id" || cookie.Path != "/" || !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("unexpected cookie attributes: %+v", cookie)
	}
	second, created := shorten(t, handler, originals[1], cookie)
	if first == second || created.Header().Get("Set-Cookie") != "" {
		t.Fatal("short IDs must differ, and a valid user cookie must be retained")
	}

	for i, short := range []string{first, second} {
		parsed, err := url.Parse(short)
		if err != nil {
			t.Fatal(err)
		}
		w := request(t, handler, http.MethodGet, parsed.Path, "", nil, http.StatusTemporaryRedirect)
		if w.Header().Get("Location") != originals[i] {
			t.Fatalf("unexpected redirect: %s", w.Header().Get("Location"))
		}
	}
	request(t, handler, http.MethodGet, "/unknown", "", nil, http.StatusNotFound)

	// An unrelated user gets a new identity and an empty history.
	empty := request(t, handler, http.MethodGet, "/api/user/urls", "", nil, http.StatusNoContent)
	if empty.Body.Len() != 0 || len(empty.Result().Cookies()) != 1 {
		t.Fatal("a new user must get a cookie and an empty 204 response")
	}
	otherCookie := empty.Result().Cookies()[0]
	empty = request(t, handler, http.MethodGet, "/api/user/urls", "", otherCookie, http.StatusNoContent)
	if empty.Body.Len() != 0 || empty.Header().Get("Set-Cookie") != "" {
		t.Fatal("an existing user with no links must get an empty 204 without a replacement cookie")
	}
	otherShort, _ := shorten(t, handler, originals[0], otherCookie)
	if otherShort == first || otherCookie.Value == cookie.Value {
		t.Fatal("users and their short IDs must differ")
	}

	for _, tc := range []struct {
		name      string
		cookie    *http.Cookie
		shorts    []string
		originals []string
	}{
		{"first user", cookie, []string{first, second}, originals},
		{"second user", otherCookie, []string{otherShort}, originals[:1]},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := request(t, handler, http.MethodGet, "/api/user/urls", "", tc.cookie, http.StatusOK)
			var links []struct {
				ShortURL    string `json:"short_url"`
				OriginalURL string `json:"original_url"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &links); err != nil {
				t.Fatal(err)
			}
			if len(links) != len(tc.shorts) {
				t.Fatalf("expected %d links, got %d", len(tc.shorts), len(links))
			}
			for i, link := range links {
				if link.ShortURL != tc.shorts[i] || link.OriginalURL != tc.originals[i] {
					t.Fatalf("unexpected link: %+v", link)
				}
			}
		})
	}
}

func TestCookieHandling(t *testing.T) {
	handler := newHandler()
	_, created := shorten(t, handler, "https://example.com", nil)
	valid := created.Result().Cookies()[0]
	userID, signature, _ := strings.Cut(valid.Value, ":")
	changed := "0" + signature[1:]
	if changed == signature {
		changed = "1" + signature[1:]
	}

	for _, tc := range []struct {
		name    string
		value   string
		status  int
		replace bool
	}{
		{"valid", valid.Value, http.StatusOK, false},
		{"empty", "", http.StatusUnauthorized, false},
		{"no separator", userID, http.StatusUnauthorized, false},
		{"missing user ID", ":" + signature, http.StatusUnauthorized, false},
		{"missing signature", userID + ":", http.StatusUnauthorized, false},
		{"extra separator", valid.Value + ":extra", http.StatusUnauthorized, false},
		{"changed signature", userID + ":" + changed, http.StatusNoContent, true},
		{"changed user ID", "other:" + signature, http.StatusNoContent, true},
		{"non-hex signature", userID + ":not-hex", http.StatusNoContent, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := request(t, handler, http.MethodGet, "/api/user/urls", "", &http.Cookie{Name: "user_id", Value: tc.value}, tc.status)
			if got := w.Header().Get("Set-Cookie") != ""; got != tc.replace {
				t.Fatalf("cookie replacement: got %v, want %v", got, tc.replace)
			}
			if tc.status == http.StatusNoContent && w.Body.Len() != 0 {
				t.Fatal("204 response must have no body")
			}
			if tc.replace && w.Result().Cookies()[0].Value == valid.Value {
				t.Fatal("an invalid signature must produce a new identity")
			}
		})
	}

	for _, value := range []string{"", userID + ":" + changed} {
		_, w := shorten(t, handler, "https://example.com/new", &http.Cookie{Name: "user_id", Value: value})
		if len(w.Result().Cookies()) != 1 || w.Result().Cookies()[0].Value == valid.Value {
			t.Fatal("shortening with an invalid cookie must issue a new identity")
		}
	}
}

func TestInvalidRequests(t *testing.T) {
	handler := newHandler()
	for _, tc := range []struct {
		name string
		body string
	}{
		{"empty", ""},
		{"broken JSON", `{"url":`},
		{"missing URL", `{}`},
		{"wrong URL type", `{"url":123}`},
		{"null", `null`},
		{"relative URL", `{"url":"/path"}`},
		{"missing host", `{"url":"https:///path"}`},
		{"unsupported scheme", `{"url":"javascript:alert(1)"}`},
		{"two objects", `{"url":"https://example.com"} {}`},
		{"trailing garbage", `{"url":"https://example.com"} garbage`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			request(t, handler, http.MethodPost, "/api/shorten", tc.body, nil, http.StatusBadRequest)
		})
	}
	request(t, handler, http.MethodPost, "/api/shorten", strings.Repeat(" ", (1<<20)+1), nil, http.StatusRequestEntityTooLarge)
	request(t, handler, http.MethodGet, "/api/shorten", "", nil, http.StatusMethodNotAllowed)
	request(t, handler, http.MethodPost, "/api/user/urls", "", nil, http.StatusMethodNotAllowed)
}
