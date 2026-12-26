package kalathos_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"

	kalathos "kalathos.ai/sdk-go"
)

func TestFetcherSeedsResolveServerSideWithTheSecretKey(t *testing.T) {
	var mu sync.Mutex
	var got *http.Request
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = r.Clone(context.Background())
		mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Cache-Control", "private, max-age=300")
		_, _ = w.Write([]byte(`{"seed_id":"sd_01","variant":"a","html":"<section><p>Hi</p></section>","jsonld":{}}`))
	}))
	defer srv.Close()
	s, err := kalathos.NewFetcherSeeds(kalathos.FetcherSeedsConfig{
		SecretKey: "kl_sk_test_x", FieldID: "fld_t", Endpoint: srv.URL,
		Routes: []kalathos.SeedRoute{{Match: "/products/*", Goal: "purchase"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if html := s.Render(context.Background(), "/products/mug"); !strings.Contains(html, `data-seed-id="sd_01"`) {
		t.Fatalf("Render = %q", html)
	}
	mu.Lock()
	defer mu.Unlock()
	if got == nil {
		t.Fatal("the resolver was not called")
	}
	if got.URL.Path != "/v1/seeds/server-resolve" {
		t.Errorf("path = %s", got.URL.Path)
	}
	if a := got.Header.Get("Authorization"); a != "Bearer kl_sk_test_x" {
		t.Errorf("Authorization = %q", a)
	}
	if o := got.Header.Get("Origin"); o != "" {
		t.Errorf("Origin = %q, want none", o)
	}
	q := got.URL.Query()
	if q.Get("field") != "fld_t" || q.Get("goal") != "purchase" || q.Get("archetype") != "products_mug" || q.Has("key") || q.Has("session") {
		t.Errorf("query = %v", q)
	}
}

func TestFetcherSeedsRequireASecretKey(t *testing.T) {
	for _, key := range []string{"", "kl_pk_live_x", "kl_pk_test_x", "sk_live_x"} {
		if _, err := kalathos.NewFetcherSeeds(kalathos.FetcherSeedsConfig{SecretKey: key, FieldID: "fld_t"}); err == nil || !strings.Contains(err.Error(), "kl_sk_") {
			t.Errorf("%q: err = %v", key, err)
		}
	}
	if _, err := kalathos.NewFetcherSeeds(kalathos.FetcherSeedsConfig{SecretKey: "kl_sk_live_x"}); err == nil {
		t.Error("FieldID is required")
	}
}

func TestRenderSeedHTMLAcceptsLinksTheAPIRenders(t *testing.T) {
	for _, href := range []string{
		"https://shop.example/it&#39;s-here",
		"https://Shop.Example.com/x",
		"/it&#x27;s",
		"https://shop.example/x?a=1&amp;b=2",
	} {
		got := kalathos.RenderSeedHTML(`<section><p><a href="`+href+`">X</a></p></section>`, nil, "sd_1", "")
		if !strings.Contains(got, `href="`+href+`"`) {
			t.Errorf("%s: link dropped, got %q", href, got)
		}
	}
	for _, href := range []string{"javascript:alert(1)", "//evil.example/", "https://x.example/&#106;", "jav&#97;script:x"} {
		if got := kalathos.RenderSeedHTML(`<section><p><a href="`+href+`">X</a></p></section>`, nil, "sd_1", ""); got != "" {
			t.Errorf("%s: unsafe link accepted: %q", href, got)
		}
	}
}

// testdata/sdk-seeds.json is generated from the API's renderer (TestSDKSeedFixtures).
func TestRenderSeedHTMLKeepsEverySeedTheAPIRenders(t *testing.T) {
	raw, err := os.ReadFile("testdata/sdk-seeds.json")
	if err != nil {
		t.Fatal(err)
	}
	var f struct {
		Cases []struct {
			Name   string                 `json:"name"`
			SeedID string                 `json:"seed_id"`
			HTML   string                 `json:"html"`
			JSONLD map[string]interface{} `json:"jsonld"`
			Hrefs  []string               `json:"hrefs"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	if len(f.Cases) == 0 {
		t.Fatal("no fixtures")
	}
	for _, c := range f.Cases {
		out := kalathos.RenderSeedHTML(c.HTML, c.JSONLD, c.SeedID, "")
		if out == "" {
			t.Errorf("%s: rejected\n%s", c.Name, c.HTML)
			continue
		}
		for _, h := range c.Hrefs {
			if !strings.Contains(out, `href="`+h+`"`) {
				t.Errorf("%s: lost href %q", c.Name, h)
			}
		}
	}
}
