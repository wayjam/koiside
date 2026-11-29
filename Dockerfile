# syntax=docker/dockerfile:1
ARG GO_VERSION=1.27.4
FROM --platform=$BUILDPLATFORM golang:${GO_VERSION} AS build

WORKDIR /src
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/koiside-server ./cmd/koiside-server
COPY internal/server ./internal/server
COPY pkg ./pkg

ARG TARGETOS
ARG TARGETARCH
RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH \
    go build -trimpath -buildvcs=false -o /out/koiside-server ./cmd/koiside-server

FROM gcr.io/distroless/static-debian13:nonroot
COPY --from=build /out/koiside-server /usr/local/bin/koiside-server
COPY LICENSE THIRD_PARTY_NOTICES.md /usr/share/doc/koiside-server/

ENV KOISIDE_SERVER_ADDR=0.0.0.0:8080
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/koiside-server"]
