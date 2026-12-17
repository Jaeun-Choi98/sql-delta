package dbhandler

import (
	"flag"
	"os"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "cmd/server/QUERIES.md 를 다시 만든다")

const guidePath = "../../../cmd/server/QUERIES.md"

// QUERIES.md 가 .sql 파일과 같은지. 다르면 go generate ./internal/db/db-handler 로 다시 만든다.
func TestQueryGuide(t *testing.T) {
	want, err := QueryGuide()
	if err != nil {
		t.Fatal(err)
	}
	if *update {
		if err := os.WriteFile(guidePath, []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	got, err := os.ReadFile(guidePath)
	if err != nil || string(got) != want {
		t.Fatalf("cmd/server/QUERIES.md 가 queries/*.sql 과 다릅니다. go generate ./internal/db/db-handler 를 실행하십시오 (%v)", err)
	}
}

func TestQueries(t *testing.T) {
	for typ, order := range queryOrder {
		qs, err := Queries(typ)
		if err != nil {
			t.Fatal(err)
		}
		if len(qs) != len(order) {
			t.Errorf("%s: 파일 %d개, 순서 목록 %d개 (queryOrder 에 새 파일을 넣으십시오)", typ, len(qs), len(order))
		}
		for i, q := range qs {
			if i < len(order) && q.File != order[i]+".sql" {
				t.Errorf("%s[%d] = %s, want %s.sql", typ, i, q.File, order[i])
			}
			if q.Title == "" || q.Params == "" || !strings.HasSuffix(q.SQL, ";") || strings.HasPrefix(q.SQL, "--") {
				t.Errorf("%s/%s: %+v", typ, q.File, q)
			}
		}
	}
	if _, err := Queries("pg"); err == nil {
		t.Error("unsupported type should fail")
	}
}
