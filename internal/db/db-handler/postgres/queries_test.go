package postgres

import (
	"strings"
	"testing"
)

// 모든 쿼리 파일이 주석/끝의 ; 없이 SELECT·SHOW 로 시작하는 문장이 되는지
func TestQueryFiles(t *testing.T) {
	entries, err := QueryFS.ReadDir("queries")
	if err != nil || len(entries) == 0 {
		t.Fatalf("queries: %v", err)
	}
	for _, e := range entries {
		raw, _ := QueryFS.ReadFile("queries/" + e.Name())
		q := sqlText(string(raw))
		if !(strings.HasPrefix(q, "SELECT") || strings.HasPrefix(q, "SHOW")) || strings.Contains(q, "--") || strings.HasSuffix(q, ";") {
			t.Errorf("%s: %q", e.Name(), q)
		}
	}
}
