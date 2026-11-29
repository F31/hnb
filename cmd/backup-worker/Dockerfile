ARG GOLANG_IMAGE=golang:1.24
FROM ${GOLANG_IMAGE} AS build
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY} GOWORK=off
WORKDIR /src
COPY . .
WORKDIR /src/cmd/backup-worker
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/backup-worker .

FROM postgres:17-alpine
COPY --from=build /out/backup-worker /usr/local/bin/backup-worker
USER 65532:65532
EXPOSE 8081
ENTRYPOINT ["/usr/local/bin/backup-worker"]
