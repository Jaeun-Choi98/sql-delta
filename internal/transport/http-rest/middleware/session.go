package middleware

import (
	"errors"

	authservice "sqldelta/internal/service/auth-service"
	"sqldelta/internal/transport/http-rest/http-utils/httperr"
	"sqldelta/internal/transport/http-rest/response"

	"github.com/gin-gonic/gin"
)

const sessionKey = "session" // gin 컨텍스트 키

// 쿠키(이름은 [AUTH] SESSION_COOKIE)의 세션 토큰을 확인한다. 통과하면 컨텍스트에 세션과 "name" 을 넣는다.
func SessionMiddleware(auth *authservice.AuthService, cookieName string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		cookie, err := ctx.Request.Cookie(cookieName)
		if err != nil {
			unauthorized(ctx, errors.New("[REST] session cookie not found"))
			return
		}
		sess, ok := auth.Authenticate(cookie.Value)
		if !ok {
			unauthorized(ctx, errors.New("[REST] invalid session"))
			return
		}
		ctx.Set(sessionKey, sess)
		ctx.Set("name", sess.Name)
		ctx.Next()
	}
}

// SessionMiddleware 뒤에 둔다.
func AdminMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		if !GetSession(ctx).Admin {
			ctx.Error(httperr.FORBIDDEN.Add(errors.New("[REST] admin only"), response.NO_PERMISSION.Add("권한이 없습니다")))
			ctx.Abort()
			return
		}
		ctx.Next()
	}
}

func GetSession(ctx *gin.Context) authservice.Session {
	sess, _ := ctx.Get(sessionKey)
	s, _ := sess.(authservice.Session)
	return s
}

func unauthorized(ctx *gin.Context, err error) {
	ctx.Error(httperr.UNAUTHORIZED.Add(err, response.INVALID_TOKEN.Add("로그인이 필요합니다")))
	ctx.Abort()
}
