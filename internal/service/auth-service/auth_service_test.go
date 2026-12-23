package authservice

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"sqldelta/internal/config"
	userstore "sqldelta/internal/repository/user-store"
)

func newService(t *testing.T) (*AuthService, *config.Configuration) {
	t.Helper()
	auth, err := config.NewAuth(strings.Repeat("cd", 32))
	if err != nil {
		t.Fatal(err)
	}
	h, _ := config.HashPassword("adminpass1")
	auth.Admin = config.Account{Name: "관리자", IDHash: auth.IDHash("admin"), PwdHash: h}
	cfg := &config.Configuration{StorageMode: config.StorageFile, DataDir: filepath.Join(t.TempDir(), "data")}
	store, err := userstore.NewUserStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	s, err := NewAuthService(auth, store, time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	return s, cfg
}

func TestAdminLoginWithoutUserFile(t *testing.T) {
	s, _ := newService(t)
	token, sess, err := s.Login(" ADMIN ", "adminpass1", "1.1.1.1")
	if err != nil || !sess.Admin || sess.Name != "관리자" {
		t.Fatalf("admin login: %+v %v", sess, err)
	}
	if got, ok := s.Authenticate(token); !ok || !got.Admin {
		t.Fatal("session not found")
	}
	s.Logout(token)
	if _, ok := s.Authenticate(token); ok {
		t.Fatal("session survived logout")
	}
}

func TestUserLifecycle(t *testing.T) {
	s, cfg := newService(t)
	_, admin, _ := s.Login("admin", "adminpass1", "1.1.1.1")

	if err := s.AddUser(admin, "홍길동", "Hong", "password1"); err != nil {
		t.Fatal(err)
	}
	if err := s.AddUser(admin, "다른 이름", " hong ", "password2"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("duplicate id: %v", err)
	}
	if err := s.AddUser(admin, "가짜", "Admin", "password2"); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("admin id: %v", err)
	}
	var input *InputError
	if err := s.AddUser(admin, "x", "y", "short"); !errors.As(err, &input) {
		t.Fatalf("short password: %v", err)
	}
	if err := s.AddUser(admin, " ", "y", "password1"); !errors.As(err, &input) {
		t.Fatalf("empty name: %v", err)
	}

	// 서버 재시작 후에도 로그인된다
	store, _ := userstore.NewUserStore(cfg)
	s2, _ := NewAuthService(s.auth, store, time.Hour)
	token, user, err := s2.Login("hong", "password1", "2.2.2.2")
	if err != nil || user.Admin || user.Name != "홍길동" {
		t.Fatalf("user login after restart: %+v %v", user, err)
	}
	list, _ := s2.ListUsers()
	if len(list) != 1 || list[0].Name != "홍길동" {
		t.Fatalf("list must not contain admin: %+v", list)
	}
	idHash := list[0].IDHash

	if err := s2.DeleteUser(admin, s.auth.Admin.IDHash); !errors.Is(err, ErrForbidden) {
		t.Fatalf("delete admin: %v", err)
	}
	if err := s2.ResetPassword(admin, s.auth.Admin.IDHash, "password9"); !errors.Is(err, ErrForbidden) {
		t.Fatalf("reset admin: %v", err)
	}
	if err := s2.ResetPassword(admin, strings.Repeat("0", 64), "password9"); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("reset missing: %v", err)
	}

	// 재설정하면 기존 세션이 끊기고 이전 비밀번호는 안 된다
	if err := s2.ResetPassword(admin, idHash, "password9"); err != nil {
		t.Fatal(err)
	}
	if _, ok := s2.Authenticate(token); ok {
		t.Fatal("session survived reset")
	}
	if _, _, err := s2.Login("hong", "password1", "2.2.2.2"); !errors.Is(err, ErrInvalidLogin) {
		t.Fatalf("old password: %v", err)
	}
	token, _, err = s2.Login("hong", "password9", "2.2.2.2")
	if err != nil {
		t.Fatal(err)
	}

	// 삭제하면 세션이 끊기고 로그인할 수 없다
	if err := s2.DeleteUser(admin, idHash); err != nil {
		t.Fatal(err)
	}
	if _, ok := s2.Authenticate(token); ok {
		t.Fatal("session survived delete")
	}
	if _, _, err := s2.Login("hong", "password9", "2.2.2.2"); !errors.Is(err, ErrInvalidLogin) {
		t.Fatalf("deleted user login: %v", err)
	}
	if err := s2.DeleteUser(admin, idHash); !errors.Is(err, ErrUserNotFound) {
		t.Fatalf("delete twice: %v", err)
	}
}

func TestLoginLockout(t *testing.T) {
	s, _ := newService(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	for i := 0; i < maxFailures; i++ {
		if _, _, err := s.Login("admin", "wrong-pass", "9.9.9.9"); !errors.Is(err, ErrInvalidLogin) {
			t.Fatalf("attempt %d: %v", i+1, err)
		}
	}
	if _, _, err := s.Login("admin", "adminpass1", "9.9.9.9"); !errors.Is(err, ErrTooManyLogin) {
		t.Fatalf("want lock, got %v", err)
	}
	if _, _, err := s.Login("admin", "adminpass1", "8.8.8.8"); err != nil {
		t.Fatalf("other ip: %v", err)
	}
	now = now.Add(lockDuration + time.Second)
	if _, _, err := s.Login("admin", "adminpass1", "9.9.9.9"); err != nil {
		t.Fatalf("after lock: %v", err)
	}
}

func TestSessionExpires(t *testing.T) {
	s, _ := newService(t)
	now := time.Now()
	s.now = func() time.Time { return now }
	token, _, _ := s.Login("admin", "adminpass1", "1.1.1.1")
	now = now.Add(time.Hour)
	if _, ok := s.Authenticate(token); ok {
		t.Fatal("expired session accepted")
	}
}

func TestConcurrentAddUsers(t *testing.T) {
	s, _ := newService(t)
	admin := Session{Name: "관리자", Admin: true}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			if err := s.AddUser(admin, "u", fmt.Sprintf("user%d", i), "password1"); err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	if list, _ := s.ListUsers(); len(list) != 8 {
		t.Fatalf("want 8, got %d", len(list))
	}
}
