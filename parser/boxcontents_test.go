package parser

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/energiegedrag-nl/needforheat-manual-server/wfs/dirfs"
)

// The marker in a device manual becomes the list of the device type; the main source's list wins, and a list that is
// not valid or not in the language of the manual leaves the manual without one.
func TestBoxContentsInManual(t *testing.T) {
	const firmware = `{"nl-NL": ["module", "sensor"], "options": [{"id": "x", "nl-NL": "lader"}]}`
	for name, tc := range map[string]struct {
		main, repo string
		want, not  string
	}{
		"firmware repository":  {"", firmware, "<li>sensor</li>", "<!--"},
		"options":              {"", `{"nl-NL": ["module"], "options": [{"id": "usb", "nl-NL": "adapter"}]}`, "<li>adapter</li>", "<!--"},
		"main source wins":     {`{"nl-NL": ["kabel"]}`, firmware, "<li>kabel</li>", "sensor"},
		"not valid":            {"", `{"nl-NL": "module", "options": []}`, "Einde", "<li>"},
		"not in this language": {"", `{"en-US": ["module"]}`, "Einde", "<li>"},
		"no list at all":       {"", "", "Einde", "<li>"},
	} {
		t.Run(name, func(t *testing.T) {
			mainDir, repoDir, dest := t.TempDir(), t.TempDir(), t.TempDir()
			write := func(dir, name, content string) {
				t.Helper()
				p := filepath.Join(dir, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			write(mainDir, "devices/template.html", "{{.Body}}")
			if tc.main != "" {
				write(mainDir, "devices/lrm/box_contents.json", tc.main)
			}
			write(repoDir, "docs/manuals/installation/languages/nl-NL.md", "# Module\n\nIn de doos:\n\n<!-- box_contents -->\n\nSoms ook:\n\n<!-- box_options -->\n\nEinde")
			if tc.repo != "" {
				write(repoDir, "docs/manuals/box_contents.json", tc.repo)
			}
			main, err := NewLabDirSource(mainDir)
			if err != nil {
				t.Fatal(err)
			}
			p := New(dirfs.New(dest))
			if err := p.Parse(main); err != nil {
				t.Fatal(err)
			}
			if err := p.Parse(DeviceRepoSource{FS: os.DirFS(repoDir), deviceName: "lrm"}); err != nil {
				t.Fatal(err)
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
