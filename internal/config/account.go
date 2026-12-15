package config

// 웹 로그인 계정. 설정 파일이 아니라 바이너리에 고정된다.
// 바꾸려면 이 값을 수정해 다시 빌드하거나, 빌드할 때 지정한다.
//
//	go build -ldflags "-X sqldelta/internal/config.AdminID=<id> -X sqldelta/internal/config.AdminPassword=<pw>" ./cmd/server
var (
	AdminID       = "admin"
	AdminPassword = "admin1234"
)
