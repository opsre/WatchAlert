package api

import (
	"errors"
	"net/http"
	"watchAlert/internal/services"
	"watchAlert/internal/types"
	"watchAlert/pkg/oidc"

	"github.com/gin-gonic/gin"
	"github.com/zeromicro/go-zero/core/logc"
)

type systemController struct{}

var SystemController = new(systemController)

func (systemController systemController) GetOidcInfo(ctx *gin.Context) {
	Service(ctx, func() (interface{}, interface{}) { return services.OidcService.GetOidcInfo() })
}

func (systemController systemController) Authorize(ctx *gin.Context) {
	_, err := services.OidcService.Authorize(ctx)
	if err != nil {
		redirectOIDCFailure(ctx, err)
	}
}

func (systemController systemController) CallBack(ctx *gin.Context) {
	r := new(types.RequestOidcCodeQuery)
	var err error
	if ctx.Request.Method == http.MethodPost {
		err = ctx.ShouldBind(r)
	} else {
		err = ctx.ShouldBindQuery(r)
	}
	if err != nil {
		redirectOIDCFailure(ctx, err)
		return
	}

	_, serviceErr := services.OidcService.CallBack(ctx, r)
	if serviceErr != nil {
		redirectOIDCFailure(ctx, serviceErr)
	}
}

func (systemController systemController) CookieConvertToken(ctx *gin.Context) {
	Service(ctx, func() (interface{}, interface{}) {
		return services.OidcService.CookieConvertToken(ctx)
	})
}

func (systemController systemController) Logout(ctx *gin.Context) {
	Service(ctx, func() (interface{}, interface{}) {
		return services.OidcService.Logout(ctx)
	})
}

func redirectOIDCFailure(ctx *gin.Context, value interface{}) {
	err, ok := value.(error)
	if !ok {
		err = errors.New("OIDC 登录失败")
	}
	logc.Errorf(ctx.Request.Context(), "OIDC 登录失败: %v", err)

	errorCode := "oidc_failed"
	switch {
	case errors.Is(err, oidc.ErrInvalidState):
		errorCode = "session_expired"
	case errors.Is(err, oidc.ErrAccessDenied):
		errorCode = "access_denied"
	}
	ctx.Redirect(http.StatusSeeOther, "/login?oidc_error="+errorCode)
}
