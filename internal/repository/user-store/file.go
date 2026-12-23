package userstore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// user.json 전체를 메모리에 두고, 바꿀 때마다 임시 파일에 쓴 뒤 교체한다.
// 같은 파일을 두 프로세스가 동시에 쓰면 안 된다.
type userFileStore struct {
	path  string
	mu    sync.RWMutex
	users []User
}

func newUserFileStore(path string) (*userFileStore, error) {
	s := &userFileStore{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil // 빈 목록으로 시작한다. 파일은 첫 저장 때 만든다
	}
	if err != nil {
		return nil, err
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil, fmt.Errorf("%s 이 비어 있습니다. 사용자가 없으면 [] 로 두거나 파일을 지우십시오", path)
	}
	if err := json.Unmarshal(data, &s.users); err != nil {
		// 덮어쓰지 않고 시작을 멈춘다
		return nil, fmt.Errorf("%s 을 해석할 수 없습니다: %w", path, err)
	}
	seen := make(map[string]bool, len(s.users))
	for i, u := range s.users {
		if u.Name == "" || u.IDHash == "" || u.PwdHash == "" {
			return nil, fmt.Errorf("%s: %d번째 사용자에 name, idHash, pwdHash 중 빈 값이 있습니다", path, i+1)
		}
		if seen[u.IDHash] {
			return nil, fmt.Errorf("%s: idHash 가 중복됩니다 (%s)", path, u.Name)
		}
		seen[u.IDHash] = true
	}
	return s, nil
}

func (s *userFileStore) List() ([]User, error) {
	s.mu.RLock()
	list := slices.Clone(s.users)
	s.mu.RUnlock()
	slices.SortFunc(list, func(a, b User) int {
		if c := strings.Compare(a.Name, b.Name); c != 0 {
			return c
		}
		return strings.Compare(a.IDHash, b.IDHash)
	})
	return list, nil
}

func (s *userFileStore) FindByIDHash(idHash string) (User, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if i := s.index(idHash); i >= 0 {
		return s.users[i], nil
	}
	return User{}, ErrNotFound
}

func (s *userFileStore) Add(user User) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.index(user.IDHash) >= 0 {
		return ErrDuplicate
	}
	next := append(slices.Clone(s.users), user)
	return s.save(next)
}

func (s *userFileStore) Delete(idHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(idHash)
	if i < 0 {
		return ErrNotFound
	}
	return s.save(slices.Delete(slices.Clone(s.users), i, i+1))
}

func (s *userFileStore) UpdatePassword(idHash, pwdHash string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	i := s.index(idHash)
	if i < 0 {
		return ErrNotFound
	}
	next := slices.Clone(s.users)
	next[i].PwdHash = pwdHash
	return s.save(next)
}

// 잠금을 잡은 상태에서 부른다.
func (s *userFileStore) index(idHash string) int {
	return slices.IndexFunc(s.users, func(u User) bool { return u.IDHash == idHash })
}

// 쓰기 잠금을 잡은 상태에서 부른다. 저장에 성공했을 때만 메모리를 바꾼다.
func (s *userFileStore) save(next []User) error {
	if next == nil {
		next = []User{}
	}
	data, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return err
	}
	if err := writeFileAtomic(s.path, append(data, '\n')); err != nil {
		return fmt.Errorf("사용자 파일 저장 실패: %w", err)
	}
	s.users = next
	return nil
}

// 같은 폴더의 임시 파일에 쓰고 rename 으로 교체한다. 권한은 0600 (Windows 는 폴더 ACL 로 제한).
func writeFileAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(name)
		}
	}()
	if err := tmp.Chmod(0o600); err != nil && !errors.Is(err, errors.ErrUnsupported) {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(name, path); err != nil {
		return err
	}
	ok = true
	return nil
}
