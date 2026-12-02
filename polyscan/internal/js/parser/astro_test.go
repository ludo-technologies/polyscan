package parser

import "testing"

func TestAstroFrontmatter(t *testing.T) {
	tests := []struct {
		name    string
		source  string
		want    string
		wantErr bool
	}{
		{"script and template", "---\nimport { a } from './a';\n---\n<p>{a}</p>\n", "import { a } from './a';\n", false},
		{"CRLF line endings", "---\r\nimport { a } from './a';\r\n---\r\n<p/>", "import { a } from './a';\r\n", false},
		{"byte order mark and blank lines", "\xef\xbb\xbf\n\n---\nconst x = 1;\n---\n", "const x = 1;\n", false},
		{"empty script", "---\n---\n<p/>", "", false},
		{"no script", "<p>a --- b</p>\n---\n", "", false},
		{"dashes inside the script", "---\nconst s = '---';\n---\n", "const s = '---';\n", false},
		{"no closing line", "---\nconst x = 1;\n<p/>", "", true},
	}
	for _, tt := range tests {
		got, err := AstroFrontmatter([]byte(tt.source))
		if (err != nil) != tt.wantErr || string(got) != tt.want {
			t.Errorf("%s: AstroFrontmatter = %q, %v, want %q, error %v", tt.name, got, err, tt.want, tt.wantErr)
		}
	}
}
