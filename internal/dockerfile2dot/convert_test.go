package dockerfile2dot

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestScratchModeFromString(t *testing.T) {
	tests := []struct {
		input string
		want  ScratchMode
	}{
		{"collapsed", ScratchCollapsed},
		{"separated", ScratchSeparated},
		{"hidden", ScratchHidden},
		{"", ScratchCollapsed},
		{"invalid", ScratchCollapsed},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			if got := ScratchModeFromString(tt.input); got != tt.want {
				t.Errorf("ScratchModeFromString(%q) = %v, want %v", tt.input, got, tt.want)
			}
		})
	}
}

func Test_findStageIndex(t *testing.T) {
	stages := []Stage{
		{Name: "base"},
		{Name: ""},
		{Name: "final"},
	}
	tests := []struct {
		nameOrID  string
		wantIndex int
		wantFound bool
	}{
		{"base", 0, true},
		{"final", 2, true},
		{"0", 0, true},
		{"2", 2, true},
		{"1", 1, true},
		{"3", 3, false},   // out of range
		{"-1", -1, false}, // negative
		{"unknown", -1, false},
	}
	for _, tt := range tests {
		t.Run(tt.nameOrID, func(t *testing.T) {
			gotIndex, gotFound := findStageIndex(stages, tt.nameOrID)
			if gotFound != tt.wantFound || gotIndex != tt.wantIndex {
				t.Errorf("findStageIndex(%q) = (%d, %v), want (%d, %v)",
					tt.nameOrID, gotIndex, gotFound, tt.wantIndex, tt.wantFound)
			}
		})
	}
}

func Test_dockerfileToSimplifiedDockerfile(t *testing.T) {
	type args struct {
		content        []byte
		maxLabelLength int
		scratchMode    ScratchMode
		separateImages []string
	}
	tests := []struct {
		name string
		args args
		want SimplifiedDockerfile
	}{
		{
			name: "Most minimal Dockerfile",
			args: args{
				content:        []byte("FROM scratch"),
				maxLabelLength: 20,
				scratchMode:    ScratchCollapsed,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "scratch", Name: "scratch"},
				},
				Stages: []Stage{
					{
						Layers: []Layer{
							{
								Label:    "FROM scratch",
								WaitFors: []WaitFor{{ID: "scratch", Type: waitForType(waitForFrom)}},
							},
						},
					},
				},
			},
		},
		{
			name: "All waitFor types",
			args: args{
				content: []byte(`
# syntax=docker/dockerfile:1
FROM ubuntu as base
FROM scratch
COPY --from=base . .
RUN --mount=type=cache,from=buildcache,source=/go/pkg/mod/cache/,target=/go/pkg/mod/cache/ go build
`),
				maxLabelLength: 20,
				scratchMode:    ScratchCollapsed,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "ubuntu", Name: "ubuntu"},
					{ID: "scratch", Name: "scratch"},
					{ID: "buildcache", Name: "buildcache"},
				},
				Stages: []Stage{
					{
						Name: "base",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu as base",
								WaitFors: []WaitFor{{ID: "ubuntu", Type: waitForType(waitForFrom)}},
							},
						},
					},
					{
						Layers: []Layer{
							{
								Label:    "FROM scratch",
								WaitFors: []WaitFor{{ID: "scratch", Type: waitForType(waitForFrom)}},
							},
							{
								Label:    "COPY --from=base . .",
								WaitFors: []WaitFor{{ID: "base", Type: waitForType(waitForCopy)}},
							},
							{
								Label:    "RUN --mount=type=...",
								WaitFors: []WaitFor{{ID: "buildcache", Type: waitForType(waitForMount)}},
							},
						},
					},
				},
			},
		},
		{
			name: "Wait for multiple mounts",
			args: args{
				content: []byte(`
# syntax=docker/dockerfile:1
FROM ubuntu as base
RUN \
  --mount=type=cache,from=buildcache,source=/go/pkg/mod/cache/,target=/go/pkg/mod/cache/ \
  --mount=from=artifacts,source=/artifacts/embeddata,target=/artifacts/embeddata go build
`),
				maxLabelLength: 20,
				scratchMode:    ScratchCollapsed,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "ubuntu", Name: "ubuntu"},
					{ID: "buildcache", Name: "buildcache"},
					{ID: "artifacts", Name: "artifacts"},
				},
				Stages: []Stage{
					{
						Name: "base",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu as base",
								WaitFors: []WaitFor{{ID: "ubuntu", Type: waitForType(waitForFrom)}},
							},
							{
								Label: "RUN --mount=type=...",
								WaitFors: []WaitFor{
									{ID: "buildcache", Type: waitForType(waitForMount)},
									{ID: "artifacts", Type: waitForType(waitForMount)},
								},
							},
						},
					},
				},
			},
		},
		{
			name: "bind mount",
			args: args{
				content: []byte(`
# syntax=docker/dockerfile:1
FROM scratch
RUN --mount=from=build,source=/build/,target=/build/ go build
`),
				maxLabelLength: 20,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "scratch", Name: "scratch"},
					{ID: "build", Name: "build"},
				},
				Stages: []Stage{
					{
						Layers: []Layer{
							{
								Label:    "FROM scratch",
								WaitFors: []WaitFor{{ID: "scratch", Type: waitForType(waitForFrom)}},
							},
							{
								Label:    "RUN --mount=from=...",
								WaitFors: []WaitFor{{ID: "build", Type: waitForType(waitForMount)}},
							},
						},
					},
				},
			},
		},
		{
			name: "ARGs before FROM",
			args: args{
				content: []byte(`
# syntax=docker/dockerfile:1
ARG UBUNTU_VERSION=22.04
ARG PHP_VERSION=8.0
ARG ALPINE_VERSION=3.15

FROM ubuntu:$UBUNTU_VERSION as base
USER app

FROM php:${PHP_VERSION}-fpm-alpine${ALPINE_VERSION} as php

FROM scratch
COPY --from=base . .
RUN --mount=type=cache,source=/go/pkg/mod/cache/,target=/go/pkg/mod/cache/,from=buildcache go build
`),
				maxLabelLength: 20,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "ubuntu:22.04", Name: "ubuntu:22.04"},
					{ID: "php:8.0-fpm-alpine3.15", Name: "php:8.0-fpm-alpine3.15"},
					{ID: "scratch", Name: "scratch"},
					{ID: "buildcache", Name: "buildcache"},
				},
				Stages: []Stage{
					{
						Name: "base",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu:22.04...",
								WaitFors: []WaitFor{{ID: "ubuntu:22.04", Type: waitForType(waitForFrom)}},
							},
							{
								Label: "USER app",
							},
						},
					},
					{
						Name: "php",
						Layers: []Layer{
							{
								Label: "FROM php:8.0-fpm-...",
								WaitFors: []WaitFor{{
									ID:   "php:8.0-fpm-alpine3.15",
									Type: waitForType(waitForFrom),
								}},
							},
						},
					},
					{
						Layers: []Layer{
							{
								Label:    "FROM scratch",
								WaitFors: []WaitFor{{ID: "scratch", Type: waitForType(waitForFrom)}},
							},
							{
								Label:    "COPY --from=base . .",
								WaitFors: []WaitFor{{ID: "base", Type: waitForType(waitForCopy)}},
							},
							{
								Label:    "RUN --mount=type=...",
								WaitFors: []WaitFor{{ID: "buildcache", Type: waitForType(waitForMount)}},
							},
						},
					},
				},
				BeforeFirstStage: []Layer{
					{Label: "ARG UBUNTU_VERSIO..."},
					{Label: "ARG PHP_VERSION=8.0"},
					{Label: "ARG ALPINE_VERSIO..."},
				},
			},
		},
		{
			name: "External image used in multiple stages",
			args: args{
				content: []byte(`
# syntax=docker/dockerfile:1.4

FROM scratch AS download-node-setup
ADD https://deb.nodesource.com/setup_16.x ./

FROM scratch AS download-get-pip
ADD https://bootstrap.pypa.io/get-pip.py ./

FROM alpine AS final
COPY --from=download-node-setup setup_16.x ./
COPY --from=download-get-pip get-pip.py ./
`),
				maxLabelLength: 20,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "scratch", Name: "scratch"},
					{ID: "alpine", Name: "alpine"},
				},
				Stages: []Stage{
					{
						Name: "download-node-setup",
						Layers: []Layer{
							{
								Label: "FROM scratch AS d...",
								WaitFors: []WaitFor{{
									ID:   "scratch",
									Type: waitForType(waitForFrom),
								}},
							},
							{Label: "ADD https://deb.n..."},
						},
					},
					{
						Name: "download-get-pip",
						Layers: []Layer{
							{
								Label: "FROM scratch AS d...",
								WaitFors: []WaitFor{{
									ID:   "scratch",
									Type: waitForType(waitForFrom),
								}},
							},
							{Label: "ADD https://boots..."},
						},
					},
					{
						Name: "final",
						Layers: []Layer{
							{
								Label: "FROM alpine AS final",
								WaitFors: []WaitFor{{
									ID:   "alpine",
									Type: waitForType(waitForFrom),
								}},
							},
							{
								Label: "COPY --from=downl...",
								WaitFors: []WaitFor{{
									ID:   "download-node-setup",
									Type: waitForType(waitForCopy),
								}},
							},
							{
								Label: "COPY --from=downl...",
								WaitFors: []WaitFor{{
									ID:   "download-get-pip",
									Type: waitForType(waitForCopy),
								}},
							},
						},
					},
				},
			},
		},
		{
			name: "Nested ARG variable substitution",
			args: args{
				content: []byte(`
ARG WORLD=world
ARG IMAGE1=hello-${WORLD}-1
ARG IMAGE2=hello-${WORLD}-2

FROM ${IMAGE1}:latest AS stage1
RUN echo "Stage 1"

FROM ${IMAGE2}:latest AS stage2
RUN echo "Stage 2"
`),
				maxLabelLength: 20,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "hello-world-1:latest", Name: "hello-world-1:latest"},
					{ID: "hello-world-2:latest", Name: "hello-world-2:latest"},
				},
				Stages: []Stage{
					{
						Name: "stage1",
						Layers: []Layer{
							{
								Label: "FROM hello-world-...",
								WaitFors: []WaitFor{{
									ID:   "hello-world-1:latest",
									Type: waitForType(waitForFrom),
								}},
							},
							{Label: "RUN echo 'Stage 1'"},
						},
					},
					{
						Name: "stage2",
						Layers: []Layer{
							{
								Label: "FROM hello-world-...",
								WaitFors: []WaitFor{{
									ID:   "hello-world-2:latest",
									Type: waitForType(waitForFrom),
								}},
							},
							{Label: "RUN echo 'Stage 2'"},
						},
					},
				},
				BeforeFirstStage: []Layer{
					{Label: "ARG WORLD=world"},
					{Label: "ARG IMAGE1=hello-..."},
					{Label: "ARG IMAGE2=hello-..."},
				},
			},
		},
		{
			// This test verifies that an ARG referenced before its definition resolves to an empty string.
			// This aligns with the Docker specification's behavior for ARG variable substitution,
			// where only previously defined ARGs are considered for replacement.
			name: "ARG referencing later ARG (should not resolve)",
			args: args{
				content: []byte(`
ARG IMAGE1=$IMAGE2
ARG IMAGE2=scratch
FROM $IMAGE1
FROM $IMAGE2
`),
				maxLabelLength: 20,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "", Name: ""},
					{ID: "scratch", Name: "scratch"},
				},
				Stages: []Stage{
					{
						Layers: []Layer{{
							Label:    "FROM",
							WaitFors: []WaitFor{{ID: "", Type: waitForType(waitForFrom)}},
						}},
					},
					{
						Layers: []Layer{{
							Label:    "FROM scratch",
							WaitFors: []WaitFor{{ID: "scratch", Type: waitForType(waitForFrom)}},
						}},
					},
				},
				BeforeFirstStage: []Layer{
					{Label: "ARG IMAGE1=$IMAGE2"},
					{Label: "ARG IMAGE2=scratch"},
				},
			},
		},
		{
			name: "Scratch mode separated - multiple scratch images",
			args: args{
				content: []byte(`
FROM scratch AS app1
COPY app1.txt /app1.txt

FROM scratch AS app2
COPY app2.txt /app2.txt
`),
				maxLabelLength: 20,
				scratchMode:    ScratchSeparated,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "scratch-0", Name: "scratch"},
					{ID: "scratch-1", Name: "scratch"},
				},
				Stages: []Stage{
					{
						Name: "app1",
						Layers: []Layer{
							{
								Label:    "FROM scratch AS app1",
								WaitFors: []WaitFor{{ID: "scratch-0", Type: waitForType(waitForFrom)}},
							},
							{Label: "COPY app1.txt /ap..."},
						},
					},
					{
						Name: "app2",
						Layers: []Layer{
							{
								Label:    "FROM scratch AS app2",
								WaitFors: []WaitFor{{ID: "scratch-1", Type: waitForType(waitForFrom)}},
							},
							{Label: "COPY app2.txt /ap..."},
						},
					},
				},
			},
		},
		{
			name: "Scratch mode separated - single scratch image",
			args: args{
				content: []byte(`FROM scratch AS app
COPY app.txt /app.txt`),
				maxLabelLength: 20,
				scratchMode:    ScratchSeparated,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "scratch-0", Name: "scratch"},
				},
				Stages: []Stage{
					{
						Name: "app",
						Layers: []Layer{
							{
								Label:    "FROM scratch AS app",
								WaitFors: []WaitFor{{ID: "scratch-0", Type: waitForType(waitForFrom)}},
							},
							{Label: "COPY app.txt /app..."},
						},
					},
				},
			},
		},
		{
			name: "Scratch mode separated - no scratch images",
			args: args{
				content: []byte(`FROM ubuntu AS base
COPY app.txt /app.txt

FROM alpine AS final
COPY --from=base /app.txt /final.txt`),
				maxLabelLength: 20,
				scratchMode:    ScratchSeparated,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "ubuntu", Name: "ubuntu"},
					{ID: "alpine", Name: "alpine"},
				},
				Stages: []Stage{
					{
						Name: "base",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS base",
								WaitFors: []WaitFor{{ID: "ubuntu", Type: waitForType(waitForFrom)}},
							},
							{Label: "COPY app.txt /app..."},
						},
					},
					{
						Name: "final",
						Layers: []Layer{
							{
								Label:    "FROM alpine AS final",
								WaitFors: []WaitFor{{ID: "alpine", Type: waitForType(waitForFrom)}},
							},
							{
								Label:    "COPY --from=base ...",
								WaitFors: []WaitFor{{ID: "base", Type: waitForType(waitForCopy)}},
							},
						},
					},
				},
			},
		},
		{
			name: "Scratch mode collapsed - multiple scratch images",
			args: args{
				content: []byte(`FROM scratch AS app1
COPY app1.txt /app1.txt

FROM scratch AS app2
COPY app2.txt /app2.txt`),
				maxLabelLength: 20,
				scratchMode:    ScratchCollapsed,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "scratch", Name: "scratch"},
				},
				Stages: []Stage{
					{
						Name: "app1",
						Layers: []Layer{
							{
								Label:    "FROM scratch AS app1",
								WaitFors: []WaitFor{{ID: "scratch", Type: waitForType(waitForFrom)}},
							},
							{Label: "COPY app1.txt /ap..."},
						},
					},
					{
						Name: "app2",
						Layers: []Layer{
							{
								Label:    "FROM scratch AS app2",
								WaitFors: []WaitFor{{ID: "scratch", Type: waitForType(waitForFrom)}},
							},
							{Label: "COPY app2.txt /ap..."},
						},
					},
				},
			},
		},
		{
			name: "Scratch mode hidden - multiple scratch images",
			args: args{
				content: []byte(`FROM scratch AS app1
COPY app1.txt /app1.txt

FROM scratch AS app2
COPY app2.txt /app2.txt`),
				maxLabelLength: 20,
				scratchMode:    ScratchHidden,
			},
			want: SimplifiedDockerfile{
				ExternalImages: nil,
				Stages: []Stage{
					{
						Name: "app1",
						Layers: []Layer{
							{
								Label:    "FROM scratch AS app1",
								WaitFors: nil,
							},
							{Label: "COPY app1.txt /ap..."},
						},
					},
					{
						Name: "app2",
						Layers: []Layer{
							{
								Label:    "FROM scratch AS app2",
								WaitFors: nil,
							},
							{Label: "COPY app2.txt /ap..."},
						},
					},
				},
			},
		},
		{
			name: "Separate flag - single image used in multiple stages",
			args: args{
				content: []byte(`FROM ubuntu AS base
RUN echo base

FROM ubuntu AS other
RUN echo other

FROM alpine AS final
COPY --from=base . .`),
				maxLabelLength: 20,
				scratchMode:    ScratchCollapsed,
				separateImages: []string{"ubuntu"},
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "ubuntu-0", Name: "ubuntu"},
					{ID: "ubuntu-1", Name: "ubuntu"},
					{ID: "alpine", Name: "alpine"},
				},
				Stages: []Stage{
					{
						Name: "base",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS base",
								WaitFors: []WaitFor{{ID: "ubuntu-0", Type: waitForType(waitForFrom)}},
							},
							{Label: "RUN echo base"},
						},
					},
					{
						Name: "other",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS other",
								WaitFors: []WaitFor{{ID: "ubuntu-1", Type: waitForType(waitForFrom)}},
							},
							{Label: "RUN echo other"},
						},
					},
					{
						Name: "final",
						Layers: []Layer{
							{
								Label:    "FROM alpine AS final",
								WaitFors: []WaitFor{{ID: "alpine", Type: waitForType(waitForFrom)}},
							},
							{
								Label:    "COPY --from=base . .",
								WaitFors: []WaitFor{{ID: "base", Type: waitForType(waitForCopy)}},
							},
						},
					},
				},
			},
		},
		{
			name: "Separate flag - image not in Dockerfile is a no-op",
			args: args{
				content: []byte(`FROM ubuntu AS base
RUN echo base

FROM ubuntu AS other
RUN echo other`),
				maxLabelLength: 20,
				scratchMode:    ScratchCollapsed,
				separateImages: []string{"nonexistent"},
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "ubuntu", Name: "ubuntu"},
				},
				Stages: []Stage{
					{
						Name: "base",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS base",
								WaitFors: []WaitFor{{ID: "ubuntu", Type: waitForType(waitForFrom)}},
							},
							{Label: "RUN echo base"},
						},
					},
					{
						Name: "other",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS other",
								WaitFors: []WaitFor{{ID: "ubuntu", Type: waitForType(waitForFrom)}},
							},
							{Label: "RUN echo other"},
						},
					},
				},
			},
		},
		{
			name: "Separate flag - whitespace in image names is normalized",
			args: args{
				content: []byte(`FROM ubuntu AS base
RUN echo base

FROM ubuntu AS other
RUN echo other`),
				maxLabelLength: 20,
				scratchMode:    ScratchCollapsed,
				separateImages: []string{"ubuntu", " ubuntu", "ubuntu "},
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "ubuntu-0", Name: "ubuntu"},
					{ID: "ubuntu-1", Name: "ubuntu"},
				},
				Stages: []Stage{
					{
						Name: "base",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS base",
								WaitFors: []WaitFor{{ID: "ubuntu-0", Type: waitForType(waitForFrom)}},
							},
							{Label: "RUN echo base"},
						},
					},
					{
						Name: "other",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS other",
								WaitFors: []WaitFor{{ID: "ubuntu-1", Type: waitForType(waitForFrom)}},
							},
							{Label: "RUN echo other"},
						},
					},
				},
			},
		},
		{
			name: "Numeric stage reference is not treated as an external image",
			args: args{
				content: []byte(`FROM ubuntu AS base
RUN echo base

FROM alpine
COPY --from=0 /app /app`),
				maxLabelLength: 20,
				scratchMode:    ScratchCollapsed,
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "ubuntu", Name: "ubuntu"},
					{ID: "alpine", Name: "alpine"},
				},
				Stages: []Stage{
					{
						Name: "base",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS base",
								WaitFors: []WaitFor{{ID: "ubuntu", Type: waitForType(waitForFrom)}},
							},
							{Label: "RUN echo base"},
						},
					},
					{
						Layers: []Layer{
							{
								Label:    "FROM alpine",
								WaitFors: []WaitFor{{ID: "alpine", Type: waitForType(waitForFrom)}},
							},
							{
								Label:    "COPY --from=0 /ap...",
								WaitFors: []WaitFor{{ID: "0", Type: waitForType(waitForCopy)}},
							},
						},
					},
				},
			},
		},
		{
			name: "Separate flag combined with scratch separated",
			args: args{
				content: []byte(`FROM scratch AS app1
COPY app1.txt /app1.txt

FROM ubuntu AS base
RUN echo base

FROM scratch AS app2
COPY app2.txt /app2.txt

FROM ubuntu AS other
RUN echo other`),
				maxLabelLength: 20,
				scratchMode:    ScratchSeparated,
				separateImages: []string{"ubuntu"},
			},
			want: SimplifiedDockerfile{
				ExternalImages: []ExternalImage{
					{ID: "scratch-0", Name: "scratch"},
					{ID: "ubuntu-0", Name: "ubuntu"},
					{ID: "scratch-1", Name: "scratch"},
					{ID: "ubuntu-1", Name: "ubuntu"},
				},
				Stages: []Stage{
					{
						Name: "app1",
						Layers: []Layer{
							{
								Label:    "FROM scratch AS app1",
								WaitFors: []WaitFor{{ID: "scratch-0", Type: waitForType(waitForFrom)}},
							},
							{Label: "COPY app1.txt /ap..."},
						},
					},
					{
						Name: "base",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS base",
								WaitFors: []WaitFor{{ID: "ubuntu-0", Type: waitForType(waitForFrom)}},
							},
							{Label: "RUN echo base"},
						},
					},
					{
						Name: "app2",
						Layers: []Layer{
							{
								Label:    "FROM scratch AS app2",
								WaitFors: []WaitFor{{ID: "scratch-1", Type: waitForType(waitForFrom)}},
							},
							{Label: "COPY app2.txt /ap..."},
						},
					},
					{
						Name: "other",
						Layers: []Layer{
							{
								Label:    "FROM ubuntu AS other",
								WaitFors: []WaitFor{{ID: "ubuntu-1", Type: waitForType(waitForFrom)}},
							},
							{Label: "RUN echo other"},
						},
					},
				},
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dockerfileToSimplifiedDockerfile(
				tt.args.content,
				ParseOptions{
					MaxLabelLength: tt.args.maxLabelLength,
					ScratchMode:    tt.args.scratchMode,
					SeparateImages: tt.args.separateImages,
				},
			)
			if err != nil {
				t.Errorf("dockerfileToSimplifiedDockerfile() error = %v", err)
				return
			}
			if diff := cmp.Diff(tt.want, got); diff != "" {
				t.Errorf("Output mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestARGNamesAreNotPrefixes(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "unbraced FROM",
			input: "ARG BASE=alpine\nARG BASE_IMAGE=debian\nFROM $BASE_IMAGE",
			want:  "debian",
		},
		{
			name:  "nested ARG",
			input: "ARG BASE=alpine\nARG BASE_IMAGE=debian\nARG IMAGE=$BASE_IMAGE:bookworm\nFROM $IMAGE",
			want:  "debian:bookworm",
		},
		{
			name:  "braced FROM",
			input: "ARG BASE=alpine\nARG BASE_IMAGE=debian\nFROM ${BASE_IMAGE}:bookworm",
			want:  "debian:bookworm",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := dockerfileToSimplifiedDockerfile([]byte(tt.input), ParseOptions{MaxLabelLength: 80})
			if err != nil {
				t.Fatal(err)
			}
			want := []ExternalImage{{ID: tt.want, Name: tt.want}}
			if diff := cmp.Diff(want, got.ExternalImages); diff != "" {
				t.Errorf("External images mismatch (-want +got):\n%s", diff)
			}
			wantDependency := []WaitFor{{ID: tt.want, Type: waitForFrom}}
			if diff := cmp.Diff(wantDependency, got.Stages[0].Layers[0].WaitFors); diff != "" {
				t.Errorf("FROM dependencies mismatch (-want +got):\n%s", diff)
			}
			if got.Stages[0].Layers[0].Label != "FROM "+tt.want {
				t.Errorf("FROM label = %q, want %q", got.Stages[0].Layers[0].Label, "FROM "+tt.want)
			}
		})
	}
}
