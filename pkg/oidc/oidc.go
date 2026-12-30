package oidc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"watchAlert/internal/types"
	"watchAlert/pkg/tools"
)

var (
	ErrInvalidState = errors.New("OIDC 登录状态无效或已过期")
	ErrAccessDenied = errors.New("身份提供方拒绝授权")
)

const (
	wellKnownOidcConfiguration = "/.well-known/openid-configuration"
	maxResponseBodyBytes       = 1 << 20
	maxErrorBodyBytes          = 512

	TokenAuthBasic = "client_secret_basic"
	TokenAuthPost  = "client_secret_post"
	TokenAuthNone  = "none"
)

type TokenRequest struct {
	Code         string
	CodeVerifier string
	RedirectURI  string
	ClientID     string
	ClientSecret string
	AuthMethod   string
}

func GetOpenIDConfiguration(upper string) (*types.RespOpenIDConfiguration, error) {
	resp, err := tools.GetWithTransport(nil, resolveDiscoveryURL(upper), 10, oidcTransport)
	if err != nil {
		return nil, err
	}
	body, err := readResponseBody(resp)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, responseError("failed to get OIDC configuration", resp.StatusCode, body)
	}

	var d types.RespOpenIDConfiguration
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, fmt.Errorf("解析 OIDC Discovery 响应失败: %v", err)
	}
	if d.AuthorizationEndpoint == "" || d.TokenEndpoint == "" {
		return nil, fmt.Errorf("OIDC Discovery 缺少授权或 Token 端点")
	}
	return &d, nil
}

// resolveDiscoveryURL 将 Issuer 基础地址解析为 OIDC Discovery 标准路径。
// 同时兼容已把完整 discovery URL 存入 UpperURI 的历史配置。
func resolveDiscoveryURL(issuer string) string {
	if strings.HasSuffix(issuer, wellKnownOidcConfiguration) {
		return issuer
	}
	return strings.TrimSuffix(issuer, "/") + wellKnownOidcConfiguration
}

func ResolveTokenAuthMethod(preference string, supported []string, clientSecret string) (string, error) {
	preference = strings.TrimSpace(preference)
	if preference == "auto" {
		preference = ""
	}
	if preference != "" {
		switch preference {
		case TokenAuthBasic, TokenAuthPost:
			if clientSecret == "" {
				return "", fmt.Errorf("OIDC 客户端认证方式 %s 需要 client_secret", preference)
			}
			return preference, nil
		case TokenAuthNone:
			return TokenAuthNone, nil
		default:
			return "", fmt.Errorf("不支持的 OIDC 客户端认证方式: %s", preference)
		}
	}

	if clientSecret == "" {
		return TokenAuthNone, nil
	}
	if len(supported) == 0 {
		return TokenAuthBasic, nil
	}
	for _, method := range []string{TokenAuthBasic, TokenAuthPost} {
		for _, candidate := range supported {
			if method == candidate {
				return method, nil
			}
		}
	}
	return "", fmt.Errorf("OIDC 身份提供方不支持 client_secret_basic 或 client_secret_post")
}

func GetOauthToken(cfg *types.RespOpenIDConfiguration, request TokenRequest) (*types.OauthToken, error) {
	authMethod, err := ResolveTokenAuthMethod(request.AuthMethod, cfg.TokenEndpointAuthMethodsSupported, request.ClientSecret)
	if err != nil {
		return nil, err
	}

	header := map[string]string{"Content-Type": "application/x-www-form-urlencoded"}
	form := url.Values{}
	form.Set("grant_type", "authorization_code")
	form.Set("code", request.Code)
	form.Set("redirect_uri", request.RedirectURI)
	if request.CodeVerifier != "" {
		form.Set("code_verifier", request.CodeVerifier)
	}

	switch authMethod {
	case TokenAuthBasic:
		for key, value := range tools.CreateBasicAuthHeader(request.ClientID, request.ClientSecret) {
			header[key] = value
		}
	case TokenAuthPost:
		form.Set("client_id", request.ClientID)
		form.Set("client_secret", request.ClientSecret)
	case TokenAuthNone:
		form.Set("client_id", request.ClientID)
	}

	resp, err := tools.PostWithTransport(header, cfg.TokenEndpoint, bytes.NewReader([]byte(form.Encode())), 10, oidcTransport)
	if err != nil {
		return nil, err
	}
	body, err := readResponseBody(resp)
	if err != nil {
		return nil, err
	}

	var d types.OauthToken
	parseErr := json.Unmarshal(body, &d)
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, responseError("failed to get oauth token", resp.StatusCode, body)
	}
	if parseErr != nil {
		return nil, fmt.Errorf("解析 OIDC Token 响应失败: %v", parseErr)
	}
	if d.AccessToken == "" {
		if d.Error != "" || d.ErrorDescription != "" {
			return nil, responseError("failed to get oauth token", resp.StatusCode, body)
		}
		return nil, fmt.Errorf("failed to get oauth token: status=%d, error=empty_access_token", resp.StatusCode)
	}
	return &d, nil
}

func GetCurrentUser(userInfoUrl, token string) (*types.RespOidcUserInfo, error) {
	if userInfoUrl == "" {
		return nil, fmt.Errorf("OIDC Discovery 缺少 userinfo_endpoint")
	}
	header := map[string]string{"Authorization": "Bearer " + token}
	resp, err := tools.GetWithTransport(header, userInfoUrl, 10, oidcTransport)
	if err != nil {
		return nil, err
	}
	body, err := readResponseBody(resp)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return nil, responseError("failed to get OIDC userinfo", resp.StatusCode, body)
	}

	var d types.RespOidcUserInfo
	if err := json.Unmarshal(body, &d); err != nil {
		return nil, fmt.Errorf("解析 OIDC userinfo 响应失败: %v", err)
	}
	return &d, nil
}

func readResponseBody(resp *http.Response) ([]byte, error) {
	defer func() {
		_ = resp.Body.Close()
	}()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes+1))
	if err != nil {
		return nil, fmt.Errorf("读取 OIDC 响应失败: %v", err)
	}
	if len(body) > maxResponseBodyBytes {
		return nil, fmt.Errorf("OIDC 响应体超过 %d 字节", maxResponseBodyBytes)
	}
	return body, nil
}

func responseError(action string, status int, body []byte) error {
	var oauthError struct {
		Error            string `json:"error"`
		ErrorDescription string `json:"error_description"`
	}
	_ = json.Unmarshal(body, &oauthError)
	if oauthError.Error != "" || oauthError.ErrorDescription != "" {
		errorCode := truncateResponseText(oauthError.Error, 128)
		description := truncateResponseText(oauthError.ErrorDescription, maxErrorBodyBytes)
		return fmt.Errorf("%s: status=%d, error=%s, error_description=%s", action, status, errorCode, description)
	}
	if len(body) > maxErrorBodyBytes {
		body = body[:maxErrorBodyBytes]
	}
	return fmt.Errorf("%s: status=%d, body=%s", action, status, strings.TrimSpace(string(body)))
}

func truncateResponseText(value string, limit int) string {
	if len(value) > limit {
		return value[:limit]
	}
	return value
}
