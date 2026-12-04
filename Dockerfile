### Release image
FROM alpine:3.25.0@sha256:69447917796609cfd4bc55d0e4989e311549510ca3c5ee4eb768e25dce5f78bc

LABEL org.opencontainers.image.source="https://github.com/patrickhoefler/dockerfilegraph"

# renovate: datasource=apk depName=font-dejavu versioning=apk registryUrl=https://dl-cdn.alpinelinux.org/alpine?branch=v3.25&components=main,community&arch=x86_64
ENV FONT_DEJAVU_VERSION="2.37-r6"

# renovate: datasource=apk depName=graphviz versioning=apk registryUrl=https://dl-cdn.alpinelinux.org/alpine?branch=v3.25&components=main,community&arch=x86_64
ENV GRAPHVIZ_VERSION="12.2.1-r3"

RUN apk add --update --no-cache \
  font-dejavu="${FONT_DEJAVU_VERSION}" \
  graphviz="${GRAPHVIZ_VERSION}" \
  \
  # Add a non-root user
  && adduser -D app

# Run as non-root user
USER app

# This only works after running `task build-linux`
# or when using goreleaser
COPY dockerfilegraph /

ENTRYPOINT ["/dockerfilegraph"]
