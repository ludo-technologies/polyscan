package parser

import "testing"

func TestAstroScripts(t *testing.T) {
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

		{"script element", "---\nconst x = 1;\n---\n<nav></nav>\n<script>\n  import { a } from './a';\n</script>\n", "const x = 1;\n;\n\n  import { a } from './a';\n\n", false},
		{"script element without a component script", "<script>a()</script><script >b()</script>", ";\na()\n;\nb()\n", false},
		{"src attribute", "<script src=\"./a.ts\"></script><script src='./b.ts' /><script>c()</script>", ";\nc()\n", false},
		{"inline script", "<script is:inline>window.a = 1 <</script>", "", false},
		{"inline script with src", "<script is:inline src=\"/a.js\"></script>", "", false},
		{"typed script", "<script type=\"application/ld+json\">{\"a\": 1}</script>", "", false},
		{"expression attribute", "<script define:vars={{ a: '>' }}>a</script>", "", false},
		{"markup inside a script", "<script>const s = '<script>';</script><p/>", ";\nconst s = '<script>';\n", false},
		{"commented script", "<!-- <script>a()</script> --><script>b()</script>", ";\nb()\n", false},
		{"unclosed comment", "<!-- <script>a()", "", false},
		{"script tag in an attribute value", "<div data-example=\"<script>\"></div><script>a()</script>", ";\na()\n", false},
		{"space in the closing tag", "<script>a()</script\n><script>b()</script >", ";\na()\n;\nb()\n", false},
		{"escaped quote in an expression", "<script define:vars={{ text: 'it\\'s > fine' }}>a</script><script>b()</script>", ";\nb()\n", false},
		{"backslash in an attribute value", "<p title=\"a\\\"></p><script>a()</script>", ";\na()\n", false},
		{"less-than sign in the text", "<script>a()</script><p>a <b and c", ";\na()\n", false},
		{"longer tag name", "<scripted>a()</scripted>", "", false},
		{"no closing tag", "<script>a()", "", true},
		{"unclosed opening tag", "<script src=\"./a.ts\"", "", true},
	}
	for _, tt := range tests {
		got, err := AstroScripts([]byte(tt.source))
		if (err != nil) != tt.wantErr || string(got) != tt.want {
			t.Errorf("%s: AstroScripts = %q, %v, want %q, error %v", tt.name, got, err, tt.want, tt.wantErr)
		}
	}
}
