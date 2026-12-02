package analyzer

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
	"github.com/ludo-technologies/polyscan/polyscan/internal/js/parser"
)

// astroPagesExports are the exports that Astro reads from every file under
// the pages directory of a source directory: the handlers of an endpoint and
// the route options.
var astroPagesExports = []string{
	"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "ALL",
	"prerender", "getStaticPaths", "partial",
}

// astroSourceFileExports maps each file convention that Astro looks for in a
// source directory to the exports that it reads from that file. A key is the
// path of the file below the source directory, without its extension.
var astroSourceFileExports = map[string][]string{
	"middleware":       {"onRequest"},
	"middleware/index": {"onRequest"},
	"content.config":   {"collections"},
	"content/config":   {"collections"},
	"actions/index":    {"server"},
}

// astroSourceDirs returns the directories named src that hold an Astro
// component among the files read. Astro looks for the files in
// astroSourceFileExports and for the pages directory in these directories,
// so a tree without a component gets none of the Astro exemptions.
func astroSourceDirs(allModuleInfos map[string]*domain.ModuleInfo) map[string]bool {
	dirs := make(map[string]bool)
	for filePath := range allModuleInfos {
		if !parser.IsAstroFile(filePath) {
			continue
		}
		for dir := filepath.Dir(filePath); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if filepath.Base(dir) == "src" {
				dirs[dir] = true
				break
			}
		}
	}
	return dirs
}

// isAstroReservedExport reports whether Astro reads exportedName from
// filePath because of the file's location in a source directory, in which
// case no import of the export is expected. sourceDirs comes from
// astroSourceDirs.
func isAstroReservedExport(filePath, exportedName string, sourceDirs map[string]bool) bool {
	for dir := filepath.Dir(filePath); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if !sourceDirs[dir] {
			continue
		}
		rel, err := filepath.Rel(dir, filePath)
		if err != nil {
			return false
		}
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "pages/") {
			return slices.Contains(astroPagesExports, exportedName)
		}
		return slices.Contains(astroSourceFileExports[strings.TrimSuffix(rel, filepath.Ext(rel))], exportedName)
	}
	return false
}
