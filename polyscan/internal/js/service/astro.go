package service

import (
	"bytes"
	"errors"
	"os"

	"github.com/ludo-technologies/polyscan/polyscan/internal/js/analyzer"
	"github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
	"github.com/ludo-technologies/polyscan/polyscan/internal/js/parser"
)

// astroModuleInfo reads only the frontmatter as TypeScript. The component
// template is not JS, and the component itself has no exports to report.
func astroModuleInfo(path string) (*domain.ModuleInfo, error) {
	source, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	source = bytes.TrimSpace(bytes.TrimPrefix(source, []byte{0xef, 0xbb, 0xbf}))
	line, rest, newline := bytes.Cut(source, []byte("\n"))
	if !bytes.Equal(bytes.TrimSpace(line), []byte("---")) {
		return &domain.ModuleInfo{FilePath: path}, nil
	}
	if !newline {
		return nil, errors.New("missing closing frontmatter delimiter")
	}
	body := rest
	for len(rest) > 0 {
		frontmatter := body[:len(body)-len(rest)]
		line, rest, _ = bytes.Cut(rest, []byte("\n"))
		if bytes.Equal(bytes.TrimSpace(line), []byte("---")) {
			p := parser.NewTypeScriptParser()
			defer p.Close()
			ast, err := p.ParseFile(path, frontmatter)
			if err != nil {
				return nil, err
			}
			module, err := analyzer.NewModuleAnalyzer(nil).AnalyzeFile(ast, path)
			if err == nil {
				module.Exports = nil
			}
			return module, err
		}
	}
	return nil, errors.New("missing closing frontmatter delimiter")
}
