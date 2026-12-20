package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/energiegedrag-nl/needforheat-manual-server/wfs/dirfs"
)

// The marker in a device manual becomes the list of the device type; the main source's list wins, and a list that is
// not valid or not in the language of the manual leaves the manual without one.
func TestBoxContentsInManual(t *testing.T) {
	const firmware = `{"nl-NL": ["module", "sensor"]}`
	for name, tc := range map[string]struct {
		main, repo string
		want, not  string
	}{
		"firmware repository":  {"", firmware, "<li>sensor</li>", "<!--"},
		"main source wins":     {`{"nl-NL": ["kabel"]}`, firmware, "<li>kabel</li>", "sensor"},
		"not valid":            {"", `{"nl-NL": "module"}`, "Einde", "<li>"},
		"not in this language": {"", `{"en-US": ["module"]}`, "Einde", "<li>"},
		"no list at all":       {"", "", "Einde", "<li>"},
	} {
		t.Run(name, func(t *testing.T) {
			main := fstest.MapFS{"devices/template.html": {Data: []byte("{{.Body}}")}}
			if tc.main != "" {
				main["devices/lrm/box_contents.json"] = &fstest.MapFile{Data: []byte(tc.main)}
			}
			files := fstest.MapFS{
				"docs/manuals/installation/languages/nl-NL.md": {Data: []byte("# Module\n\nIn de doos:\n\n<!-- box_contents -->\n\nEinde")},
			}
			if tc.repo != "" {
				files["docs/manuals/box_contents.json"] = &fstest.MapFile{Data: []byte(tc.repo)}
			}
			dest := t.TempDir()
			p := New(dirfs.New(dest))
			for _, source := range []error{p.Parse(main), p.Parse(DeviceRepoSource{FS: files, deviceName: "lrm"})} {
				if source != nil {
					t.Fatal(source)
				}
			}
			page, err := os.ReadFile(filepath.Join(dest, "devices", "lrm", "installation", "manufacturer", "nl-NL", "index.html"))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(page), tc.want) || strings.Contains(string(page), tc.not) {
				t.Errorf("want %q and not %q in %s", tc.want, tc.not, page)
			}
			_, err = os.Stat(filepath.Join(dest, "devices", "lrm", "manufacturer", "box_contents.json"))
			if served := err == nil; served != (tc.repo != "" && name != "not valid") {
				t.Errorf("box_contents.json copied: %v", served)
			}
		})
	}
}
