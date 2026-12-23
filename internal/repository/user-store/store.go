// Package userstore 는 일반 사용자 계정을 저장한다. 관리자 계정은 config 에 있다.
// 핸들러와 서비스는 저장 방식(file, db)을 모르고 UserStore 만 쓴다.
package userstore

import (
	"errors"
	"fmt"
	"path/filepath"

	"sqldelta/internal/config"
)

var (
	ErrNotFound  = errors.New("not found")
	ErrDuplicate = errors.New("duplicate")
)

// 필수 필드 이름(name, idHash, pwdHash)은 AUTH.md 를 따른다. idHash 가 식별 키다.
type User struct {
	Name    string `json:"name"`
	IDHash  string `json:"idHash"`
	PwdHash string `json:"pwdHash"`
}

type UserStore interface {
	List() ([]User, error) // 이름, idHash 순
	FindByIDHash(idHash string) (User, error)
	Add(user User) error
	Delete(idHash string) error
	UpdatePassword(idHash, pwdHash string) error
}

// 저장 방식에 따른 분기는 여기 한 곳에만 둔다.
func NewUserStore(cfg *config.Configuration) (UserStore, error) {
	switch cfg.StorageMode {
	case config.StorageFile:
		return newUserFileStore(filepath.Join(cfg.DataDir, "user.json"))
	case config.StorageDB:
		return nil, errors.New("[STORAGE] MODE=db 는 아직 지원하지 않습니다. file 로 바꾸십시오")
	default:
		return nil, fmt.Errorf("알 수 없는 STORAGE.MODE: %q", cfg.StorageMode)
	}
}
