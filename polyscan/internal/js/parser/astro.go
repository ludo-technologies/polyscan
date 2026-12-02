package parser

import (
	"bytes"
	"errors"
	"path/filepath"
	"strings"
)

// IsAstroFile reports whether filename names an Astro component.
func IsAstroFile(filename string) bool {
	return strings.EqualFold(filepath.Ext(filename), ".astro")
}

// AstroFrontmatter returns the component script of an Astro component: the
// TypeScript between the two `---` lines at the top of the file. A component
// without that block has no script, and the result is empty. The template
// below the block is not JavaScript and is left out.
func AstroFrontmatter(source []byte) ([]byte, error) {
	source = bytes.TrimLeft(bytes.TrimPrefix(source, []byte("\xef\xbb\xbf")), " \t\r\n")
	first, rest, _ := bytes.Cut(source, []byte("\n"))
	if !isAstroFence(first) {
		return nil, nil
	}
	for offset := 0; offset < len(rest); {
		line, _, _ := bytes.Cut(rest[offset:], []byte("\n"))
		if isAstroFence(line) {
			return rest[:offset], nil
		}
		offset += len(line) + 1
	}
	return nil, errors.New("the component script has no closing --- line")
}

func isAstroFence(line []byte) bool {
	return string(bytes.TrimSpace(line)) == "---"
}
