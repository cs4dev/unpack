package api

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	// NoPassword as the setting lets everyone in. It is for a developer's own computer.
	NoPassword = "off"

	shortestPassword = 10
	rounds           = 600_000 // of PBKDF2; changing it makes every stored hash useless
	triesPerWindow   = 10      // from one network address
	triesWindow      = 15 * time.Minute
	accessCookie     = "access"
)

// Door lets in visitors who know the site password (SPEC §4.9).
type Door struct {
	salt, hash []byte // no hash: everyone may enter
	access     string // the cookie of those let in; another password or secret makes another one
	checking   chan struct{}

	mu    sync.Mutex
	until time.Time
	tries map[string]int
}

// NewDoor reads the setting: NoPassword, or what HashPassword returned.
func NewDoor(setting, secret string) (*Door, error) {
	d := &Door{access: visitors{[]byte(secret)}.hash("access", setting), checking: make(chan struct{}, 1)}
	if setting == NoPassword {
		return d, nil
	}
	salt, hash, _ := strings.Cut(setting, ":")
	var errs [2]error
	d.salt, errs[0] = hex.DecodeString(salt)
	d.hash, errs[1] = hex.DecodeString(hash)
	if errors.Join(errs[:]...) != nil || len(d.salt) == 0 || len(d.hash) != sha256.Size {
		return nil, errors.New("the site password setting is not a hash: set it with scripts/set-password.sh")
	}
	return d, nil
}

// HashPassword returns what the setting holds instead of the password itself.
func HashPassword(password string) (string, error) {
	password = strings.TrimSpace(password)
	if utf8.RuneCountInString(password) < shortestPassword {
		return "", errors.New("the site password needs at least 10 characters")
	}
	salt := make([]byte, 16)
	_, _ = rand.Read(salt) // never fails
	hash, err := derive(password, salt)
	return hex.EncodeToString(salt) + ":" + hex.EncodeToString(hash), err
}

func derive(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, rounds, sha256.Size)
}

func (d *Door) open(r *http.Request) bool {
	if d.hash == nil {
		return true
	}
	c, err := r.Cookie(accessCookie)
	return err == nil && hmac.Equal([]byte(c.Value), []byte(d.access))
}

// guard keeps everyone else out of next.
func (d *Door) guard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !d.open(r) {
			reply(w, http.StatusUnauthorized, map[string]string{"error": "password"})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// addSession calls enter for each visitor who opens the site and may come in.
func (d *Door) addSession(mux *http.ServeMux, enter http.HandlerFunc) {
	mux.HandleFunc("GET /api/session", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if d.open(r) {
			enter(w, r)
		}
		reply(w, http.StatusOK, map[string]bool{"open": d.open(r), "password": d.hash != nil})
	})
	mux.HandleFunc("DELETE /api/session", func(w http.ResponseWriter, r *http.Request) {
		gone := lasting(r, accessCookie, "")
		gone.MaxAge = -1
		http.SetCookie(w, gone)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/session", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Password string `json:"password"`
		}
		if !read(w, r, &in) {
			return
		}
		from := network(r)
		if !d.mayTry(from) {
			slog.WarnContext(r.Context(), "too many wrong site passwords from one address")
			reply(w, http.StatusTooManyRequests, map[string]string{"error": "too_many_tries"})
			return
		}
		right, err := d.right(r.Context(), in.Password)
		if err != nil {
			reply(w, http.StatusServiceUnavailable, map[string]string{"error": "failed"})
			return
		}
		if !right {
			reply(w, http.StatusUnauthorized, map[string]string{"error": "wrong_password"})
			return
		}
		d.forget(from)
		http.SetCookie(w, lasting(r, accessCookie, d.access))
		enter(w, r)
		reply(w, http.StatusOK, map[string]bool{"open": true})
	})
}

// right compares one password at a time, so that guesses cannot keep every processor busy.
func (d *Door) right(ctx context.Context, password string) (bool, error) {
	if d.hash == nil {
		return true, nil
	}
	select {
	case d.checking <- struct{}{}:
		defer func() { <-d.checking }()
	case <-ctx.Done():
		return false, ctx.Err()
	}
	got, err := derive(strings.TrimSpace(password), d.salt)
	return hmac.Equal(got, d.hash), err
}

// mayTry counts a try before it is checked, so many at once do not slip through.
func (d *Door) mayTry(from string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	if now := time.Now(); now.After(d.until) {
		d.until, d.tries = now.Add(triesWindow), map[string]int{}
	}
	d.tries[from]++
	return d.tries[from] <= triesPerWindow
}

func (d *Door) forget(from string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.tries, from)
}
