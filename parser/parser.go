// Package parser implements types and methods to parse markdown files in a filesystem to HTML
// to a destination filesystem that can be used to serve needforheat manuals.
package parser

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"html/template"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"strings"

	"github.com/energiegedrag-nl/needforheat-manual-server/defaults"
	"github.com/energiegedrag-nl/needforheat-manual-server/wfs"
	"github.com/gomarkdown/markdown"
	"github.com/gomarkdown/markdown/ast"
	"github.com/gomarkdown/markdown/html"
	"github.com/gomarkdown/markdown/parser"
)

const (
	htmlTemplateFileName = "template.html"
	fallbackManualTitle  = "NeedForHeat manual"

	// deviceTemplatePath is the template for device manuals in the main manual source. The manuals of a firmware
	// repository use it instead of the repository's own template, so that they have the deployment's brand and
	// light/dark handling (needforheat-manuals tools/apply_brand.py), like all other pages.
	deviceTemplatePath = "devices/" + htmlTemplateFileName
)

var (
	ErrTemplateNotFound = errors.New("template file could not be found")
	ErrCategoryUnknown  = errors.New("file has no default template")
)

// ManualCategory is the type of manual.
type ManualCategory string

const (
	ManualCategoryUnknown ManualCategory = "unknown"
)

// HTMLTemplate contains data for filling a template.html.
type HTMLTemplate struct {
	Language string
	Title    string
	Body     template.HTML
}

// A Parser can parse manuals written in markdown to html files.
//
// Following the folder structure specification, the parser will parse all markdown files to HTML
// while checking languages and creating a structure that can be served by a [Server].
type Parser struct {
	destFS fs.FS

	// mainFS is the main manual source being parsed (not a firmware repository); see deviceTemplatePath.
	mainFS fs.FS

	// Temporarily store the current filePath being parsed.
	currentFile string
}

// Create a new Parser that uses sourceFS as its filesystem to parse manuals.
func New(destFS fs.FS) *Parser {
	parser := &Parser{
		destFS: destFS,
	}

	parser.eraseDest()
	return parser
}

// Parse files following the folder structure specification
// to a filesystem that a [Server] can use to serve HTML.
//
// destFS has to be a writable filessytem.
func (p *Parser) Parse(sourceFS fs.FS) error {
	if sourceFS == nil {
		return nil
	}
	if _, isDeviceRepo := sourceFS.(DeviceRepoSource); !isDeviceRepo {
		p.mainFS = sourceFS
	}

	err := p.parseRecursive(sourceFS, ".")
	if err != nil {
		return err
	}

	return nil
}

// Erase the destination filesystem.
func (p *Parser) eraseDest() error {
	return wfs.RemoveAll(p.destFS, ".")
}

// Parse the source folder recursively and process each file or folder appropriately.
func (p *Parser) parseRecursive(sourceFS fs.FS, pathName string) error {
	entries, err := fs.ReadDir(sourceFS, pathName)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		fullPath := path.Join(pathName, entry.Name())
		if isIgnoredFile(entry) {
			continue
		} else if isMarkdownFile(entry) {
			// Manuals always live in a languages/ folder (docs/source-folder-structure.md). Other markdown,
			// such as a TODO.md or CHANGELOG.md in the root of the manual source or of a firmware repository,
			// has no template and used to stop the server ("pattern matches no files: `unknown.html`").
			if !isManualFile(pathName) {
				log.Println("skipping markdown outside a languages folder:", fullPath)
				continue
			}
			err = p.parseMdToHTML(sourceFS, fullPath)
			if err != nil {
				return err
			}
		} else if isDetailsFile(entry) {
			err = p.getRepoManual(sourceFS, fullPath)
			if err != nil {
				return err
			}
		} else if isDisplayNamesFile(entry) {
			err = p.copyFileToDest(sourceFS, fullPath)
			if err != nil {
				return err
			}
		} else if isChartsFile(entry) {
			// Which measurements of a device type are main and which diagnostic, for the app's charts. A file
			// that is not valid JSON is left out, so a typo in a firmware repository does not stop the server.
			data, err := fs.ReadFile(sourceFS, fullPath)
			if err != nil {
				return err
			}
			if !json.Valid(data) {
				log.Println("skipping charts.json that is not valid JSON:", fullPath)
				continue
			}
			err = p.copyFileToDest(sourceFS, fullPath)
			if err != nil {
				return err
			}
		} else if isBoxContentsFile(entry) {
			// What is in the box with a device of this type; see insertBoxContents. Also left out when not valid.
			if _, err := readBoxContents(sourceFS, fullPath); err != nil {
				log.Println("skipping box_contents.json:", fullPath, err)
				continue
			}
			err = p.copyFileToDest(sourceFS, fullPath)
			if err != nil {
				return err
			}
		} else if isAssetFolder(entry) {
			err = p.copyDirToDest(sourceFS, fullPath)
			if err != nil {
				return err
			}
		} else if entry.IsDir() {
			err = p.parseRecursive(sourceFS, fullPath)
			if err != nil {
				return err
			}
		}
	}

	return nil
}

// Parse a markdown at filepath in p.SourceFS and parse it to HTML.
//
// The generated HTML-file will be called index.html in a folder named after the language code.
// The language code is taken from the markdown file's name.
// The folder will be placed in the same spot as in p.sourceFS, except not in a language directory.
func (p *Parser) parseMdToHTML(sourceFS fs.FS, filePath string) error {
	md, err := fs.ReadFile(sourceFS, filePath)
	if err != nil {
		return err
	}

	p.currentFile = filePath

	md = p.insertBoxContents(sourceFS, filePath, md)

	mdParser := parser.NewWithExtensions(parser.CommonExtensions)
	doc := mdParser.Parse(md)

	doc = base64EncodeImages(doc, sourceFS, filePath)

	htmlRenderer := html.NewRenderer(html.RendererOptions{Flags: html.CommonFlags})

	renderedHTML := markdown.Render(doc, htmlRenderer)

	t, err := p.templateFor(sourceFS, filePath)
	if err != nil {
		return err
	}

	destFilePath, err := GetDestinationFilePath(sourceFS, filePath)
	if err != nil {
		return err
	}

	destinationHTMLPath := createDestinationPath(destFilePath)

	err = wfs.MkdirAll(p.destFS, path.Dir(destinationHTMLPath), fs.ModePerm)
	if err != nil {
		return err
	}

	file, err := wfs.CreateFile(p.destFS, destinationHTMLPath)
	if err != nil {
		return err
	}
	defer file.Close()

	language := strings.TrimSuffix(path.Base(filePath), ".md")
	title := findTitle(md)

	templateData := HTMLTemplate{
		Language: language,
		Title:    title,
		Body:     template.HTML(renderedHTML),
	}

	return t.Execute(file, templateData)
}

// Get the repo manuals for the device based on details.json file at filePath.
func (p *Parser) getRepoManual(sourceFS fs.FS, filePath string) error {
	file, err := fs.ReadFile(sourceFS, filePath)
	if err != nil {
		return err
	}

	details := struct {
		Repo string `json:"firmware_repository"`
	}{}
	err = json.Unmarshal(file, &details)
	if err != nil {
		return err
	}

	// TODO: possibly support authentication.
	// filePath is devices/<device type>/details.json: the device type folder names the destination.
	deviceRepo, err := NewDeviceRepoSource(details.Repo, path.Base(path.Dir(filePath)), nil)
	if err != nil {
		return err
	}
	if deviceRepo == nil {
		return nil // needs authentication; logged
	}
	defer CloseSource(deviceRepo) //nolint:errcheck // a leftover temporary directory is harmless

	return p.Parse(deviceRepo)
}

// Return the template for the file at filePath: for the manuals of a firmware repository the main source's
// devices/template.html when it has one, otherwise the nearest template.html (see findTemplate).
func (p *Parser) templateFor(sourceFS fs.FS, filePath string) (*template.Template, error) {
	if _, isDeviceRepo := sourceFS.(DeviceRepoSource); isDeviceRepo && p.mainFS != nil && fileExists(p.mainFS, deviceTemplatePath) {
		return template.New(htmlTemplateFileName).ParseFS(p.mainFS, deviceTemplatePath)
	}
	return p.findTemplate(sourceFS, filePath)
}

// Return the template that should be used for the file at the specified filePath.
func (p *Parser) findTemplate(sourceFS fs.FS, filePath string) (*template.Template, error) {
	splitFilePath := strings.Split(filePath, string(os.PathSeparator))
	if len(splitFilePath) <= 1 {
		templateName, err := p.findDefaultTemplate()
		if err != nil {
			return nil, fmt.Errorf("%w: %s", err, p.currentFile)
		}
		return template.New(templateName).ParseFS(defaults.DefaultTemplates, templateName)
	}

	parentDir := path.Join(splitFilePath[:len(splitFilePath)-1]...)
	testFilePath := path.Join(parentDir, htmlTemplateFileName)

	if !fileExists(sourceFS, testFilePath) {
		// Look for template file in the next directory up.
		return p.findTemplate(sourceFS, parentDir)
	}

	return template.New(htmlTemplateFileName).ParseFS(sourceFS, testFilePath)
}

// Copy file at filePath from p.sourceFS to p.destFS.
func (p *Parser) copyFileToDest(sourceFS fs.FS, filePath string) error {
	sourceFile, err := sourceFS.Open(filePath)
	if err != nil {
		return err
	}
	defer sourceFile.Close()

	destFilePath, err := GetDestinationFilePath(sourceFS, filePath)
	if err != nil {
		return err
	}

	destFile, err := wfs.CreateFile(p.destFS, destFilePath)
	if errors.Is(err, fs.ErrNotExist) {
		info, err := fs.Stat(sourceFS, path.Dir(filePath))
		if err != nil {
			return err
		}
		err = wfs.MkdirAll(p.destFS, path.Dir(destFilePath), info.Mode())
		if err != nil {
			return err
		}
		destFile, err = wfs.CreateFile(p.destFS, destFilePath)
		if err != nil {
			return err
		}
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	defer destFile.Close()

	_, err = io.Copy(destFile, sourceFile)
	return err
}

// Copy dir at path from p.sourceFS to p.destFS.
func (p *Parser) copyDirToDest(sourceFS fs.FS, dirPath string) error {
	entries, err := fs.ReadDir(sourceFS, dirPath)
	if err != nil {
		return err
	}

	for _, entry := range entries {
		fullPath := path.Join(dirPath, entry.Name())

		if entry.IsDir() {
			p.copyDirToDest(sourceFS, fullPath)
		} else {
			p.copyFileToDest(sourceFS, fullPath)
		}
	}

	return nil
}

// Return the default template name for the current file being parsed (if it exists).
func (p *Parser) findDefaultTemplate() (string, error) {
	splitFilePath := strings.Split(p.currentFile, string(os.PathSeparator))

	for _, part := range splitFilePath {
		if _, err := fs.Stat(defaults.DefaultTemplates, part+".html"); !os.IsNotExist(err) {
			return part + ".html", nil
		}
	}

	return "", ErrTemplateNotFound
}

// Find the title of a markdown file.
//
// input is the bytes read from a markdown file.
// If a title could not be found, a fallback will be used.
func findTitle(input []byte) string {
	// We only need to replace the first occurance, so use Replace, instead of ReplaceAll.
	osIndependentInputString := strings.Replace(string(input), "\r\n", "\n", 1)
	lines := strings.Split(osIndependentInputString, "\n")
	if len(lines) <= 0 {
		return fallbackManualTitle
	}

	title, ok := strings.CutPrefix(lines[0], "# ")
	if ok {
		return strings.TrimSpace(title)
	}
	return fallbackManualTitle
}

// Find all images and embed them into the src as base64, instead of a (relative) link.
func base64EncodeImages(doc ast.Node, fsys fs.FS, mdFilepath string) ast.Node {
	ast.WalkFunc(doc, func(node ast.Node, entering bool) ast.WalkStatus {
		if img, ok := node.(*ast.Image); ok && entering {
			imageExtension := path.Ext(string(img.Destination))
			imageExtension = strings.TrimPrefix(imageExtension, ".")

			imageData, err := readImage(string(img.Destination), fsys, mdFilepath)
			if err != nil {
				log.Println("error reading image:", err)
				return ast.Terminate
			}

			base64Image := base64.StdEncoding.EncodeToString(imageData)

			src := "data:image/" + imageExtension + ";base64," + base64Image

			img.Destination = []byte(src)
		}

		return ast.GoToNext
	})
	return doc
}

// Read image data from a source.
// Returns the bytes.
func readImage(source string, fsys fs.FS, mdFilepath string) ([]byte, error) {
	if strings.HasPrefix(source, "http://") || strings.HasPrefix(source, "https://") {
		// Image has to be downloaded first.
		resp, err := http.Get(source)
		if err != nil {
			return []byte{}, err
		}

		defer resp.Body.Close()
		return io.ReadAll(resp.Body)
	} else {
		relativePath := path.Join(path.Dir(mdFilepath), source)
		return fs.ReadFile(fsys, relativePath)
	}
}

// Returns if file at filePath exists.
func fileExists(sourceFS fs.FS, filePath string) bool {
	_, err := fs.Stat(sourceFS, filePath)
	return err == nil
}

// Returns if d is a README file.
func isIgnoredFile(d fs.DirEntry) bool {
	switch d.Name() {
	case "README.md", "readme.md", "LICENSE.md", "license.md":
		return !d.IsDir()
	default:
		return false
	}
}

// Returns if a markdown file in the directory dirPath is a manual: only files in a languages folder are.
func isManualFile(dirPath string) bool {
	return path.Base(dirPath) == "languages"
}

// Returns if d is a markdown file.
func isMarkdownFile(d fs.DirEntry) bool {
	return path.Ext(d.Name()) == ".md"
}

func isDisplayNamesFile(d fs.DirEntry) bool {
	return !d.IsDir() && d.Name() == "display_names.json"
}

// Returns if d is the charts description of a device type (docs/manuals/charts.json in a firmware repository,
// devices/<device type>/charts.json in the manual source).
func isChartsFile(d fs.DirEntry) bool {
	return !d.IsDir() && d.Name() == "charts.json"
}

// Returns if d is the list of what is in the box with a device type (same places as charts.json).
func isBoxContentsFile(d fs.DirEntry) bool {
	return !d.IsDir() && d.Name() == boxContentsFileName
}

func isDetailsFile(d fs.DirEntry) bool {
	return !d.IsDir() && d.Name() == "details.json"
}

// Returns if d is an asset directory as decribed in the specification.
func isAssetFolder(d fs.DirEntry) bool {
	return d.IsDir() && d.Name() == "assets"
}

// Returns the destinationPath for an HTML file, based on the markdown source path.
func createDestinationPath(sourcePath string) string {
	dirPath, sourceFile := path.Split(sourcePath)

	// Remove languages directory.
	dirPath = strings.TrimSuffix(dirPath, "languages/")

	// Add folder with language code name.
	languageCode := strings.TrimSuffix(sourceFile, ".md")
	dirPath = path.Join(dirPath, languageCode)

	return path.Join(dirPath, "index.html")
}
