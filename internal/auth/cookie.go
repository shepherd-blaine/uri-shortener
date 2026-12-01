package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const CookieName = "user_id"

var (
	ErrMissing   = errors.New("user cookie is missing")
	ErrMalformed = errors.New("invalid user cookie format")
	ErrSignature = errors.New("invalid user cookie signature")
)

type Auth struct {
	secret []byte
	secure bool
}

func New(secret string, secure bool) *Auth {
	return &Auth{secret: []byte(secret), secure: secure}
}

func (a *Auth) UserID(r *http.Request) (string, error) {
	cookie, err := r.Cookie(CookieName)
	if err != nil {
		return "", ErrMissing
	}

	userID, signature, ok := strings.Cut(cookie.Value, ":")
	if !ok || userID == "" || signature == "" || strings.Contains(signature, ":") {
		return "", ErrMalformed
	}

	actual, err := hex.DecodeString(signature)
	if err != nil || !hmac.Equal(a.sign(userID), actual) {
		return "", ErrSignature
	}
	return userID, nil
}

func (a *Auth) Issue(w http.ResponseWriter) (string, error) {
	var random [16]byte
	if _, err := rand.Read(random[:]); err != nil {
		return "", fmt.Errorf("generate user ID: %w", err)
	}
	userID := hex.EncodeToString(random[:])

	http.SetCookie(w, &http.Cookie{
		Name:     CookieName,
		Value:    userID + ":" + hex.EncodeToString(a.sign(userID)),
		Path:     "/",
		HttpOnly: true,
		Secure:   a.secure,
		SameSite: http.SameSiteLaxMode,
	})
	return userID, nil
}

func (a *Auth) sign(userID string) []byte {
	h := hmac.New(sha256.New, a.secret)
	h.Write([]byte(userID))
	return h.Sum(nil)
}
