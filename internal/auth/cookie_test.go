package auth_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http/httptest"
	"strings"
	"testing"

	"uri-shortener/internal/auth"
)

func TestCookieSignature(t *testing.T) {
	a := auth.New("test-secret", true)
	w := httptest.NewRecorder()
	userID, err := a.Issue(w)
	if err != nil {
		t.Fatal(err)
	}
	cookies := w.Result().Cookies()
	if len(cookies) != 1 || !cookies[0].Secure || len(userID) != 32 {
		t.Fatal("expected a secure cookie with a random 128-bit user ID")
	}
	mac := hmac.New(sha256.New, []byte("test-secret"))
	mac.Write([]byte(userID))
	want := userID + ":" + hex.EncodeToString(mac.Sum(nil))
	if cookies[0].Value != want {
		t.Fatal("cookie does not contain the expected HMAC-SHA256 signature")
	}

	r := httptest.NewRequest("GET", "/", strings.NewReader(""))
	r.AddCookie(cookies[0])
	if got, err := a.UserID(r); err != nil || got != userID {
		t.Fatalf("valid cookie was rejected: user=%q, err=%v", got, err)
	}
	if _, err := auth.New("different-secret", true).UserID(r); !errors.Is(err, auth.ErrSignature) {
		t.Fatalf("a different signing key must reject the cookie, got %v", err)
	}
}
