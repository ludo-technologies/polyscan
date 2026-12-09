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

// AstroScripts returns the TypeScript of an Astro component as one source:
// the component script, followed by every script element of the template
// that Astro bundles as a module. The rest of the template is left out.
func AstroScripts(source []byte) ([]byte, error) {
	frontmatter, template, err := splitAstroFrontmatter(source)
	if err != nil {
		return nil, err
	}
	var scripts bytes.Buffer
	scripts.Write(frontmatter)
	if err := writeAstroModuleScripts(&scripts, template); err != nil {
		return nil, err
	}
	return scripts.Bytes(), nil
}

// splitAstroFrontmatter cuts a component into its component script, which is
// the TypeScript between the two `---` lines at the top of the file, and the
// template below it. A component without that block is all template.
func splitAstroFrontmatter(source []byte) (frontmatter, template []byte, err error) {
	source = bytes.TrimLeft(bytes.TrimPrefix(source, []byte("\xef\xbb\xbf")), " \t\r\n")
	first, rest, _ := bytes.Cut(source, []byte("\n"))
	if !isAstroFence(first) {
		return nil, source, nil
	}
	for offset := 0; offset < len(rest); {
		line, _, _ := bytes.Cut(rest[offset:], []byte("\n"))
		if isAstroFence(line) {
			return rest[:offset], rest[min(offset+len(line)+1, len(rest)):], nil
		}
		offset += len(line) + 1
	}
	return nil, nil, errors.New("the component script has no closing --- line")
}

func isAstroFence(line []byte) bool {
	return string(bytes.TrimSpace(line)) == "---"
}

const astroScriptOpen = "<script"

var (
	astroCommentOpen  = []byte("<!--")
	astroCommentClose = []byte("-->")
	astroScriptClose  = []byte("</script>")
)

// writeAstroModuleScripts appends the module scripts of template to out.
// Astro bundles the content of a script element as a module when the element
// has no attribute. An element with an attribute such as is:inline or type
// reaches the browser as written, and one with src has no content of its own,
// so both are skipped.
func writeAstroModuleScripts(out *bytes.Buffer, template []byte) error {
	for {
		start := bytes.IndexByte(template, '<')
		if start < 0 {
			return nil
		}
		template = template[start:]
		switch {
		case bytes.HasPrefix(template, astroCommentOpen):
			_, template, _ = bytes.Cut(template, astroCommentClose)
		case isAstroScriptOpen(template):
			attributes, rest, err := cutAstroTagEnd(template[len(astroScriptOpen):])
			if err != nil {
				return err
			}
			attributes = bytes.TrimSpace(attributes)
			if selfClosing := bytes.HasSuffix(attributes, []byte("/")); selfClosing {
				template = rest
				continue
			}
			body, rest, closed := bytes.Cut(rest, astroScriptClose)
			if !closed {
				return errors.New("a script element has no closing </script> tag")
			}
			template = rest
			if len(attributes) == 0 {
				// The semicolon keeps a script from continuing the last
				// statement of the one before it.
				out.WriteString(";\n")
				out.Write(body)
				out.WriteString("\n")
			}
		default:
			template = template[1:]
		}
	}
}

// isAstroScriptOpen reports whether tag starts with the opening tag of a
// script element, and not with a longer name such as <scripted.
func isAstroScriptOpen(tag []byte) bool {
	if !bytes.HasPrefix(tag, []byte(astroScriptOpen)) || len(tag) == len(astroScriptOpen) {
		return false
	}
	return strings.IndexByte(" \t\r\n/>", tag[len(astroScriptOpen)]) >= 0
}

// cutAstroTagEnd cuts the rest of an opening tag at the `>` that ends it.
// A `>` inside a quoted attribute value or a `{}` expression does not end it.
func cutAstroTagEnd(tag []byte) (attributes, rest []byte, err error) {
	var quote byte
	depth := 0
	for i, c := range tag {
		switch {
		case quote != 0:
			if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			depth--
		case c == '>' && depth == 0:
			return tag[:i], tag[i+1:], nil
		}
	}
	return nil, nil, errors.New("the opening tag of a script element has no closing >")
}
