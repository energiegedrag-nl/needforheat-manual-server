package needforheatmanualserver

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"

	"golang.org/x/text/language"
)

func testServer() *Server {
	page := &fstest.MapFile{Data: []byte("<p>x</p>")}
	fsys := fstest.MapFS{
		"campaigns/generic/privacy/nl-NL/index.html":      page,
		"campaigns/generic/privacy/en-US/index.html":      page,
		"campaigns/generic/privacy-full/nl-NL/index.html": page,
		"campaigns/generic/privacy-full/en-US/index.html": page,
		"devices/lrm/display_names.json":                  {Data: []byte(`{}`)},
		"devices/lrm/manufacturer/charts.json":            {Data: []byte(`{"from":"firmware"}`)},
		"devices/lrm/manufacturer/box_contents.json":      {Data: []byte(`{"nl-NL":["module"]}`)},
		"devices/p1/charts.json":                          {Data: []byte(`{"from":"campaign"}`)},
		"devices/p1/manufacturer/charts.json":             {Data: []byte(`{"from":"firmware"}`)},
	}
	return NewServer(fsys, ServerOptions{FallbackLanguage: language.MustParse("nl-NL")})
}

func get(t *testing.T, s *Server, target, acceptLang, referer string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, target, nil) // Host: example.com
	if acceptLang != "" {
		req.Header.Set("Accept-Language", acceptLang)
	}
	if referer != "" {
		req.Header.Set("Referer", referer)
	}
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	return rec
}

// A relative link (../../privacy-full/) from a Dutch page stays Dutch, even if the browser prefers English.
func TestLanguageFromReferer(t *testing.T) {
	s := testServer()
	cases := []struct{ name, referer, want string }{
		{"same host keeps page language", "http://example.com/campaigns/generic/privacy/nl-NL/", "/campaigns/generic/privacy-full/nl-NL/"},
		{"no referer uses Accept-Language", "", "/campaigns/generic/privacy-full/en-US/"},
		{"other host is ignored", "http://elsewhere.org/campaigns/generic/privacy/nl-NL/", "/campaigns/generic/privacy-full/en-US/"},
		{"unavailable language is ignored", "http://example.com/campaigns/generic/privacy/de-DE/", "/campaigns/generic/privacy-full/en-US/"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			rec := get(t, s, "/campaigns/generic/privacy-full/", "en-US", c.referer)
			if rec.Code != http.StatusFound || rec.Header().Get("Location") != c.want {
				t.Fatalf("got %d %q, want 302 %q", rec.Code, rec.Header().Get("Location"), c.want)
			}
		})
	}
}

// Without a generic and without a manufacturer manual: one redirect to manufacturer, then 404 (no redirect loop).
func TestNoManufacturerRedirectLoop(t *testing.T) {
	s := testServer()
	rec := get(t, s, "/devices/lrm/installation/generic/", "", "")
	if rec.Code != http.StatusFound || rec.Header().Get("Location") != "/devices/lrm/installation/manufacturer/" {
		t.Fatalf("generic: got %d %q", rec.Code, rec.Header().Get("Location"))
	}
	rec = get(t, s, "/devices/lrm/installation/manufacturer/", "", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("manufacturer: got %d %q, want 404", rec.Code, rec.Header().Get("Location"))
	}
}

// An old device type name (twomes-…) is sent to the new one (nfh-…), with the rest of the path and the query.
func TestLegacyTypeNameRedirect(t *testing.T) {
	s := testServer()
	cases := []struct{ target, want string }{
		{"/devices/twomes-co2-occupancy-scd41-m5coreink-firmware/installation/", "/devices/nfh-co2-occupancy-scd41-m5coreink-firmware/installation/"},
		{"/devices/twomes-p1-reader-firmware/faq/manufacturer/nl-NL/?x=1", "/devices/nfh-p1-reader-firmware/faq/manufacturer/nl-NL/?x=1"},
	}
	for _, c := range cases {
		rec := get(t, s, c.target, "", "")
		if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != c.want {
			t.Fatalf("%s: got %d %q, want 301 %q", c.target, rec.Code, rec.Header().Get("Location"), c.want)
		}
	}
	// Other paths are left alone.
	if rec := get(t, s, "/devices/lrm/", "", ""); rec.Code == http.StatusMovedPermanently {
		t.Fatalf("/devices/lrm/: unexpected redirect to %q", rec.Header().Get("Location"))
	}
}

// The files of a device type: the manual source's own file wins over the firmware repository's; none gives 404.
func TestCharts(t *testing.T) {
	s := testServer()
	cases := map[string]struct {
		code int
		body string
	}{
		"/devices/lrm/charts.json":   {http.StatusOK, `{"from":"firmware"}`},
		"/devices/p1/charts.json":    {http.StatusOK, `{"from":"campaign"}`},
		"/devices/other/charts.json": {http.StatusNotFound, ""},

		"/devices/lrm/box_contents.json":   {http.StatusOK, `{"nl-NL":["module"]}`},
		"/devices/other/box_contents.json": {http.StatusNotFound, ""},
	}
	for target, want := range cases {
		rec := get(t, s, target, "", "")
		if rec.Code != want.code || (want.body != "" && rec.Body.String() != want.body) {
			t.Errorf("%s: got %d %q, want %d %q", target, rec.Code, rec.Body.String(), want.code, want.body)
		}
	}
}
