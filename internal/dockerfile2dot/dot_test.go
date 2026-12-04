package dockerfile2dot

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func Test_dotGraph_String(t *testing.T) {
	tests := []struct {
		name  string
		build func(g *dotGraph)
		want  string
	}{
		{
			name:  "empty graph",
			build: func(*dotGraph) {},
			want:  "digraph G {\n\n}\n",
		},
		{
			name: "graph attributes are sorted by name",
			build: func(g *dotGraph) {
				g.attr("rankdir", "LR")
				g.attr("compound", "true")
				g.attr("nodesep", "1.00")
			},
			want: "digraph G {\n\tcompound=true;\n\tnodesep=1.00;\n\trankdir=LR;\n\n}\n",
		},
		{
			name: "edges keep insertion order and come before subgraphs and nodes",
			build: func(g *dotGraph) {
				g.addNode(nil, "b", nil)
				g.addNode(nil, "a", map[string]string{"shape": "box"})
				g.addSubgraph("cluster_x", nil)
				g.addEdge("b", "", "a", "", nil)
				g.addEdge("a", "", "b", "", map[string]string{"style": "dashed", "arrowhead": "empty"})
			},
			want: "digraph G {\n" +
				"\tb->a;\n" +
				"\ta->b[ arrowhead=empty, style=dashed ];\n" +
				"\tsubgraph cluster_x {\n\n}\n;\n" +
				"\ta [ shape=box ];\n" +
				"\tb;\n" +
				"\n}\n",
		},
		{
			name: "edges with ports",
			build: func(g *dotGraph) {
				g.addEdge("key", "i0:e", "key2", "i0:w", nil)
			},
			want: "digraph G {\n\tkey:i0:e->key2:i0:w;\n\n}\n",
		},
		{
			name: "subgraphs hold their attributes and nodes, sorted by name",
			build: func(g *dotGraph) {
				s1 := g.addSubgraph("cluster_b", map[string]string{"margin": "16", "label": "b"})
				s0 := g.addSubgraph("cluster_a", nil)
				g.addNode(s1, "n2", map[string]string{"width": "2"})
				g.addNode(s1, "n1", nil)
				g.addNode(s0, "n0", nil)
			},
			want: "digraph G {\n" +
				"\tsubgraph cluster_a {\n\tn0;\n\n}\n;\n" +
				"\tsubgraph cluster_b {\n\tlabel=\"b\";\n\tmargin=16;\n\tn1;\n\tn2 [ width=2 ];\n\n}\n;\n" +
				"\n}\n",
		},
		{
			name: "labels are always quoted, other values only when needed",
			build: func(g *dotGraph) {
				g.addNode(nil, "n", map[string]string{
					"label":    "0",
					"style":    "filled,rounded",
					"penwidth": "0.5",
					"color":    "grey20",
					"width":    "-2",
				})
			},
			want: "digraph G {\n" +
				"\tn [ color=grey20, label=\"0\", penwidth=0.5, style=\"filled,rounded\", width=-2 ];\n" +
				"\n}\n",
		},
		{
			name: "quotes and backslashes in values are escaped",
			build: func(g *dotGraph) {
				g.addNode(nil, "n", map[string]string{"label": `say "hi" \`})
				g.addNode(nil, "m", map[string]string{"tooltip": `C:\path`})
			},
			want: "digraph G {\n" +
				"\tm [ tooltip=\"C:\\\\path\" ];\n" +
				"\tn [ label=\"say \\\"hi\\\" \\\\\" ];\n" +
				"\n}\n",
		},
		{
			name: "IDs that are not plain DOT IDs are quoted",
			build: func(g *dotGraph) {
				g.addNode(nil, "my node", nil)
				g.addEdge("my node", "", "other-node", "", nil)
			},
			want: "digraph G {\n\t\"my node\"->\"other-node\";\n\t\"my node\";\n\n}\n",
		},
		{
			name: "HTML labels are written verbatim",
			build: func(g *dotGraph) {
				g.addHTMLNode(nil, "key", "<table><tr><td>x</td></tr></table>",
					map[string]string{"shape": "plaintext"})
			},
			want: "digraph G {\n\tkey [ label=<<table><tr><td>x</td></tr></table>>, shape=plaintext ];\n\n}\n",
		},
		{
			name: "attribute maps are copied when nodes are added",
			build: func(g *dotGraph) {
				attrs := map[string]string{"label": "first"}
				g.addNode(nil, "a", attrs)
				attrs["label"] = "second"
				g.addNode(nil, "b", attrs)
			},
			want: "digraph G {\n\ta [ label=\"first\" ];\n\tb [ label=\"second\" ];\n\n}\n",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := newDotGraph("G")
			tt.build(g)
			if diff := cmp.Diff(tt.want, g.String()); diff != "" {
				t.Errorf("String() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
