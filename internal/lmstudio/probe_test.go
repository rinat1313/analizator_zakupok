package lmstudio_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rinat1313/analizator_zakupok/internal/lmstudio"
)

func TestProbeHitsModelsWithoutChat(t *testing.T) {
	var got string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Method + " " + r.URL.Path
		if r.URL.Path != "/v1/models" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[]}`))
	}))
	defer srv.Close()

	cl := lmstudio.New(lmstudio.Options{BaseURL: srv.URL + "/v1", Model: "x"})
	u, err := cl.Probe(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(u, "/v1/models") {
		t.Fatalf("url=%s", u)
	}
	if got != "GET /v1/models" {
		t.Fatalf("got=%q", got)
	}
}
