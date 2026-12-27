package diffservice

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"sqldelta/internal/repository/entity"
)

// Mermaid erDiagram 에 쓸 수 있는 이름/타입 (영문자로 시작, 영문자·숫자·_·-, 타입은 ()·[] 도 허용)
var (
	mermaidWord    = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_-]*$`)
	mermaidBadType = regexp.MustCompile(`[^A-Za-z0-9_\-\[\]()]`)
	mermaidBadName = regexp.MustCompile(`[^A-Za-z0-9_-]`)
)

// Mermaid 는 다이어그램 하나가 기본 50,000자를 넘으면 "Maximum text size in diagram exceeded" 로 그리지 않는다.
// 여유를 두고 40,000자로 나눈다. (maxEdges 500 은 flowchart 에만 적용되어 ER 에는 해당 없음)
var erdMaxChars = 40000

// 관계를 왼쪽→오른쪽으로 놓는다. 한 부모의 자식들이 세로로 쌓여 그림이 옆으로 길어지지 않는다.
const erdDirection = "direction LR"

// ERDDiagram 은 Mermaid erDiagram 하나다. 한도를 넘으면 여러 개로 나뉜다.
type ERDDiagram struct {
	Title  string // 화면 표시용 ex) "dept 등 테이블 12개, 관계 30개"
	Code   string // Mermaid 코드
	Tables int
	Rels   int
}

// 다이어그램에 넣을 단위. FK 로 이어진 테이블 묶음(또는 너무 큰 묶음을 자른 조각)이다.
type erdPart struct {
	first  string   // 대표(이름순 첫) 테이블
	tables int      // 테이블 수
	rels   []string // 관계선
	notes  []string // 그리지 않은 관계 주석
	blocks []string // 엔티티 정의 (컬럼 표시면 컬럼 블록, 아니면 관계 없는 테이블 이름)
	piece  string   // 큰 묶음을 자른 조각이면 "k/n"
	chars  int
}

func (p *erdPart) add(list *[]string, text string) {
	if text == "" {
		return
	}
	*list = append(*list, text)
	p.chars += erdSize(text)
}

// 줄마다 들여쓰기 4칸과 줄바꿈을 더한 글자 수 (Mermaid 는 글자 수로 센다)
func erdSize(text string) int {
	return len([]rune(text)) + 5*(strings.Count(text, "\n")+1)
}

// ERD 는 테이블과 외래키 관계를 Mermaid erDiagram 코드로 만든다. columns 면 컬럼(타입, PK/FK/UK, 설명)도 넣는다.
// 인덱스, 뷰, 시퀀스, 코드 객체는 넣지 않는다.
// Mermaid 한도를 넘으면 FK 로 이어진 테이블끼리 묶어 여러 다이어그램으로 나눈다. 항상 하나 이상을 돌려준다.
func ERD(s *entity.Schema, title string, columns bool) []ERDDiagram {
	names := make([]string, 0, len(s.Tables))
	for n := range s.Tables {
		names = append(names, n)
	}
	slices.SortFunc(names, func(a, c string) int { return strings.Compare(s.DBType.Fold(a), s.DBType.Fold(c)) })

	// 관계로 이어진 테이블을 한 묶음으로 (union-find)
	root := map[string]string{}
	var find func(string) string
	find = func(n string) string {
		if root[n] == "" || root[n] == n {
			root[n] = n
			return n
		}
		root[n] = find(root[n])
		return root[n]
	}
	type rel struct{ child, parent, line string }
	var rels, notes []rel
	related := map[string]bool{}
	for _, n := range names {
		t := s.Tables[n]
		for _, c := range t.Constraints {
			if c.Type != entity.ConForeign {
				continue
			}
			if c.RefSchema != "" && c.RefSchema != s.Name {
				notes = append(notes, rel{child: n, line: fmt.Sprintf("%%%% %s.%s -> %s.%s (다른 스키마 참조, 그리지 않음)", t.Name, c.Name, c.RefSchema, c.RefTable)})
				continue
			}
			parent := findTable(s, c.RefTable)
			if parent == nil {
				notes = append(notes, rel{child: n, line: fmt.Sprintf("%%%% %s.%s -> %s (추출되지 않은 테이블, 그리지 않음)", t.Name, c.Name, c.RefTable)})
				continue
			}
			rels = append(rels, rel{n, parent.Name, relationship(s, t, parent, c)})
			related[n], related[parent.Name] = true, true
			root[find(n)] = find(parent.Name)
		}
	}

	// 엔티티 정의: 컬럼 표시면 컬럼 블록. 아니면 관계 없는 테이블만 이름을 적는다 (관계에 나온 테이블은 저절로 그려진다)
	block := func(n string) string {
		switch {
		case columns:
			return entityBlock(s, s.Tables[n])
		case !related[n]:
			return entityName(n)
		}
		return ""
	}

	type group struct {
		tables      []string
		rels, notes []rel
	}
	groups := map[string]*group{}
	var order []*group
	for _, n := range names { // 이름순이므로 tables[0] 은 묶음의 이름순 첫 테이블
		r := find(n)
		if groups[r] == nil {
			groups[r] = &group{}
			order = append(order, groups[r])
		}
		groups[r].tables = append(groups[r].tables, n)
	}
	for _, r := range rels {
		g := groups[find(r.child)]
		g.rels = append(g.rels, r)
	}
	for _, r := range notes {
		g := groups[find(r.child)]
		g.notes = append(g.notes, r)
	}

	var parts []*erdPart
	for _, g := range order {
		whole := &erdPart{first: g.tables[0], tables: len(g.tables)}
		for _, r := range g.rels {
			whole.add(&whole.rels, r.line)
		}
		for _, r := range g.notes {
			whole.add(&whole.notes, r.line)
		}
		for _, n := range g.tables {
			whole.add(&whole.blocks, block(n))
		}
		if whole.chars <= erdMaxChars {
			parts = append(parts, whole)
			continue
		}

		// 너무 큰 묶음은 관계선 순서대로 자른다. 경계의 테이블은 양쪽 그림에 모두 나온다 (컬럼 표시면 정의도 양쪽에).
		var pieces []*erdPart
		var cur *erdPart
		var seen map[string]bool
		for _, r := range g.rels {
			cost := erdSize(r.line)
			for _, n := range []string{r.child, r.parent} {
				if cur == nil || !seen[n] {
					if b := block(n); b != "" {
						cost += erdSize(b)
					}
				}
			}
			if cur == nil || (len(cur.rels) > 0 && cur.chars+cost > erdMaxChars) {
				cur = &erdPart{first: g.tables[0]}
				seen = map[string]bool{}
				pieces = append(pieces, cur)
			}
			cur.add(&cur.rels, r.line)
			for _, n := range []string{r.child, r.parent} {
				if !seen[n] {
					seen[n] = true
					cur.tables++
					cur.add(&cur.blocks, block(n))
				}
			}
		}
		for _, r := range g.notes {
			cur.add(&cur.notes, r.line)
		}
		for i, p := range pieces {
			p.piece = fmt.Sprintf("%d/%d", i+1, len(pieces))
		}
		parts = append(parts, pieces...)
	}

	// 자른 조각은 순서대로 앞에 따로 두고, 나머지는 관계가 많은 묶음부터 넣을 수 있는 첫 다이어그램에 채운다
	slices.SortStableFunc(parts, func(a, b *erdPart) int {
		switch {
		case a.piece != "" && b.piece != "":
			return 0
		case a.piece != "":
			return -1
		case b.piece != "":
			return 1
		}
		if c := len(b.rels) - len(a.rels); c != 0 {
			return c
		}
		return strings.Compare(s.DBType.Fold(a.first), s.DBType.Fold(b.first))
	})
	var diagrams [][]*erdPart
	for _, p := range parts {
		placed := false
		for i, d := range diagrams {
			nc := p.chars
			for _, q := range d {
				nc += q.chars
			}
			if p.piece == "" && d[0].piece == "" && nc <= erdMaxChars {
				diagrams[i] = append(d, p)
				placed = true
				break
			}
		}
		if !placed {
			diagrams = append(diagrams, []*erdPart{p})
		}
	}
	if len(diagrams) == 0 {
		diagrams = [][]*erdPart{{}}
	}

	out := make([]ERDDiagram, 0, len(diagrams))
	for i, d := range diagrams {
		dg := ERDDiagram{}
		for _, p := range d {
			dg.Tables += p.tables
			dg.Rels += len(p.rels)
		}
		switch {
		case len(diagrams) == 1:
			dg.Title = fmt.Sprintf("테이블 %d개, 관계 %d개", dg.Tables, dg.Rels)
		case d[0].piece != "":
			dg.Title = fmt.Sprintf("%s 묶음 %s (관계가 많아 나눔), 테이블 %d개, 관계 %d개", d[0].first, d[0].piece, dg.Tables, dg.Rels)
		default:
			dg.Title = fmt.Sprintf("%s 등 테이블 %d개, 관계 %d개", d[0].first, dg.Tables, dg.Rels)
		}
		var b strings.Builder
		if title != "" {
			fmt.Fprintf(&b, "%%%% %s\n", oneLine(title))
		}
		if len(diagrams) > 1 {
			fmt.Fprintf(&b, "%%%% 다이어그램 %d/%d: %s\n", i+1, len(diagrams), dg.Title)
		}
		writeDiagram(&b, d)
		dg.Code = b.String()
		out = append(out, dg)
	}
	return out
}

func writeDiagram(b *strings.Builder, parts []*erdPart) {
	b.WriteString("erDiagram\n    " + erdDirection + "\n")
	for _, p := range parts {
		for _, l := range slices.Concat(p.rels, p.notes) {
			b.WriteString("    " + l + "\n")
		}
	}
	for _, p := range parts {
		for _, blk := range p.blocks {
			for _, l := range strings.Split(blk, "\n") {
				b.WriteString("    " + l + "\n")
			}
		}
	}
}

// 컬럼 블록 (들여쓰기 없이). 테이블 설명은 주석으로 앞에 둔다.
func entityBlock(s *entity.Schema, t *entity.Table) string {
	var lines []string
	if t.Comment != "" {
		lines = append(lines, fmt.Sprintf("%%%% %s: %s", t.Name, oneLine(t.Comment)))
	}
	if len(t.Columns) == 0 {
		return strings.Join(append(lines, entityName(t.Name)), "\n")
	}
	lines = append(lines, entityName(t.Name)+" {")
	uks := uniqueKeys(t)
	for i, c := range t.Columns {
		var keys []string
		if t.PrimaryKey != nil && contains(s, t.PrimaryKey.Columns, c.Name) {
			keys = append(keys, "PK")
		}
		if slices.ContainsFunc(t.Constraints, func(con *entity.Constraint) bool {
			return con.Type == entity.ConForeign && contains(s, con.Columns, c.Name)
		}) {
			keys = append(keys, "FK")
		}
		if slices.ContainsFunc(uks, func(u []string) bool { return contains(s, u, c.Name) }) {
			keys = append(keys, "UK")
		}
		name, comment := attrName(c.Name, i+1), c.Comment
		if name != c.Name { // 바꾼 이름이면 원래 이름을 설명 앞에 남긴다
			comment = strings.TrimSuffix(c.Name+": "+comment, ": ")
		}
		line := "    " + attrType(c.Type) + " " + name
		if len(keys) > 0 {
			line += " " + strings.Join(keys, ", ")
		}
		if comment != "" {
			line += " " + quote(comment)
		}
		lines = append(lines, line)
	}
	return strings.Join(append(lines, "}"), "\n")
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
