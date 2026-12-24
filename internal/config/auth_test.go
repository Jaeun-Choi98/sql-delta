package config

import (
	"os"
	"strings"
	"testing"
)

func TestParseAuthRejectsExampleAndEmpty(t *testing.T) {
	example, err := os.ReadFile("auth.example.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, data := range [][]byte{example, []byte(`{}`), []byte(``)} {
		if _, err := ParseAuth(data); err == nil {
			t.Fatalf("%q: want error", data)
		}
	}
}

func TestAuthHashes(t *testing.T) {
	a, err := NewAuth(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatal(err)
	}
	if a.IDHash("  Admin ") != a.IDHash("admin") || !IsIDHash(a.IDHash("admin")) {
		t.Fatal("ID must be normalized (trim + lower) and hashed to 64 hex")
	}
	if a.IDHash("admin") == a.IDHash("admin2") {
		t.Fatal("different IDs must differ")
	}
	if _, err := NewAuth("abcd"); err == nil {
		t.Fatal("short key must fail")
	}

	for pw, ok := range map[string]bool{"1234567": false, "12345678": true, "가나다라마바사아": true, strings.Repeat("가", 24): true, strings.Repeat("가", 25): false} {
		if (ValidatePassword(pw) == nil) != ok {
			t.Fatalf("ValidatePassword(%q) want ok=%v", pw, ok)
		}
	}
	h, err := HashPassword(" Pass word1 ")
	if err != nil {
		t.Fatal(err)
	}
	if !CheckPassword(h, " Pass word1 ") || CheckPassword(h, "Pass word1") {
		t.Fatal("password must be used as typed")
	}

	a.Admin = Account{Name: "관리자", IDHash: a.IDHash("admin"), PwdHash: h}
	if err := a.validate(); err != nil {
		t.Fatal(err)
	}
	if !a.IsAdmin(a.IDHash("ADMIN")) || a.IsAdmin(a.IDHash("user")) {
		t.Fatal("IsAdmin")
	}
}

func TestSessionNamePattern(t *testing.T) {
	for name, ok := range map[string]bool{
		"sqldelta-session": true, "sqldelta-dev-session": true, "app2-session": true,
		"session": false, "-session": false, "sid": false, "token": false, "Sqldelta-session": false,
		"sqldelta--session": false, "sqldelta_session": false, "sqldelta session": false, "": false,
	} {
		if sessionNamePattern.MatchString(name) != ok {
			t.Fatalf("%q: want %v", name, ok)
		}
	}
}
