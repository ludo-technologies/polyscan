// Package generated recognizes source files that declare themselves
// machine-generated in their leading comment.
package generated

import (
	"bufio"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
)

// goHeader is the line Go defines for generated code
// (https://go.dev/s/generatedcode). Generators for other languages write
// the same line, so it counts in every language.
var goHeader = regexp.MustCompile(`^// Code generated .* DO NOT EDIT\.$`)

// marker is the tag that prost-build, tonic, Relay and many other generators
// write. A longer word such as an annotation named after it does not count.
var marker = regexp.MustCompile(`@generated\b`)

// File reports whether the file at path carries a generated-code marker.
func File(path string) (bool, error) {
	file, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer file.Close()
	return Header(file)
}

// Header reports whether the leading comment of a source file carries a
// generated-code marker: Go's "// Code generated ... DO NOT EDIT." line, or
// the @generated tag. The leading comment is every line and block comment
// before the first line of code, with blank lines and a "#!" first line
// passed over. Every language polyscan analyzes writes comments as "//" and
// "/* */", so one reading serves them all. A marker below the first line of
// code does not count: there it is more likely to be data than a declaration
// about the file.
func Header(r io.Reader) (bool, error) {
	reader := bufio.NewReader(r)
	inBlock := false
	for first := true; ; first = false {
		line, err := reader.ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return false, err
		}
		atEOF := err != nil
		rest := strings.TrimSpace(line)
		if first {
			rest = strings.TrimPrefix(rest, "\uFEFF")
			if strings.HasPrefix(rest, "#!") {
				rest = ""
			}
		}
		// One line can hold several block comments, or the end of one and
		// then code.
		for rest != "" {
			switch {
			case inBlock:
				text, after, closed := strings.Cut(rest, "*/")
				if marker.MatchString(text) {
					return true, nil
				}
				inBlock = !closed
				rest = strings.TrimSpace(after)
			case strings.HasPrefix(rest, "//"):
				if goHeader.MatchString(rest) || marker.MatchString(rest) {
					return true, nil
				}
				rest = ""
			case strings.HasPrefix(rest, "/*"):
				inBlock = true
				rest = rest[2:]
			default:
				return false, nil
			}
		}
		if atEOF {
			return false, nil
		}
	}
}
