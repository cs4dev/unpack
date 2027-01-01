package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVisitorCookie(t *testing.T) {
	v := visitors{[]byte("secret key")}
	visit := func(cookie string, headers ...string) (string, *http.Cookie) {
		r := httptest.NewRequest("POST", "/api/questions", nil)
		r.RemoteAddr = "127.0.0.1:5000"
		if cookie != "" {
			r.AddCookie(&http.Cookie{Name: visitorCookie, Value: cookie})
		}
		for _, h := range headers {
			name, value, _ := strings.Cut(h, "=")
			r.Header.Set(name, value)
		}
		w := httptest.NewRecorder()
		who := v.identify(w, r)
		if set := w.Result().Cookies(); len(set) == 1 {
			return who.ID, set[0]
		}
		return who.ID, nil
	}
	id, set := visit("")
	if set == nil || !set.HttpOnly || set.SameSite != http.SameSiteLaxMode || set.Secure {
		t.Fatalf("first visit set %v", set)
	}
	if again, other := visit(set.Value); again != id || other != nil {
		t.Errorf("the next question came from %q and set %v", again, other)
	}
	_, signature, _ := strings.Cut(set.Value, ".")
	elsewhere := visitors{[]byte("another key")}
	for _, forged := range []string{"someone", "someone.", "someone." + signature, id + ".", id, "." + signature, "someone." + elsewhere.hash("visitor", "someone")} {
		if got, other := visit(forged); got == "someone" || got == id || got == "" || other == nil {
			t.Errorf("%q was accepted as %q", forged, got)
		}
	}
	if _, set := visit("", "X-Forwarded-Proto=https"); !set.Secure {
		t.Error("not Secure over HTTPS")
	}
}

func TestNetwork(t *testing.T) {
	for _, c := range []struct{ name, peer, forwarded, want string }{
		{"direct", "203.0.113.7:1", "", "203.0.113.7"},
		{"direct, with a made-up header", "203.0.113.7:1", "198.51.100.1", "203.0.113.7"},
		{"through the proxy", "172.18.0.1:1", "198.51.100.1", "198.51.100.1"},
		{"through the proxy, with a made-up entry", "127.0.0.1:1", "1.2.3.4, 198.51.100.1", "198.51.100.1"},
		{"unreadable header", "127.0.0.1:1", "nobody", "127.0.0.1"},
		{"IPv6 by connection", "[::1]:1", "2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64"},
		{"IPv4 written as IPv6", "[::ffff:127.0.0.1]:1", "::ffff:198.51.100.1", "198.51.100.1"},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = c.peer
		if c.forwarded != "" {
			r.Header.Set("X-Forwarded-For", c.forwarded)
		}
		if got := network(r); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
		if who := (visitors{[]byte("k")}).identify(httptest.NewRecorder(), r); strings.Contains(who.Address, c.want) || len(who.Address) != 64 {
			t.Errorf("%s: the address is not hidden: %s", c.name, who.Address)
		}
	}
}
