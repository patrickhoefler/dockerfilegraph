### Release image
FROM alpine:3.25.1@sha256:deacde40308b959536d03736c06b3d40e090189155a25fe244ec5c606cf9dc2e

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

# This only works after running `mise run build-docker-image`
# or when using goreleaser
COPY LICENSE THIRD_PARTY_LICENSES.txt /licenses/
COPY dockerfilegraph /

ENTRYPOINT ["/dockerfilegraph"]
