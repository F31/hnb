ARG GOLANG_IMAGE=golang:1.24
FROM ${GOLANG_IMAGE} AS build
ARG GOPROXY=https://goproxy.cn,direct
# 本模块无 replace，但仓库构建上下文统一为仓库根（与其它 cmd/* 一致），
# 这样 .dockerignore 的 allowlist 规则只需维护一处。
# 用 scratch 而非 alpine：二进制静态编译，连 apiserver 用的集群 CA 由
# client-go 从 ServiceAccount 挂载处读取，不依赖系统 CA 包。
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
WORKDIR /src/cmd/projection-controller
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/projection-controller .

FROM scratch
COPY --from=build /out/projection-controller /projection-controller
EXPOSE 8080
ENTRYPOINT ["/projection-controller"]
