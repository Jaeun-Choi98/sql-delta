// Package authservice 는 로그인, 세션, 사용자 관리를 맡는다 (AUTH.md).
// 세션은 메모리에만 두므로 서버를 다시 시작하면 다시 로그인해야 한다.
package authservice

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"sqldelta/internal/config"
	userstore "sqldelta/internal/repository/user-store"

	"github.com/Jaeun-Choi98/modules/logger"
)

var (
	ErrInvalidLogin = errors.New("invalid login")
	ErrTooManyLogin = errors.New("too many login failures")
	ErrForbidden    = errors.New("forbidden")
	ErrDuplicate    = errors.New("duplicate id")
	ErrUserNotFound = errors.New("user not found")
)

// 사용자에게 그대로 보여줄 입력 오류
type InputError struct{ Message string }

func (e *InputError) Error() string { return e.Message }

func invalid(format string, a ...any) error { return &InputError{Message: fmt.Sprintf(format, a...)} }

const (
	maxFailures  = 5
	lockDuration = time.Minute
	maxNameLen   = 100 // 글자 수
	maxIDLen     = 100 // 글자 수
)

type Session struct {
	IDHash  string
	Name    string
	Admin   bool
	Expires time.Time
}

type failure struct {
	count       int
	last        time.Time
	lockedUntil time.Time
}

type AuthService struct {
	auth  *config.Auth
	store userstore.UserStore
	ttl   time.Duration
	dummy string // 없는 계정도 bcrypt 비교를 해서 응답 시간 차이를 줄인다

	mu       sync.Mutex
	sessions map[string]Session // token → 세션
	failures map[string]*failure
	now      func() time.Time
}

func NewAuthService(auth *config.Auth, store userstore.UserStore, ttl time.Duration) (*AuthService, error) {
	dummy, err := config.HashPassword(randomToken())
	if err != nil {
		return nil, err
	}
	return &AuthService{
		auth:     auth,
		store:    store,
		ttl:      ttl,
		dummy:    dummy,
		sessions: map[string]Session{},
		failures: map[string]*failure{},
		now:      time.Now,
	}, nil
}

func (s *AuthService) TTL() time.Duration { return s.ttl }

// 성공하면 새 세션 토큰을 돌려준다. 실패 원인은 구분하지 않고 ErrInvalidLogin 이다.
func (s *AuthService) Login(id, password, ip string) (string, Session, error) {
	if s.locked(ip) {
		return "", Session{}, ErrTooManyLogin
	}

	idHash := s.auth.IDHash(id)
	sess, pwdHash, found := Session{IDHash: idHash}, s.dummy, false
	if s.auth.IsAdmin(idHash) {
		sess.Name, sess.Admin, pwdHash, found = s.auth.Admin.Name, true, s.auth.Admin.PwdHash, true
	} else if u, err := s.store.FindByIDHash(idHash); err == nil {
		sess.Name, pwdHash, found = u.Name, u.PwdHash, true
	} else if !errors.Is(err, userstore.ErrNotFound) {
		return "", Session{}, err
	}
	ok := config.CheckPassword(pwdHash, password) && found

	s.mu.Lock()
	defer s.mu.Unlock()
	if !ok {
		s.fail(ip)
		return "", Session{}, ErrInvalidLogin
	}
	// 비밀번호를 비교하는 동안 삭제되거나 재설정되었으면 거부한다.
	// 삭제/재설정은 저장 후 이 잠금을 잡고 세션을 끊으므로, 여기서 확인하고 넣으면 놓치지 않는다.
	if !sess.Admin {
		if u, err := s.store.FindByIDHash(idHash); err != nil || u.PwdHash != pwdHash {
			s.fail(ip)
			return "", Session{}, ErrInvalidLogin
		}
	}
	delete(s.failures, ip)
	s.pruneLocked()

	token := randomToken()
	sess.Expires = s.now().Add(s.ttl)
	s.sessions[token] = sess
	return token, sess, nil
}

func (s *AuthService) locked(ip string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	f := s.failures[ip]
	return f != nil && s.now().Before(f.lockedUntil)
}

// 잠금을 잡은 상태에서 부른다. 연속 5회 실패하면 1분간 막는다.
func (s *AuthService) fail(ip string) {
	now := s.now()
	f := s.failures[ip]
	if f == nil || (!f.lockedUntil.IsZero() && !now.Before(f.lockedUntil)) {
		f = &failure{}
		s.failures[ip] = f
	}
	f.count++
	f.last = now
	if f.count >= maxFailures {
		f.lockedUntil = now.Add(lockDuration)
		logger.Warnf("[Auth] login locked for %v: remote=%s", lockDuration, ip)
	}
}

// 잠금을 잡은 상태에서 부른다. 만료된 세션과 오래된 실패 기록을 지운다.
func (s *AuthService) pruneLocked() {
	now := s.now()
	for t, sess := range s.sessions {
		if !now.Before(sess.Expires) {
			delete(s.sessions, t)
		}
	}
	for ip, f := range s.failures {
		if now.Sub(f.last) > lockDuration && !now.Before(f.lockedUntil) {
			delete(s.failures, ip)
		}
	}
}

func (s *AuthService) Authenticate(token string) (Session, bool) {
	if token == "" {
		return Session{}, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sess, ok := s.sessions[token]
	if !ok {
		return Session{}, false
	}
	if !s.now().Before(sess.Expires) {
		delete(s.sessions, token)
		return Session{}, false
	}
	return sess, true
}

func (s *AuthService) Logout(token string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.sessions, token)
}

func (s *AuthService) endSessions(idHash string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for t, sess := range s.sessions {
		if sess.IDHash == idHash {
			delete(s.sessions, t)
		}
	}
}

// 관리자 계정은 목록에 넣지 않는다.
func (s *AuthService) ListUsers() ([]userstore.User, error) {
	return s.store.List()
}

func (s *AuthService) AddUser(actor Session, name, id, password string) (err error) {
	name = strings.TrimSpace(name)
	defer func() { audit("add", actor, name, err) }()

	if name == "" || utf8.RuneCountInString(name) > maxNameLen {
		return invalid("이름은 1~%d자로 입력하십시오", maxNameLen)
	}
	if n := utf8.RuneCountInString(config.NormalizeID(id)); n == 0 || n > maxIDLen {
		return invalid("아이디는 1~%d자로 입력하십시오", maxIDLen)
	}
	if err := config.ValidatePassword(password); err != nil {
		return invalid("%v", err)
	}
	idHash := s.auth.IDHash(id)
	if s.auth.IsAdmin(idHash) {
		return ErrDuplicate
	}
	pwdHash, err := config.HashPassword(password)
	if err != nil {
		return err
	}
	if err := s.store.Add(userstore.User{Name: name, IDHash: idHash, PwdHash: pwdHash}); err != nil {
		if errors.Is(err, userstore.ErrDuplicate) {
			return ErrDuplicate
		}
		return err
	}
	return nil
}

func (s *AuthService) DeleteUser(actor Session, idHash string) (err error) {
	target, err := s.target(idHash)
	defer func() { audit("delete", actor, target, err) }()
	if err != nil {
		return err
	}
	if err := s.store.Delete(idHash); err != nil {
		return storeErr(err)
	}
	s.endSessions(idHash)
	return nil
}

func (s *AuthService) ResetPassword(actor Session, idHash, password string) (err error) {
	target, err := s.target(idHash)
	defer func() { audit("reset password", actor, target, err) }()
	if err != nil {
		return err
	}
	if err := config.ValidatePassword(password); err != nil {
		return invalid("%v", err)
	}
	pwdHash, err := config.HashPassword(password)
	if err != nil {
		return err
	}
	if err := s.store.UpdatePassword(idHash, pwdHash); err != nil {
		return storeErr(err)
	}
	s.endSessions(idHash)
	return nil
}

// 대상 사용자의 이름을 찾는다 (로그용).
func (s *AuthService) target(idHash string) (string, error) {
	if s.auth.IsAdmin(idHash) {
		return s.auth.Admin.Name, ErrForbidden
	}
	if !config.IsIDHash(idHash) {
		return "", ErrUserNotFound
	}
	u, err := s.store.FindByIDHash(idHash)
	if err != nil {
		return "", storeErr(err)
	}
	return u.Name, nil
}

func storeErr(err error) error {
	if errors.Is(err, userstore.ErrNotFound) {
		return ErrUserNotFound
	}
	return err
}

// 시각(로그 줄), 수행자, 대상 이름, 결과를 남긴다. 요청 본문은 남기지 않는다.
func audit(action string, actor Session, target string, err error) {
	result := "ok"
	if err != nil {
		result = "failed: " + err.Error()
	}
	logger.Infof("[Auth] user %s by %q: target=%q, result=%s", action, actor.Name, target, result)
}

func randomToken() string {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		panic(err) // crypto/rand 는 Go 1.24 부터 실패하지 않는다
	}
	return base64.RawURLEncoding.EncodeToString(b)
}
