package services

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"watchAlert/internal/models"
	"watchAlert/pkg/oidc"

	"github.com/gin-gonic/gin"
	"github.com/go-redis/redis"
)

const (
	oidcStateTTL          = 10 * time.Minute
	oidcSessionCookieName = "w8t_oidc_session"
	oidcCookiePath        = "/api/oidc"
	oidcDefaultScope      = "openid profile email"
)

type oidcAuthorizationContext struct {
	CodeVerifier string `json:"codeVerifier"`
	RedirectURI  string `json:"redirectURI"`
	SessionID    string `json:"sessionID"`
}

func (os oidcService) Authorize(ctx *gin.Context) (interface{}, interface{}) {
	setting, err := os.ctx.DB.Setting().Get()
	if err != nil {
		return nil, err
	}
	if setting.AuthType == nil || *setting.AuthType != models.SettingOidcAuth {
		return nil, fmt.Errorf("OIDC 认证未启用")
	}
	if setting.OidcConfig.ClientID == "" || setting.OidcConfig.RedirectURI == "" {
		return nil, fmt.Errorf("OIDC 客户端 ID 和回调地址不能为空")
	}

	cfg, err := oidc.GetOpenIDConfiguration(setting.OidcConfig.UpperURI)
	if err != nil {
		return nil, err
	}
	authorizationURL, err := url.Parse(cfg.AuthorizationEndpoint)
	if err != nil || authorizationURL.Host == "" ||
		(authorizationURL.Scheme != "https" && authorizationURL.Scheme != "http") {
		return nil, fmt.Errorf("OIDC 授权端点无效")
	}

	state, err := randomOIDCValue()
	if err != nil {
		return nil, err
	}
	verifier, err := randomOIDCValue()
	if err != nil {
		return nil, err
	}
	sessionID, err := randomOIDCValue()
	if err != nil {
		return nil, err
	}

	challenge := sha256.Sum256([]byte(verifier))
	authorizationContext := oidcAuthorizationContext{
		CodeVerifier: verifier,
		RedirectURI:  setting.OidcConfig.RedirectURI,
		SessionID:    sessionID,
	}
	data, err := json.Marshal(authorizationContext)
	if err != nil {
		return nil, fmt.Errorf("保存 OIDC 授权上下文失败: %v", err)
	}
	key := oidcStateKey(state)
	if err := os.ctx.Redis.Redis().Set(key, data, oidcStateTTL).Err(); err != nil {
		return nil, fmt.Errorf("保存 OIDC 授权状态失败: %v", err)
	}

	query := authorizationURL.Query()
	query.Set("client_id", setting.OidcConfig.ClientID)
	query.Set("redirect_uri", setting.OidcConfig.RedirectURI)
	query.Set("response_type", "code")
	scope := strings.TrimSpace(setting.OidcConfig.Scope)
	if scope == "" {
		scope = oidcDefaultScope
	}
	query.Set("scope", scope)
	query.Set("state", state)
	query.Set("code_challenge", base64.RawURLEncoding.EncodeToString(challenge[:]))
	query.Set("code_challenge_method", "S256")
	authorizationURL.RawQuery = query.Encode()

	setOIDCSessionCookie(ctx, setting.OidcConfig.Domain, sessionID, int(oidcStateTTL.Seconds()))
	ctx.Redirect(http.StatusFound, authorizationURL.String())
	return nil, nil
}

func (os oidcService) consumeOIDCAuthorization(ctx *gin.Context, state, domain string) (oidcAuthorizationContext, error) {
	var authorizationContext oidcAuthorizationContext
	defer clearOIDCSessionCookie(ctx, domain)

	sessionID, err := ctx.Cookie(oidcSessionCookieName)
	if err != nil || state == "" || sessionID == "" {
		return authorizationContext, oidc.ErrInvalidState
	}

	const consumeScript = `local value = redis.call("get", KEYS[1]); if not value then return nil end; redis.call("del", KEYS[1]); return value`
	result, err := os.ctx.Redis.Redis().Eval(consumeScript, []string{oidcStateKey(state)}).Result()
	if err == redis.Nil {
		return authorizationContext, oidc.ErrInvalidState
	}
	if err != nil {
		return authorizationContext, fmt.Errorf("读取 OIDC 授权状态失败: %v", err)
	}
	serialized, ok := result.(string)
	if !ok || serialized == "" {
		return authorizationContext, oidc.ErrInvalidState
	}
	if err := json.Unmarshal([]byte(serialized), &authorizationContext); err != nil {
		return authorizationContext, fmt.Errorf("解析 OIDC 授权状态失败: %v", err)
	}
	if authorizationContext.CodeVerifier == "" || authorizationContext.RedirectURI == "" ||
		subtle.ConstantTimeCompare([]byte(authorizationContext.SessionID), []byte(sessionID)) != 1 {
		return authorizationContext, oidc.ErrInvalidState
	}

	return authorizationContext, nil
}

func randomOIDCValue() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", fmt.Errorf("生成 OIDC 随机参数失败: %v", err)
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

func oidcStateKey(state string) string {
	return "w8t:oidc:state:" + state
}

func setOIDCSessionCookie(ctx *gin.Context, domain, value string, maxAge int) {
	secure := oidcRequestSecure(ctx)
	sameSite := http.SameSiteLaxMode
	if secure {
		// form_post 是跨站 POST 回调，HTTPS 下需要 None 才能携带本次登录的会话 Cookie。
		sameSite = http.SameSiteNoneMode
	}
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     oidcSessionCookieName,
		Value:    value,
		Path:     oidcCookiePath,
		Domain:   domain,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   secure,
		SameSite: sameSite,
	})
}

func clearOIDCSessionCookie(ctx *gin.Context, domain string) {
	cookie := &http.Cookie{
		Name:     oidcSessionCookieName,
		Path:     oidcCookiePath,
		Domain:   domain,
		MaxAge:   -1,
		Expires:  time.Unix(1, 0),
		HttpOnly: true,
		Secure:   oidcRequestSecure(ctx),
		SameSite: http.SameSiteLaxMode,
	}
	if cookie.Secure {
		cookie.SameSite = http.SameSiteNoneMode
	}
	http.SetCookie(ctx.Writer, cookie)
}

func setOIDCAuthCookies(ctx *gin.Context, domain, accessToken, refreshToken string) {
	setOIDCAuthCookie(ctx, domain, "token", accessToken, 60*60*24)
	setOIDCAuthCookie(ctx, domain, "rftoken", refreshToken, 60*60*24)
}

func setOIDCAuthCookie(ctx *gin.Context, domain, name, value string, maxAge int) {
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     name,
		Value:    value,
		Path:     "/",
		Domain:   domain,
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   oidcRequestSecure(ctx),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearOIDCAuthCookies(ctx *gin.Context, domain string) {
	for _, name := range []string{"token", "rftoken"} {
		http.SetCookie(ctx.Writer, &http.Cookie{
			Name:     name,
			Path:     "/",
			Domain:   domain,
			MaxAge:   -1,
			Expires:  time.Unix(1, 0),
			HttpOnly: true,
			Secure:   oidcRequestSecure(ctx),
			SameSite: http.SameSiteLaxMode,
		})
	}
	clearOIDCSessionCookie(ctx, domain)
}

func oidcRequestSecure(ctx *gin.Context) bool {
	if ctx.Request.TLS != nil {
		return true
	}
	forwardedProto := strings.TrimSpace(strings.Split(ctx.GetHeader("X-Forwarded-Proto"), ",")[0])
	return strings.EqualFold(forwardedProto, "https")
}
