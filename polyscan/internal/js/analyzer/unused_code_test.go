package analyzer

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
	"github.com/ludo-technologies/polyscan/polyscan/internal/js/parser"
)

// helper to parse JS source and get module info + AST
func parseAndAnalyze(t *testing.T, source string) (*parser.Node, *domain.ModuleInfo) {
	t.Helper()
	p := parser.NewParser()
	defer p.Close()

	ast, err := p.ParseString(source)
	if err != nil {
		t.Fatalf("Failed to parse: %v", err)
	}

	ma := NewModuleAnalyzer(DefaultModuleAnalyzerConfig())
	info, err := ma.AnalyzeFile(ast, "test.js")
	if err != nil {
		t.Fatalf("Failed to analyze module: %v", err)
	}

	return ast, info
}

// helper to parse TS source with a custom filename and get module info + AST
func parseAndAnalyzeTSNamed(t *testing.T, filename, source string) (*parser.Node, *domain.ModuleInfo) {
	t.Helper()
	p := parser.NewTypeScriptParser()
	defer p.Close()

	ast, err := p.ParseFile(filename, []byte(source))
	if err != nil {
		t.Fatalf("Failed to parse TS: %v", err)
	}

	ma := NewModuleAnalyzer(DefaultModuleAnalyzerConfig())
	info, err := ma.AnalyzeFile(ast, filename)
	if err != nil {
		t.Fatalf("Failed to analyze module: %v", err)
	}

	return ast, info
}

// helper to parse TS source and get module info + AST
func parseAndAnalyzeTS(t *testing.T, source string) (*parser.Node, *domain.ModuleInfo) {
	t.Helper()
	return parseAndAnalyzeTSNamed(t, "test.ts", source)
}

func TestBarrelReExports(t *testing.T) {
	for _, tc := range []struct {
		name   string
		barrel string
		unused []string
	}{
		{"star", `export * from './mod.js';`, []string{"default"}},
		{"named", `export { used } from './mod.js';`, []string{"unused", "default"}},
		{"aliased", `export { used as publicName } from './mod.js';`, []string{"unused", "default"}},
		{"default", `export { default as publicName } from './mod.js';`, []string{"used", "unused"}},
		{"extensionless", `export { used } from './mod';`, []string{"unused", "default"}},
		{"path alias", `export { used } from '@/mod.js';`, []string{"unused", "default"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, mod := parseAndAnalyzeTS(t, "export function used() {}\nexport class unused {}\nexport default function hidden() {}")
			_, barrel := parseAndAnalyzeTS(t, tc.barrel)
			infos := map[string]*domain.ModuleInfo{"/project/mod.ts": mod, "/project/index.ts": barrel}
			graph := BuildImportGraph(infos, map[string]bool{"/project/mod.ts": true, "/project/index.ts": true})
			for _, detect := range []func(map[string]*domain.ModuleInfo, *ImportGraph) []*DeadCodeFinding{
				DetectUnusedExports, DetectUnusedExportedFunctions,
			} {
				findings := detect(infos, graph)
				if len(findings) != len(tc.unused) {
					t.Fatalf("expected unused %v, got %+v", tc.unused, findings)
				}
				for i, name := range tc.unused {
					if !strings.Contains(findings[i].Description, "'"+name+"'") {
						t.Errorf("expected unused %s, got %s", name, findings[i].Description)
					}
				}
			}
		})
	}
}

func TestBarrelReExports_ChainsAndCycles(t *testing.T) {
	sources := map[string]string{
		"/project/index.ts":  `export * from './barrel.js';`,
		"/project/barrel.ts": `export { used as publicName } from './mod.js'; export * from './index.js';`,
		"/project/mod.ts":    `import './barrel.js'; export function used() {}`,
	}
	infos := make(map[string]*domain.ModuleInfo)
	files := make(map[string]bool)
	for path, source := range sources {
		_, infos[path] = parseAndAnalyzeTS(t, source)
		files[path] = true
	}
	graph := BuildImportGraph(infos, files)
	for _, detect := range []func(map[string]*domain.ModuleInfo, *ImportGraph) []*DeadCodeFinding{
		DetectUnusedExports, DetectUnusedExportedFunctions, DetectOrphanFiles,
	} {
		if findings := detect(infos, graph); len(findings) != 0 {
			t.Errorf("expected no findings for reachable barrel chain, got %+v", findings)
		}
	}
}

// --- Unused Import Tests ---

func TestDetectUnusedImports_AllUsed(t *testing.T) {
	source := `
import { useState, useEffect } from 'react';

const [count, setCount] = useState(0);
useEffect(() => {}, []);
`
	ast, info := parseAndAnalyze(t, source)
	findings := DetectUnusedImports(ast, info, "test.js", []byte(source))

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when all imports are used, got %d", len(findings))
		for _, f := range findings {
			t.Logf("  finding: %s", f.Description)
		}
	}
}

func TestDetectUnusedImports_OneUnused(t *testing.T) {
	source := `
import { useState, useEffect } from 'react';

const [count, setCount] = useState(0);
`
	ast, info := parseAndAnalyze(t, source)
	findings := DetectUnusedImports(ast, info, "test.js", []byte(source))

	if len(findings) != 1 {
		t.Fatalf("Expected 1 finding for unused useEffect, got %d", len(findings))
	}

	if findings[0].Reason != ReasonUnusedImport {
		t.Errorf("Expected reason %s, got %s", ReasonUnusedImport, findings[0].Reason)
	}
	if findings[0].Severity != SeverityLevelWarning {
		t.Errorf("Expected severity warning, got %s", findings[0].Severity)
	}
}

func TestDetectUnusedImports_DefaultUnused(t *testing.T) {
	source := `
import React from 'react';
import { useState } from 'react';

const x = useState(0);
`
	ast, info := parseAndAnalyze(t, source)
	findings := DetectUnusedImports(ast, info, "test.js", []byte(source))

	// React (default import) should be unused
	found := false
	for _, f := range findings {
		if f.Reason == ReasonUnusedImport {
			found = true
		}
	}
	if !found {
		t.Error("Expected at least one unused import finding for default import 'React'")
	}
}

func TestDetectUnusedImports_SideEffectSkipped(t *testing.T) {
	source := `
import 'polyfill';

console.log('hello');
`
	ast, info := parseAndAnalyze(t, source)
	findings := DetectUnusedImports(ast, info, "test.js", []byte(source))

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for side-effect import, got %d", len(findings))
	}
}

func TestDetectUnusedImports_TypeOnlySkipped(t *testing.T) {
	// When IsTypeOnly is set on the import, it should be skipped.
	// We test this with manually constructed ModuleInfo since the parser
	// does not yet fully detect `import type` syntax.
	ast := &parser.Node{
		Type: parser.NodeProgram,
		Body: []*parser.Node{
			{Type: parser.NodeExpressionStatement, Children: []*parser.Node{
				{Type: parser.NodeIdentifier, Name: "x"},
			}},
		},
	}

	info := &domain.ModuleInfo{
		FilePath: "test.ts",
		Imports: []*domain.Import{
			{
				Source:     "./types",
				SourceType: domain.ModuleTypeRelative,
				ImportType: domain.ImportTypeTypeOnly,
				IsTypeOnly: true,
				Specifiers: []domain.ImportSpecifier{
					{Imported: "Foo", Local: "Foo"},
				},
			},
		},
	}

	findings := DetectUnusedImports(ast, info, "test.ts", nil)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for type-only import, got %d", len(findings))
		for _, f := range findings {
			t.Logf("  finding: %s", f.Description)
		}
	}
}

func TestDetectUnusedImports_TypeOnlyStatementAndInline_Parsed(t *testing.T) {
	source := `
import type { TypeA } from './a';
import { type TypeB, usedFunc, unusedFunc } from './b';

usedFunc();
`
	ast, info := parseAndAnalyzeTS(t, source)
	findings := DetectUnusedImports(ast, info, "test.ts", []byte(source))

	if len(findings) != 1 {
		t.Fatalf("Expected 1 finding for unusedFunc, got %d: %+v", len(findings), findings)
	}
	expectedDesc := "Imported name 'unusedFunc' from './b' is never used"
	if findings[0].Description != expectedDesc {
		t.Errorf("Expected description %q, got %q", expectedDesc, findings[0].Description)
	}
}

func TestDetectUnusedExports_TypeOnlyStatementAndInline_Parsed(t *testing.T) {
	source := `
export type { StmtType };
export { type InlineType, RegularExport };
`
	_, mod := parseAndAnalyzeTSNamed(t, "/src/types.ts", source)
	allInfos := map[string]*domain.ModuleInfo{
		"/src/types.ts": mod,
		"/src/app.ts": {
			FilePath: "/src/app.ts",
			Imports:  []*domain.Import{},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/types.ts": true,
		"/src/app.ts":   true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	if len(findings) != 1 {
		t.Fatalf("Expected 1 finding for RegularExport, got %d: %+v", len(findings), findings)
	}
	expectedDesc := "Export 'RegularExport' is not imported by any other analyzed file"
	if findings[0].Description != expectedDesc {
		t.Errorf("Expected description %q, got %q", expectedDesc, findings[0].Description)
	}
}

func TestDetectUnusedExports_TypeOnlyImportCountsAsUsage(t *testing.T) {
	libSource := `export class Widget { x = 1 }`
	appSource := `
import type { Widget } from './lib';
export const f = (w: Widget) => w;
`
	_, libMod := parseAndAnalyzeTSNamed(t, "/src/lib.ts", libSource)
	_, appMod := parseAndAnalyzeTSNamed(t, "/src/app.ts", appSource)

	allInfos := map[string]*domain.ModuleInfo{
		"/src/lib.ts": libMod,
		"/src/app.ts": appMod,
	}
	analyzedFiles := map[string]bool{
		"/src/lib.ts": true,
		"/src/app.ts": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	for _, f := range findings {
		if strings.Contains(f.Description, "'Widget'") && f.FilePath == "/src/lib.ts" {
			t.Errorf("Expected 'Widget' in lib.ts to be considered imported by type-only import, but got finding: %s", f.Description)
		}
	}
}

func TestDetectUnusedExports_TypeOnlyBarrelReExportRegistersEdge(t *testing.T) {
	libSource := `export class Widget { x = 1 }`
	barrelSource := `export type { Widget } from './lib';`
	appSource := `import { Widget } from './barrel'; export const w = new Widget();`

	_, libMod := parseAndAnalyzeTSNamed(t, "/src/lib.ts", libSource)
	_, barrelMod := parseAndAnalyzeTSNamed(t, "/src/barrel.ts", barrelSource)
	_, appMod := parseAndAnalyzeTSNamed(t, "/src/app.ts", appSource)

	allInfos := map[string]*domain.ModuleInfo{
		"/src/lib.ts":    libMod,
		"/src/barrel.ts": barrelMod,
		"/src/app.ts":    appMod,
	}
	analyzedFiles := map[string]bool{
		"/src/lib.ts":    true,
		"/src/barrel.ts": true,
		"/src/app.ts":    true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	for _, f := range findings {
		if strings.Contains(f.Description, "'Widget'") && f.FilePath == "/src/lib.ts" {
			t.Errorf("Expected 'Widget' in lib.ts to be considered imported via barrel re-export, but got finding: %s", f.Description)
		}
	}
}

func TestDetectUnusedExportedFunctions_TypeOnlyImportCountsAsUsage(t *testing.T) {
	libSource := `export class Widget { x = 1 }`
	appSource := `
import type { Widget } from './lib';
export const f = (w: Widget) => w;
`
	_, libMod := parseAndAnalyzeTSNamed(t, "/src/lib.ts", libSource)
	_, appMod := parseAndAnalyzeTSNamed(t, "/src/app.ts", appSource)

	allInfos := map[string]*domain.ModuleInfo{
		"/src/lib.ts": libMod,
		"/src/app.ts": appMod,
	}
	analyzedFiles := map[string]bool{
		"/src/lib.ts": true,
		"/src/app.ts": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)

	for _, f := range findings {
		if strings.Contains(f.Description, "'Widget'") && f.FilePath == "/src/lib.ts" {
			t.Errorf("Expected 'Widget' in lib.ts to be considered imported by type-only import, but got finding: %s", f.Description)
		}
	}
}

func TestDetectUnusedImports_TypeReferenceCountsAsUsage(t *testing.T) {
	source := `
import { Metadata } from "next";

type PageMeta = Metadata;
`
	ast, info := parseAndAnalyzeTS(t, source)
	findings := DetectUnusedImports(ast, info, "test.ts", []byte(source))

	if len(findings) != 0 {
		t.Fatalf("Expected 0 findings when import is used in type position, got %d", len(findings))
	}
}

func TestDetectUnusedImports_TypeScriptDeclarationReferencesCountAsUsage(t *testing.T) {
	tests := []struct {
		name   string
		source string
	}{
		{
			name:   "class extends imported base",
			source: `import { Base } from './base'; export class A extends Base {}`,
		},
		{
			name:   "abstract class extends imported base",
			source: `import { Base } from './base'; export abstract class A extends Base {}`,
		},
		{
			name:   "abstract class uses imported decorator",
			source: `import { Deco } from './base'; @Deco() export abstract class D {}`,
		},
		{
			name:   "class expression extends imported base",
			source: `import { Base } from './base'; export const A = class extends Base {};`,
		},
		{
			name:   "class type parameter constrained by imported type",
			source: `import { Res } from './base'; export class A<T extends Res> {}`,
		},
		{
			name:   "abstract class type parameter defaults to imported type",
			source: `import { Res } from './base'; export abstract class A<T = Res> {}`,
		},
		{
			name:   "class implements imported interface",
			source: `import { Iface } from './base'; export class B implements Iface { m() {} }`,
		},
		{
			name:   "function returns imported type",
			source: `import { Res } from './base'; export function result(): Res { return { n: 1 }; }`,
		},
		{
			name:   "class uses imported decorator",
			source: `import { Deco } from './base'; @Deco() export class D {}`,
		},
		{
			name:   "unexported class uses imported decorator",
			source: `import { Deco } from './base'; @Deco() class D {}`,
		},
		{
			name:   "method returns imported type",
			source: `import { Res } from './base'; class A { result(): Res { return { n: 1 }; } }`,
		},
		{
			name:   "method uses imported decorator",
			source: `import { Deco } from './base'; class A { @Deco() result() {} }`,
		},
		{
			name:   "arrow function returns imported type",
			source: `import { Res } from './base'; const result = (): Res => ({ n: 1 });`,
		},
		{
			name:   "function expression returns imported type",
			source: `import { Res } from './base'; const result = function (): Res { return { n: 1 }; };`,
		},
		{
			name:   "generator returns imported type",
			source: `import { Res } from './base'; function* result(): Res { return { n: 1 }; }`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ast, info := parseAndAnalyzeTS(t, tt.source)
			findings := DetectUnusedImports(ast, info, "test.ts", []byte(tt.source))

			if len(findings) != 0 {
				t.Fatalf("Expected 0 findings when import is referenced, got %d: %s", len(findings), findings[0].Description)
			}
		})
	}
}

func TestDetectUnusedImports_ImportTypeLineSkipped(t *testing.T) {
	tmpDir := t.TempDir()
	filePath := filepath.Join(tmpDir, "sample.ts")
	source := `import type { ScanResult } from "@/types/scan";
export async function getScanResult(id: string): Promise<ScanResult> {
	return {} as ScanResult;
}`
	// Write a plain (non-type-only) import to disk: the detection must judge the
	// content it is handed, never re-read the file, so the finding count below
	// also pins that the analysis reads each file exactly once.
	stale := `import { ScanResult } from "@/types/scan";`
	if err := os.WriteFile(filePath, []byte(stale), 0o600); err != nil {
		t.Fatalf("Failed to write temp file: %v", err)
	}

	p := parser.NewTypeScriptParser()
	defer p.Close()

	ast, err := p.ParseFile(filePath, []byte(source))
	if err != nil {
		t.Fatalf("Failed to parse TS: %v", err)
	}

	ma := NewModuleAnalyzer(DefaultModuleAnalyzerConfig())
	info, err := ma.AnalyzeFile(ast, filePath)
	if err != nil {
		t.Fatalf("Failed to analyze module: %v", err)
	}

	findings := DetectUnusedImports(ast, info, filePath, []byte(source))
	if len(findings) != 0 {
		t.Fatalf("Expected 0 findings for `import type` line, got %d", len(findings))
	}
}

func TestDetectUnusedImports_NilInputs(t *testing.T) {
	findings := DetectUnusedImports(nil, nil, "test.js", nil)
	if findings != nil {
		t.Errorf("Expected nil findings for nil inputs, got %d", len(findings))
	}
}

func TestDetectUnusedImports_NoImports(t *testing.T) {
	source := `
const x = 1;
const y = 2;
`
	ast, info := parseAndAnalyze(t, source)
	findings := DetectUnusedImports(ast, info, "test.js", []byte(source))

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when no imports, got %d", len(findings))
	}
}

// --- Unused Export Tests ---

func TestDetectUnusedExports_AllImported(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.js": {
			FilePath: "/src/utils.js",
			Exports: []*domain.Export{
				{
					ExportType: "declaration",
					Name:       "helper",
					Location:   domain.SourceLocation{StartLine: 1, EndLine: 1},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports: []*domain.Import{
				{
					Source:     "./utils",
					SourceType: domain.ModuleTypeRelative,
					ImportType: domain.ImportTypeNamed,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "helper", Local: "helper"},
					},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.js": true,
		"/src/app.js":   true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when export is imported, got %d", len(findings))
		for _, f := range findings {
			t.Logf("  finding: %s", f.Description)
		}
	}
}

func TestDetectUnusedExports_NeverImported(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.js": {
			FilePath: "/src/utils.js",
			Exports: []*domain.Export{
				{
					ExportType: "declaration",
					Name:       "unusedHelper",
					Location:   domain.SourceLocation{StartLine: 5, EndLine: 5},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports:  []*domain.Import{},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.js": true,
		"/src/app.js":   true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	if len(findings) != 1 {
		t.Fatalf("Expected 1 finding for unused export, got %d", len(findings))
	}

	if findings[0].Reason != ReasonUnusedExport {
		t.Errorf("Expected reason %s, got %s", ReasonUnusedExport, findings[0].Reason)
	}
	if findings[0].Severity != SeverityLevelInfo {
		t.Errorf("Expected severity info, got %s", findings[0].Severity)
	}
}

func TestDetectUnusedExports_ReExportSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.js": {
			FilePath: "/src/utils.js",
			Exports: []*domain.Export{
				{
					ExportType: "named",
					Source:     "./other", // re-export
					Name:       "foo",
					Specifiers: []domain.ExportSpecifier{
						{Local: "foo", Exported: "foo"},
					},
					Location: domain.SourceLocation{StartLine: 1, EndLine: 1},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.js": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for re-export, got %d", len(findings))
	}
}

func TestDetectUnusedExports_IndexFileSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/index.js": {
			FilePath: "/src/index.js",
			Exports: []*domain.Export{
				{
					ExportType: "declaration",
					Name:       "App",
					Location:   domain.SourceLocation{StartLine: 1, EndLine: 1},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/index.js": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for index file exports, got %d", len(findings))
	}
}

func TestDetectUnusedExports_TestFileSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.test.js": {
			FilePath: "/src/utils.test.js",
			Exports: []*domain.Export{
				{
					ExportType: "declaration",
					Name:       "testHelper",
					Location:   domain.SourceLocation{StartLine: 1, EndLine: 1},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.test.js": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for test file exports, got %d", len(findings))
	}
}

func TestDetectUnusedExports_SpecFileSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.spec.ts": {
			FilePath: "/src/utils.spec.ts",
			Exports: []*domain.Export{
				{
					ExportType: "declaration",
					Name:       "testHelper",
					Location:   domain.SourceLocation{StartLine: 1, EndLine: 1},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.spec.ts": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for spec file exports, got %d", len(findings))
	}
}

func TestDetectUnusedExports_NilInput(t *testing.T) {
	graph := BuildImportGraph(nil, nil)
	findings := DetectUnusedExports(nil, graph)
	if findings != nil {
		t.Errorf("Expected nil findings for nil input, got %d", len(findings))
	}
}

// --- Path Resolution Tests ---

func TestResolveImportPath_BasicResolution(t *testing.T) {
	knownFiles := map[string]bool{
		"/src/utils.js": true,
		"/src/app.js":   true,
	}

	resolved := resolveImportPath("/src/app.js", "./utils", knownFiles)
	if resolved != "/src/utils.js" {
		t.Errorf("Expected /src/utils.js, got %s", resolved)
	}
}

func TestResolveImportPath_WithExtension(t *testing.T) {
	knownFiles := map[string]bool{
		"/src/utils.ts": true,
	}

	resolved := resolveImportPath("/src/app.ts", "./utils", knownFiles)
	if resolved != "/src/utils.ts" {
		t.Errorf("Expected /src/utils.ts, got %s", resolved)
	}
}

func TestResolveImportPath_IndexFile(t *testing.T) {
	knownFiles := map[string]bool{
		"/src/components/index.ts": true,
	}

	resolved := resolveImportPath("/src/app.ts", "./components", knownFiles)
	if resolved != "/src/components/index.ts" {
		t.Errorf("Expected /src/components/index.ts, got %s", resolved)
	}
}

func TestResolveImportPath_EmittedExtension(t *testing.T) {
	knownFiles := map[string]bool{
		"/src/utils.ts":      true,
		"/src/widget.tsx":    true,
		"/src/lib/index.mts": true,
	}

	cases := map[string]string{
		"./utils.js":      "/src/utils.ts",
		"./widget.jsx":    "/src/widget.tsx",
		"./lib/index.mjs": "/src/lib/index.mts",
	}
	for source, expected := range cases {
		if resolved := resolveImportPath("/src/app.ts", source, knownFiles); resolved != expected {
			t.Errorf("resolveImportPath(%q) = %q, expected %q", source, resolved, expected)
		}
	}
}

func TestResolveImportPath_ParentDirectory(t *testing.T) {
	knownFiles := map[string]bool{
		"/src/utils.js": true,
	}

	resolved := resolveImportPath("/src/sub/app.js", "../utils", knownFiles)
	if resolved != "/src/utils.js" {
		t.Errorf("Expected /src/utils.js, got %s", resolved)
	}
}

func TestResolveImportPath_NonRelative(t *testing.T) {
	knownFiles := map[string]bool{
		"/node_modules/react/index.js": true,
	}

	resolved := resolveImportPath("/src/app.js", "react", knownFiles)
	if resolved != "" {
		t.Errorf("Expected empty string for non-relative import, got %s", resolved)
	}
}

func TestResolveImportPath_NotFound(t *testing.T) {
	knownFiles := map[string]bool{
		"/src/app.js": true,
	}

	resolved := resolveImportPath("/src/app.js", "./nonexistent", knownFiles)
	if resolved != "" {
		t.Errorf("Expected empty string for unresolved path, got %s", resolved)
	}
}

// --- Entry Point / Test File Helpers ---

func TestIsEntryPointFile(t *testing.T) {
	tests := []struct {
		path     string
		expected bool
	}{
		{"/src/index.ts", true},
		{"/src/index.js", true},
		{"/src/index.tsx", true},
		{"/src/main.ts", true},
		{"/src/app.js", true},
		{"/src/server.js", true},
		{"/src/utils.ts", false},
		{"/src/helper.js", false},
	}

	for _, tc := range tests {
		result := isEntryPointFile(tc.path)
		if result != tc.expected {
			t.Errorf("isEntryPointFile(%q) = %v, want %v", tc.path, result, tc.expected)
		}
	}
}

func TestIsTestFile(t *testing.T) {
	tests := []struct {
		path     string
		expected bool
	}{
		{"/src/utils.test.ts", true},
		{"/src/utils.spec.js", true},
		{"/src/__tests__/utils.js", true},
		{"/src/utils.ts", false},
		{"/src/app.js", false},
	}

	for _, tc := range tests {
		result := IsTestFile(tc.path)
		if result != tc.expected {
			t.Errorf("IsTestFile(%q) = %v, want %v", tc.path, result, tc.expected)
		}
	}
}

// --- Integration-style Test ---

func TestDetectUnusedExports_DefaultExport(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/component.js": {
			FilePath: "/src/component.js",
			Exports: []*domain.Export{
				{
					ExportType: "default",
					Name:       "MyComponent",
					Location:   domain.SourceLocation{StartLine: 10, EndLine: 10},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports: []*domain.Import{
				{
					Source:     "./component",
					SourceType: domain.ModuleTypeRelative,
					ImportType: domain.ImportTypeDefault,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "default", Local: "MyComponent"},
					},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/component.js": true,
		"/src/app.js":       true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when default export is imported, got %d", len(findings))
		for _, f := range findings {
			t.Logf("  finding: %s", f.Description)
		}
	}
}

func TestDetectUnusedImports_ReExportedNotFlagged(t *testing.T) {
	source := `
import { foo } from './a';
export { foo };
`
	ast, info := parseAndAnalyze(t, source)
	findings := DetectUnusedImports(ast, info, "test.js", []byte(source))

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when import is re-exported, got %d", len(findings))
		for _, f := range findings {
			t.Logf("  finding: %s", f.Description)
		}
	}
}

func TestDetectUnusedImports_ExportDefaultUsesImport(t *testing.T) {
	source := `
import { foo } from './a';
export default foo;
`
	ast, info := parseAndAnalyze(t, source)
	findings := DetectUnusedImports(ast, info, "test.js", []byte(source))

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when import is used in export default, got %d", len(findings))
		for _, f := range findings {
			t.Logf("  finding: %s", f.Description)
		}
	}
}

func TestResolveImportPath_MjsExtension(t *testing.T) {
	knownFiles := map[string]bool{
		"/src/utils.mjs": true,
	}

	resolved := resolveImportPath("/src/app.js", "./utils", knownFiles)
	if resolved != "/src/utils.mjs" {
		t.Errorf("Expected /src/utils.mjs, got %q", resolved)
	}
}

func TestResolveImportPath_CtsExtension(t *testing.T) {
	knownFiles := map[string]bool{
		"/src/helper.cts": true,
	}

	resolved := resolveImportPath("/src/app.ts", "./helper", knownFiles)
	if resolved != "/src/helper.cts" {
		t.Errorf("Expected /src/helper.cts, got %q", resolved)
	}
}

func TestResolveImportPath_MtsExtension(t *testing.T) {
	knownFiles := map[string]bool{
		"/src/lib.mts": true,
	}

	resolved := resolveImportPath("/src/app.ts", "./lib", knownFiles)
	if resolved != "/src/lib.mts" {
		t.Errorf("Expected /src/lib.mts, got %q", resolved)
	}
}

// --- Orphan Files Tests ---

func TestDetectOrphanFiles_BasicOrphan(t *testing.T) {
	// A→B→C chain, D is orphan (no one imports it, it imports nothing from the chain)
	allInfos := map[string]*domain.ModuleInfo{
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports: []*domain.Import{
				{
					Source:     "./utils",
					SourceType: domain.ModuleTypeRelative,
					ImportType: domain.ImportTypeNamed,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "helper", Local: "helper"},
					},
				},
			},
		},
		"/src/utils.js": {
			FilePath: "/src/utils.js",
			Imports: []*domain.Import{
				{
					Source:     "./lib",
					SourceType: domain.ModuleTypeRelative,
					ImportType: domain.ImportTypeNamed,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "doStuff", Local: "doStuff"},
					},
				},
			},
		},
		"/src/lib.js": {
			FilePath: "/src/lib.js",
		},
		"/src/orphan.js": {
			FilePath: "/src/orphan.js",
			Imports: []*domain.Import{
				{
					Source:     "./orphan-dep",
					SourceType: domain.ModuleTypeRelative,
					ImportType: domain.ImportTypeNamed,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "x", Local: "x"},
					},
				},
			},
		},
		"/src/orphan-dep.js": {
			FilePath: "/src/orphan-dep.js",
		},
	}
	analyzedFiles := map[string]bool{
		"/src/app.js":        true,
		"/src/utils.js":      true,
		"/src/lib.js":        true,
		"/src/orphan.js":     true,
		"/src/orphan-dep.js": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectOrphanFiles(allInfos, graph)

	// app.js is a root (entry point by name), utils.js and lib.js are reachable from app.
	// orphan.js is also a root (no one imports it), orphan-dep.js is reachable from orphan.
	// So there should be no orphans (all files are reachable from some root).
	if len(findings) != 0 {
		t.Errorf("Expected 0 orphan findings (all reachable from roots), got %d", len(findings))
		for _, f := range findings {
			t.Logf("  finding: %s - %s", f.FilePath, f.Description)
		}
	}
}

func TestDetectOrphanFiles_EntryPointNotOrphan(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/index.js": {
			FilePath: "/src/index.js",
		},
		"/src/main.js": {
			FilePath: "/src/main.js",
		},
		"/src/server.ts": {
			FilePath: "/src/server.ts",
		},
	}
	analyzedFiles := map[string]bool{
		"/src/index.js":  true,
		"/src/main.js":   true,
		"/src/server.ts": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectOrphanFiles(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for entry point files, got %d", len(findings))
		for _, f := range findings {
			t.Logf("  finding: %s", f.Description)
		}
	}
}

func TestDetectOrphanFiles_TestFileSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/index.js": {
			FilePath: "/src/index.js",
		},
		"/src/utils.test.js": {
			FilePath: "/src/utils.test.js",
		},
	}
	analyzedFiles := map[string]bool{
		"/src/index.js":      true,
		"/src/utils.test.js": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectOrphanFiles(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when only test files are unreachable, got %d", len(findings))
	}
}

func TestDetectOrphanFiles_ConfigFileSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/index.js": {
			FilePath: "/src/index.js",
		},
		"/jest.config.js": {
			FilePath: "/jest.config.js",
		},
		"/vitest.setup.ts": {
			FilePath: "/vitest.setup.ts",
		},
	}
	analyzedFiles := map[string]bool{
		"/src/index.js":    true,
		"/jest.config.js":  true,
		"/vitest.setup.ts": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectOrphanFiles(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for config/setup files, got %d", len(findings))
		for _, f := range findings {
			t.Logf("  finding: %s", f.Description)
		}
	}
}

func TestDetectOrphanFiles_AllConnected(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/index.js": {
			FilePath: "/src/index.js",
			Imports: []*domain.Import{
				{
					Source:     "./app",
					SourceType: domain.ModuleTypeRelative,
					ImportType: domain.ImportTypeDefault,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "default", Local: "App"},
					},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports: []*domain.Import{
				{
					Source:     "./utils",
					SourceType: domain.ModuleTypeRelative,
					ImportType: domain.ImportTypeNamed,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "helper", Local: "helper"},
					},
				},
			},
		},
		"/src/utils.js": {
			FilePath: "/src/utils.js",
		},
	}
	analyzedFiles := map[string]bool{
		"/src/index.js": true,
		"/src/app.js":   true,
		"/src/utils.js": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectOrphanFiles(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when all files are connected, got %d", len(findings))
	}
}

func TestDetectOrphanFiles_NilInput(t *testing.T) {
	graph := BuildImportGraph(nil, nil)
	findings := DetectOrphanFiles(nil, graph)
	if findings != nil {
		t.Errorf("Expected nil findings for nil input, got %d", len(findings))
	}
}

// --- Unused Exported Functions Tests ---

func TestDetectUnusedExportedFunctions_UnusedFunction(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.js": {
			FilePath: "/src/utils.js",
			Exports: []*domain.Export{
				{
					ExportType:  "declaration",
					Declaration: "FunctionDeclaration",
					Name:        "unusedFunc",
					Location:    domain.SourceLocation{StartLine: 1, EndLine: 3},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports:  []*domain.Import{},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.js": true,
		"/src/app.js":   true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)

	if len(findings) != 1 {
		t.Fatalf("Expected 1 finding for unused exported function, got %d", len(findings))
	}
	if findings[0].Reason != ReasonUnusedExportedFunction {
		t.Errorf("Expected reason %s, got %s", ReasonUnusedExportedFunction, findings[0].Reason)
	}
	if findings[0].Severity != SeverityLevelWarning {
		t.Errorf("Expected severity warning, got %s", findings[0].Severity)
	}
}

func TestDetectUnusedExportedFunctions_UsedFunction(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.js": {
			FilePath: "/src/utils.js",
			Exports: []*domain.Export{
				{
					ExportType:  "declaration",
					Declaration: "FunctionDeclaration",
					Name:        "usedFunc",
					Location:    domain.SourceLocation{StartLine: 1, EndLine: 3},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports: []*domain.Import{
				{
					Source:     "./utils",
					SourceType: domain.ModuleTypeRelative,
					ImportType: domain.ImportTypeNamed,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "usedFunc", Local: "usedFunc"},
					},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.js": true,
		"/src/app.js":   true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when exported function is imported, got %d", len(findings))
	}
}

func TestDetectUnusedExportedFunctions_ConstNotTargeted(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.js": {
			FilePath: "/src/utils.js",
			Exports: []*domain.Export{
				{
					ExportType:  "declaration",
					Declaration: "const",
					Name:        "MY_CONST",
					Location:    domain.SourceLocation{StartLine: 1, EndLine: 1},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports:  []*domain.Import{},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.js": true,
		"/src/app.js":   true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for const export (not function/class), got %d", len(findings))
	}
}

func TestDetectUnusedExportedFunctions_EntryPointSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/index.js": {
			FilePath: "/src/index.js",
			Exports: []*domain.Export{
				{
					ExportType:  "declaration",
					Declaration: "FunctionDeclaration",
					Name:        "main",
					Location:    domain.SourceLocation{StartLine: 1, EndLine: 3},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/index.js": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for entry point file exports, got %d", len(findings))
	}
}

func TestDetectUnusedExportedFunctions_TestFileSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.test.js": {
			FilePath: "/src/utils.test.js",
			Exports: []*domain.Export{
				{
					ExportType:  "declaration",
					Declaration: "FunctionDeclaration",
					Name:        "testHelper",
					Location:    domain.SourceLocation{StartLine: 1, EndLine: 1},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.test.js": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings for test file exports, got %d", len(findings))
	}
}

func TestDetectUnusedExportedFunctions_DefaultExportFunction(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/component.js": {
			FilePath: "/src/component.js",
			Exports: []*domain.Export{
				{
					ExportType:  "default",
					Declaration: "FunctionDeclaration",
					Name:        "MyComponent",
					Location:    domain.SourceLocation{StartLine: 1, EndLine: 10},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports:  []*domain.Import{},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/component.js": true,
		"/src/app.js":       true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)

	if len(findings) != 1 {
		t.Fatalf("Expected 1 finding for unused default export function, got %d", len(findings))
	}
	if findings[0].Reason != ReasonUnusedExportedFunction {
		t.Errorf("Expected reason %s, got %s", ReasonUnusedExportedFunction, findings[0].Reason)
	}
}

func TestDetectUnusedExportedFunctions_ClassExport(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/service.js": {
			FilePath: "/src/service.js",
			Exports: []*domain.Export{
				{
					ExportType:  "declaration",
					Declaration: "ClassDeclaration",
					Name:        "UserService",
					Location:    domain.SourceLocation{StartLine: 1, EndLine: 20},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports:  []*domain.Import{},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/service.js": true,
		"/src/app.js":     true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)

	if len(findings) != 1 {
		t.Fatalf("Expected 1 finding for unused exported class, got %d", len(findings))
	}
}

func TestDetectUnusedExportedFunctions_NilInput(t *testing.T) {
	graph := BuildImportGraph(nil, nil)
	findings := DetectUnusedExportedFunctions(nil, graph)
	if findings != nil {
		t.Errorf("Expected nil findings for nil input, got %d", len(findings))
	}
}

// --- Config File Helper Tests ---

func TestIsConfigFile(t *testing.T) {
	tests := []struct {
		path     string
		expected bool
	}{
		{"/jest.config.js", true},
		{"/vitest.config.ts", true},
		{"/vitest.setup.ts", true},
		{"/src/utils.js", false},
		{"/src/app.js", false},
		{"/webpack.config.js", true},
		{"/babel.config.json", true},
	}

	for _, tc := range tests {
		result := isConfigFile(tc.path)
		if result != tc.expected {
			t.Errorf("isConfigFile(%q) = %v, want %v", tc.path, result, tc.expected)
		}
	}
}

// A tool loads its config or setup file by name and reads the default
// export, so only the other exports of such a file need an import.
func TestDetectUnusedExports_ConfigFileDefaultExport(t *testing.T) {
	sources := map[string]string{
		"/project/src/index.ts":       `export function main() {}`,
		"/project/src/settings.ts":    `export default { debug: false };`,
		"/project/next.config.ts":     `const nextConfig = {}; export default nextConfig;`,
		"/project/eslint.config.mjs":  `export default [];`,
		"/project/postcss.config.mjs": `const config = { plugins: {} }; export { config as default };`,
		"/project/jest.config.js":     `module.exports = { preset: "ts-jest" };`,
		"/project/global.setup.ts":    `export default async function globalSetup() {}`,
		"/project/vitest.config.ts": `
export function helper() {}
export default { test: {} };
`,
	}
	allInfos := make(map[string]*domain.ModuleInfo, len(sources))
	analyzedFiles := make(map[string]bool, len(sources))
	for path, source := range sources {
		_, allInfos[path] = parseAndAnalyzeTSNamed(t, path, source)
		analyzedFiles[path] = true
	}
	graph := BuildImportGraph(allInfos, analyzedFiles)

	for _, tc := range []struct {
		name   string
		detect func(map[string]*domain.ModuleInfo, *ImportGraph) []*DeadCodeFinding
		want   []string
	}{
		{"exports", DetectUnusedExports, []string{
			"/project/src/settings.ts: Export 'default' is not imported by any other analyzed file",
			"/project/vitest.config.ts: Export 'helper' is not imported by any other analyzed file",
		}},
		{"exported functions", DetectUnusedExportedFunctions, []string{
			"/project/vitest.config.ts: Exported function 'helper' is not imported by any other analyzed file",
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := findingDescriptions(tc.detect(allInfos, graph))
			if !slices.Equal(got, tc.want) {
				t.Errorf("findings:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
		})
	}
}

func TestDetectUnusedExports_NamespaceImportCoversAll(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/src/utils.js": {
			FilePath: "/src/utils.js",
			Exports: []*domain.Export{
				{
					ExportType: "declaration",
					Name:       "foo",
					Location:   domain.SourceLocation{StartLine: 1, EndLine: 1},
				},
				{
					ExportType: "declaration",
					Name:       "bar",
					Location:   domain.SourceLocation{StartLine: 2, EndLine: 2},
				},
			},
		},
		"/src/app.js": {
			FilePath: "/src/app.js",
			Imports: []*domain.Import{
				{
					Source:     "./utils",
					SourceType: domain.ModuleTypeRelative,
					ImportType: domain.ImportTypeNamespace,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "*", Local: "utils"},
					},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/src/utils.js": true,
		"/src/app.js":   true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)

	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when namespace import covers all exports, got %d", len(findings))
	}
}

func TestDetectUnusedExports_AliasImportResolvesTarget(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/repo/src/utils/math.ts": {
			FilePath: "/repo/src/utils/math.ts",
			Exports: []*domain.Export{
				{
					ExportType: "declaration",
					Name:       "sum",
					Location:   domain.SourceLocation{StartLine: 1, EndLine: 1},
				},
			},
		},
		"/repo/src/app.ts": {
			FilePath: "/repo/src/app.ts",
			Imports: []*domain.Import{
				{
					Source:     "@/utils/math",
					SourceType: domain.ModuleTypeAlias,
					ImportType: domain.ImportTypeNamed,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "sum", Local: "sum"},
					},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/repo/src/utils/math.ts": true,
		"/repo/src/app.ts":        true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)
	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when export is imported through alias, got %d", len(findings))
	}
}

func TestDetectUnusedExportedFunctions_AliasImportResolvesTarget(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/repo/src/service/user.ts": {
			FilePath: "/repo/src/service/user.ts",
			Exports: []*domain.Export{
				{
					ExportType:  "declaration",
					Declaration: "FunctionDeclaration",
					Name:        "loadUser",
					Location:    domain.SourceLocation{StartLine: 1, EndLine: 3},
				},
			},
		},
		"/repo/src/app.ts": {
			FilePath: "/repo/src/app.ts",
			Imports: []*domain.Import{
				{
					Source:     "@/service/user",
					SourceType: domain.ModuleTypeAlias,
					ImportType: domain.ImportTypeNamed,
					Specifiers: []domain.ImportSpecifier{
						{Imported: "loadUser", Local: "loadUser"},
					},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/repo/src/service/user.ts": true,
		"/repo/src/app.ts":          true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)
	if len(findings) != 0 {
		t.Errorf("Expected 0 findings when exported function is imported through alias, got %d", len(findings))
	}
}

func TestDetectUnusedExportedFunctions_NextPageReservedExportsSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/repo/src/app/scan/[id]/page.tsx": {
			FilePath: "/repo/src/app/scan/[id]/page.tsx",
			Exports: []*domain.Export{
				{
					ExportType:  "declaration",
					Declaration: "AsyncFunctionDeclaration",
					Name:        "generateMetadata",
					Location:    domain.SourceLocation{StartLine: 8, EndLine: 43},
				},
				{
					ExportType:  "default",
					Declaration: "AsyncFunctionDeclaration",
					Name:        "ScanPage",
					Location:    domain.SourceLocation{StartLine: 45, EndLine: 59},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/repo/src/app/scan/[id]/page.tsx": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExportedFunctions(allInfos, graph)
	if len(findings) != 0 {
		t.Fatalf("Expected 0 findings for Next.js reserved page exports, got %d", len(findings))
	}
}

func TestDetectUnusedExports_NextPageDefaultExportSkipped(t *testing.T) {
	allInfos := map[string]*domain.ModuleInfo{
		"/repo/src/app/page.tsx": {
			FilePath: "/repo/src/app/page.tsx",
			Exports: []*domain.Export{
				{
					ExportType: "default",
					Name:       "Home",
					Location:   domain.SourceLocation{StartLine: 3, EndLine: 34},
				},
			},
		},
	}
	analyzedFiles := map[string]bool{
		"/repo/src/app/page.tsx": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)
	findings := DetectUnusedExports(allInfos, graph)
	if len(findings) != 0 {
		t.Fatalf("Expected 0 findings for Next.js page default export, got %d", len(findings))
	}
}

func TestDetectUnusedExports_VariableDeclarations(t *testing.T) {
	libSource := `
export const usedConst = 1;
export const unusedConst = 1;
export const unusedArrow = () => 1;
export let unusedA = 1, usedB = 2;
export const { usedC, unusedD } = { usedC: 1, unusedD: 2 };
`
	appSource := `
import { usedConst, usedB, usedC } from './lib';
console.log(usedConst, usedB, usedC);
`
	_, libMod := parseAndAnalyzeTSNamed(t, "/src/lib.ts", libSource)
	_, appMod := parseAndAnalyzeTSNamed(t, "/src/app.ts", appSource)

	allInfos := map[string]*domain.ModuleInfo{
		"/src/lib.ts": libMod,
		"/src/app.ts": appMod,
	}
	analyzedFiles := map[string]bool{
		"/src/lib.ts": true,
		"/src/app.ts": true,
	}

	graph := BuildImportGraph(allInfos, analyzedFiles)

	var got []string
	for _, f := range DetectUnusedExports(allInfos, graph) {
		if f.Severity != SeverityLevelInfo {
			t.Errorf("Expected info severity, got %v: %s", f.Severity, f.Description)
		}
		got = append(got, f.Description)
	}
	var want []string
	for _, name := range []string{"unusedConst", "unusedArrow", "unusedA", "unusedD"} {
		want = append(want, "Export '"+name+"' is not imported by any other analyzed file")
	}
	if !slices.Equal(got, want) {
		t.Errorf("Expected findings %v, got %v", want, got)
	}

	// An exported arrow function stays an info-level unused export.
	if findings := DetectUnusedExportedFunctions(allInfos, graph); len(findings) != 0 {
		t.Errorf("Expected no unused exported function findings, got %+v", findings)
	}
}

func TestResolveAliasImportPaths_AnyDepth(t *testing.T) {
	known := map[string]bool{
		"src/a/b/c/d/e/deep.ts":  true,
		"src/f/g/h/i/j/index.ts": true,
		"src/other/deep.ts":      true,
	}
	idx := buildSuffixIndex(known)
	for source, expected := range map[string]string{
		"@/a/b/c/d/e/deep": "src/a/b/c/d/e/deep.ts",
		"@/f/g/h/i/j":      "src/f/g/h/i/j/index.ts",
	} {
		got := resolveAliasImportPaths(source, idx)
		if len(got) != 1 || got[0] != expected {
			t.Errorf("resolveAliasImportPaths(%q) = %v, expected [%s]", source, got, expected)
		}
	}
	if got := resolveAliasImportPaths("@/a/b/c/d/e/missing", idx); got != nil {
		t.Errorf("expected no match for a file that does not exist, got %v", got)
	}
}
