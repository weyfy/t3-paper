package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHTTPContract(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer fixture" || r.Header.Get("Accept") != "application/json" {
			t.Error("missing authentication or accept")
		}
		if r.Method != "POST" || r.Header.Get("Content-Type") != "application/json" {
			t.Error("request metadata")
		}
		b, _ := io.ReadAll(r.Body)
		if string(b) != `{"hello":"world"}` {
			t.Errorf("body: %s", b)
		}
		want := ""
		if strings.HasPrefix(r.URL.Path, "/api/orchestration/") {
			want = "2"
		}
		if r.Header.Get("x-t3-orchestration-protocol") != want {
			t.Error("protocol header scope")
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	c := newClient(config{URL: srv.URL + "///", Token: "fixture"})
	for _, path := range []string{"/api/orchestration/example", "/api/auth/example"} {
		var out struct {
			OK bool `json:"ok"`
		}
		if err := c.doProtocol("POST", path, map[string]string{"hello": "world"}, &out, 2); err != nil || !out.OK {
			t.Fatalf("%+v %v", out, err)
		}
	}
}

func TestHTTPErrors(t *testing.T) {
	for _, status := range []int{200, 204, 401, 500} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(status)
				w.Write([]byte(strings.Repeat("x", 400)))
			}))
			defer srv.Close()
			c := newClient(config{URL: srv.URL})
			err := c.do("GET", "/", nil, nil)
			if status < 300 {
				if err != nil {
					t.Fatal(err)
				}
				return
			}
			var he *httpError
			if !errors.As(err, &he) || he.status != status || len(he.body) != 300 {
				t.Fatalf("error: %v", err)
			}
		})
	}
	c := newClient(config{URL: ":bad"})
	if err := c.do("GET", "/", nil, nil); err == nil {
		t.Fatal("invalid URL accepted")
	}
	if err := c.do("POST", "/", make(chan int), nil); err == nil {
		t.Fatal("unserializable input accepted")
	}
}
