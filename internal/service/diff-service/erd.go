package diffservice

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"sqldelta/internal/repository/entity"
)

// Mermaid erDiagram 에 쓸 수 있는 이름/타입 (영문자로 시작, 영문자·숫자·_·-·()·[])
var (
	mermaidWord    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
	mermaidBadType = regexp.MustCompile(`[^A-Za-z0-9_\-\[\]()]`)
	mermaidBadName = regexp.MustCompile(`[^A-Za-z0-9_-]`)
)

// ERD 는 테이블, 컬럼, PK/FK/UK, 외래키 관계를 Mermaid erDiagram 코드로 만든다.
// 뷰, 시퀀스, 코드 객체는 넣지 않는다.
func ERD(s *entity.Schema, title string) string {
	var b strings.Builder
	if title != "" {
		fmt.Fprintf(&b, "%%%% %s\n", oneLine(title))
	}
	b.WriteString("erDiagram\n")

	names := make([]string, 0, len(s.Tables))
	for n := range s.Tables {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, c string) int { return strings.Compare(s.DBType.Fold(a), s.DBType.Fold(c)) })

	// 관계를 먼저, 엔티티 정의를 뒤에 둔다 (Mermaid 권장 순서와 같음)
	var rels, external []string
	for _, n := range names {
		t := s.Tables[n]
		for _, c := range t.Constraints {
			if c.Type != entity.ConForeign {
				continue
			}
			if c.RefSchema != "" && c.RefSchema != s.Name {
				external = append(external, fmt.Sprintf("%%%% %s.%s -> %s.%s (다른 스키마 참조, 그리지 않음)", t.Name, c.Name, c.RefSchema, c.RefTable))
				continue
			}
			parent := findTable(s, c.RefTable)
			if parent == nil {
				external = append(external, fmt.Sprintf("%%%% %s.%s -> %s (추출되지 않은 테이블, 그리지 않음)", t.Name, c.Name, c.RefTable))
				continue
			}
			rels = append(rels, relationship(s, t, parent, c))
		}
	}
	for _, r := range rels {
		b.WriteString("    " + r + "\n")
	}
	for _, e := range external {
		b.WriteString("    " + e + "\n")
	}

	for _, n := range names {
		writeEntity(&b, s, s.Tables[n])
	}
	return b.String()
}

func findTable(s *entity.Schema, name string) *entity.Table {
	if t, ok := s.Tables[name]; ok {
		return t
	}
	for n, t := range s.Tables {
		if s.DBType.Fold(n) == s.DBType.Fold(name) {
			return t
		}
	}
	return nil
}

// 부모 ||(NOT NULL) 또는 |o(NULL 허용) — 자식 o{(여러 건) 또는 o|(PK/UNIQUE 라 한 건).
// FK 컬럼이 자식 PK 에 포함되면 식별 관계(--), 아니면 비식별 관계(..).
func relationship(s *entity.Schema, child, parent *entity.Table, fk *entity.Constraint) string {
	parentSide := "||"
	for _, col := range fk.Columns {
		if c := findColumn(s, child, col); c == nil || c.Nullable {
			parentSide = "|o"
			break
		}
	}
	childSide := "o{"
	if child.PrimaryKey != nil && sameColumns(s, fk.Columns, child.PrimaryKey.Columns) {
		childSide = "o|"
	}
	for _, u := range uniqueKeys(child) {
		if sameColumns(s, fk.Columns, u) {
			childSide = "o|"
		}
	}
	line := "--"
	if child.PrimaryKey == nil || !subset(s, fk.Columns, child.PrimaryKey.Columns) {
		line = ".."
	}
	return fmt.Sprintf("%s %s%s%s %s : %s", entityName(parent.Name), parentSide, line, childSide, entityName(child.Name), quote(fk.Name))
}

func writeEntity(b *strings.Builder, s *entity.Schema, t *entity.Table) {
	if t.Comment != "" {
		fmt.Fprintf(b, "    %%%% %s: %s\n", t.Name, oneLine(t.Comment))
	}
	if len(t.Columns) == 0 {
		fmt.Fprintf(b, "    %s\n", entityName(t.Name))
		return
	}
	fmt.Fprintf(b, "    %s {\n", entityName(t.Name))
	for i, c := range t.Columns {
		var keys []string
		if t.PrimaryKey != nil && contains(s, t.PrimaryKey.Columns, c.Name) {
			keys = append(keys, "PK")
		}
		fk, uk := false, false
		for _, con := range t.Constraints {
			if con.Type == entity.ConForeign && contains(s, con.Columns, c.Name) {
				fk = true
			}
		}
		for _, u := range uniqueKeys(t) {
			if contains(s, u, c.Name) {
				uk = true
			}
		}
		if fk {
			keys = append(keys, "FK")
		}
		if uk {
			keys = append(keys, "UK")
		}
		name, comment := attrName(c.Name, i+1), c.Comment
		if name != c.Name { // 바꾼 이름이면 원래 이름을 설명 앞에 남긴다
			comment = strings.TrimSuffix(c.Name+": "+comment, ": ")
		}
		line := "        " + attrType(c.Type) + " " + name
		if len(keys) > 0 {
			line += " " + strings.Join(keys, ", ")
		}
		if comment != "" {
			line += " " + quote(comment)
		}
		b.WriteString(line + "\n")
	}
	b.WriteString("    }\n")
}

// UNIQUE 제약과 UNIQUE 인덱스(maria 는 UNIQUE 를 인덱스로 추출)의 컬럼 목록.
// 식 인덱스는 컬럼을 알 수 없으므로 뺀다.
func uniqueKeys(t *entity.Table) [][]string {
	var keys [][]string
	for _, c := range t.Constraints {
		if c.Type == entity.ConUnique {
			keys = append(keys, c.Columns)
		}
	}
	for _, idx := range t.Indexes {
		if !idx.Unique {
			continue
		}
		cols := make([]string, 0, len(idx.Columns))
		for _, c := range idx.Columns {
			name, ok := indexColumnName(c)
			if !ok {
				cols = nil
				break
			}
			cols = append(cols, name)
		}
		if len(cols) > 0 {
			keys = append(keys, cols)
		}
	}
	return keys
}

var indexColumn = regexp.MustCompile("^[`\"]?([^`\"()\\s]+)[`\"]?(?:\\(\\d+\\))?(?:\\s+(?:ASC|DESC))?$")

// "name(10)", "\"COL\" DESC" → 컬럼 이름. 식이면 false
func indexColumnName(c string) (string, bool) {
	m := indexColumn.FindStringSubmatch(strings.TrimSpace(c))
	if m == nil {
		return "", false
	}
	return m[1], true
}

// 엔티티 이름: 규칙에 맞으면 그대로, 아니면 큰따옴표로 감싼다 (한글, 공백, $ 등).
func entityName(n string) string {
	if mermaidWord.MatchString(n) {
		return n
	}
	return quote(n)
}

// 타입: 공백과 쉼표는 _ 로 바꾸고 쓸 수 없는 문자는 뺀다. ex) NUMBER(10,2) → NUMBER(10_2)
func attrType(t string) string {
	t = strings.NewReplacer(" ", "_", ",", "_").Replace(strings.TrimSpace(t))
	t = mermaidBadType.ReplaceAllString(t, "")
	if t == "" {
		return "unknown"
	}
	if !(t[0] >= 'A' && t[0] <= 'Z' || t[0] >= 'a' && t[0] <= 'z' || t[0] == '_') {
		t = "t_" + t
	}
	return t
}

// 컬럼 이름: 쓸 수 없는 문자(한글 등)는 _ 로 바꾼다 (Mermaid 는 속성 이름을 따옴표로 감쌀 수 없음).
// 남는 글자가 없으면 col<순번> 으로 한다. 원래 이름은 호출한 쪽이 설명에 남긴다.
func attrName(n string, pos int) string {
	out := mermaidBadName.ReplaceAllString(n, "_")
	if strings.Trim(out, "_-") == "" {
		return fmt.Sprintf("col%d", pos)
	}
	if !(out[0] >= 'A' && out[0] <= 'Z' || out[0] >= 'a' && out[0] <= 'z' || out[0] == '_') {
		out = "_" + out
	}
	return out
}

func quote(s string) string {
	return `"` + strings.ReplaceAll(oneLine(s), `"`, `'`) + `"`
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func findColumn(s *entity.Schema, t *entity.Table, name string) *entity.Column {
	for _, c := range t.Columns {
		if s.DBType.Fold(c.Name) == s.DBType.Fold(name) {
			return c
		}
	}
	return nil
}

func contains(s *entity.Schema, list []string, name string) bool {
	return slices.ContainsFunc(list, func(x string) bool { return s.DBType.Fold(x) == s.DBType.Fold(name) })
}

func subset(s *entity.Schema, cols, of []string) bool {
	for _, c := range cols {
		if !contains(s, of, c) {
			return false
		}
	}
	return len(cols) > 0
}

func sameColumns(s *entity.Schema, a, b []string) bool {
	return len(a) == len(b) && subset(s, a, b)
}
