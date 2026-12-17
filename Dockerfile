FROM golang:1.24.11-alpine AS build

ARG VERSION

ENV GOPROXY=https://goproxy.cn,direct

WORKDIR /root

COPY . /root

RUN CGO_ENABLED=0 go build --ldflags="-X main.Version=${VERSION}" -o w8t ./cmd/main.go \
    && chmod +x w8t

FROM alpine:3.25

COPY --from=build /root/w8t /app/w8t

RUN sed -i 's|https://cdn.alpinelinux.org|https://mirrors.aliyun.com/alpine|g' /etc/apk/repositories \
    && apk add --no-cache ca-certificates tzdata

WORKDIR /app

ENTRYPOINT ["/app/w8t"]
