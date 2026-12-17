package transformservice

import "strings"

type statement struct {
	toks []token
	sig  []int // 공백/주석을 뺀 토큰 위치
}

// SQL*Plus 명령: 줄 끝에서 끝난다 (세미콜론 없음)
var sqlplusCommands = map[string]bool{
	"SET": true, "PROMPT": true, "REM": true, "REMARK": true, "SPOOL": true, "EXIT": true, "QUIT": true,
	"WHENEVER": true, "DEFINE": true, "UNDEFINE": true, "COLUMN": true, "COL": true, "TTITLE": true,
	"BTITLE": true, "SHOW": true, "CONNECT": true, "CONN": true, "DESC": true, "DESCRIBE": true,
	"EXEC": true, "EXECUTE": true, "HOST": true, "PAUSE": true, "ACCEPT": true, "VARIABLE": true,
	"VAR": true, "PRINT": true, "BREAK": true, "CLEAR": true, "START": true,
}

// 토큰을 문장으로 나눈다. 문장 사이의 공백/주석은 앞 문장에 붙지 않고 다음 문장 앞에 붙는다.
func split(toks []token, src string, oracle bool) []*statement {
	var out []*statement
	cur := &statement{}
	flush := func() {
		if len(cur.toks) > 0 {
			out = append(out, cur)
		}
		cur = &statement{}
	}
	add := func(t token) {
		cur.toks = append(cur.toks, t)
		if t.kind != tSpace && t.kind != tComment {
			cur.sig = append(cur.sig, len(cur.toks)-1)
		}
	}

	for i := 0; i < len(toks); i++ {
		t := toks[i]
		if !oracle {
			add(t)
			if t.kind == tDelim || t.kind == tDirective {
				flush()
			}
			continue
		}

		// oracle: 줄에 / 만 있으면 문장(또는 PL/SQL 블록) 끝
		if t.kind == tPunct && t.text == "/" && atLineStart(src, t.start) && restOfLineBlank(src, t.end) {
			t.kind = tDelim
			add(t)
			flush()
			continue
		}
		// SQL*Plus 명령은 줄 끝까지
		if len(cur.sig) == 0 && atLineStart(src, t.start) &&
			(t.kind == tWord && sqlplusCommands[strings.ToUpper(t.text)] || t.kind == tPunct && t.text == "@") {
			t.kind = tDirective
			add(t)
			for i+1 < len(toks) && !(toks[i+1].kind == tSpace && strings.Contains(toks[i+1].text, "\n")) {
				i++
				add(toks[i])
			}
			flush()
			continue
		}
		add(t)
		if t.kind == tPunct && t.text == ";" && !cur.isPLSQL() {
			cur.toks[len(cur.toks)-1].kind = tDelim
			flush()
		}
	}
	flush()

	for _, s := range out {
		depth := 0
		for i := range s.toks {
			if s.toks[i].kind == tPunct && s.toks[i].text == ")" && depth > 0 {
				depth--
			}
			s.toks[i].depth = depth
			if s.toks[i].kind == tPunct && s.toks[i].text == "(" {
				depth++
			}
		}
	}
	return out
}

// / 줄로 끝나는 PL/SQL 단위인지 (oracle)
func (s *statement) isPLSQL() bool {
	i := 0
	switch s.word(0) {
	case "DECLARE", "BEGIN":
		return true
	case "CREATE":
		i = 1
	default:
		return false
	}
	if s.word(i) == "OR" && s.word(i+1) == "REPLACE" {
		i += 2
	}
	for s.word(i) == "EDITIONABLE" || s.word(i) == "NONEDITIONABLE" {
		i++
	}
	switch s.word(i) {
	case "PROCEDURE", "FUNCTION", "PACKAGE", "TRIGGER", "TYPE", "LIBRARY", "JAVA":
		return true
	}
	return false
}

func (s *statement) n() int { return len(s.sig) }

func (s *statement) tok(i int) *token {
	if i < 0 || i >= len(s.sig) {
		return nil
	}
	return &s.toks[s.sig[i]]
}

// i 번째 의미 토큰이 따옴표 없는 단어면 대문자로, 아니면 ""
func (s *statement) word(i int) string {
	if t := s.tok(i); t != nil && t.kind == tWord {
		return strings.ToUpper(t.text)
	}
	return ""
}

func (s *statement) punct(i int, p string) bool {
	t := s.tok(i)
	return t != nil && t.kind == tPunct && t.text == p
}

func (s *statement) isIdent(i int) bool {
	t := s.tok(i)
	return t != nil && (t.kind == tWord || t.kind == tQuoted)
}

// 여는 괄호 i 와 짝이 되는 닫는 괄호 위치. 없으면 -1.
func (s *statement) closeParen(i int) int {
	d := s.tok(i).depth
	for j := i + 1; j < s.n(); j++ {
		if s.punct(j, ")") && s.tok(j).depth == d {
			return j
		}
	}
	return -1
}

// i 부터 a.b.c 형태의 이름. 이름 조각 위치와 다음 위치를 돌려준다.
func (s *statement) name(i int) ([]int, int) {
	if !s.isIdent(i) {
		return nil, i
	}
	parts := []int{i}
	i++
	for s.punct(i, ".") && s.isIdent(i+1) && s.tok(i).start == s.tok(i-1).end {
		parts = append(parts, i+1)
		i += 2
	}
	return parts, i
}

// 다음 단어들이 순서대로 나오면 그 뒤 위치, 아니면 i
func (s *statement) skip(i int, words ...string) int {
	for k, w := range words {
		if s.word(i+k) != w {
			return i
		}
	}
	return i + len(words)
}
