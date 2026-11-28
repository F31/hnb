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
WORKDIR /src/cmd/hnb-core-provider
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/hnb-core-provider .

FROM scratch
COPY --from=build /out/hnb-core-provider /hnb-core-provider
USER 65532:65532
EXPOSE 8080 18083
ENTRYPOINT ["/hnb-core-provider"]
