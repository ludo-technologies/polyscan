package analyzer

import (
	"fmt"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ludo-technologies/polyscan/polyscan/internal/js/domain"
	"github.com/ludo-technologies/polyscan/polyscan/internal/js/parser"
)

// DependencyGraphBuilderConfig configures the DependencyGraphBuilder
type DependencyGraphBuilderConfig struct {
	// IncludeExternal includes external modules (node_modules) in the graph
	IncludeExternal bool

	// IncludeTypeImports includes TypeScript type-only imports
	IncludeTypeImports bool

	// ProjectRoot is the root directory for path normalization
	ProjectRoot string
}

// DefaultDependencyGraphBuilderConfig returns a config with sensible defaults
func DefaultDependencyGraphBuilderConfig() *DependencyGraphBuilderConfig {
	return &DependencyGraphBuilderConfig{
		IncludeExternal:    false,
		IncludeTypeImports: true,
		ProjectRoot:        "",
	}
}

// DependencyGraphBuilder builds a dependency graph from module analysis results
type DependencyGraphBuilder struct {
	config         *DependencyGraphBuilderConfig
	moduleAnalyzer *ModuleAnalyzer
}

// NewDependencyGraphBuilder creates a new DependencyGraphBuilder
func NewDependencyGraphBuilder(config *DependencyGraphBuilderConfig) *DependencyGraphBuilder {
	if config == nil {
		config = DefaultDependencyGraphBuilderConfig()
	}

	moduleConfig := DefaultModuleAnalyzerConfig()
	moduleConfig.IncludeTypeImports = config.IncludeTypeImports

	return &DependencyGraphBuilder{
		config:         config,
		moduleAnalyzer: NewModuleAnalyzer(moduleConfig),
	}
}

// BuildGraph constructs a DependencyGraph from ModuleAnalysisResult. The
// warnings say how many internal imports no analyzed file answers, when any.
func (b *DependencyGraphBuilder) BuildGraph(moduleResult *domain.ModuleAnalysisResult) (*domain.DependencyGraph, []string) {
	if moduleResult == nil {
		return domain.NewDependencyGraph(), nil
	}

	graph := domain.NewDependencyGraph()

	// Create nodes for all analyzed files
	for filePath, moduleInfo := range moduleResult.Files {
		node := b.createModuleNode(filePath, moduleInfo)
		graph.AddNode(node)
	}

	// Build set of known node IDs for extension resolution
	knownNodeIDs := make(map[string]bool, len(graph.Nodes))
	for id := range graph.Nodes {
		knownNodeIDs[id] = true
	}

	aliasIndex := buildSuffixIndex(knownNodeIDs)
	var unresolved unresolvedImports

	// Create edges from imports
	for filePath, moduleInfo := range moduleResult.Files {
		fromID := b.normalizeModuleID(filePath)

		for _, imp := range moduleInfo.Imports {
			// Skip type-only imports if not configured
			if imp.IsTypeOnly && !b.config.IncludeTypeImports {
				continue
			}

			// Skip external modules if not configured
			if b.isExternalModule(imp.Source, imp.SourceType) && !b.config.IncludeExternal {
				continue
			}

			edge := b.createDependencyEdge(fromID, imp, filePath, knownNodeIDs, aliasIndex)
			if edge != nil {
				// Ensure target node exists (for external or unresolved modules)
				toID := edge.To
				if !b.isExternalModule(imp.Source, imp.SourceType) {
					unresolved.count(fromID, imp.Source, knownNodeIDs[toID])
				}
				if graph.GetNode(toID) == nil {
					externalNode := b.createExternalNode(toID, imp.SourceType)
					graph.AddNode(externalNode)
				}
				graph.AddEdge(edge)
			}
		}
	}

	// Update node flags (IsEntryPoint, IsLeaf)
	graph.UpdateNodeFlags()

	return graph, unresolved.warnings()
}

// unresolvedImports counts the internal imports of a graph, which are the
// relative, aliased and absolute ones, and those among them that no analyzed
// file answers. An unresolved import whose specifier ends in an extension
// other than a JavaScript or TypeScript one, such as "./page.module.css",
// names a file the analysis never reads, so it is not counted at all.
type unresolvedImports struct {
	total, missing int
	// file and source name one unresolved import as an example: the first
	// in file order, so the warning does not depend on map iteration.
	file, source string
}

func (u *unresolvedImports) count(fromID, source string, resolved bool) {
	if resolved {
		u.total++
		return
	}
	if ext := path.Ext(source); ext != "" && !slices.Contains(sourceExtensions, ext) {
		return
	}
	u.total++
	u.missing++
	if u.file == "" || fromID < u.file || (fromID == u.file && source < u.source) {
		u.file, u.source = fromID, source
	}
}

func (u *unresolvedImports) warnings() []string {
	if u.missing == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d of %d internal imports could not be resolved to an analyzed file, such as %q in %s", u.missing, u.total, u.source, u.file)}
}

// BuildGraphFromASTs constructs a DependencyGraph directly from parsed ASTs
func (b *DependencyGraphBuilder) BuildGraphFromASTs(asts map[string]*parser.Node) (*domain.DependencyGraph, []string, error) {
	moduleResult, err := b.moduleAnalyzer.AnalyzeAll(asts)
	if err != nil {
		return nil, nil, err
	}
	graph, warnings := b.BuildGraph(moduleResult)
	return graph, warnings, nil
}

// normalizeModuleID normalizes a file path to a module ID
func (b *DependencyGraphBuilder) normalizeModuleID(filePath string) string {
	// Use relative path if project root is set
	if b.config.ProjectRoot != "" {
		rel, err := filepath.Rel(b.config.ProjectRoot, filePath)
		if err == nil {
			return filepath.ToSlash(rel)
		}
	}
	return filepath.ToSlash(filePath)
}

// moduleDisplayName derives a module name from a path: the base name without
// its extension
func moduleDisplayName(path string) string {
	name := filepath.Base(path)
	ext := filepath.Ext(name)
	if ext != "" {
		name = strings.TrimSuffix(name, ext)
	}
	return name
}

// createModuleNode creates a ModuleNode from file path and module info
func (b *DependencyGraphBuilder) createModuleNode(filePath string, info *domain.ModuleInfo) *domain.ModuleNode {
	id := b.normalizeModuleID(filePath)
	name := moduleDisplayName(filePath)

	// Extract export names. A declaration and its specifier can name the same
	// export, so each name is listed once.
	exports := []string{}
	seen := make(map[string]bool)
	addExport := func(name string) {
		if name != "" && !seen[name] {
			seen[name] = true
			exports = append(exports, name)
		}
	}
	if info != nil {
		for _, exp := range info.Exports {
			addExport(exp.Name)
			for _, spec := range exp.Specifiers {
				addExport(spec.Exported)
			}
		}
	}

	return &domain.ModuleNode{
		ID:           id,
		Name:         name,
		FilePath:     filePath,
		ModuleType:   domain.ModuleTypeRelative,
		IsExternal:   false,
		Exports:      exports,
		Abstractness: ExportAbstractness(exports),
	}
}

// ExportAbstractness grades a JavaScript module's abstractness by its export
// count: more exports generally indicate more abstraction, and ten or more
// count as fully abstract. A module with no exports is concrete.
func ExportAbstractness(exports []string) float64 {
	return min(float64(len(exports))/10.0, 1.0)
}

// createExternalNode creates a ModuleNode for an external/unresolved module.
// The name comes from the resolved ID, not from the importing file's specifier:
// several files can reach the same unresolved module through different relative
// specifiers, and the first importer visited depends on map iteration order.
func (b *DependencyGraphBuilder) createExternalNode(id string, moduleType domain.ModuleType) *domain.ModuleNode {
	name := id
	switch moduleType {
	case domain.ModuleTypeRelative, domain.ModuleTypeAbsolute:
		// These IDs are paths, so show the file name like project nodes do.
		name = moduleDisplayName(id)
	}

	return &domain.ModuleNode{
		ID:         id,
		Name:       name,
		FilePath:   "",
		ModuleType: moduleType,
		IsExternal: true,
	}
}

// createDependencyEdge creates a DependencyEdge from an import
func (b *DependencyGraphBuilder) createDependencyEdge(fromID string, imp *domain.Import, fromFilePath string, knownNodeIDs map[string]bool, aliasIndex *suffixIndex) *domain.DependencyEdge {
	if imp == nil {
		return nil
	}

	// Determine edge type
	edgeType := b.getEdgeType(imp)

	// Resolve target module ID
	toID := b.resolveImportTarget(imp.Source, imp.SourceType, fromFilePath, knownNodeIDs, aliasIndex)

	// Extract specifier names
	var specifiers []string
	for _, spec := range imp.Specifiers {
		specifiers = append(specifiers, spec.Local)
	}

	// Calculate weight (number of specifiers or 1 for namespace/default)
	weight := len(specifiers)
	if weight == 0 {
		weight = 1
	}

	return &domain.DependencyEdge{
		From:       fromID,
		To:         toID,
		EdgeType:   edgeType,
		Specifiers: specifiers,
		Location:   &imp.Location,
		Weight:     weight,
	}
}

// getEdgeType determines the edge type from an import
func (b *DependencyGraphBuilder) getEdgeType(imp *domain.Import) domain.DependencyEdgeType {
	if imp.IsDynamic {
		return domain.EdgeTypeDynamic
	}
	if imp.IsTypeOnly {
		return domain.EdgeTypeTypeOnly
	}
	return domain.EdgeTypeImport
}

// resolveImportTarget resolves an import source to a target module ID
func (b *DependencyGraphBuilder) resolveImportTarget(source string, sourceType domain.ModuleType, fromFilePath string, knownNodeIDs map[string]bool, aliasIndex *suffixIndex) string {
	switch sourceType {
	case domain.ModuleTypeRelative:
		// Resolve relative path from the importing file
		dir := filepath.Dir(fromFilePath)
		resolved := filepath.Join(dir, source)
		// Normalize the path
		resolved = filepath.Clean(resolved)
		normalized := b.normalizeModuleID(resolved)

		if target := resolveModuleCandidate(normalized, knownNodeIDs); target != "" {
			return target
		}
		// No match found; return normalized as-is (will become external)
		return normalized

	case domain.ModuleTypePackage, domain.ModuleTypeBuiltin:
		// Use the source as-is for packages and builtins
		return source

	case domain.ModuleTypeAlias:
		if target := resolveAliasTarget(source, b.normalizeModuleID(fromFilePath), aliasIndex); target != "" {
			return target
		}
		// No single match; keep the specifier (will become external)
		return source

	case domain.ModuleTypeAbsolute:
		return b.normalizeModuleID(source)

	default:
		return source
	}
}

// resolveAliasTarget picks the module an aliased specifier such as
// "@/lib/util" denotes for the file fromID. No tsconfig.json is read: the
// candidates are the modules whose path ends with the rest of the specifier,
// as in the dead code analysis, and the directory in front of that ending is
// the root the alias would stand for. A root that encloses the importing file
// wins, the deepest first, which is the nearest tsconfig.json of a monorepo.
// Without one, the root that shares the most leading directories with the
// importing file wins, then the shallowest, which finds "src/lib/util.ts" from
// "tests/util.test.ts". It returns "" when no module matches or two roots
// rank the same.
func resolveAliasTarget(source, fromID string, idx *suffixIndex) string {
	rest := source[strings.Index(source, "/")+1:]
	endings := moduleCandidates(rest)
	fromDir := path.Dir(fromID) + "/"

	type candidate struct {
		id       string
		root     string
		encloses bool
		shared   int // leading directories the root shares with fromDir
		depth    int // directories of the root
		priority int // position of the matched ending in endings
	}
	// better reports whether a ranks before b; equal roots rank by priority.
	better := func(a, b candidate) bool {
		if a.encloses != b.encloses {
			return a.encloses
		}
		if a.shared != b.shared {
			return a.shared > b.shared
		}
		if a.depth != b.depth {
			return a.depth < b.depth
		}
		return a.root == b.root && a.priority < b.priority
	}

	var best candidate
	tied := false
	for _, id := range resolveAliasImportPaths(source, idx) {
		priority := slices.IndexFunc(endings, func(ending string) bool {
			return id == ending || strings.HasSuffix(id, "/"+ending)
		})
		if priority < 0 {
			continue
		}
		root := strings.TrimSuffix(id, endings[priority])
		c := candidate{
			id:       id,
			root:     root,
			encloses: strings.HasPrefix(fromDir, root),
			shared:   sharedDirectories(root, fromDir),
			depth:    strings.Count(root, "/"),
			priority: priority,
		}
		switch {
		case best.id == "" || better(c, best):
			// A better file under the same root leaves a tie with another
			// root standing.
			tied = tied && c.root == best.root
			best = c
		case !better(best, c):
			tied = true
		}
	}
	if tied {
		return ""
	}
	return best.id
}

// sharedDirectories counts the leading directories two slash-terminated
// directory paths have in common.
func sharedDirectories(a, b string) int {
	shared := 0
	for {
		i := strings.Index(a, "/")
		if i < 0 || !strings.HasPrefix(b, a[:i+1]) {
			return shared
		}
		shared++
		a, b = a[i+1:], b[i+1:]
	}
}

// isExternalModule checks if a module is external (not part of the project)
func (b *DependencyGraphBuilder) isExternalModule(source string, sourceType domain.ModuleType) bool {
	switch sourceType {
	case domain.ModuleTypePackage, domain.ModuleTypeBuiltin:
		return true
	default:
		return false
	}
}
