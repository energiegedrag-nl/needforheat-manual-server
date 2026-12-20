package parser

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"log"
	"path"
	"strings"
)

const (
	boxContentsFileName = "box_contents.json"

	// boxContentsMarker is the line in a device manual that is replaced by the list of what is in the box.
	boxContentsMarker = "<!-- box_contents -->"
)

// Read a box_contents.json: per language, one line per item.
func readBoxContents(sourceFS fs.FS, filePath string) (map[string][]string, error) {
	data, err := fs.ReadFile(sourceFS, filePath)
	if err != nil {
		return nil, err
	}
	var contents map[string][]string
	err = json.Unmarshal(data, &contents)
	return contents, err
}

// Replace the marker in a device manual by the list in box_contents.json, so that the manual and the sheet that the
// Cockpit prints for in the box say the same. The file in the main manual source wins over the one in the firmware
// repository, as in the server. Without a list in the manual's language the marker stays: an HTML comment, not visible.
func (p *Parser) insertBoxContents(sourceFS fs.FS, filePath string, md []byte) []byte {
	if !bytes.Contains(md, []byte(boxContentsMarker)) {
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
		if items := contents[language]; len(items) > 0 {
			list := "- " + strings.Join(items, "\n- ")
			return bytes.ReplaceAll(md, []byte(boxContentsMarker), []byte(list))
		}
		break
	}
	log.Println("no", boxContentsFileName, "in the language of", filePath)
	return md
}
