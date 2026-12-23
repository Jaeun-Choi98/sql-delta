package diffservice

import (
	"regexp"
	"strings"

	"sqldelta/internal/repository/entity"
)

// 정규화 결과: 비교용 문자열과 참조 식별자 집합
type normalized struct {
	text string
	refs map[string]bool // 본문에 등장한 식별자(소문자). 코드 객체 의존성 추정에 사용
}

// SQL/코드 본문을 비교용으로 정규화한다.
//   - 주석 제거 (--, /* */, maria 는 # 포함)
//   - 공백 차이 제거: 토큰 단위로 나눈 뒤 공백 하나로 연결
//   - 문자열 리터럴 외의 대소문자 무시, 식별자 인용부호(`, oracle 단순 대문자 "X", postgres 단순 소문자 "x") 제거
//   - 자기 스키마 한정자(schema.) 제거, 끝의 ; 와 / 제거
func normalize(sql string, dbType entity.DBType, schema string) normalized {
	tokens := tokenize(sql, dbType)

	schemaKey := strings.ToLower(schema)
	out := make([]string, 0, len(tokens))
	refs := map[string]bool{}
	for i := 0; i < len(tokens); i++ {
		t := tokens[i]
		if t.ident && schemaKey != "" && t.text == schemaKey && i+1 < len(tokens) && tokens[i+1].text == "." {
			i++ // schema. 건너뜀
			continue
		}
		if t.ident {
			refs[t.text] = true
		}
		out = append(out, t.text)
	}
	for len(out) > 0 && (out[len(out)-1] == ";" || out[len(out)-1] == "/") {
		out = out[:len(out)-1]
	}
	return normalized{text: strings.Join(out, " "), refs: refs}
}

// 단일 식(기본값, CHECK, 계산 컬럼 등) 비교용
func normExpr(expr string, dbType entity.DBType) string {
	n := normalize(expr, dbType, "")
	// 바깥 괄호 한 겹 차이는 무시: (a > 0) == a > 0
	for strings.HasPrefix(n.text, "( ") && strings.HasSuffix(n.text, " )") && balanced(n.text[2:len(n.text)-2]) {
		n.text = n.text[2 : len(n.text)-2]
	}
	return n.text
}

func balanced(s string) bool {
	depth := 0
	for _, f := range strings.Fields(s) {
		switch f {
		case "(":
			depth++
		case ")":
			depth--
			if depth < 0 {
				return false
			}
		}
	}
	return depth == 0
}

type token struct {
	text  string
	ident bool
}

func tokenize(s string, dbType entity.DBType) []token {
	var tokens []token
	maria := dbType == entity.Maria
	oracle := dbType.OracleLike()
	postgres := dbType == entity.Postgres
	n := len(s)

	isWord := func(c byte) bool {
		return c == '_' || (c == '$' && !postgres) || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' ||
			c >= 0x80 || (oracle && (c == '#' || c == '@'))
	}

	for i := 0; i < n; {
		c := s[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f':
			i++

		case c == '-' && i+1 < n && s[i+1] == '-', maria && c == '#':
			for i < n && s[i] != '\n' {
				i++
			}

		case c == '/' && i+1 < n && s[i+1] == '*':
			end := strings.Index(s[i+2:], "*/")
			if end < 0 {
				i = n
			} else {
				i += end + 4
			}

		case postgres && c == '$' && reDollarTag.MatchString(s[i:]):
			// 함수 본문을 감싸는 $$, $function$. 안쪽은 일반 코드로 나눈다
			tag := reDollarTag.FindString(s[i:])
			tokens = append(tokens, token{text: tag})
			i += len(tag)

		case oracle && (c == 'q' || c == 'Q') && i+2 < n && s[i+1] == '\'':
			// oracle q'[...]' 리터럴
			open := s[i+2]
			closeCh := map[byte]byte{'[': ']', '{': '}', '(': ')', '<': '>'}[open]
			if closeCh == 0 {
				closeCh = open
			}
			end := strings.Index(s[i+3:], string(closeCh)+"'")
			if end < 0 {
				end = n - i - 3
			} else {
				end += 2
			}
			stop := min(i+3+end, n)
			tokens = append(tokens, token{text: s[i:stop]})
			i = stop

		case c == '\'' || (maria && c == '"'):
			j := scanQuoted(s, i, c, maria)
			tokens = append(tokens, token{text: s[i:j]})
			i = j

		case c == '`' || (!maria && c == '"'):
			j := scanQuoted(s, i, c, false)
			inner := s[i+1 : max(i+1, j-1)]
			if c == '`' || oracle && isPlainUpper(inner) || postgres && isPlainLower(inner) {
				// `col`, oracle "COL", postgres "col" 은 인용부호 없는 식별자와 같다
				tokens = append(tokens, token{text: strings.ToLower(inner), ident: true})
			} else {
				tokens = append(tokens, token{text: s[i:j], ident: true})
			}
			i = j

		case isWord(c):
			j := i
			for j < n && isWord(s[j]) {
				j++
			}
			tokens = append(tokens, token{text: strings.ToLower(s[i:j]), ident: true})
			i = j

		default:
			tokens = append(tokens, token{text: string(c)})
			i++
		}
	}
	return tokens
}

// 시작 인용부호 위치 i 부터 닫는 인용부호 다음 위치를 돌려준다. 같은 문자 두 번은 이스케이프.
func scanQuoted(s string, i int, q byte, backslash bool) int {
	j := i + 1
	for j < len(s) {
		if backslash && s[j] == '\\' {
			j += 2
			continue
		}
		if s[j] == q {
			if j+1 < len(s) && s[j+1] == q {
				j += 2
				continue
			}
			return j + 1
		}
		j++
	}
	return len(s)
}

var (
	reDollarTag  = regexp.MustCompile(`^\$([A-Za-z_][A-Za-z0-9_]*)?\$`)
	rePlainLower = regexp.MustCompile(`^[a-z_][a-z0-9_]*$`)
)

func isPlainLower(s string) bool { return rePlainLower.MatchString(s) }

func isPlainUpper(s string) bool {
	if s == "" || s[0] < 'A' || s[0] > 'Z' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_' || c == '$' || c == '#') {
			return false
		}
	}
	return true
}
