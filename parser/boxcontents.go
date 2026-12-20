package parser

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"path"
	"strings"
)

const (
	boxContentsFileName = "box_contents.json"

	// Lines in a device manual that are replaced: by the list of what is always in the box, and by the list of what a
	// campaign can add.
	boxContentsMarker = "<!-- box_contents -->"
	boxOptionsMarker  = "<!-- box_options -->"

	boxOptionsKey = "options"
)

// boxContents is a box_contents.json: per language, one line per item.
type boxContents struct {
	items   map[string][]string
	options map[string][]string // in the order of the file
}

func readBoxContents(sourceFS fs.FS, filePath string) (*boxContents, error) {
	data, err := fs.ReadFile(sourceFS, filePath)
	if err != nil {
		return nil, err
	}
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return nil, err
	}
	contents := &boxContents{items: map[string][]string{}, options: map[string][]string{}}
	for key, value := range raw {
		if key != boxOptionsKey {
			var items []string
			if err := json.Unmarshal(value, &items); err != nil {
				return nil, err
			}
			contents.items[key] = items
			continue
		}
		var options []map[string]string
		if err := json.Unmarshal(value, &options); err != nil {
			return nil, err
		}
		for _, option := range options {
			if option["id"] == "" {
				return nil, errors.New("an option has no id")
			}
			for language, text := range option {
				if language != "id" {
					contents.options[language] = append(contents.options[language], text)
				}
			}
		}
	}
	return contents, nil
}

// Replace the markers in a device manual by the lists in box_contents.json, so that the manual and the sheet that the
// Cockpit prints for in the box say the same. The file in the main manual source wins over the one in the firmware
// repository, as in the server. Without a list in the manual's language a marker stays: an HTML comment, not visible.
func (p *Parser) insertBoxContents(sourceFS fs.FS, filePath string, md []byte) []byte {
	if !bytes.Contains(md, []byte(boxContentsMarker)) && !bytes.Contains(md, []byte(boxOptionsMarker)) {
		return md
	}

	type place struct {
		fsys fs.FS
		path string
	}
	var places []place
	if repo, ok := sourceFS.(DeviceRepoSource); ok {
		if p.mainFS != nil {
			places = append(places, place{p.mainFS, path.Join("devices", repo.deviceName, boxContentsFileName)})
		}
		places = append(places, place{sourceFS, path.Join("docs", "manuals", boxContentsFileName)})
	} else if parts := strings.Split(filePath, "/"); len(parts) > 2 && parts[0] == "devices" {
		places = append(places, place{sourceFS, path.Join("devices", parts[1], boxContentsFileName)})
	}

	language := strings.TrimSuffix(path.Base(filePath), ".md")
	for _, pl := range places {
		contents, err := readBoxContents(pl.fsys, pl.path)
		if err != nil {
			continue // not there, or not valid (logged when it is parsed)
		}
		for marker, items := range map[string][]string{
			boxContentsMarker: contents.items[language],
			boxOptionsMarker:  contents.options[language],
		} {
			if len(items) > 0 {
				list := "- " + strings.Join(items, "\n- ")
				md = bytes.ReplaceAll(md, []byte(marker), []byte(list))
			}
		}
		return md
	}
	log.Println("no", boxContentsFileName, "for", filePath)
	return md
}
