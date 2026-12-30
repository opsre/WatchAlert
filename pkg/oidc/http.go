package oidc

import (
	"crypto/tls"
	"net/http"
)

// OIDC 使用独立的 Transport，默认通过系统 CA 校验证书，避免继承全局 HTTP 客户端的跳过校验行为。
var oidcTransport = func() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: false}
	return transport
}()
