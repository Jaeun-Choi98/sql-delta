package config

import (
	"crypto/hmac"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"
)

// 관리자 계정은 auth.json 을 바이너리에 포함한다 (평문 없이 해시만).
// auth.json 은 커밋하지 않으며 cmd/authgen 으로 만든다. 형식은 auth.example.json 을 본다.
// auth.json 이 없어도 CLI 는 빌드되도록 패턴으로 포함하고, 웹 서버 시작 시 LoadAuth 가 검사한다.
//
//go:embed auth*.json
var authFiles embed.FS

const (
	AuthFile        = "auth.json"
	PasswordCost    = 12
	MinPasswordLen  = 8  // 글자 수
	MaxPasswordSize = 72 // 바이트 (bcrypt 가 처리하는 최대 길이)
	minIDHashKey    = 32 // 바이트
)

type Account struct {
	Name    string `json:"name"`
	IDHash  string `json:"idHash"`
	PwdHash string `json:"pwdHash"`
}

type Auth struct {
	IDHashKey string  `json:"idHashKey"`
	Admin     Account `json:"admin"`

	key []byte
}

// 바이너리에 포함된 auth.json 을 읽고 검증한다.
func LoadAuth() (*Auth, error) {
	data, err := authFiles.ReadFile(AuthFile)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("관리자 계정(internal/config/auth.json)이 없습니다. go run ./cmd/authgen 으로 만든 뒤 다시 빌드하십시오")
	}
	if err != nil {
		return nil, err
	}
	return ParseAuth(data)
}

func ParseAuth(data []byte) (*Auth, error) {
	var a Auth
	if err := json.Unmarshal(data, &a); err != nil {
		return nil, fmt.Errorf("auth.json 을 해석할 수 없습니다: %w", err)
	}
	if err := a.validate(); err != nil {
		return nil, fmt.Errorf("auth.json: %w (go run ./cmd/authgen 으로 다시 만들고 빌드하십시오)", err)
	}
	return &a, nil
}

func (a *Auth) validate() error {
	key, err := hex.DecodeString(a.IDHashKey)
	if err != nil || len(key) < minIDHashKey {
		return fmt.Errorf("idHashKey 는 %d바이트 이상의 hex 값이어야 합니다", minIDHashKey)
	}
	a.key = key
	if strings.TrimSpace(a.Admin.Name) == "" {
		return errors.New("admin.name 이 비어 있습니다")
	}
	if !IsIDHash(a.Admin.IDHash) {
		return errors.New("admin.idHash 가 올바르지 않습니다")
	}
	if cost, err := bcrypt.Cost([]byte(a.Admin.PwdHash)); err != nil || cost < PasswordCost {
		return errors.New("admin.pwdHash 가 올바른 bcrypt 해시가 아닙니다")
	}
	return nil
}

// NewAuth 는 주어진 키로 관리자 정보가 빈 Auth 를 만든다 (cmd/authgen 용).
func NewAuth(idHashKey string) (*Auth, error) {
	key, err := hex.DecodeString(idHashKey)
	if err != nil || len(key) < minIDHashKey {
		return nil, fmt.Errorf("idHashKey 는 %d바이트 이상의 hex 값이어야 합니다", minIDHashKey)
	}
	return &Auth{IDHashKey: idHashKey, key: key}, nil
}

// 로그인, 사용자 추가, 관리자 해시 생성이 모두 이 정규화를 쓴다.
func NormalizeID(id string) string {
	return strings.ToLower(strings.TrimSpace(id))
}

// HMAC-SHA256(idHashKey, 정규화한 ID), hex 소문자
func (a *Auth) IDHash(id string) string {
	m := hmac.New(sha256.New, a.key)
	m.Write([]byte(NormalizeID(id)))
	return hex.EncodeToString(m.Sum(nil))
}

func (a *Auth) IsAdmin(idHash string) bool {
	return hmac.Equal([]byte(idHash), []byte(a.Admin.IDHash))
}

func IsIDHash(s string) bool {
	if len(s) != sha256.Size*2 || strings.ToLower(s) != s {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil
}

// 비밀번호는 정규화하지 않는다. 8자 이상, 72바이트 이하.
func ValidatePassword(pw string) error {
	if utf8.RuneCountInString(pw) < MinPasswordLen {
		return fmt.Errorf("비밀번호는 %d자 이상이어야 합니다", MinPasswordLen)
	}
	if len(pw) > MaxPasswordSize {
		return fmt.Errorf("비밀번호는 %d바이트 이하여야 합니다 (한글은 한 글자가 3바이트)", MaxPasswordSize)
	}
	return nil
}

func HashPassword(pw string) (string, error) {
	if err := ValidatePassword(pw); err != nil {
		return "", err
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), PasswordCost)
	return string(h), err
}

func CheckPassword(pwdHash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(pwdHash), []byte(pw)) == nil
}
