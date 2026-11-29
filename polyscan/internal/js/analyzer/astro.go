package analyzer

import (
	"path/filepath"
	"slices"
	"strings"

	"github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
)

// astroSourceDirs identifies conventional src directories with an analyzed
// Astro component. Do not apply Astro conventions to unrelated projects.
func astroSourceDirs(modules map[string]*domain.ModuleInfo) map[string]bool {
	dirs := make(map[string]bool)
	for path := range modules {
		if !strings.EqualFold(filepath.Ext(path), ".astro") {
			continue
		}
		for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
			if filepath.Base(dir) == "src" {
				dirs[dir] = true
				break
			}
		}
	}
	return dirs
}

// Astro's endpoint handlers and route configuration exports are read by
// the framework from src/pages, not imported by other source files.
var astroPageExports = []string{
	"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS", "ALL",
	"prerender", "getStaticPaths", "partial",
}

func isAstroReservedExport(path, name string, sourceDirs map[string]bool) bool {
	for dir := filepath.Dir(path); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if !sourceDirs[dir] {
			continue
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return false
		}
		rel = filepath.ToSlash(rel)
		switch strings.TrimSuffix(rel, filepath.Ext(rel)) {
		case "middleware":
			return name == "onRequest"
		case "content.config":
			return name == "collections"
		}
		return strings.HasPrefix(rel, "pages/") &&
			slices.Contains(astroPageExports, name)
	}
	return false
}
