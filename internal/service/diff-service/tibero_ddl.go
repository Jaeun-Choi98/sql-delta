package diffservice

// 티베로 DDL 은 oracle 과 같고, 참조 안내서에 없는 파티션 변경 구문만 쓰지 않는다.
type tiberoDialect struct {
	oracleDialect
}

func (t *tiberoDialect) partition(d *TableDiff) []stmt {
	if d.Source.Partition != nil && d.Partition.Repartition {
		return []stmt{t.warn("%s: 파티션 적용과 방식/키 변경은 자동 변환하지 않습니다. 테이블 재생성이 필요합니다", d.Name)}
	}
	if d.Source.Partition != nil && d.Partition.CountOnly {
		return []stmt{t.warn("%s: HASH 파티션 개수 변경은 자동 변환하지 않습니다 (%d개 → %d개)", d.Name,
			len(d.Target.Partition.Parts), len(d.Source.Partition.Parts))}
	}
	return t.oracleDialect.partition(d)
}
