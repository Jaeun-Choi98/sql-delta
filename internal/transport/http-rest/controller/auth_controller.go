package controller

import (
	"errors"
	"net/http"

	authservice "sqldelta/internal/service/auth-service"
	"sqldelta/internal/transport/http-rest/http-utils/httperr"
	"sqldelta/internal/transport/http-rest/middleware"
	"sqldelta/internal/transport/http-rest/request"
	"sqldelta/internal/transport/http-rest/response"

	"github.com/Jaeun-Choi98/modules/logger"
	"github.com/gin-gonic/gin"
)

const invalidLoginMessage = "ID 또는 비밀번호가 올바르지 않습니다."

// 사용자 요청 본문의 최대 크기
const maxAuthBodyBytes = 64 << 10

func (c *Controller) HandleLogin(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxAuthBodyBytes)
	var req request.LoginRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("요청 형식이 올바르지 않습니다")))
		return
	}

	token, sess, err := c.AuthService.Login(req.ID, req.Password, ctx.ClientIP())
	switch {
	case errors.Is(err, authservice.ErrTooManyLogin):
		ctx.Error(httperr.TOO_MANY.Add(err, response.TOO_MANY_LOGIN.Add("로그인에 여러 번 실패했습니다. 1분 후 다시 시도하십시오")))
		return
	case errors.Is(err, authservice.ErrInvalidLogin):
		logger.Warnf("[REST] login failed: remote=%s", ctx.ClientIP())
		ctx.Error(httperr.UNAUTHORIZED.Add(err, response.INVALID_LOGIN.Add(invalidLoginMessage)))
		return
	case err != nil:
		ctx.Error(httperr.INNER_ERROR.Add(err, response.FAIL.Add("로그인 처리 중 오류가 발생했습니다")))
		return
	}

	c.setSessionCookie(ctx, token, int(c.AuthService.TTL().Seconds()))
	logger.Infof("[REST] login: name=%q, admin=%v, remote=%s", sess.Name, sess.Admin, ctx.ClientIP())
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(response.MeResponse{Name: sess.Name, Admin: sess.Admin}))
}

func (c *Controller) HandleLogout(ctx *gin.Context) {
	if cookie, err := ctx.Request.Cookie(c.Config.SessionName); err == nil {
		c.AuthService.Logout(cookie.Value)
	}
	c.setSessionCookie(ctx, "", -1)
	ctx.JSON(http.StatusOK, response.SUCCESS)
}

func (c *Controller) HandleMe(ctx *gin.Context) {
	sess := middleware.GetSession(ctx)
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(response.MeResponse{Name: sess.Name, Admin: sess.Admin}))
}

func (c *Controller) setSessionCookie(ctx *gin.Context, value string, maxAge int) {
	http.SetCookie(ctx.Writer, &http.Cookie{
		Name:     c.Config.SessionName,
		Value:    value,
		MaxAge:   maxAge,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
		Secure:   ctx.Request.TLS != nil,
	})
}

func (c *Controller) HandleListUsers(ctx *gin.Context) {
	users, err := c.AuthService.ListUsers()
	if err != nil {
		ctx.Error(httperr.INNER_ERROR.Add(err, response.FAIL.Add("사용자 목록을 읽지 못했습니다")))
		return
	}
	ctx.JSON(http.StatusOK, response.SUCCESS.Add(response.NewUserListResponse(users)))
}

func (c *Controller) HandleAddUser(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxAuthBodyBytes)
	var req request.AddUserRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("요청 형식이 올바르지 않습니다")))
		return
	}
	if err := c.AuthService.AddUser(middleware.GetSession(ctx), req.Name, req.ID, req.Password); err != nil {
		userError(ctx, err, "사용자를 추가하지 못했습니다")
		return
	}
	ctx.JSON(http.StatusOK, response.SUCCESS)
}

func (c *Controller) HandleDeleteUser(ctx *gin.Context) {
	if err := c.AuthService.DeleteUser(middleware.GetSession(ctx), ctx.Param("idHash")); err != nil {
		userError(ctx, err, "사용자를 삭제하지 못했습니다")
		return
	}
	ctx.JSON(http.StatusOK, response.SUCCESS)
}

func (c *Controller) HandleResetPassword(ctx *gin.Context) {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxAuthBodyBytes)
	var req request.PasswordRequest
	if err := ctx.ShouldBindJSON(&req); err != nil {
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add("요청 형식이 올바르지 않습니다")))
		return
	}
	if err := c.AuthService.ResetPassword(middleware.GetSession(ctx), ctx.Param("idHash"), req.Password); err != nil {
		userError(ctx, err, "비밀번호를 재설정하지 못했습니다")
		return
	}
	ctx.JSON(http.StatusOK, response.SUCCESS)
}

func userError(ctx *gin.Context, err error, fallback string) {
	var input *authservice.InputError
	switch {
	case errors.As(err, &input):
		ctx.Error(httperr.BADREQUEST.Add(err, response.INVAILD_DATA.Add(input.Message)))
	case errors.Is(err, authservice.ErrDuplicate):
		ctx.Error(httperr.CONFLICT.Add(err, response.USER_DUPLICATE.Add("이미 사용 중인 아이디입니다")))
	case errors.Is(err, authservice.ErrForbidden):
		ctx.Error(httperr.FORBIDDEN.Add(err, response.NO_PERMISSION.Add("관리자 계정은 바꿀 수 없습니다")))
	case errors.Is(err, authservice.ErrUserNotFound):
		ctx.Error(httperr.NOT_FOUND.Add(err, response.USER_NOT_FOUND.Add("사용자를 찾을 수 없습니다")))
	default:
		ctx.Error(httperr.INNER_ERROR.Add(err, response.FAIL.Add(fallback)))
	}
}
