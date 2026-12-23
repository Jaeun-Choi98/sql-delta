package diffservice

import (
	"sort"
	"strings"

	"sqldelta/internal/repository/entity"
)

// 위상 정렬. deps[a] = a 가 먼저 필요로 하는 항목들.
// 준비된 항목 중 (rank, 이름) 이 작은 것부터 내보낸다. 순환이 있으면 남은 항목을 rank 순으로 붙이고 cyclic=true.
func topoSort(items []string, deps map[string][]string, rank func(string) int) (ordered []string, cyclic []string) {
	in := map[string]bool{}
	for _, it := range items {
		in[it] = true
	}
	pending := map[string]int{}
	users := map[string][]string{}
	for _, it := range items {
		for _, d := range deps[it] {
			if d == it || !in[d] {
				continue
			}
			pending[it]++
			users[d] = append(users[d], it)
		}
	}

	less := func(a, b string) bool {
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		return a < b
	}

	var ready []string
	for _, it := range items {
		if pending[it] == 0 {
			ready = append(ready, it)
		}
	}
	done := map[string]bool{}
	for len(ready) > 0 {
		sort.Slice(ready, func(i, j int) bool { return less(ready[i], ready[j]) })
		cur := ready[0]
		ready = ready[1:]
		ordered = append(ordered, cur)
		done[cur] = true
		for _, u := range users[cur] {
			pending[u]--
			if pending[u] == 0 {
				ready = append(ready, u)
			}
		}
	}

	if len(ordered) < len(items) {
		for _, it := range items {
			if !done[it] {
				cyclic = append(cyclic, it)
			}
		}
		sort.Slice(cyclic, func(i, j int) bool { return less(cyclic[i], cyclic[j]) })
		ordered = append(ordered, cyclic...)
	}
	return ordered, cyclic
}

// 새 테이블을 FK 참조 순서로 정렬한다 (참조되는 테이블 먼저).
func orderTables(tables []*entity.Table, fold func(string) string) []*entity.Table {
	byKey := map[string]*entity.Table{}
	keys := make([]string, 0, len(tables))
	deps := map[string][]string{}
	for _, t := range tables {
		k := fold(t.Name)
		byKey[k] = t
		keys = append(keys, k)
		for _, c := range t.Constraints {
			if c.Type == entity.ConForeign && c.RefSchema == "" {
				deps[k] = append(deps[k], fold(c.RefTable))
			}
		}
	}
	ordered, _ := topoSort(keys, deps, func(string) int { return 0 })
	out := make([]*entity.Table, len(ordered))
	for i, k := range ordered {
		out[i] = byKey[k]
	}
	return out
}

// 코드 객체를 본문 참조 관계와 종류 우선순위로 정렬한다.
// 참조 관계는 본문 식별자에 다른 객체 이름이 나오는지로 추정한다.
func orderCodes(codes []*entity.CodeObject, src *entity.Schema, rank func(entity.CodeKind) int) ([]*entity.CodeObject, []string) {
	fold := src.DBType.Fold
	byKey := map[string]*entity.CodeObject{}
	byName := map[string][]string{} // 소문자 이름 → 키 목록
	keys := make([]string, 0, len(codes))
	for _, c := range codes {
		k := src.CodeKey(c.Kind, c.Name)
		byKey[k] = c
		keys = append(keys, k)
		if c.Kind == entity.KindTrigger && c.Table != "" {
			continue // postgres 트리거 이름은 다른 객체가 참조하지 않는다 (함수와 이름이 같은 경우가 많음)
		}
		name := strings.ToLower(c.BaseName())
		byName[name] = append(byName[name], k)
	}

	deps := map[string][]string{}
	for _, k := range keys {
		c := byKey[k]
		for ref := range normalize(c.DDL, src.DBType, src.Name).refs {
			for _, other := range byName[strings.ToLower(strings.Trim(ref, `"`))] {
				o := byKey[other]
				if fold(o.BaseName()) == fold(c.BaseName()) && c.Table == "" {
					// 같은 이름: 패키지 본문은 명세에 의존
					if c.Kind == entity.KindPackageBody && o.Kind == entity.KindPackage {
						deps[k] = append(deps[k], other)
					}
					continue
				}
				deps[k] = append(deps[k], other)
			}
		}
	}

	ordered, cyclic := topoSort(keys, deps, func(k string) int { return rank(byKey[k].Kind) })
	out := make([]*entity.CodeObject, len(ordered))
	for i, k := range ordered {
		out[i] = byKey[k]
	}
	names := make([]string, len(cyclic))
	for i, k := range cyclic {
		names[i] = string(byKey[k].Kind) + " " + byKey[k].Name
	}
	return out, names
}
