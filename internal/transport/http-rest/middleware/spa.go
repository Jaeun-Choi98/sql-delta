package middleware

import (
	"errors"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"

	"github.com/gin-gonic/gin"
)

/**
 * Gin을 사용한 spa 구현, gin은 미들웨어를 통해 url을 검증하고 서비스를 제공.
 * 이 앱은 클라이언트 라우팅이 없으므로 없는 파일은 404 로 응답한다.
 */
func SpaHandlerRoot(staticPath string) gin.HandlerFunc {
	return func(c *gin.Context) {
		url := c.Request.URL.Path
		ext := filepath.Ext(url)

		// 1. 민감한 확장자 차단
		blockedExt := map[string]bool{
			".git": true,
			".ini": true,
			".txt": true,
			".sql": true,
		}
		if blockedExt[ext] {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}

		// 2. 경로 정리 및 탐색 방지
		cleanPath := filepath.Clean(url)
		absPath := filepath.Join(staticPath, cleanPath)
		if _, err := os.Stat(absPath); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				c.AbortWithStatus(http.StatusNotFound)
				return
			}
			http.Error(c.Writer, err.Error(), http.StatusInternalServerError)
			c.Abort()
			return
		}

		http.FileServer(http.Dir(staticPath)).ServeHTTP(c.Writer, c.Request)
	}
}
