package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDoor(t *testing.T) {
	const password = "open the parcel"
	setting, err := HashPassword(password + "\n")
	if err != nil || strings.Contains(setting, password) {
		t.Fatalf("hashed to %q, %v", setting, err)
	}
	site := func(setting string) http.Handler {
		door, err := NewDoor(setting, "secret key")
		if err != nil {
			t.Fatal(err)
		}
		return New(fakeDB{}, nil, fakeAsker{}, door, "secret key", t.TempDir(), "test")
	}
	send := func(h http.Handler, method, path, body, from string, cookies ...*http.Cookie) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
		r.RemoteAddr = from + ":1"
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	const me, other = "203.0.113.7", "203.0.113.8"
	h := site(setting)

	t.Run("closed without the password", func(t *testing.T) {
		for _, c := range [][2]string{
			{"GET", "/api/metrics"}, {"GET", "/api/metrics/net_gmv"}, {"GET", "/api/evals/latest"}, {"GET", "/api/map?service=food"},
			{"GET", "/api/map/stores"}, {"GET", "/api/places?q=a"}, {"GET", "/api/answers/a"}, {"POST", "/api/questions"},
			{"POST", "/api/questions/a/choice"}, {"GET", "/api/nope"}, {"PUT", "/api/session"}, {"POST", "/api/health"},
		} {
			if w := send(h, c[0], c[1], `{"question":"hello"}`, me); w.Code != 401 || w.Body.String() != "{\"error\":\"password\"}\n" {
				t.Errorf("%s %s: got %d %q", c[0], c[1], w.Code, w.Body)
			}
		}
		for _, path := range []string{"//api/metrics", "/x/../api/metrics", "/api/health/../metrics", "/api/session/../metrics"} {
			r := httptest.NewRequest("GET", "/", nil)
			r.URL.Path = path
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if strings.Contains(w.Body.String(), "net_gmv") {
				t.Errorf("%s: got %d %q", path, w.Code, w.Body)
			}
		}
		if w := send(h, "GET", "/api/health", "", me); w.Code != 200 {
			t.Errorf("health: got %d", w.Code)
		}
		if w := send(h, "GET", "/api/session", "", me); w.Body.String() != "{\"open\":false,\"password\":true}\n" {
			t.Errorf("session: got %q", w.Body)
		}
	})

	var access *http.Cookie
	t.Run("open with it", func(t *testing.T) {
		w := send(h, "POST", "/api/session", `{"password":" `+password+` "}`, me) // phones add spaces
		if w.Code != 200 || len(w.Result().Cookies()) != 1 {
			t.Fatalf("got %d %q", w.Code, w.Body)
		}
		access = w.Result().Cookies()[0]
		if !access.HttpOnly || access.SameSite != http.SameSiteLaxMode || strings.Contains(access.Value, setting) {
			t.Errorf("cookie %v", access)
		}
		if w := send(h, "GET", "/api/metrics", "", me, access); w.Code != 200 {
			t.Errorf("metrics: got %d", w.Code)
		}
		if w := send(h, "GET", "/api/session", "", me, access); w.Body.String() != "{\"open\":true,\"password\":true}\n" {
			t.Errorf("session: got %q", w.Body)
		}
	})
	t.Run("signing out", func(t *testing.T) {
		w := send(h, "DELETE", "/api/session", "", me, access)
		if set := w.Result().Cookies(); w.Code != 204 || len(set) != 1 || set[0].Name != access.Name || set[0].Path != access.Path || set[0].MaxAge >= 0 {
			t.Errorf("got %d %v", w.Code, set)
		}
	})
	t.Run("a made-up cookie, and a new password", func(t *testing.T) {
		if w := send(h, "GET", "/api/metrics", "", me, &http.Cookie{Name: accessCookie, Value: "yes"}); w.Code != 401 {
			t.Errorf("made up: got %d", w.Code)
		}
		changed, _ := HashPassword("another password")
		if w := send(site(changed), "GET", "/api/metrics", "", me, access); w.Code != 401 {
			t.Errorf("after a change: got %d", w.Code)
		}
	})
	t.Run("guessing", func(t *testing.T) {
		h := site(setting)
		for i := range triesPerWindow {
			if w := send(h, "POST", "/api/session", `{"password":"a guess"}`, me); w.Code != 401 || !strings.Contains(w.Body.String(), "wrong_password") || len(w.Result().Cookies()) != 0 {
				t.Fatalf("guess %d: got %d %q", i, w.Code, w.Body)
			}
		}
		if w := send(h, "POST", "/api/session", `{"password":"`+password+`"}`, me); w.Code != 429 {
			t.Errorf("one more: got %d", w.Code)
		}
		if w := send(h, "POST", "/api/session", `{"password":"`+password+`"}`, other); w.Code != 200 {
			t.Errorf("someone else: got %d", w.Code)
		}
	})
	t.Run("settings", func(t *testing.T) {
		if w := send(site(NoPassword), "GET", "/api/metrics", "", me); w.Code != 200 {
			t.Errorf("no password: got %d", w.Code)
		}
		for _, bad := range []string{"", ":", "open", password, "00:00", setting[:40]} {
			if _, err := NewDoor(bad, "secret key"); err == nil || (bad != "" && strings.Contains(err.Error(), bad) && len(bad) > 4) {
				t.Errorf("%q: %v", bad, err)
			}
		}
		if _, err := HashPassword("too short "); err == nil {
			t.Error("accepted a short password")
		}
	})
}
