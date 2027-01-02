package api

import (
	"cmp"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"unpack/internal/ask"
)

const visitorCookie = "visitor"

// The day changes when the limits start again, so the same address gives another hash tomorrow.
var singapore = time.FixedZone("SGT", 8*60*60)

// visitors tells visitors apart without knowing who they are.
type visitors struct{ secret []byte }

// identify reads the visitor's cookie, or sets a new one when it is missing or not ours.
func (v visitors) identify(w http.ResponseWriter, r *http.Request) ask.Visitor {
	who := ask.Visitor{Address: v.hash("address", time.Now().In(singapore).Format(time.DateOnly), network(r))}
	if who.ID = v.known(r); who.ID == "" {
		who.ID = v.remember(w, r, rand.Text())
	}
	return who
}

// enter does the same when a visitor opens the site, and starts the cookie's 30 days again.
func (v visitors) enter(w http.ResponseWriter, r *http.Request) (id string) {
	return v.remember(w, r, cmp.Or(v.known(r), rand.Text()))
}

// known is the id in the visitor's cookie, or empty when that is missing or not ours.
func (v visitors) known(r *http.Request) string {
	if c, err := r.Cookie(visitorCookie); err == nil {
		if id, signature, _ := strings.Cut(c.Value, "."); hmac.Equal([]byte(signature), []byte(v.hash("visitor", id))) {
			return id
		}
	}
	return ""
}

func (v visitors) remember(w http.ResponseWriter, r *http.Request, id string) string {
	http.SetCookie(w, lasting(r, visitorCookie, id+"."+v.hash("visitor", id)))
	return id
}

// lasting is a cookie for 30 days that scripts cannot read.
func lasting(r *http.Request, name, value string) *http.Cookie {
	return &http.Cookie{
		Name: name, Value: value, Path: "/api",
		MaxAge: int((30 * 24 * time.Hour).Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode,
		Secure: behindProxy(r) && r.Header.Get("X-Forwarded-Proto") == "https",
	}
}

func (v visitors) hash(parts ...string) string {
	h := hmac.New(sha256.New, v.secret)
	h.Write([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(h.Sum(nil))
}

// network is where a request came from: an IPv4 address, or an IPv6 /64, which is one connection.
func network(r *http.Request) string {
	from := peer(r)
	if behindProxy(r) {
		// The last entry is the one our own proxy wrote. A visitor can make up the others.
		list := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
		if a, err := netip.ParseAddr(strings.TrimSpace(list[len(list)-1])); err == nil {
			from = a.Unmap().WithZone("")
		}
	}
	if from.Is6() {
		return netip.PrefixFrom(from, 64).Masked().String()
	}
	return from.String()
}

// behindProxy is true for a request from this machine or a private network. Headers about the
// visitor are believed only then.
func behindProxy(r *http.Request) bool {
	from := peer(r)
	return from.IsLoopback() || from.IsPrivate()
}

func peer(r *http.Request) netip.Addr {
	from, _ := netip.ParseAddrPort(r.RemoteAddr) // set by net/http; the zero address counts as one visitor
	return from.Addr().Unmap().WithZone("")
}
