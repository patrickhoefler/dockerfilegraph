package dockerfile2dot

import (
	"maps"
	"regexp"
	"slices"
	"strings"
)

// dotGraph is a minimal builder for Graphviz DOT digraphs. It supports what
// dockerfilegraph needs: graph attributes, top-level subgraphs, nodes and
// directed edges with optional ports.
//
// The output is deterministic. Graph attributes, subgraphs, nodes and node or
// edge attributes are sorted by name, while edges keep their insertion order.
type dotGraph struct {
	name      string
	attrs     map[string]string
	edges     []dotEdge
	subgraphs map[string]*dotSubgraph
	nodes     map[string]dotNode // top-level nodes only
}

// dotSubgraph is a subgraph of a dotGraph, created with addSubgraph.
type dotSubgraph struct {
	attrs map[string]string
	nodes map[string]dotNode
}

type dotNode struct {
	attrs     map[string]string
	htmlLabel string
}

type dotEdge struct {
	src, srcPort, dst, dstPort string
	attrs                      map[string]string
}

var (
	// dotIDRegex matches a DOT ID that does not need quoting.
	dotIDRegex = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)
	// dotNumeralRegex matches a DOT numeral.
	dotNumeralRegex = regexp.MustCompile(`^-?(\.[0-9]+|[0-9]+(\.[0-9]*)?)$`)
)

func newDotGraph(name string) *dotGraph {
	return &dotGraph{
		name:      name,
		attrs:     map[string]string{},
		subgraphs: map[string]*dotSubgraph{},
		nodes:     map[string]dotNode{},
	}
}

// attr sets a graph attribute.
func (g *dotGraph) attr(key, value string) {
	g.attrs[key] = value
}

// addSubgraph adds a top-level subgraph and returns it, so that nodes can be
// added to it.
func (g *dotGraph) addSubgraph(name string, attrs map[string]string) *dotSubgraph {
	s := &dotSubgraph{attrs: maps.Clone(attrs), nodes: map[string]dotNode{}}
	g.subgraphs[name] = s
	return s
}

// addNode adds a node to the given subgraph, or to the graph itself if parent
// is nil. The attributes are copied, so the caller may reuse the map.
func (g *dotGraph) addNode(parent *dotSubgraph, id string, attrs map[string]string) {
	g.putNode(parent, id, dotNode{attrs: maps.Clone(attrs)})
}

// addHTMLNode adds a node whose label is a Graphviz HTML-like label. The
// label is written verbatim between angle brackets.
func (g *dotGraph) addHTMLNode(
	parent *dotSubgraph, id string, htmlLabel string, attrs map[string]string,
) {
	g.putNode(parent, id, dotNode{attrs: maps.Clone(attrs), htmlLabel: htmlLabel})
}

func (g *dotGraph) putNode(parent *dotSubgraph, id string, node dotNode) {
	if parent == nil {
		g.nodes[id] = node
		return
	}
	parent.nodes[id] = node
}

// addEdge adds a directed edge. Ports are optional and use the DOT
// "port:compass" form, e.g. "i0:e".
func (g *dotGraph) addEdge(src, srcPort, dst, dstPort string, attrs map[string]string) {
	g.edges = append(g.edges, dotEdge{
		src: src, srcPort: srcPort, dst: dst, dstPort: dstPort,
		attrs: maps.Clone(attrs),
	})
}

// String returns the graph in DOT format.
func (g *dotGraph) String() string {
	var b strings.Builder

	b.WriteString("digraph " + dotID(g.name) + " {\n")
	writeAttrStmts(&b, g.attrs)

	for _, e := range g.edges {
		b.WriteString("\t" + dotNodeRef(e.src, e.srcPort) + "->" + dotNodeRef(e.dst, e.dstPort))
		b.WriteString(dotAttrList(e.attrs, ""))
		b.WriteString(";\n")
	}

	for _, name := range slices.Sorted(maps.Keys(g.subgraphs)) {
		s := g.subgraphs[name]
		b.WriteString("\tsubgraph " + dotID(name) + " {\n")
		writeAttrStmts(&b, s.attrs)
		writeNodeStmts(&b, s.nodes)
		b.WriteString("\n}\n;\n")
	}

	writeNodeStmts(&b, g.nodes)
	b.WriteString("\n}\n")

	return b.String()
}

func writeAttrStmts(b *strings.Builder, attrs map[string]string) {
	for _, key := range slices.Sorted(maps.Keys(attrs)) {
		b.WriteString("\t" + dotID(key) + "=" + dotValue(key, attrs[key]) + ";\n")
	}
}

func writeNodeStmts(b *strings.Builder, nodes map[string]dotNode) {
	for _, id := range slices.Sorted(maps.Keys(nodes)) {
		node := nodes[id]
		b.WriteString("\t" + dotID(id))
		if attrList := dotAttrList(node.attrs, node.htmlLabel); attrList != "" {
			b.WriteString(" " + attrList)
		}
		b.WriteString(";\n")
	}
}

// dotAttrList formats attributes as "[ k=v, k=v ]", sorted by key. A non-empty
// htmlLabel replaces any plain label. It returns "" if there is nothing to
// write.
func dotAttrList(attrs map[string]string, htmlLabel string) string {
	formatted := map[string]string{}
	for key, value := range attrs {
		formatted[key] = dotValue(key, value)
	}
	if htmlLabel != "" {
		formatted["label"] = "<" + htmlLabel + ">"
	}
	if len(formatted) == 0 {
		return ""
	}

	parts := make([]string, 0, len(formatted))
	for _, key := range slices.Sorted(maps.Keys(formatted)) {
		parts = append(parts, dotID(key)+"="+formatted[key])
	}
	return "[ " + strings.Join(parts, ", ") + " ]"
}

// dotNodeRef formats a node reference with an optional port.
func dotNodeRef(id, port string) string {
	if port == "" {
		return dotID(id)
	}
	var ref strings.Builder
	ref.WriteString(dotID(id))
	for part := range strings.SplitSeq(port, ":") {
		ref.WriteString(":" + dotID(part))
	}
	return ref.String()
}

// dotValue formats an attribute value. Labels are always quoted, so that
// e.g. a stage named "0" stays a string; other values are quoted only when
// they are not plain DOT IDs or numerals.
func dotValue(key, value string) string {
	if key == "label" {
		return dotQuote(value)
	}
	return dotID(value)
}

// dotID returns s unchanged if it is a plain DOT ID or numeral, and quoted
// otherwise.
func dotID(s string) string {
	if dotIDRegex.MatchString(s) || dotNumeralRegex.MatchString(s) {
		return s
	}
	return dotQuote(s)
}

// dotQuote returns s as a quoted DOT string, escaping backslashes and double
// quotes so that they are shown literally.
func dotQuote(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return `"` + s + `"`
}
