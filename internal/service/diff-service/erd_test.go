package diffservice

import (
	"fmt"
	"strings"
	"testing"

	"sqldelta/internal/repository/entity"
)

func TestERD(t *testing.T) {
	s := entity.NewSchema(entity.Oracle, "APP")
	s.Tables["DEPT"] = &entity.Table{
		Name: "DEPT", Comment: "부서",
		Columns:    []*entity.Column{{Name: "ID", Type: "NUMBER(10,0)"}, {Name: "NAME", Type: "VARCHAR2(100 BYTE)", Comment: `부서 "이름"`}},
		PrimaryKey: &entity.Constraint{Type: entity.ConPrimary, Columns: []string{"ID"}},
		Constraints: []*entity.Constraint{
			{Name: "UK_DEPT_NAME", Type: entity.ConUnique, Columns: []string{"NAME"}},
		},
	}
	s.Tables["EMP"] = &entity.Table{
		Name: "EMP",
		Columns: []*entity.Column{
			{Name: "ID", Type: "NUMBER"}, {Name: "DEPT_ID", Type: "NUMBER", Nullable: true}, {Name: "MGR#", Type: "NUMBER", Nullable: true},
		},
		PrimaryKey: &entity.Constraint{Type: entity.ConPrimary, Columns: []string{"ID"}},
		Constraints: []*entity.Constraint{
			{Name: "FK_EMP_DEPT", Type: entity.ConForeign, Columns: []string{"DEPT_ID"}, RefTable: "DEPT", RefColumns: []string{"ID"}},
			{Name: "FK_EMP_X", Type: entity.ConForeign, Columns: []string{"MGR#"}, RefSchema: "HR", RefTable: "PEOPLE"},
		},
	}
	// UNIQUE 인덱스(maria)로 1:1, 식 인덱스는 무시
	s.Tables["BADGE"] = &entity.Table{
		Name:    "BADGE",
		Columns: []*entity.Column{{Name: "EMP_ID", Type: "NUMBER"}, {Name: "CODE", Type: "VARCHAR2(10)"}},
		Indexes: []*entity.Index{
			{Name: "UX_BADGE_EMP", Unique: true, Columns: []string{"`EMP_ID`"}},
			{Name: "UX_BADGE_CODE", Unique: true, Columns: []string{`UPPER("CODE")`}},
		},
		Constraints: []*entity.Constraint{
			{Name: "FK_BADGE_EMP", Type: entity.ConForeign, Columns: []string{"EMP_ID"}, RefTable: "EMP", RefColumns: []string{"ID"}},
		},
	}
	// 1:1 식별 관계 (PK 가 곧 FK)
	s.Tables["EMP_DETAIL"] = &entity.Table{
		Name:       "EMP_DETAIL",
		Columns:    []*entity.Column{{Name: "EMP_ID", Type: "NUMBER"}, {Name: "MEMO", Type: "CLOB"}},
		PrimaryKey: &entity.Constraint{Type: entity.ConPrimary, Columns: []string{"EMP_ID"}},
		Constraints: []*entity.Constraint{
			{Name: "FK_DETAIL_EMP", Type: entity.ConForeign, Columns: []string{"EMP_ID"}, RefTable: "EMP", RefColumns: []string{"ID"}},
		},
	}
	s.Tables["한글 테이블"] = &entity.Table{Name: "한글 테이블", Columns: []*entity.Column{{Name: "값", Type: "enum('a','b')"}, {Name: "이름", Type: "int", Comment: "설명"}}}

	s.Tables["LOG"] = &entity.Table{Name: "LOG", Columns: []*entity.Column{{Name: "ID", Type: "NUMBER"}}}

	ds := ERD(s, "test", false)
	if len(ds) != 1 || ds[0].Tables != 6 || ds[0].Rels != 3 {
		t.Fatalf("want one diagram with 6 tables, 3 rels: %+v", ds)
	}
	got := ds[0].Code
	want := `%% test
erDiagram
    direction LR
    EMP ||..o| BADGE : "FK_BADGE_EMP"
    DEPT |o..o{ EMP : "FK_EMP_DEPT"
    EMP ||--o| EMP_DETAIL : "FK_DETAIL_EMP"
    %% EMP.FK_EMP_X -> HR.PEOPLE (다른 스키마 참조, 그리지 않음)
    LOG
    "한글 테이블"
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	// 컬럼, 인덱스는 넣지 않는다
	for _, no := range []string{" {\n", "PK", "UK", "NUMBER"} {
		if strings.Contains(got, no) {
			t.Errorf("unexpected %q in\n%s", no, got)
		}
	}
}

// 한도를 넘으면 FK 로 이어진 테이블끼리 묶어 나눈다
func TestERDSplit(t *testing.T) {
	old := erdMaxChars
	erdMaxChars = 100 // 관계선 한 줄 약 31자(들여쓰기 포함) → 관계 3개까지
	defer func() { erdMaxChars = old }()

	s := entity.NewSchema(entity.Maria, "app")
	fk := func(child, parent string) {
		t := s.Tables[child]
		t.Constraints = append(t.Constraints, &entity.Constraint{Name: "fk_" + child + "_" + parent, Type: entity.ConForeign, Columns: []string{"p"}, RefTable: parent})
	}
	for _, n := range []string{"a1", "a2", "a3", "b1", "b2", "c1", "c2", "c3", "c4", "c5", "c6", "z"} {
		s.Tables[n] = &entity.Table{Name: n, Columns: []*entity.Column{{Name: "p", Type: "int"}}}
	}
	fk("a2", "a1")
	fk("a3", "a1") // a 묶음: 관계 2
	fk("b2", "b1") // b 묶음: 관계 1
	for _, c := range []string{"c2", "c3", "c4", "c5", "c6"} {
		fk(c, "c1") // c 묶음: 관계 5 → 한도 3 이라 3 + 2 로 자른다
	}

	ds := ERD(s, "t", false)
	var titles []string
	for _, d := range ds {
		titles = append(titles, d.Title)
		body := 0
		for _, l := range strings.Split(d.Code, "\n") {
			if strings.HasPrefix(l, "    ") && l != "    "+erdDirection {
				body += len([]rune(l)) + 1
			}
		}
		if body > erdMaxChars {
			t.Errorf("diagram over limit (%d): %s", body, d.Code)
		}
		if !strings.Contains(d.Code, "erDiagram\n") {
			t.Errorf("no header: %s", d.Code)
		}
	}
	want := []string{
		"c1 묶음 1/2 (관계가 많아 나눔), 테이블 4개, 관계 3개",
		"c1 묶음 2/2 (관계가 많아 나눔), 테이블 3개, 관계 2개",
		"a1 등 테이블 6개, 관계 3개", // a 묶음(3) + b 묶음(2) + 관계 없는 z(1)
	}
	if strings.Join(titles, "|") != strings.Join(want, "|") {
		t.Fatalf("titles:\n%s\nwant:\n%s", strings.Join(titles, "\n"), strings.Join(want, "\n"))
	}
	if !strings.Contains(ds[0].Code, "%% 다이어그램 1/3: ") {
		t.Errorf("missing part header: %s", ds[0].Code)
	}
}

func TestERDColumns(t *testing.T) {
	s := entity.NewSchema(entity.Oracle, "APP")
	s.Tables["DEPT"] = &entity.Table{
		Name: "DEPT", Comment: "부서",
		Columns:     []*entity.Column{{Name: "ID", Type: "NUMBER(10,0)"}, {Name: "NAME", Type: "VARCHAR2(100 BYTE)", Comment: `부서 "이름"`}},
		PrimaryKey:  &entity.Constraint{Type: entity.ConPrimary, Columns: []string{"ID"}},
		Constraints: []*entity.Constraint{{Name: "UK_DEPT_NAME", Type: entity.ConUnique, Columns: []string{"NAME"}}},
	}
	s.Tables["EMP"] = &entity.Table{
		Name:       "EMP",
		Columns:    []*entity.Column{{Name: "ID", Type: "NUMBER"}, {Name: "DEPT_ID", Type: "NUMBER", Nullable: true}, {Name: "MGR#", Type: "NUMBER"}},
		PrimaryKey: &entity.Constraint{Type: entity.ConPrimary, Columns: []string{"ID"}},
		Constraints: []*entity.Constraint{
			{Name: "FK_EMP_DEPT", Type: entity.ConForeign, Columns: []string{"DEPT_ID"}, RefTable: "DEPT", RefColumns: []string{"ID"}},
		},
	}
	s.Tables["한글"] = &entity.Table{Name: "한글", Columns: []*entity.Column{{Name: "값", Type: "enum('a','b')"}, {Name: "이름", Type: "int", Comment: "설명"}}}

	ds := ERD(s, "", true)
	if len(ds) != 1 {
		t.Fatalf("want 1 diagram, got %d", len(ds))
	}
	got := ds[0].Code
	want := `erDiagram
    direction LR
    DEPT |o..o{ EMP : "FK_EMP_DEPT"
    %% DEPT: 부서
    DEPT {
        NUMBER(10_0) ID PK
        VARCHAR2(100_BYTE) NAME UK "부서 '이름'"
    }
    EMP {
        NUMBER ID PK
        NUMBER DEPT_ID FK
        NUMBER MGR_ "MGR#"
    }
    "한글" {
        enum(a_b) col1 "값"
        int col2 "이름: 설명"
    }
`
	if got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

// 컬럼 표시로 크기가 커지면 나누고, 자른 조각마다 필요한 테이블 정의를 넣는다
func TestERDColumnsSplit(t *testing.T) {
	old := erdMaxChars
	erdMaxChars = 300
	defer func() { erdMaxChars = old }()

	s := entity.NewSchema(entity.Maria, "app")
	s.Tables["hub"] = &entity.Table{Name: "hub", Columns: []*entity.Column{{Name: "id", Type: "int"}}}
	for i := 0; i < 6; i++ {
		n := fmt.Sprintf("child%d", i)
		s.Tables[n] = &entity.Table{Name: n, Columns: []*entity.Column{{Name: "id", Type: "int"}, {Name: "hub_id", Type: "int"}},
			Constraints: []*entity.Constraint{{Name: "fk_" + n, Type: entity.ConForeign, Columns: []string{"hub_id"}, RefTable: "hub"}}}
	}
	ds := ERD(s, "", true)
	if len(ds) < 2 {
		t.Fatalf("want split, got %d", len(ds))
	}
	rels := 0
	for _, d := range ds {
		rels += d.Rels
		if !strings.Contains(d.Code, "    hub {\n") {
			t.Errorf("each piece must define hub:\n%s", d.Code)
		}
		for i := 0; i < 6; i++ {
			n := fmt.Sprintf("child%d", i)
			if strings.Contains(d.Code, `: "fk_`+n+`"`) != strings.Contains(d.Code, "    "+n+" {") {
				t.Errorf("%s relation and definition must be in the same piece:\n%s", n, d.Code)
			}
		}
	}
	if rels != 6 {
		t.Fatalf("want 6 relations in total, got %d", rels)
	}
}
