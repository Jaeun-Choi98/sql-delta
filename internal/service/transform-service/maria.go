package transformservice

// CREATE/ALTER 뒤에서 종류 키워드를 찾을 때까지 건너뛸 수 있는 최대 토큰 수 (DEFINER=`a`@`b`, ALGORITHM=... 등)
const mariaMaxModifiers = 16

var mariaKinds = map[string]bool{
	"TABLE": true, "INDEX": true, "VIEW": true, "PROCEDURE": true, "FUNCTION": true,
	"TRIGGER": true, "EVENT": true, "SEQUENCE": true,
}

func (t *transformer) mariaStatement(s *statement) {
	switch s.word(0) {
	case "CREATE":
		t.mariaCreate(s)
	case "ALTER":
		t.mariaAlter(s)
	case "DROP":
		t.mariaDrop(s)
	case "USE":
		t.sawUse = true
		if t.opt.Schema != "" && s.isIdent(1) {
			t.replace(s.tok(1), t.schemaText(s.tok(1)))
		}
	case "TRUNCATE":
		t.qualifyAt(s, s.skip(1, "TABLE"))
	case "RENAME":
		// RENAME TABLE a TO b [, c TO d]
		if s.word(1) != "TABLE" {
			return
		}
		for i := 2; i < s.n(); {
			i = t.qualifyAt(s, i)
			if s.word(i) != "TO" {
				return
			}
			i = t.qualifyAt(s, i+1)
			if !s.punct(i, ",") {
				return
			}
			i++
		}
	}
}

// 종류 키워드 위치. 못 찾으면 -1.
func mariaKind(s *statement, from int) int {
	for i := from; i < s.n() && i < from+mariaMaxModifiers; i++ {
		if mariaKinds[s.word(i)] {
			return i
		}
		if s.punct(i, "(") {
			return -1
		}
	}
	return -1
}

func (t *transformer) mariaCreate(s *statement) {
	k := mariaKind(s, 1)
	if k < 0 {
		return
	}
	i := skipIfExists(s, k+1)
	switch s.word(k) {
	case "TABLE":
		i = t.qualifyAt(s, i)
		if s.word(i) == "LIKE" {
			t.qualifyAt(s, i+1)
			return
		}
		if s.punct(i, "(") {
			if c := s.closeParen(i); c > 0 {
				t.references(s, i+1, c)
			}
		}
	case "INDEX":
		// 인덱스 이름에는 데이터베이스를 붙일 수 없다. ON 뒤 테이블만.
		for j := i; j < s.n() && j < i+4; j++ {
			if s.word(j) == "ON" {
				t.qualifyAt(s, j+1)
				return
			}
		}
	case "TRIGGER":
		next := t.qualifyAt(s, i)
		t.triggerTable(s, next, s.n())
	default:
		t.qualifyAt(s, i)
	}
}

func (t *transformer) mariaAlter(s *statement) {
	k := mariaKind(s, 1)
	if k < 0 {
		return
	}
	next := t.qualifyAt(s, skipIfExists(s, k+1))
	if s.word(k) == "TABLE" {
		t.references(s, next, s.n())
	}
}

func (t *transformer) mariaDrop(s *statement) {
	k := mariaKind(s, 1)
	if k < 0 {
		return
	}
	i := skipIfExists(s, k+1)
	switch s.word(k) {
	case "INDEX":
		// DROP INDEX [IF EXISTS] 이름 ON 테이블
		_, next := s.name(i)
		if s.word(next) == "ON" {
			t.qualifyAt(s, next+1)
		}
	case "TABLE", "VIEW", "SEQUENCE":
		// 여러 개를 쉼표로 나열할 수 있다
		for {
			i = t.qualifyAt(s, i)
			if !s.punct(i, ",") {
				return
			}
			i++
		}
	default:
		t.qualifyAt(s, i)
	}
}
