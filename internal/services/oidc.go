package services

import (
	"fmt"
	"net/http"
	"time"
	"watchAlert/config"
	"watchAlert/internal/ctx"
	"watchAlert/internal/models"
	"watchAlert/internal/types"
	"watchAlert/pkg/oidc"
	"watchAlert/pkg/tools"

	"github.com/gin-gonic/gin"
	"github.com/zeromicro/go-zero/core/logc"
)

type oidcService struct {
	ctx *ctx.Context
}

type InterOidcService interface {
	GetOidcInfo() (interface{}, interface{})
	Authorize(ctx *gin.Context) (interface{}, interface{})
	CallBack(ctx *gin.Context, req interface{}) (interface{}, interface{})
	CookieConvertToken(ctx *gin.Context) (interface{}, interface{})
	Logout(ctx *gin.Context) (interface{}, interface{})
}

func newInterOidcService(ctx *ctx.Context) InterOidcService {
	return &oidcService{ctx: ctx}
}

func (os oidcService) GetOidcInfo() (interface{}, interface{}) {
	setting, err := os.ctx.DB.Setting().Get()
	if err != nil {
		return nil, err
	}

	return &types.OidcInfo{
		AuthType:    setting.AuthType,
		ClientID:    setting.OidcConfig.ClientID,
		UpperURI:    setting.OidcConfig.UpperURI,
		RedirectURI: setting.OidcConfig.RedirectURI,
	}, nil
}

func (os oidcService) CallBack(ctx *gin.Context, req interface{}) (interface{}, interface{}) {
	setting, err := os.ctx.DB.Setting().Get()
	if err != nil {
		return nil, err
	}
	cfg, err := oidc.GetOpenIDConfiguration(setting.OidcConfig.UpperURI)
	if err != nil {
		return nil, err
	}

	r := req.(*types.RequestOidcCodeQuery)
	authorizationContext, err := os.consumeOIDCAuthorization(ctx, r.State, setting.OidcConfig.Domain)
	if err != nil {
		return nil, err
	}
	if r.Error != "" {
		return nil, oidc.ErrAccessDenied
	}
	if r.Code == "" {
		return nil, fmt.Errorf("OIDC 回调缺少 code 参数")
	}

	data, err := oidc.GetOauthToken(cfg, oidc.TokenRequest{
		Code:         r.Code,
		CodeVerifier: authorizationContext.CodeVerifier,
		RedirectURI:  authorizationContext.RedirectURI,
		ClientID:     setting.OidcConfig.ClientID,
		ClientSecret: setting.OidcConfig.ClientSecret,
		AuthMethod:   setting.OidcConfig.TokenAuthMethod,
	})
	if err != nil {
		return nil, err
	}
	result, err := oidc.GetCurrentUser(cfg.UserinfoEndpoint, data.AccessToken)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, fmt.Errorf("获取用户信息失败")
	}

	issuer := cfg.Issuer
	if issuer == "" {
		issuer = setting.OidcConfig.UpperURI
	}
	identity, err := resolveOIDCUserIdentity(issuer, result)
	if err != nil {
		return nil, err
	}
	user, exists, err := os.findOIDCUser(identity)
	if err != nil {
		return nil, err
	}
	if exists {
		logc.Infof(os.ctx.Ctx, "用户 %s 已存在", user.UserName)
	} else {
		userID := identity.UserID
		if userID == "" {
			userID = tools.RandUid()
		}
		if err := os.ctx.DB.User().Create(models.Member{
			UserId:   userID,
			UserName: identity.Username,
			Email:    identity.Email,
			Phone:    identity.Phone,
			Password: tools.GenerateHashPassword(types.OidcPassword),
			CreateBy: "OIDC",
			CreateAt: time.Now().Unix(),
		}); err != nil {
			return nil, err
		}
	}

	setOIDCAuthCookies(ctx, setting.OidcConfig.Domain, data.AccessToken, data.RefreshToken)
	ctx.Redirect(http.StatusSeeOther, "/")
	return nil, nil
}

func (os oidcService) CookieConvertToken(ctx *gin.Context) (interface{}, interface{}) {
	setting, err := os.ctx.DB.Setting().Get()
	if err != nil {
		return nil, err
	}
	accessToken, err := ctx.Cookie("token")
	if err != nil {
		return nil, err
	}
	cfg, err := oidc.GetOpenIDConfiguration(setting.OidcConfig.UpperURI)
	if err != nil {
		return nil, err
	}
	result, err := oidc.GetCurrentUser(cfg.UserinfoEndpoint, accessToken)
	if err != nil {
		return nil, err
	}
	if result == nil {
		return nil, fmt.Errorf("获取用户信息失败")
	}

	issuer := cfg.Issuer
	if issuer == "" {
		issuer = setting.OidcConfig.UpperURI
	}
	identity, err := resolveOIDCUserIdentity(issuer, result)
	if err != nil {
		return nil, err
	}
	data, exists, err := os.findOIDCUser(identity)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("OIDC 用户不存在，请重新登录")
	}
	tokenData, err := tools.GenerateToken(data.UserId, data.UserName, data.Password)
	if err != nil {
		return nil, err
	}

	r := &types.RequestUserLogin{
		Identifier: data.UserName,
		Password:   tools.GenerateHashPassword(types.OidcPassword),
	}
	duration := time.Duration(config.Application.Jwt.Expire) * time.Second
	if err := os.ctx.Redis.Redis().Set("uid-"+data.UserId, tools.JsonMarshalToString(r), duration).Err(); err != nil {
		return nil, err
	}

	return models.ResponseLoginInfo{
		Token:      tokenData,
		Identifier: data.UserName,
		UserId:     data.UserId,
	}, nil
}

func (os oidcService) Logout(ctx *gin.Context) (interface{}, interface{}) {
	setting, err := os.ctx.DB.Setting().Get()
	if err != nil {
		return nil, err
	}
	clearOIDCAuthCookies(ctx, setting.OidcConfig.Domain)
	return nil, nil
}
