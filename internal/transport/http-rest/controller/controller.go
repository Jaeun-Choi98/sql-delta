package controller

import (
	"context"
	"crypto/subtle"
	"errors"
	"net/http"

	"sqldelta/internal/config"
	"sqldelta/internal/service"
	"sqldelta/internal/transport/http-rest/http-utils/httperr"
	"sqldelta/internal/transport/http-rest/http-utils/jwt"
	"sqldelta/internal/transport/http-rest/middleware"
	"sqldelta/internal/transport/http-rest/request"
	"sqldelta/internal/transport/http-rest/response"

	"github.com/Jaeun-Choi98/modules/logger"
	"github.com/gin-gonic/gin"
)

type Controller struct {
	Router     *gin.Engine
	ApiService service.APIServiceInterface
	Config     *config.Configuration
}

func NewController(router *gin.Engine, apiService service.APIServiceInterface, config *config.Configuration) *Controller {
	controller := &Controller{
		Router:     router,
		ApiService: apiService,
		Config:     config,
	}
	controller.RoutePath()
	return controller
}

func (c *Controller) RoutePath() {
	c.Router.Use(middleware.LogMiddleware())
	c.Router.Use(middleware.ErrorMiddleware())

	api := c.Router.Group("/api")
	api.POST("/auth/login", c.HandleLogin)
	api.POST("/auth/logout", c.HandleLogout)

	auth := api.Group("")
	auth.Use(middleware.JWTMiddleware())
	auth.GET("/auth/me", c.HandleMe)
	auth.POST("/connection/test", c.HandleConnectionTest)
	auth.POST("/compare", c.HandleCompare)
	auth.POST("/compare/:id/script", c.HandleRenderScript)
	auth.POST("/extract", c.HandleExtract)
	auth.POST("/transform", c.HandleTransform)
	auth.GET("/queries/:type", c.HandleQueries)

	// 웹 화면 (web/ 빌드 결과물)
	c.Router.Use(middleware.SpaHandlerRoot("build"))
}

func (c *Controller) HandleLogin(ctx *gin.Context) {
	var req request.LoginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("요청 형식이 올바르지 않습니다")))
		return
	}

	idOK := subtle.ConstantTimeCompare([]byte(req.ID), []byte(config.AdminID)) == 1
	pwOK := subtle.ConstantTimeCompare([]byte(req.Password), []byte(config.AdminPassword)) == 1
	if !idOK || !pwOK {
		logger.Warnf("[REST] login failed: id=%q, remote=%s", req.ID, ctx.ClientIP())
		ctx.Error(httperr.UNAUTHORIZED.Add(errors.New("[REST] invalid login"), response.INVALID_LOGIN.Add("아이디 또는 비밀번호가 올바르지 않습니다")))
		return
	}

	token, err := jwt.NewJwtHS256(req.ID)
	if err != nil {
		ctx.Error(httperr.INNER_ERROR.Add(err, response.FAIL.Add("로그인 처리 중 오류가 발생했습니다")))
		return
	}
	setJwtCookie(ctx, token, int(jwt.TTL.Seconds()))
	logger.Infof("[REST] login: id=%q, remote=%s", req.ID, ctx.ClientIP())
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(gin.H{"name": req.ID}))
}

func (c *Controller) HandleLogout(ctx *gin.Context) {
	setJwtCookie(ctx, "", -1)
	ctx.JSON(http.StatusOK, response.SUCCESS)
}

func (c *Controller) HandleMe(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(gin.H{"name": ctx.GetString("name")}))
}

func setJwtCookie(ctx *gin.Context, value string, maxAge int) {
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     middleware.JwtCookie,
		Value:    value,
		MaxAge:   maxAge,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   ctx.Request.TLS != nil,
	})
}

func (c *Controller) HandleConnectionTest(ctx *gin.Context) {
	var req request.ConnectionTestRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("요청 형식이 올바르지 않습니다")))
		return
	}
	db, err := req.Database.ToConfig("접속 정보")
	if err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add(err.Error())))
		return
	}
	if err := c.ApiService.TestConnection(ctx.Request.Context(), db); err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.DB_CONNECT_ERR.Add("접속에 실패했습니다: "+err.Error())))
		return
	}
	ctx.JSON(http.StatusOK, response.SUCCESS)
}

func (c *Controller) HandleCompare(ctx *gin.Context) {
	var req request.CompareRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("요청 형식이 올바르지 않습니다")))
		return
	}
	source, target, dropMode, ts, err := req.ToConfig()
	if err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add(err.Error())))
		return
	}

	logger.Infof("[REST] compare requested by %s: %s -> %s", ctx.GetString("name"), source.Describe(), target.Describe())
	id, out, err := c.ApiService.Compare(ctx.Request.Context(), source, target, dropMode, ts)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return // 브라우저가 요청을 취소함
		}
		ctx.Error(httperr.INNER_ERROR.Add(err, response.FAIL.Add("비교에 실패했습니다: "+err.Error())))
		return
	}
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(response.NewCompareResponse(id, out)))
}

func (c *Controller) HandleRenderScript(ctx *gin.Context) {
	var req request.ScriptRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("요청 형식이 올바르지 않습니다")))
		return
	}
	ts, err := req.ToConfig()
	if err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add(err.Error())))
		return
	}

	out, err := c.ApiService.RenderScript(ctx.Param("id"), ts)
	if err != nil {
		if errors.Is(err, service.ErrCompareNotFound) {
			ctx.Error(httperr.NOT_FOUND.Add(err, response.COMPARE_EXPIRED.Add("비교 결과가 만료되었습니다. 다시 비교하십시오")))
			return
		}
		ctx.Error(httperr.INNER_ERROR.Add(err, response.FAIL.Add("스크립트 생성에 실패했습니다: "+err.Error())))
		return
	}
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(response.NewScriptResponse(out)))
}

func (c *Controller) HandleExtract(ctx *gin.Context) {
	var req request.ExtractRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("요청 형식이 올바르지 않습니다")))
		return
	}
	db, err := req.Database.ToConfig("추출 대상")
	if err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add(err.Error())))
		return
	}

	logger.Infof("[REST] extract requested by %s: %s", ctx.GetString("name"), db.Describe())
	out, err := c.ApiService.Extract(ctx.Request.Context(), db)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return
		}
		ctx.Error(httperr.INNER_ERROR.Add(err, response.FAIL.Add("추출에 실패했습니다: "+err.Error())))
		return
	}
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(response.NewExtractResponse(out)))
}

// 변환할 스크립트의 최대 크기
const maxTransformBytes = 32 << 20

func (c *Controller) HandleTransform(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxTransformBytes)
	var req request.TransformRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("스크립트가 너무 큽니다 (최대 32MB)")))
			return
		}
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("요청 형식이 올바르지 않습니다")))
		return
	}
	opt, err := req.ToOptions()
	if err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add(err.Error())))
		return
	}

	res, err := c.ApiService.Transform(req.Script, opt)
	if err != nil {
		ctx.Error(httperr.INNER_ERROR.Add(err, response.FAIL.Add("변환에 실패했습니다: "+err.Error())))
		return
	}
	logger.Infof("[REST] transform by %s: type=%s statements=%d changed=%d", ctx.GetString("name"), opt.DBType, res.Statements, res.Changed)
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(response.NewTransformResponse(res)))
}

// 비교/추출에 쓰는 카탈로그 조회 쿼리 (쿼리 가이드 화면)
func (c *Controller) HandleQueries(ctx *gin.Context) {
	dbType := ctx.Param("type")
	if dbType != "maria" && dbType != "oracle" && dbType != "postgres" && dbType != "tibero" {
		ctx.Error(httperr.BADREQUEST.Add(nil, response.INVAILD_DATA.Add("DB 종류는 maria, oracle, postgres, tibero 중 하나여야 합니다")))
		return
	}
	qs, err := c.ApiService.Queries(dbType)
	if err != nil {
		ctx.Error(httperr.INNER_ERROR.Add(err, response.FAIL.Add("쿼리 목록을 읽지 못했습니다: "+err.Error())))
		return
	}
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(qs))
}
