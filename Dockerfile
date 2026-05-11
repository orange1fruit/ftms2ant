# syntax=docker/dockerfile:1

ARG GO_VERSION=1.26.2

FROM golang:${GO_VERSION}-bookworm AS build

WORKDIR /src

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG VERSION=dev
ARG COMMIT=unknown
ARG BUILD_DATE=unknown

RUN CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
      -ldflags "-s -w -X 'github.com/orange1fruit/ftms2ant/internal/buildinfo.version=${VERSION}' -X 'github.com/orange1fruit/ftms2ant/internal/buildinfo.commit=${COMMIT}' -X 'github.com/orange1fruit/ftms2ant/internal/buildinfo.date=${BUILD_DATE}'" \
      -o /out/ftms2ant ./cmd/ftms2ant \
    && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath \
      -o /out/ftms2ant-device-plugin ./cmd/ftms2ant-device-plugin
RUN mkdir -p /out/rootfs/etc/ftms2ant /out/rootfs/var/lib/ftms2ant/reports /out/rootfs/tmp \
    && chmod 1777 /out/rootfs/tmp

FROM scratch

COPY --from=build /out/rootfs/ /
COPY --from=build /out/ftms2ant /usr/local/bin/ftms2ant
COPY --from=build /out/ftms2ant-device-plugin /usr/local/bin/ftms2ant-device-plugin

ENTRYPOINT ["/usr/local/bin/ftms2ant"]
