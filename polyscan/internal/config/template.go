package config

import (
	"fmt"
	"strings"
)

// Template returns the content of a configuration file that holds every
// setting at its default, each under a comment that says what it does. The
// values come from Default, so the file changes nothing until it is edited.
func Template() string {
	cfg := Default()
	var b strings.Builder

	comment(&b,
		"polyscan configuration, for every language.",
		DocsURL,
		"",
		"Every setting is listed with its default, so this file changes nothing",
		"until you edit it. A setting you remove keeps its default.")

	section(&b, "analysis")
	comment(&b,
		"Further files and directories to leave out of every analysis. They are",
		"added to the built-in skips, such as node_modules, vendor and dist.",
		"A glob without a slash matches a file or directory name anywhere on the",
		"path. One with a slash matches a path relative to the analyzed directory,",
		"with ** for any number of segments.",
		`Example: exclude = ["fixtures", "src/generated/**"]`)
	fmt.Fprintf(&b, "exclude = %s\n\n", stringArray(cfg.Analysis.Exclude))
	comment(&b,
		"Analyze test files and test code for complexity and dead code. They stay",
		"out of clone detection, cohesion, coupling and dependency analysis.")
	fmt.Fprintf(&b, "include_tests = %t\n\n", cfg.Analysis.IncludeTests)
	comment(&b,
		"Analyze the files that declare themselves generated in their leading",
		`comment, with "// Code generated ... DO NOT EDIT." or "@generated".`)
	fmt.Fprintf(&b, "include_generated = %t\n", cfg.Analysis.IncludeGenerated)

	section(&b, "complexity")
	comment(&b,
		"The highest cyclomatic complexity of the low risk band. Must be at",
		"least 1.")
	fmt.Fprintf(&b, "low_threshold = %d\n\n", cfg.Complexity.LowThreshold)
	comment(&b,
		"The highest cyclomatic complexity of the medium risk band. A function",
		"above it is high risk. Must be greater than low_threshold.")
	fmt.Fprintf(&b, "medium_threshold = %d\n", cfg.Complexity.MediumThreshold)

	section(&b, "check")
	comment(&b,
		"The limits of polyscan check. The flag of the same name, such as",
		"--max-complexity, takes precedence.",
		"",
		"The highest cyclomatic complexity a function may have before the check",
		"fails. Must be at least 1.")
	fmt.Fprintf(&b, "max_complexity = %d\n\n", cfg.Check.MaxComplexity)
	comment(&b, "The number of circular dependency cycles the check allows.")
	fmt.Fprintf(&b, "max_cycles = %d\n\n", cfg.Check.MaxCycles)
	comment(&b, "Print critical dead code without failing the check.")
	fmt.Fprintf(&b, "allow_dead_code = %t\n\n", cfg.Check.AllowDeadCode)
	comment(&b, "Print circular dependencies without failing the check.")
	fmt.Fprintf(&b, "allow_circular_deps = %t\n\n", cfg.Check.AllowCircularDeps)
	comment(&b,
		"Skip files with a syntax error without failing the check. A file that",
		"cannot be read still fails.")
	fmt.Fprintf(&b, "allow_parse_errors = %t\n", cfg.Check.AllowParseErrors)

	return b.String()
}

// section starts a table, after a blank line.
func section(b *strings.Builder, name string) {
	fmt.Fprintf(b, "\n[%s]\n", name)
}

// comment writes each line as a TOML comment.
func comment(b *strings.Builder, lines ...string) {
	for _, line := range lines {
		if line == "" {
			b.WriteString("#\n")
			continue
		}
		b.WriteString("# " + line + "\n")
	}
}

// stringArray formats values as a TOML array of strings.
func stringArray(values []string) string {
	quoted := make([]string, len(values))
	for i, value := range values {
		quoted[i] = fmt.Sprintf("%q", value)
	}
	return "[" + strings.Join(quoted, ", ") + "]"
}
