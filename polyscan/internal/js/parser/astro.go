package parser

import (
	"bytes"
	"errors"
	"path/filepath"
	"regexp"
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
	astroScriptClose  = regexp.MustCompile(`</script\s*>`)
)

// writeAstroModuleScripts appends the module scripts of template to out.
// Astro bundles the content of a script element as a module when the element
// has no attribute. An element with an attribute such as is:inline or type
// reaches the browser as written, and one with src has no content of its own,
// so both are skipped.
func writeAstroModuleScripts(out *bytes.Buffer, template []byte) error {
	for {
		start := bytes.IndexByte(template, '<')
		if start < 0 || start+1 == len(template) {
			return nil
		}
		template = template[start:]
		if bytes.HasPrefix(template, astroCommentOpen) {
			_, template, _ = bytes.Cut(template, astroCommentClose)
			continue
		}
		if !isASCIILetter(template[1]) {
			template = template[1:]
			continue
		}
		// The opening tag of every element is cut whole, so that the text
		// <script> inside an attribute value does not start an element.
		script := isAstroScriptOpen(template)
		tag, rest, closed := cutAstroTagEnd(template)
		if !closed {
			if script {
				return errors.New("the opening tag of a script element has no closing >")
			}
			// A < in the text of the template opens no tag.
			template = template[1:]
			continue
		}
		template = rest
		if !script {
			continue
		}
		attributes := bytes.TrimSpace(tag[len(astroScriptOpen):])
		if selfClosing := bytes.HasSuffix(attributes, []byte("/")); selfClosing {
			continue
		}
		end := astroScriptClose.FindIndex(rest)
		if end == nil {
			return errors.New("a script element has no closing </script> tag")
		}
		template = rest[end[1]:]
		if len(attributes) == 0 {
			// The semicolon keeps a script from continuing the last
			// statement of the one before it.
			out.WriteString(";\n")
			out.Write(rest[:end[0]])
			out.WriteString("\n")
		}
	}
}

func isASCIILetter(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z'
}

// isAstroScriptOpen reports whether tag starts with the opening tag of a
// script element, and not with a longer name such as <scripted.
func isAstroScriptOpen(tag []byte) bool {
	if !bytes.HasPrefix(tag, []byte(astroScriptOpen)) || len(tag) == len(astroScriptOpen) {
		return false
	}
	return strings.IndexByte(" \t\r\n/>", tag[len(astroScriptOpen)]) >= 0
}

// cutAstroTagEnd cuts an opening tag after the `>` that ends it, and reports
// whether it found one. A `>` inside a quoted attribute value or a `{}`
// expression does not end the tag. A backslash escapes the next character of
// a string inside an expression, which is JavaScript, and is an ordinary
// character of an attribute value, which is HTML.
func cutAstroTagEnd(source []byte) (tag, rest []byte, closed bool) {
	var quote byte
	depth := 0
	for i := 0; i < len(source); i++ {
		c := source[i]
		switch {
		case quote != 0:
			if c == '\\' && depth > 0 {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			depth--
		case c == '>' && depth == 0:
			return source[:i], source[i+1:], true
		}
	}
	return nil, nil, false
}
