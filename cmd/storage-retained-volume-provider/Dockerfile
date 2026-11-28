ARG GOLANG_IMAGE=golang:1.24
FROM ${GOLANG_IMAGE} AS build
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY} \
    HTTP_PROXY= \
    HTTPS_PROXY= \
    ALL_PROXY= \
    http_proxy= \
    https_proxy= \
    all_proxy= \
    NO_PROXY="*" \
    no_proxy="*" \
    GOWORK=off
WORKDIR /src
COPY . .
WORKDIR /src/cmd/storage-retained-volume-provider
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/storage-retained-volume-provider .

FROM scratch
COPY --from=build /out/storage-retained-volume-provider /storage-retained-volume-provider
USER 65532:65532
EXPOSE 18083
ENTRYPOINT ["/storage-retained-volume-provider"]
