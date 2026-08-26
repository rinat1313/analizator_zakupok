package lmpool

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/rinat1313/analizator_zakupok/internal/lmstudio"
)

func stubDocker(t *testing.T, docker bool) {
	t.Helper()
	orig := inDocker
	inDocker = func() bool { return docker }
	t.Cleanup(func() { inDocker = orig })
}

func TestLoadSingleEndpointIgnoresExtras(t *testing.T) {
	stubDocker(t, false)
	t.Setenv("LM_STUDIO_BASE_URL", "")
	dir := t.TempDir()
	path := filepath.Join(dir, "lm.yaml")
	content := []byte(`
endpoints:
  - base_url: http://127.0.0.1:1234/v1
    name: a
    model: m1
  - base_url: http://127.0.0.1:1235/v1
    name: b
    model: m2
health_interval_sec: 30
`)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := Load(path, lmstudio.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if p.MaxParallel() != 1 {
		t.Fatalf("max_parallel=%d", p.MaxParallel())
	}
	st := p.Status()
	if st.Total != 1 || st.MaxParallel != 1 || st.Mode != "single_exclusive" {
		t.Fatalf("status=%+v", st)
	}
	if p.BaseURL() != "http://127.0.0.1:1234/v1" {
		t.Fatalf("base=%s", p.BaseURL())
	}
	if p.Model() != "m1" {
		t.Fatalf("model=%s", p.Model())
	}
}

func TestLoadYAMLWinsOverEnv(t *testing.T) {
	stubDocker(t, false)
	t.Setenv("LM_STUDIO_BASE_URL", "http://host.docker.internal:1234/v1")
	dir := t.TempDir()
	path := filepath.Join(dir, "lm.yaml")
	content := []byte(`
endpoints:
  - base_url: http://192.168.1.124:1234/v1
    api_key: from-yaml
    model: yaml-model
    name: lan
`)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}

	p, err := Load(path, lmstudio.Options{
		BaseURL: "http://host.docker.internal:1234/v1",
		APIKey:  "from-env",
		Model:   "env-model",
	})
	if err != nil {
		t.Fatal(err)
	}
	if p.BaseURL() != "http://192.168.1.124:1234/v1" {
		t.Fatalf("base=%s", p.BaseURL())
	}
	if p.Model() != "yaml-model" {
		t.Fatalf("model=%s", p.Model())
	}
	st := p.Status()
	if len(st.Endpoints) != 1 || st.Endpoints[0].Name != "lan" {
		t.Fatalf("status=%+v", st)
	}
	info := p.Info()
	if info.Source != "file" || info.RawBaseURL != "http://192.168.1.124:1234/v1" || info.EffectiveURL != "http://192.168.1.124:1234/v1" || info.Rewritten {
		t.Fatalf("info=%+v", info)
	}
	if !info.FileRead || info.FilePath != path {
		t.Fatalf("file info=%+v", info)
	}
}

func TestPickSingleEndpointYAMLWinsAPIKey(t *testing.T) {
	stubDocker(t, false)
	t.Setenv("LM_STUDIO_BASE_URL", "http://host.docker.internal:1234/v1")
	ep, _, _, _, err := pickSingleEndpoint([]EndpointConfig{{
		BaseURL: "http://192.168.1.124:1234/v1",
		APIKey:  "from-yaml",
		Model:   "yaml-model",
		Name:    "lan",
	}}, lmstudio.Options{
		BaseURL: "http://host.docker.internal:1234/v1",
		APIKey:  "from-env",
		Model:   "env-model",
	})
	if err != nil {
		t.Fatal(err)
	}
	if ep.BaseURL != "http://192.168.1.124:1234/v1" || ep.APIKey != "from-yaml" || ep.Model != "yaml-model" || ep.Name != "lan" {
		t.Fatalf("%+v", ep)
	}
}

func TestPickSingleEndpointEnvFallback(t *testing.T) {
	stubDocker(t, false)
	t.Setenv("LM_STUDIO_BASE_URL", "http://10.0.0.5:1234/v1")
	ep, _, _, _, err := pickSingleEndpoint(nil, lmstudio.Options{Model: "env-model", APIKey: "k"})
	if err != nil {
		t.Fatal(err)
	}
	if ep.BaseURL != "http://10.0.0.5:1234/v1" {
		t.Fatalf("base=%s", ep.BaseURL)
	}
	if ep.Model != "env-model" {
		t.Fatalf("model=%s", ep.Model)
	}
}

func TestPickSingleEndpointEmptyYAMLUsesEnv(t *testing.T) {
	stubDocker(t, false)
	t.Setenv("LM_STUDIO_BASE_URL", "http://10.0.0.5:1234/v1")
	ep, _, _, _, err := pickSingleEndpoint([]EndpointConfig{{BaseURL: "  ", Name: "x"}}, lmstudio.Options{Model: "m"})
	if err != nil {
		t.Fatal(err)
	}
	if ep.BaseURL != "http://10.0.0.5:1234/v1" {
		t.Fatalf("base=%s", ep.BaseURL)
	}
}

func TestPickSingleEndpointEmptyEnvUsesYAML(t *testing.T) {
	stubDocker(t, false)
	t.Setenv("LM_STUDIO_BASE_URL", "")
	ep, _, _, _, err := pickSingleEndpoint([]EndpointConfig{{
		BaseURL: "http://192.168.1.124:1234/v1",
		Model:   "m",
	}}, lmstudio.Options{BaseURL: "http://127.0.0.1:1234/v1"})
	if err != nil {
		t.Fatal(err)
	}
	if ep.BaseURL != "http://192.168.1.124:1234/v1" {
		t.Fatalf("base=%s", ep.BaseURL)
	}
}

func TestRewriteLoopbackURL(t *testing.T) {
	cases := []struct {
		name     string
		raw      string
		inDocker bool
		want     string
	}{
		{"host loopback", "http://127.0.0.1:1234/v1", false, "http://127.0.0.1:1234/v1"},
		{"docker loopback", "http://127.0.0.1:1234/v1", true, "http://host.docker.internal:1234/v1"},
		{"docker localhost", "http://localhost:1234/v1", true, "http://host.docker.internal:1234/v1"},
		{"docker ipv6", "http://[::1]:1234/v1", true, "http://host.docker.internal:1234/v1"},
		{"docker lan", "http://192.168.1.124:1234/v1", true, "http://192.168.1.124:1234/v1"},
		{"docker already", "http://host.docker.internal:1234/v1", true, "http://host.docker.internal:1234/v1"},
		{"host lan", "http://192.168.1.124:1234/v1", false, "http://192.168.1.124:1234/v1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := rewriteLoopbackURL(tc.raw, tc.inDocker)
			if got != tc.want {
				t.Fatalf("got %s want %s", got, tc.want)
			}
		})
	}
}

func TestPickSingleEndpointDockerRewritesLoopback(t *testing.T) {
	stubDocker(t, true)
	t.Setenv("LM_STUDIO_BASE_URL", "")
	ep, source, raw, rewritten, err := pickSingleEndpoint([]EndpointConfig{{
		BaseURL: "http://127.0.0.1:1234/v1",
		Model:   "m",
	}}, lmstudio.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if ep.BaseURL != "http://host.docker.internal:1234/v1" {
		t.Fatalf("base=%s", ep.BaseURL)
	}
	if source != "file" || raw != "http://127.0.0.1:1234/v1" || !rewritten {
		t.Fatalf("source=%s raw=%s rewritten=%v", source, raw, rewritten)
	}
}

func TestPickSingleEndpointDockerKeepsLAN(t *testing.T) {
	stubDocker(t, true)
	t.Setenv("LM_STUDIO_BASE_URL", "http://host.docker.internal:1234/v1")
	ep, source, raw, rewritten, err := pickSingleEndpoint([]EndpointConfig{{
		BaseURL: "http://192.168.1.124:1234/v1",
		Model:   "m",
	}}, lmstudio.Options{BaseURL: "http://host.docker.internal:1234/v1"})
	if err != nil {
		t.Fatal(err)
	}
	if ep.BaseURL != "http://192.168.1.124:1234/v1" {
		t.Fatalf("base=%s", ep.BaseURL)
	}
	if source != "file" || rewritten || raw != "http://192.168.1.124:1234/v1" {
		t.Fatalf("source=%s raw=%s rewritten=%v", source, raw, rewritten)
	}
}

func TestTryHoldExclusive(t *testing.T) {
	stubDocker(t, false)
	p, err := Load("", lmstudio.Options{BaseURL: "http://127.0.0.1:1/v1", Model: "x"})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	ctx1, release, err := p.Hold(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer release()

	if _, _, ok := p.TryHold(ctx); ok {
		t.Fatal("second TryHold must fail while busy")
	}

	_, _, err = p.ChatMaxTokens(context.Background(), nil, 8)
	if err == nil || !strings.Contains(err.Error(), "занята") {
		t.Fatalf("expected busy error, got %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, _, e := p.ChatMaxTokens(ctx1, []lmstudio.Message{
			{Role: "user", Content: "hi"},
		}, 8)
		done <- e
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("owner chat blocked unexpectedly")
	}

	if p.Status().Busy != 1 {
		t.Fatal("expected busy while held")
	}
	release()
	if p.Status().Busy != 0 {
		t.Fatal("busy leaked after release")
	}
}

func TestHoldQueuesSecondCaller(t *testing.T) {
	stubDocker(t, false)
	p, err := Load("", lmstudio.Options{BaseURL: "http://127.0.0.1:1/v1", Model: "x"})
	if err != nil {
		t.Fatal(err)
	}
	_, release, err := p.Hold(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	got := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		defer cancel()
		_, _, e := p.Hold(ctx)
		got <- e
	}()

	select {
	case e := <-got:
		if e == nil {
			t.Fatal("second Hold should time out while first holds")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("second Hold did not return")
	}
	release()

	ctx2, release2, err := p.Hold(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	_ = ctx2
	release2()
}

func TestProbeDoesNotHold(t *testing.T) {
	stubDocker(t, false)
	p, err := Load("", lmstudio.Options{BaseURL: "http://127.0.0.1:1/v1", Model: "x"})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	_, _ = p.Probe(ctx)
	if p.Status().Busy != 0 {
		t.Fatal("probe must not take exclusive hold")
	}
}
