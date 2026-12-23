package userstore

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func hash(i int) string { return fmt.Sprintf("%064x", i) }

func TestFileStoreMissingDirAndPersist(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "data", "user.json")
	s, err := newUserFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := s.List(); len(list) != 0 {
		t.Fatalf("want empty, got %v", list)
	}
	if err := s.Add(User{Name: "나", IDHash: hash(1), PwdHash: "p1"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(User{Name: "가", IDHash: hash(2), PwdHash: "p2"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Add(User{Name: "x", IDHash: hash(1), PwdHash: "p"}); !errors.Is(err, ErrDuplicate) {
		t.Fatalf("want ErrDuplicate, got %v", err)
	}
	if err := s.UpdatePassword(hash(2), "p2b"); err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(hash(3)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}

	again, err := newUserFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	list, _ := again.List()
	if len(list) != 2 || list[0].Name != "가" || list[0].PwdHash != "p2b" || list[1].Name != "나" {
		t.Fatalf("unexpected list after reload: %+v", list)
	}
	if runtime.GOOS != "windows" {
		if fi, _ := os.Stat(path); fi.Mode().Perm() != 0o600 {
			t.Fatalf("want 0600, got %v", fi.Mode().Perm())
		}
	}
	if _, err := again.FindByIDHash(hash(9)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("want ErrNotFound, got %v", err)
	}
}

func TestFileStoreCorruptNotOverwritten(t *testing.T) {
	for _, body := range []string{"{broken", "", `[{"name":"a","idHash":""}]`} {
		path := filepath.Join(t.TempDir(), "user.json")
		os.WriteFile(path, []byte(body), 0o600)
		if _, err := newUserFileStore(path); err == nil {
			t.Fatalf("%q: want error", body)
		}
		if got, _ := os.ReadFile(path); string(got) != body {
			t.Fatalf("%q: file changed to %q", body, got)
		}
	}
}

func TestFileStoreExtraFieldsAndMissingOptional(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user.json")
	os.WriteFile(path, []byte(`[{"name":"a","idHash":"`+hash(1)+`","pwdHash":"p","department":"x"}]`), 0o600)
	s, err := newUserFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if u, err := s.FindByIDHash(hash(1)); err != nil || u.Name != "a" {
		t.Fatalf("got %+v, %v", u, err)
	}
}

func TestFileStoreConcurrentAdd(t *testing.T) {
	path := filepath.Join(t.TempDir(), "user.json")
	s, _ := newUserFileStore(path)
	const n = 50
	var wg sync.WaitGroup
	errs := make(chan error, n*2)
	for i := 0; i < n; i++ {
		wg.Add(2)
		go func(i int) { defer wg.Done(); errs <- s.Add(User{Name: "u", IDHash: hash(i), PwdHash: "p"}) }(i)
		go func(i int) { defer wg.Done(); errs <- s.Add(User{Name: "dup", IDHash: hash(i), PwdHash: "p"}) }(i) // 같은 ID 를 동시에
	}
	wg.Wait()
	close(errs)
	ok, dup := 0, 0
	for err := range errs {
		switch {
		case err == nil:
			ok++
		case errors.Is(err, ErrDuplicate):
			dup++
		default:
			t.Fatal(err)
		}
	}
	if ok != n || dup != n {
		t.Fatalf("ok=%d dup=%d", ok, dup)
	}
	again, err := newUserFileStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if list, _ := again.List(); len(list) != n {
		t.Fatalf("want %d users in file, got %d", n, len(list))
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".*.tmp")); len(left) != 0 {
		t.Fatalf("temp files left: %v", left)
	}
}

func TestFileStoreSaveFailureKeepsMemory(t *testing.T) {
	if runtime.GOOS == "windows" || os.Getuid() == 0 {
		t.Skip("needs unix permissions")
	}
	dir := t.TempDir()
	s, _ := newUserFileStore(filepath.Join(dir, "user.json"))
	s.Add(User{Name: "a", IDHash: hash(1), PwdHash: "p"})
	os.Chmod(dir, 0o500)
	defer os.Chmod(dir, 0o700)
	if err := s.Add(User{Name: "b", IDHash: hash(2), PwdHash: "p"}); err == nil {
		t.Fatal("want save error")
	}
	if list, _ := s.List(); len(list) != 1 {
		t.Fatalf("memory changed: %+v", list)
	}
}
