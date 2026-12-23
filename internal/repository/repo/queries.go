package repo

import (
	"fmt"
	"io/fs"
	"sort"
	"strings"

	"sqldelta/internal/repository/repo/maria"
	"sqldelta/internal/repository/repo/oracle"
	"sqldelta/internal/repository/repo/postgres"
	"sqldelta/internal/repository/repo/tibero"
)

//go:generate go test . -run TestQueryGuide -update

// 카탈로그 조회 쿼리 하나 (queries/*.sql)
type Query struct {
	File   string `json:"file"`
	Title  string `json:"title"`  // 머리 주석 첫 줄
	Params string `json:"params"` // 머리 주석 나머지 (바인드/치환 안내)
	SQL    string `json:"sql"`    // 끝의 ; 포함. DB 클라이언트에서 실행할 수 있는 형태
}

// 가이드에 보여 줄 순서 (추출 순서). 목록에 없는 파일은 뒤에 이름순으로 붙는다.
var queryOrder = map[string][]string{
	"maria": {"tables", "columns", "indexes", "foreign_keys", "checks", "partitions", "show_create",
		"sequence", "routines", "views", "triggers", "events"},
	"oracle": {"tables", "columns", "column_comments", "identity_columns", "constraints", "constraint_columns",
		"foreign_key_refs", "indexes", "index_columns", "constraint_indexes", "partition_tables", "partition_keys",
		"partitions", "sequences", "views", "view_columns", "source", "jobs"},
	"postgres": {"types", "tables", "columns", "constraints", "indexes", "partitions", "sequences", "functions",
		"views", "triggers", "unsupported"},
	"tibero": {"tables", "columns", "column_comments", "identity_columns", "constraints", "constraint_columns",
		"foreign_key_refs", "indexes", "index_columns", "constraint_indexes", "partition_tables", "partition_keys",
		"partitions", "sequences", "views", "view_columns", "source", "jobs"},
}

var queryFS = map[string]fs.FS{"maria": maria.QueryFS, "oracle": oracle.QueryFS, "postgres": postgres.QueryFS, "tibero": tibero.QueryFS}

// DB 종류별 카탈로그 조회 쿼리 목록
func Queries(dbType string) ([]Query, error) {
	fsys, ok := queryFS[dbType]
	if !ok {
		return nil, fmt.Errorf("unsupported db type: %s", dbType)
	}
	entries, err := fs.ReadDir(fsys, "queries")
	if err != nil {
		return nil, err
	}
	rank := map[string]int{}
	for i, n := range queryOrder[dbType] {
		rank[n+".sql"] = i + 1
	}
	sort.SliceStable(entries, func(i, j int) bool {
		ri, rj := rank[entries[i].Name()], rank[entries[j].Name()]
		if ri == 0 || rj == 0 {
			if ri != rj {
				return ri != 0
			}
			return entries[i].Name() < entries[j].Name()
		}
		return ri < rj
	})

	var out []Query
	for _, e := range entries {
		raw, err := fs.ReadFile(fsys, "queries/"+e.Name())
		if err != nil {
			return nil, err
		}
		out = append(out, parseQuery(e.Name(), string(raw)))
	}
	return out, nil
}

// 맨 앞의 연속된 주석 줄이 머리 주석이다. 첫 줄은 제목, 나머지는 바인드/치환 안내.
func parseQuery(file, raw string) Query {
	q := Query{File: file}
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")
	var params []string
	i := 0
	for ; i < len(lines); i++ {
		line := strings.TrimSpace(lines[i])
		if !strings.HasPrefix(line, "--") {
			break
		}
		text := strings.TrimSpace(strings.TrimPrefix(line, "--"))
		if q.Title == "" {
			q.Title = text
		} else if text != "" {
			params = append(params, text)
		}
	}
	q.Params = strings.Join(params, "\n")
	q.SQL = strings.TrimSpace(strings.Join(lines[i:], "\n"))
	return q
}

// cmd/server/QUERIES.md 내용
func QueryGuide() (string, error) {
	var b strings.Builder
	b.WriteString(`# 카탈로그 조회 쿼리

> 이 파일은 ` + "`internal/repository/repo/{maria,oracle,postgres,tibero}/queries/*.sql`" + ` 에서 자동으로 만듭니다. 직접 고치지 마십시오.
> 쿼리나 설명을 바꾸려면 .sql 파일을 고친 뒤 ` + "`go generate ./internal/repository/repo`" + ` 를 실행합니다.

비교와 추출은 아래 쿼리로 스키마 정보를 읽습니다. 쿼리는 서버/CLI 바이너리에 포함되어 있고,
웹 화면의 "쿼리" 메뉴에서도 같은 내용을 볼 수 있습니다.

## 직접 실행하는 방법

- MariaDB: ` + "`?`" + ` 자리에 데이터베이스 이름을 문자열로 넣습니다. 예: ` + "`WHERE TABLE_SCHEMA = 'app'`" + `
- Oracle: ` + "`:1`, `:2`" + ` 자리에 스키마(OWNER) 이름을 **대문자** 문자열로 넣습니다. 예: ` + "`WHERE OWNER = 'APP'`" + `
  ` + "`ALL_*`" + ` 뷰는 접속한 계정이 접근할 수 있는 객체만 보여 주므로, 도구와 같은 계정으로 실행해야 같은 결과가 나옵니다.
- Tibero: ` + "`?`" + ` 자리에 스키마(OWNER) 이름을 **대문자** 문자열로 넣습니다. 예: ` + "`WHERE OWNER = 'APP'`" + `
- PostgreSQL: ` + "`$1`" + ` 자리에 스키마 이름을 문자열로 넣습니다. 예: ` + "`WHERE n.nspname = 'public'`" + `
  먼저 ` + "`SET search_path TO 스키마;`" + ` 를 실행해야 정의에 나오는 자기 스키마 이름이 도구와 같이 생략됩니다.
- ` + "`%s`" + ` 가 있는 쿼리는 식별자를 넣는 형식입니다. 각 쿼리의 안내를 따라 값을 바꿔 넣습니다.
`)
	for _, db := range []struct{ typ, label string }{{"maria", "MariaDB"}, {"oracle", "Oracle"}, {"postgres", "PostgreSQL"}, {"tibero", "Tibero"}} {
		qs, err := Queries(db.typ)
		if err != nil {
			return "", err
		}
		fmt.Fprintf(&b, "\n## %s\n", db.label)
		for i, q := range qs {
			fmt.Fprintf(&b, "\n### %d. %s\n\n`%s`", i+1, q.Title, q.File)
			for _, p := range strings.Split(q.Params, "\n") {
				if p != "" {
					fmt.Fprintf(&b, "  \n%s", p)
				}
			}
			fmt.Fprintf(&b, "\n\n```sql\n%s\n```\n", q.SQL)
		}
	}
	return b.String(), nil
}
