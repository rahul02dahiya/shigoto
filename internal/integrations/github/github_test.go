package github

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAssignedReadOnly(t *testing.T) {
	var seen int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen++
		if r.Method != "GET" || r.Header.Get("Authorization") != "Bearer fixture" {
			t.Errorf("unexpected request")
		}
		switch r.URL.Path {
		case "/user":
			w.Write([]byte(`{"login":"demo"}`))
		case "/repos/owner/repo/issues":
			if r.URL.Query().Get("assignee") != "demo" || r.URL.Query().Get("page") != "2" {
				t.Error("wrong query")
			}
			w.Write([]byte(`[{"number":1,"title":"Issue","state":"open"},{"number":2,"pull_request":{}}]`))
		default:
			t.Error("unexpected endpoint")
			w.WriteHeader(404)
		}
	}))
	defer server.Close()
	c := Client{base: server.URL, http: server.Client(), token: "fixture"}
	rows, err := c.Assigned(context.Background(), "owner/repo", 2)
	if err != nil || len(rows) != 1 || rows[0].Number != 1 || seen != 2 {
		t.Fatalf("%+v %v seen=%d", rows, err, seen)
	}
}
