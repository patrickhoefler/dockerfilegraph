package cmd_test

import (
	"bytes"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/patrickhoefler/dockerfilegraph/internal/cmd"
	"github.com/spf13/afero"
)

type test struct {
	name               string
	cliArgs            []string
	dockerfileContent  string
	dotCmd             string
	wantErr            bool
	wantOut            string
	wantOutRegex       string
	wantOutFile        string
	wantOutFileContent string
}

var usage = `Usage:
  dockerfilegraph [flags]

Flags:
  -c, --concentrate             concentrate the edges (default false)
  -d, --dpi uint                dots per inch of the PNG export (default 96)
  -e, --edgestyle               style of the graph edges, one of: default, solid (default default)
  -f, --filename string         name of the Dockerfile (default "Dockerfile")
  -h, --help                    help for dockerfilegraph
      --layers                  display all layers (default false)
      --legend                  add a legend (default false)
  -m, --max-label-length uint   maximum length of the node labels, must be at least 4 (default 20)
  -n, --nodesep float           minimum space between two adjacent nodes in the same rank (default 1)
  -o, --output                  output file format, one of: canon, dot, pdf, png, raw, svg (default pdf)
  -r, --ranksep float           minimum separation between ranks (default 0.5)
      --scratch                 how to handle scratch images, one of: collapsed, hidden, separated (default collapsed)
      --separate strings        external images to display as separate nodes per usage (e.g. --separate ubuntu,alpine)
      --target strings          only show stages required to build the given target(s) (e.g. --target release,app)
  -u, --unflatten uint          stagger length of leaf edges between [1,u] (default 0)
      --version                 display the version of dockerfilegraph
`

var dockerfileContent = `
### TLS root certs and non-root user
FROM ubuntu:latest AS ubuntu

RUN \
  apt-get update \
  && apt-get install -y --no-install-recommends \
  ca-certificates \
  && rm -rf /var/lib/apt/lists/*

# ---

FROM golang:1.19 AS build-tool-dependencies
RUN --mount=type=cache,from=buildcache,source=/go/pkg/mod/cache/,target=/go/pkg/mod/cache/ go build

# ---

FROM scratch AS release

COPY --from=ubuntu /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build-tool-dependencies . .

ENTRYPOINT ["/example"]
`

func TestRootCmd(t *testing.T) {
	tests := []test{
		{
			name:    "help flag",
			cliArgs: []string{"--help"},
			wantOut: `dockerfilegraph visualizes your multi-stage Dockerfile.
It creates a visual graph representation of the build process.

` + usage,
		},
		{
			name:    "version flag",
			cliArgs: []string{"--version"},
			wantOut: `{` +
				`"GitVersion":"v0.0.0-dev",` +
				`"GitCommit":"da39a3ee5e6b4b0d3255bfef95601890afd80709",` +
				`"BuildDate":"0000-00-00T00:00:00Z"}
`,
		},
		{
			name:    "no args",
			wantOut: "Successfully created Dockerfile.pdf\n",
		},
		{
			name:              "empty Dockerfile",
			dockerfileContent: " ", // space is needed so that the default Dockerfile is not used
			wantErr:           true,
			wantOut:           "Error: file with no instructions\n" + usage + "\n",
		},
		{
			name:    "graphviz not installed",
			dotCmd:  "dot-not-found-in-path",
			wantErr: true,
			wantOut: "Error: exec: \"dot-not-found-in-path\": executable file not found in $PATH\n" + usage + "\n",
		},
		{
			name:    "--max-label-length too small",
			cliArgs: []string{"--max-label-length", "3"},
			wantErr: true,
			wantOut: "Error: --max-label-length must be at least 4\n" + usage + "\n",
		},
		{
			name:        "output flag dot",
			cliArgs:     []string{"--output", "dot"},
			wantOut:     "Successfully created Dockerfile.dot\n",
			wantOutFile: "Dockerfile.dot",
		},
		{
			name:        "output flag pdf",
			cliArgs:     []string{"-o", "pdf"},
			wantOut:     "Successfully created Dockerfile.pdf\n",
			wantOutFile: "Dockerfile.pdf",
		},
		{
			name:        "output flag png",
			cliArgs:     []string{"--output", "png"},
			wantOut:     "Successfully created Dockerfile.png\n",
			wantOutFile: "Dockerfile.png",
		},
		{
			name:        "output flag png with dpi",
			cliArgs:     []string{"--output", "png", "--dpi", "200"},
			wantOut:     "Successfully created Dockerfile.png\n",
			wantOutFile: "Dockerfile.png",
		},
		{
			name:        "output flag svg",
			cliArgs:     []string{"--output", "svg"},
			wantOut:     "Successfully created Dockerfile.svg\n",
			wantOutFile: "Dockerfile.svg",
		},
		{
			name:        "filename flag",
			cliArgs:     []string{"--filename", "subdir/../Dockerfile"},
			wantOut:     "Successfully created Dockerfile.pdf\n",
			wantOutFile: "Dockerfile.pdf",
		},
		{
			name:         "filename flag with missing Dockerfile",
			cliArgs:      []string{"--filename", "Dockerfile.missing"},
			wantErr:      true,
			wantOutRegex: "^Error: could not find a Dockerfile at .+Dockerfile.missing\n",
		},
		{
			name:        "layers flag",
			cliArgs:     []string{"--layers", "-o", "raw"},
			wantOut:     "Successfully created Dockerfile.raw\n",
			wantOutFile: "Dockerfile.raw",
			//nolint:lll
			wantOutFileContent: `digraph G {
	compound=true;
	nodesep=1.00;
	rankdir=LR;
	ranksep=0.50;
	stage_0_layer_0->stage_0_layer_1;
	external_image_0->stage_0_layer_0;
	stage_1_layer_0->stage_1_layer_1;
	external_image_1->stage_1_layer_0;
	external_image_2->stage_1_layer_1[ arrowhead=ediamond, style=dotted ];
	stage_2_layer_0->stage_2_layer_1;
	stage_2_layer_1->stage_2_layer_2;
	stage_2_layer_2->stage_2_layer_3;
	external_image_3->stage_2_layer_0;
	stage_0_layer_1->stage_2_layer_1[ arrowhead=empty, ltail=cluster_stage_0, style=dashed ];
	stage_1_layer_1->stage_2_layer_2[ arrowhead=empty, ltail=cluster_stage_1, style=dashed ];
	subgraph cluster_stage_0 {
	label="ubuntu";
	margin=16;
	stage_0_layer_0 [ fillcolor=white, label="FROM ubuntu:lates...", penwidth=0.5, shape=box, style="filled,rounded", width=2 ];
	stage_0_layer_1 [ fillcolor=white, label="RUN apt-get updat...", penwidth=0.5, shape=box, style="filled,rounded", width=2 ];

}
;
	subgraph cluster_stage_1 {
	label="build-tool-dependencies";
	margin=16;
	stage_1_layer_0 [ fillcolor=white, label="FROM golang:1.19 ...", penwidth=0.5, shape=box, style="filled,rounded", width=2 ];
	stage_1_layer_1 [ fillcolor=white, label="RUN --mount=type=...", penwidth=0.5, shape=box, style="filled,rounded", width=2 ];

}
;
	subgraph cluster_stage_2 {
	fillcolor=grey90;
	label="release";
	margin=16;
	style=filled;
	stage_2_layer_0 [ fillcolor=white, label="FROM scratch AS r...", penwidth=0.5, shape=box, style="filled,rounded", width=2 ];
	stage_2_layer_1 [ fillcolor=white, label="COPY --from=ubunt...", penwidth=0.5, shape=box, style="filled,rounded", width=2 ];
	stage_2_layer_2 [ fillcolor=white, label="COPY --from=build...", penwidth=0.5, shape=box, style="filled,rounded", width=2 ];
	stage_2_layer_3 [ fillcolor=white, label="ENTRYPOINT ['/exa...", penwidth=0.5, shape=box, style="filled,rounded", width=2 ];

}
;
	external_image_0 [ color=grey20, fontcolor=grey20, label="ubuntu:latest", shape=box, style="dashed,rounded", width=2 ];
	external_image_1 [ color=grey20, fontcolor=grey20, label="golang:1.19", shape=box, style="dashed,rounded", width=2 ];
	external_image_2 [ color=grey20, fontcolor=grey20, label="buildcache", shape=box, style="dashed,rounded", width=2 ];
	external_image_3 [ color=grey20, fontcolor=grey20, label="scratch", shape=box, style="dashed,rounded", width=2 ];

}
`,
		},
		{
			name:        "layers flag with solid edges",
			cliArgs:     []string{"--layers", "-e", "solid", "-o", "canon"},
			wantOut:     "Successfully created Dockerfile.canon\n",
			wantOutFile: "Dockerfile.canon",
			wantOutFileContent: `digraph G {
	graph [compound=true,
		nodesep=1.00,
		rankdir=LR,
		ranksep=0.50
	];
	node [label="\N"];
	subgraph cluster_stage_0 {
		graph [label=ubuntu,
			margin=16
		];
		stage_0_layer_0	[fillcolor=white,
			label="FROM ubuntu:lates...",
			penwidth=0.5,
			shape=box,
			style="filled,rounded",
			width=2];
		stage_0_layer_1	[fillcolor=white,
			label="RUN apt-get updat...",
			penwidth=0.5,
			shape=box,
			style="filled,rounded",
			width=2];
		stage_0_layer_0 -> stage_0_layer_1;
	}
	subgraph cluster_stage_1 {
		graph [label="build-tool-dependencies",
			margin=16
		];
		stage_1_layer_0	[fillcolor=white,
			label="FROM golang:1.19 ...",
			penwidth=0.5,
			shape=box,
			style="filled,rounded",
			width=2];
		stage_1_layer_1	[fillcolor=white,
			label="RUN --mount=type=...",
			penwidth=0.5,
			shape=box,
			style="filled,rounded",
			width=2];
		stage_1_layer_0 -> stage_1_layer_1;
	}
	subgraph cluster_stage_2 {
		graph [fillcolor=grey90,
			label=release,
			margin=16,
			style=filled
		];
		stage_2_layer_0	[fillcolor=white,
			label="FROM scratch AS r...",
			penwidth=0.5,
			shape=box,
			style="filled,rounded",
			width=2];
		stage_2_layer_1	[fillcolor=white,
			label="COPY --from=ubunt...",
			penwidth=0.5,
			shape=box,
			style="filled,rounded",
			width=2];
		stage_2_layer_0 -> stage_2_layer_1;
		stage_2_layer_2	[fillcolor=white,
			label="COPY --from=build...",
			penwidth=0.5,
			shape=box,
			style="filled,rounded",
			width=2];
		stage_2_layer_1 -> stage_2_layer_2;
		stage_2_layer_3	[fillcolor=white,
			label="ENTRYPOINT ['/exa...",
			penwidth=0.5,
			shape=box,
			style="filled,rounded",
			width=2];
		stage_2_layer_2 -> stage_2_layer_3;
	}
	stage_0_layer_1 -> stage_2_layer_1	[arrowhead=empty,
		ltail=cluster_stage_0];
	external_image_0	[color=grey20,
		fontcolor=grey20,
		label="ubuntu:latest",
		shape=box,
		style="dashed,rounded",
		width=2];
	external_image_0 -> stage_0_layer_0;
	stage_1_layer_1 -> stage_2_layer_2	[arrowhead=empty,
		ltail=cluster_stage_1];
	external_image_1	[color=grey20,
		fontcolor=grey20,
		label="golang:1.19",
		shape=box,
		style="dashed,rounded",
		width=2];
	external_image_1 -> stage_1_layer_0;
	external_image_2	[color=grey20,
		fontcolor=grey20,
		label=buildcache,
		shape=box,
		style="dashed,rounded",
		width=2];
	external_image_2 -> stage_1_layer_1	[arrowhead=ediamond];
	external_image_3	[color=grey20,
		fontcolor=grey20,
		label=scratch,
		shape=box,
		style="dashed,rounded",
		width=2];
	external_image_3 -> stage_2_layer_0;
}
`,
		},
		{
			name:        "legend flag with concentrated edges and unflattened",
			cliArgs:     []string{"--legend", "-c", "-u", "2", "-o", "canon"},
			wantOut:     "Successfully created Dockerfile.canon\n",
			wantOutFile: "Dockerfile.canon",
			wantOutFileContent: `digraph G {
	graph [compound=true,
		concentrate=true,
		nodesep=1.00,
		rankdir=LR,
		ranksep=0.50
	];
	node [label="\N"];
	subgraph cluster_legend {
		key	[fontname=monospace,
			fontsize=10,
			label=<<table border="0" cellpadding="2" cellspacing="0" cellborder="0">
	<tr><td align="right" port="i0">FROM&nbsp;...&nbsp;</td></tr>
	<tr><td align="right" port="i1">COPY --from=...&nbsp;</td></tr>
	<tr><td align="right" port="i2">RUN --mount=(.*)from=...&nbsp;</td></tr>
</table>>,
			shape=plaintext];
		key2	[fontname=monospace,
			fontsize=10,
			label=<<table border="0" cellpadding="2" cellspacing="0" cellborder="0">
	<tr><td port="i0">&nbsp;</td></tr>
	<tr><td port="i1">&nbsp;</td></tr>
	<tr><td port="i2">&nbsp;</td></tr>
</table>>,
			shape=plaintext];
		key:i0:e -> key2:i0:w;
		key:i1:e -> key2:i1:w	[arrowhead=empty,
			style=dashed];
		key:i2:e -> key2:i2:w	[arrowhead=ediamond,
			style=dotted];
	}
	external_image_0	[color=grey20,
		fontcolor=grey20,
		label="ubuntu:latest",
		shape=box,
		style="dashed,rounded",
		width=2];
	stage_0	[label=ubuntu,
		shape=box,
		style=rounded,
		width=2];
	external_image_0 -> stage_0	[minlen=1];
	stage_2	[fillcolor=grey90,
		label=release,
		shape=box,
		style="filled,rounded",
		width=2];
	stage_0 -> stage_2	[arrowhead=empty,
		style=dashed];
	external_image_1	[color=grey20,
		fontcolor=grey20,
		label="golang:1.19",
		shape=box,
		style="dashed,rounded",
		width=2];
	stage_1	[label="build-tool-depend...",
		shape=box,
		style=rounded,
		width=2];
	external_image_1 -> stage_1	[minlen=1];
	stage_1 -> stage_2	[arrowhead=empty,
		style=dashed];
	external_image_2	[color=grey20,
		fontcolor=grey20,
		label=buildcache,
		shape=box,
		style="dashed,rounded",
		width=2];
	external_image_2 -> stage_1	[arrowhead=ediamond,
		minlen=2,
		style=dotted];
	external_image_3	[color=grey20,
		fontcolor=grey20,
		label=scratch,
		shape=box,
		style="dashed,rounded",
		width=2];
	external_image_3 -> stage_2	[minlen=1];
}
`,
		},
		{
			name:        "legend flag with solid edges",
			cliArgs:     []string{"--legend", "-e", "solid", "-o", "canon"},
			wantOut:     "Successfully created Dockerfile.canon\n",
			wantOutFile: "Dockerfile.canon",
			wantOutFileContent: `digraph G {
	graph [compound=true,
		nodesep=1.00,
		rankdir=LR,
		ranksep=0.50
	];
	node [label="\N"];
	subgraph cluster_legend {
		key	[fontname=monospace,
			fontsize=10,
			label=<<table border="0" cellpadding="2" cellspacing="0" cellborder="0">
	<tr><td align="right" port="i0">FROM&nbsp;...&nbsp;</td></tr>
	<tr><td align="right" port="i1">COPY --from=...&nbsp;</td></tr>
	<tr><td align="right" port="i2">RUN --mount=(.*)from=...&nbsp;</td></tr>
</table>>,
			shape=plaintext];
		key2	[fontname=monospace,
			fontsize=10,
			label=<<table border="0" cellpadding="2" cellspacing="0" cellborder="0">
	<tr><td port="i0">&nbsp;</td></tr>
	<tr><td port="i1">&nbsp;</td></tr>
	<tr><td port="i2">&nbsp;</td></tr>
</table>>,
			shape=plaintext];
		key:i0:e -> key2:i0:w;
		key:i1:e -> key2:i1:w	[arrowhead=empty];
		key:i2:e -> key2:i2:w	[arrowhead=ediamond];
	}
	external_image_0	[color=grey20,
		fontcolor=grey20,
		label="ubuntu:latest",
		shape=box,
		style="dashed,rounded",
		width=2];
	stage_0	[label=ubuntu,
		shape=box,
		style=rounded,
		width=2];
	external_image_0 -> stage_0;
	stage_2	[fillcolor=grey90,
		label=release,
		shape=box,
		style="filled,rounded",
		width=2];
	stage_0 -> stage_2	[arrowhead=empty];
	external_image_1	[color=grey20,
		fontcolor=grey20,
		label="golang:1.19",
		shape=box,
		style="dashed,rounded",
		width=2];
	stage_1	[label="build-tool-depend...",
		shape=box,
		style=rounded,
		width=2];
	external_image_1 -> stage_1;
	stage_1 -> stage_2	[arrowhead=empty];
	external_image_2	[color=grey20,
		fontcolor=grey20,
		label=buildcache,
		shape=box,
		style="dashed,rounded",
		width=2];
	external_image_2 -> stage_1	[arrowhead=ediamond];
	external_image_3	[color=grey20,
		fontcolor=grey20,
		label=scratch,
		shape=box,
		style="dashed,rounded",
		width=2];
	external_image_3 -> stage_2;
}
`,
		},
		{
			name:    "scratch flag collapsed mode",
			cliArgs: []string{"--scratch", "collapsed", "-o", "raw"},
			dockerfileContent: "FROM scratch AS app1\nCOPY app1.txt /app1.txt\n\n" +
				"FROM scratch AS app2\nCOPY app2.txt /app2.txt\n",
			wantOut:     "Successfully created Dockerfile.raw\n",
			wantOutFile: "Dockerfile.raw",
			wantOutFileContent: `digraph G {
	compound=true;
	nodesep=1.00;
	rankdir=LR;
	ranksep=0.50;
	external_image_0->stage_0;
	external_image_0->stage_1;
	external_image_0 [ color=grey20, fontcolor=grey20, label="scratch", shape=box, style="dashed,rounded", width=2 ];
	stage_0 [ label="app1", shape=box, style=rounded, width=2 ];
	stage_1 [ fillcolor=grey90, label="app2", shape=box, style="filled,rounded", width=2 ];

}
`,
		},
		{
			name:    "scratch flag separated mode",
			cliArgs: []string{"--scratch", "separated", "-o", "raw"},
			dockerfileContent: "FROM scratch AS app1\nCOPY app1.txt /app1.txt\n\n" +
				"FROM scratch AS app2\nCOPY app2.txt /app2.txt\n",
			wantOut:     "Successfully created Dockerfile.raw\n",
			wantOutFile: "Dockerfile.raw",
			wantOutFileContent: `digraph G {
	compound=true;
	nodesep=1.00;
	rankdir=LR;
	ranksep=0.50;
	external_image_0->stage_0;
	external_image_1->stage_1;
	external_image_0 [ color=grey20, fontcolor=grey20, label="scratch", shape=box, style="dashed,rounded", width=2 ];
	external_image_1 [ color=grey20, fontcolor=grey20, label="scratch", shape=box, style="dashed,rounded", width=2 ];
	stage_0 [ label="app1", shape=box, style=rounded, width=2 ];
	stage_1 [ fillcolor=grey90, label="app2", shape=box, style="filled,rounded", width=2 ];

}
`,
		},
		{
			name:    "scratch flag hidden mode",
			cliArgs: []string{"--scratch", "hidden", "-o", "raw"},
			dockerfileContent: "FROM scratch AS app1\nCOPY app1.txt /app1.txt\n\n" +
				"FROM scratch AS app2\nCOPY app2.txt /app2.txt\n",
			wantOut:     "Successfully created Dockerfile.raw\n",
			wantOutFile: "Dockerfile.raw",
			wantOutFileContent: `digraph G {
	compound=true;
	nodesep=1.00;
	rankdir=LR;
	ranksep=0.50;
	stage_0 [ label="app1", shape=box, style=rounded, width=2 ];
	stage_1 [ fillcolor=grey90, label="app2", shape=box, style="filled,rounded", width=2 ];

}
`,
		},
		{
			name:         "scratch flag invalid mode",
			cliArgs:      []string{"--scratch", "invalid", "-o", "raw"},
			wantErr:      true,
			wantOutRegex: `invalid argument "invalid" for "--scratch" flag: invalid value: invalid`,
		},
		{
			name:    "separate flag single image",
			cliArgs: []string{"--separate", "ubuntu:latest", "-o", "raw"},
			dockerfileContent: "FROM ubuntu:latest AS base\nRUN echo base\n\n" +
				"FROM ubuntu:latest AS other\nRUN echo other\n\n" +
				"FROM alpine AS final\nCOPY --from=base . .\nCOPY --from=other . .\n",
			wantOut:     "Successfully created Dockerfile.raw\n",
			wantOutFile: "Dockerfile.raw",
			wantOutFileContent: `digraph G {
	compound=true;
	nodesep=1.00;
	rankdir=LR;
	ranksep=0.50;
	external_image_0->stage_0;
	external_image_1->stage_1;
	external_image_2->stage_2;
	stage_0->stage_2[ arrowhead=empty, style=dashed ];
	stage_1->stage_2[ arrowhead=empty, style=dashed ];
	external_image_0 [ color=grey20, fontcolor=grey20, label="ubuntu:latest", shape=box, style="dashed,rounded", width=2 ];
	external_image_1 [ color=grey20, fontcolor=grey20, label="ubuntu:latest", shape=box, style="dashed,rounded", width=2 ];
	external_image_2 [ color=grey20, fontcolor=grey20, label="alpine", shape=box, style="dashed,rounded", width=2 ];
	stage_0 [ label="base", shape=box, style=rounded, width=2 ];
	stage_1 [ label="other", shape=box, style=rounded, width=2 ];
	stage_2 [ fillcolor=grey90, label="final", shape=box, style="filled,rounded", width=2 ];

}
`,
		},
		{
			name:        "target flag single target",
			cliArgs:     []string{"--target", "ubuntu", "-o", "raw"},
			wantOut:     "Successfully created Dockerfile.raw\n",
			wantOutFile: "Dockerfile.raw",
			wantOutFileContent: `digraph G {
	compound=true;
	nodesep=1.00;
	rankdir=LR;
	ranksep=0.50;
	external_image_0->stage_0;
	external_image_0 [ color=grey20, fontcolor=grey20, label="ubuntu:latest", shape=box, style="dashed,rounded", width=2 ];
	stage_0 [ fillcolor=grey90, label="ubuntu", shape=box, style="filled,rounded", width=2 ];

}
`,
		},
		{
			name:        "target flag two targets",
			cliArgs:     []string{"--target", "ubuntu,build-tool-dependencies", "-o", "raw"},
			wantOut:     "Successfully created Dockerfile.raw\n",
			wantOutFile: "Dockerfile.raw",
			wantOutFileContent: `digraph G {
	compound=true;
	nodesep=1.00;
	rankdir=LR;
	ranksep=0.50;
	external_image_0->stage_0;
	external_image_1->stage_1;
	external_image_2->stage_1[ arrowhead=ediamond, style=dotted ];
	external_image_0 [ color=grey20, fontcolor=grey20, label="ubuntu:latest", shape=box, style="dashed,rounded", width=2 ];
	external_image_1 [ color=grey20, fontcolor=grey20, label="golang:1.19", shape=box, style="dashed,rounded", width=2 ];
	external_image_2 [ color=grey20, fontcolor=grey20, label="buildcache", shape=box, style="dashed,rounded", width=2 ];
	stage_0 [ label="ubuntu", shape=box, style=rounded, width=2 ];
	stage_1 [ fillcolor=grey90, label="build-tool-depend...", shape=box, style="filled,rounded", width=2 ];

}
`,
		},
		{
			name:         "target flag invalid target",
			cliArgs:      []string{"--target", "nonexistent", "-o", "raw"},
			wantErr:      true,
			wantOutRegex: `Error: target "nonexistent" not found in Dockerfile`,
		},
		{
			name:    "separate flag multiple images",
			cliArgs: []string{"--separate", "ubuntu:latest,alpine", "-o", "raw"},
			dockerfileContent: "FROM ubuntu:latest AS base\nRUN echo base\n\n" +
				"FROM alpine AS mid\nRUN echo mid\n\n" +
				"FROM ubuntu:latest AS other\nRUN echo other\n\n" +
				"FROM alpine AS final\nCOPY --from=base . .\n",
			wantOut:     "Successfully created Dockerfile.raw\n",
			wantOutFile: "Dockerfile.raw",
			wantOutFileContent: `digraph G {
	compound=true;
	nodesep=1.00;
	rankdir=LR;
	ranksep=0.50;
	external_image_0->stage_0;
	external_image_1->stage_1;
	external_image_2->stage_2;
	external_image_3->stage_3;
	stage_0->stage_3[ arrowhead=empty, style=dashed ];
	external_image_0 [ color=grey20, fontcolor=grey20, label="ubuntu:latest", shape=box, style="dashed,rounded", width=2 ];
	external_image_1 [ color=grey20, fontcolor=grey20, label="alpine", shape=box, style="dashed,rounded", width=2 ];
	external_image_2 [ color=grey20, fontcolor=grey20, label="ubuntu:latest", shape=box, style="dashed,rounded", width=2 ];
	external_image_3 [ color=grey20, fontcolor=grey20, label="alpine", shape=box, style="dashed,rounded", width=2 ];
	stage_0 [ label="base", shape=box, style=rounded, width=2 ];
	stage_1 [ label="mid", shape=box, style=rounded, width=2 ];
	stage_2 [ label="other", shape=box, style=rounded, width=2 ];
	stage_3 [ fillcolor=grey90, label="final", shape=box, style="filled,rounded", width=2 ];

}
`,
		},
	}

	for _, tt := range tests {
		// Create a fake filesystem for the input Dockerfile
		inputFS := afero.NewMemMapFs()
		if tt.dockerfileContent == "" {
			tt.dockerfileContent = dockerfileContent
		}
		_ = afero.WriteFile(inputFS, "Dockerfile", []byte(tt.dockerfileContent), 0644)

		t.Run(tt.name, func(t *testing.T) {
			buf := new(bytes.Buffer)

			if tt.dotCmd == "" {
				tt.dotCmd = "dot"
			}
			command := cmd.NewRootCmd(buf, inputFS, tt.dotCmd)
			command.SetArgs(tt.cliArgs)

			// Redirect Cobra output
			command.SetOut(buf)
			command.SetErr(buf)

			err := command.Execute()
			if (err != nil) != tt.wantErr {
				t.Errorf("%s: Execute() error = %v, wantErr %v", tt.name, err, tt.wantErr)
			}

			checkWantOut(t, tt, buf)

			if tt.wantOutFile != "" {
				_, err := os.Stat(tt.wantOutFile)
				if err != nil {
					t.Errorf("%s: %v", tt.name, err)
				}
			}

			if tt.wantOutFileContent != "" {
				outFileContent, err := os.ReadFile(tt.wantOutFile)
				if err != nil {
					t.Errorf("%s: %v", tt.name, err)
				}
				want, got := tt.wantOutFileContent, string(outFileContent)
				if strings.HasSuffix(tt.wantOutFile, ".canon") {
					// Graphviz versions differ in where they place edges
					// within a graph or cluster, so compare canon output
					// independently of edge order within each block.
					want, got = normalizeCanonEdgeOrder(want), normalizeCanonEdgeOrder(got)
				}
				if diff := cmp.Diff(want, got); diff != "" {
					t.Errorf("Output mismatch (-want +got):\n%s", diff)
				}
			}
		})

		// Cleanup output files written to real filesystem
		if tt.wantOutFile != "" {
			os.Remove(tt.wantOutFile)
		}
	}
}

func checkWantOut(t *testing.T, tt test, buf *bytes.Buffer) {
	if tt.wantOut == "" && tt.wantOutRegex == "" {
		t.Fatalf("Either wantOut or wantOutRegex must be set")
	}
	if tt.wantOut != "" && tt.wantOutRegex != "" {
		t.Fatalf("wantOut and wantOutRegex cannot be set at the same time")
	}

	if tt.wantOut != "" {
		if diff := cmp.Diff(tt.wantOut, buf.String()); diff != "" {
			t.Errorf("Output mismatch (-want +got):\n%s", diff)
		}
	} else if tt.wantOutRegex != "" {
		matched, err := regexp.Match(tt.wantOutRegex, buf.Bytes())
		if err != nil {
			t.Errorf("Error compiling regex: %v", err)
		}
		if !matched {
			t.Errorf(
				"Output mismatch (-want +got):\n%s",
				cmp.Diff(tt.wantOutRegex, buf.String()),
			)
		}
	}
}

// normalizeCanonEdgeOrder rewrites Graphviz canon output so that, within each
// graph or subgraph block, all edge statements are sorted and placed after the
// other statements. Everything else, including node order and the block an
// edge belongs to, is preserved.
func normalizeCanonEdgeOrder(canon string) string {
	type block struct {
		items []string
		edges []string
	}

	var stack []*block
	root := &block{}
	current := root
	var stmt []string

	for line := range strings.SplitSeq(canon, "\n") {
		trimmed := strings.TrimSpace(line)

		if len(stmt) == 0 && trimmed == "" {
			current.items = append(current.items, line)
			continue
		}

		stmt = append(stmt, line)
		if !strings.HasSuffix(trimmed, ";") &&
			!strings.HasSuffix(trimmed, "{") &&
			trimmed != "}" {
			continue
		}

		text := strings.Join(stmt, "\n")
		stmt = nil

		switch {
		case strings.HasSuffix(trimmed, "{"):
			stack = append(stack, current)
			current = &block{items: []string{text}}
		case trimmed == "}" && len(stack) > 0:
			slices.Sort(current.edges)
			rendered := strings.Join(
				append(append(current.items, current.edges...), text), "\n",
			)
			current = stack[len(stack)-1]
			stack = stack[:len(stack)-1]
			current.items = append(current.items, rendered)
		case strings.Contains(strings.SplitN(text, "\n", 2)[0], " -> "):
			current.edges = append(current.edges, text)
		default:
			current.items = append(current.items, text)
		}
	}

	slices.Sort(root.edges)
	return strings.Join(append(append(root.items, root.edges...), stmt...), "\n")
}

func Test_normalizeCanonEdgeOrder(t *testing.T) {
	tests := []struct {
		name string
		a    string
		b    string
		same bool
	}{
		{
			name: "edges interleaved with nodes match edges at the end of their block",
			a: `digraph G {
	graph [compound=true,
		rankdir=LR
	];
	subgraph cluster_stage_0 {
		graph [label=ubuntu];
		a	[label=a];
		b	[label=b];
		a -> b;
		c	[label=c];
		b -> c;
	}
	x	[label=x,
		shape=box];
	x -> a	[arrowhead=empty,
		ltail=cluster_stage_0];
	y	[label=y];
	y -> b;
}
`,
			b: `digraph G {
	graph [compound=true,
		rankdir=LR
	];
	subgraph cluster_stage_0 {
		graph [label=ubuntu];
		a	[label=a];
		b	[label=b];
		c	[label=c];
		a -> b;
		b -> c;
	}
	x	[label=x,
		shape=box];
	y	[label=y];
	y -> b;
	x -> a	[arrowhead=empty,
		ltail=cluster_stage_0];
}
`,
			same: true,
		},
		{
			name: "edges moved to a different block do not match",
			a: `digraph G {
	subgraph cluster_stage_0 {
		a	[label=a];
		b	[label=b];
		a -> b;
	}
}
`,
			b: `digraph G {
	subgraph cluster_stage_0 {
		a	[label=a];
		b	[label=b];
	}
	a -> b;
}
`,
			same: false,
		},
		{
			name: "edge attributes still have to match",
			a: `digraph G {
	a -> b	[arrowhead=empty];
}
`,
			b: `digraph G {
	a -> b	[arrowhead=ediamond];
}
`,
			same: false,
		},
		{
			name: "node order still has to match",
			a: `digraph G {
	a	[label=a];
	b	[label=b];
}
`,
			b: `digraph G {
	b	[label=b];
	a	[label=a];
}
`,
			same: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			diff := cmp.Diff(normalizeCanonEdgeOrder(tt.a), normalizeCanonEdgeOrder(tt.b))
			if tt.same && diff != "" {
				t.Errorf("expected equal after normalization (-a +b):\n%s", diff)
			}
			if !tt.same && diff == "" {
				t.Errorf("expected a difference after normalization, got none")
			}
		})
	}
}

func TestRootCmdARGNames(t *testing.T) {
	// The graph must contain the full ARG's image, not a shorter ARG with
	// the suffix of the longer variable accidentally attached to it.
	t.Chdir(t.TempDir())
	var buf bytes.Buffer
	inputFS := afero.NewMemMapFs()
	dockerfile := []byte("ARG BASE=alpine\nARG BASE_IMAGE=debian\nARG IMAGE=$BASE_IMAGE:bookworm\nFROM $IMAGE AS final\n")
	if err := afero.WriteFile(inputFS, "Dockerfile", dockerfile, 0644); err != nil {
		t.Fatal(err)
	}
	command := cmd.NewRootCmd(&buf, inputFS, "dot")
	command.SetArgs([]string{"--output", "raw", "--max-label-length", "80"})
	if err := command.Execute(); err != nil {
		t.Fatal(err)
	}
	output, err := os.ReadFile("Dockerfile.raw")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(output), "label=\"debian:bookworm\"") ||
		!strings.Contains(string(output), "external_image_0->stage_0") {
		t.Fatalf("Expected resolved external image and dependency in DOT, got:\n%s", output)
	}
}
