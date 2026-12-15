package middleware

import (
	"errors"

	"sqldelta/internal/transport/http-rest/http-utils/httperr"
	"sqldelta/internal/transport/http-rest/http-utils/jwt"
	"sqldelta/internal/transport/http-rest/response"

	"github.com/gin-gonic/gin"
)

const JwtCookie = "jwt"

// 쿠키의 JWT 를 검증한다. 통과하면 컨텍스트에 "name" 을 넣는다.
func JWTMiddleware() gin.HandlerFunc {
	return func(ctx *gin.Context) {
		cookie, err := ctx.Request.Cookie(JwtCookie)
		if err != nil {
			unauthorized(ctx, errors.New("[REST] jwt cookie not found"))
			return
		}
		claims, err := jwt.VaildJwtHS256(cookie.Value)
		if err != nil || claims.Name == "" {
			unauthorized(ctx, errors.New("[REST] invalid jwt"))
			return
		}
		ctx.Set("name", claims.Name)
		ctx.Next()
	}
}

func unauthorized(ctx *gin.Context, err error) {
	ctx.Error(httperr.UNAUTHORIZED.Add(err, response.INVALID_TOKEN.Add("로그인이 필요합니다")))
	ctx.Abort()
}
