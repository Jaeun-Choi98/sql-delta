// Package transformservice 는 DDL 스크립트에 테이블스페이스(oracle)와 스키마 식별자를 넣는다.
// 문장 전체를 해석하지 않고, 토큰 단위로 지원하는 DDL 의 머리 부분만 고친다.
package transformservice

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type tokKind int

const (
	tSpace     tokKind = iota // 공백, 줄바꿈
	tComment                  // -- ..., /* ... */, # ... (maria)
	tWord                     // 따옴표 없는 식별자/키워드/숫자
	tQuoted                   // "ident" (oracle), `ident` (maria)
	tString                   // 문자열 리터럴
	tPunct                    // ( ) , . ; 등 한 글자
	tDelim                    // 문장 끝 (maria: 현재 DELIMITER, oracle: ; 또는 / 줄)
	tDirective                // maria DELIMITER 줄, oracle SQL*Plus 명령 줄
)

type token struct {
	kind       tokKind
	text       string
	start, end int // 원문 바이트 위치
	depth      int // 문장 안의 괄호 깊이 ( '(' 와 ')' 는 바깥 깊이 )
}

type lexer struct {
	src    string
	pos    int
	oracle bool
	toks   []token

	// maria: DELIMITER 지시문으로 바뀌는 문장 종결자
	delim  string
	inStmt bool // 현재 문장에 의미 있는 토큰이 나왔는지
}

func (l *lexer) emit(kind tokKind, start int) {
	l.toks = append(l.toks, token{kind: kind, text: l.src[start:l.pos], start: start, end: l.pos})
}

func (l *lexer) peek(off int) byte {
	if l.pos+off < len(l.src) {
		return l.src[l.pos+off]
	}
	return 0
}

func isWordRune(r rune) bool {
	return r == '_' || r == '$' || r == '#' || unicode.IsLetter(r) || unicode.IsDigit(r)
}

// 따옴표 문자열/식별자: 같은 따옴표 두 번은 이스케이프. maria 는 백슬래시 이스케이프도 처리한다.
func (l *lexer) quoted(q byte, backslash bool) {
	l.pos++
	for l.pos < len(l.src) {
		c := l.src[l.pos]
		switch {
		case backslash && c == '\\':
			l.pos += 2
			continue
		case c == q && l.peek(1) == q:
			l.pos += 2
			continue
		case c == q:
			l.pos++
			return
		}
		l.pos++
	}
}

// oracle q'[...]' 문자열
func (l *lexer) qQuote() {
	l.pos += 2 // q'
	if l.pos >= len(l.src) {
		return
	}
	open := l.src[l.pos]
	closeCh := map[byte]byte{'[': ']', '(': ')', '{': '}', '<': '>'}[open]
	if closeCh == 0 {
		closeCh = open
	}
	l.pos++
	for l.pos < len(l.src) {
		if l.src[l.pos] == closeCh && l.peek(1) == '\'' {
			l.pos += 2
			return
		}
		l.pos++
	}
}

func (l *lexer) lineEnd() int {
	if i := strings.IndexByte(l.src[l.pos:], '\n'); i >= 0 {
		return l.pos + i
	}
	return len(l.src)
}

// 토큰 하나를 읽는다. 문장 경계 판단은 split 이 한다.
func (l *lexer) next() {
	start := l.pos
	c := l.src[l.pos]
	switch {
	case c == ' ' || c == '\t' || c == '\r' || c == '\n':
		for l.pos < len(l.src) && strings.IndexByte(" \t\r\n", l.src[l.pos]) >= 0 {
			l.pos++
		}
		l.emit(tSpace, start)
	case c == '-' && l.peek(1) == '-', !l.oracle && c == '#':
		l.pos = l.lineEnd()
		l.emit(tComment, start)
	case c == '/' && l.peek(1) == '*':
		if i := strings.Index(l.src[l.pos+2:], "*/"); i >= 0 {
			l.pos += i + 4
		} else {
			l.pos = len(l.src)
		}
		l.emit(tComment, start)
	case c == '\'':
		l.quoted('\'', !l.oracle)
		l.emit(tString, start)
	case c == '"' && l.oracle, c == '`' && !l.oracle:
		l.quoted(c, false)
		l.emit(tQuoted, start)
	case c == '"':
		l.quoted('"', true) // maria: 큰따옴표는 문자열
		l.emit(tString, start)
	case l.oracle && (c == 'q' || c == 'Q') && l.peek(1) == '\'':
		l.qQuote()
		l.emit(tString, start)
	case l.oracle && (c == 'n' || c == 'N') && (l.peek(1) == 'q' || l.peek(1) == 'Q') && l.peek(2) == '\'':
		l.pos++
		l.qQuote()
		l.emit(tString, start)
	default:
		r, size := utf8.DecodeRuneInString(l.src[l.pos:])
		if isWordRune(r) {
			for l.pos < len(l.src) {
				if l.pos > start && !l.oracle && l.delim != ";" && strings.HasPrefix(l.src[l.pos:], l.delim) {
					break // END$$ 처럼 종결자가 붙어 있는 경우
				}
				r, size = utf8.DecodeRuneInString(l.src[l.pos:])
				if !isWordRune(r) {
					break
				}
				l.pos += size
			}
			l.emit(tWord, start)
			return
		}
		l.pos += size
		l.emit(tPunct, start)
	}
}

// 줄의 시작부터 현재 위치까지 공백뿐인지
func atLineStart(src string, pos int) bool {
	for i := pos - 1; i >= 0; i-- {
		switch src[i] {
		case '\n':
			return true
		case ' ', '\t', '\r':
		default:
			return false
		}
	}
	return true
}

// 현재 위치부터 줄 끝까지 공백뿐인지
func restOfLineBlank(src string, pos int) bool {
	for i := pos; i < len(src); i++ {
		switch src[i] {
		case '\n':
			return true
		case ' ', '\t', '\r':
		default:
			return false
		}
	}
	return true
}

// 전체를 토큰으로 나눈다. maria 는 DELIMITER 지시문과 종결자(tDelim)를 여기서 처리한다.
func lex(src string, oracle bool) []token {
	l := &lexer{src: src, oracle: oracle, delim: ";"}
	for l.pos < len(l.src) {
		if !oracle {
			if !l.inStmt && atLineStart(src, l.pos) && hasWordPrefix(src[l.pos:], "DELIMITER") {
				start := l.pos
				l.pos = l.lineEnd()
				l.emit(tDirective, start)
				if f := strings.Fields(src[start:l.pos]); len(f) >= 2 {
					l.delim = f[1]
				}
				continue
			}
			if strings.HasPrefix(src[l.pos:], l.delim) {
				start := l.pos
				l.pos += len(l.delim)
				l.emit(tDelim, start)
				l.inStmt = false
				continue
			}
		}
		l.next()
		if k := l.toks[len(l.toks)-1].kind; k != tSpace && k != tComment {
			l.inStmt = true
		}
	}
	return l.toks
}

func hasWordPrefix(s, word string) bool {
	if len(s) < len(word) || !strings.EqualFold(s[:len(word)], word) {
		return false
	}
	return len(s) == len(word) || s[len(word)] == ' ' || s[len(word)] == '\t'
}
