package analyzer

import (
	"testing"

	"github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
)

func TestIsAstroReservedExport(t *testing.T) {
	sourceDirs := astroSourceDirs(map[string]*domain.ModuleInfo{
		"/site/src/components/Card.astro": {},
		"/site/src/lib/styles.ts":         {},
		"/other/src/middleware.ts":        {},
	})

	tests := []struct {
		filePath string
		name     string
		want     bool
	}{
		{"/site/src/pages/api/ping.ts", "GET", true},
		{"/site/src/pages/api/ping.ts", "prerender", true},
		{"/site/src/pages/blog/[slug].ts", "getStaticPaths", true},
		{"/site/src/pages/api/ping.ts", "helper", false},
		{"/site/src/lib/styles.ts", "GET", false},
		{"/site/src/middleware.ts", "onRequest", true},
		{"/site/src/middleware/index.ts", "onRequest", true},
		{"/site/src/middleware.ts", "config", false},
		{"/site/src/lib/middleware.ts", "onRequest", false},
		{"/site/src/content.config.ts", "collections", true},
		{"/site/src/content/config.ts", "collections", true},
		{"/site/src/actions/index.ts", "server", true},
		// A tree without an Astro component gets no exemption.
		{"/other/src/middleware.ts", "onRequest", false},
		{"/other/src/pages/api/ping.ts", "GET", false},
	}
	for _, tt := range tests {
		if got := isAstroReservedExport(tt.filePath, tt.name, sourceDirs); got != tt.want {
			t.Errorf("isAstroReservedExport(%q, %q) = %v, want %v", tt.filePath, tt.name, got, tt.want)
		}
	}
}
