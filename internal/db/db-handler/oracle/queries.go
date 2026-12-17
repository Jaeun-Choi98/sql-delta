package oracle

import (
	"embed"
	"strings"
)

// 카탈로그 조회 쿼리. queries/*.sql 을 바이너리에 포함한다.
// 파일은 DB 클라이언트에서 그대로 실행해 볼 수 있도록 주석과 끝의 ; 를 두고, 실행할 때 sqlText 로 뗀다.
var (
	// 쿼리 가이드(dbhandler.Queries)와 테스트에서 파일 전체를 읽는다
	//go:embed queries/*.sql
	QueryFS embed.FS

	//go:embed queries/column_comments.sql
	qColumnComments string
	//go:embed queries/columns.sql
	qColumns string
	//go:embed queries/constraint_columns.sql
	qConstraintColumns string
	//go:embed queries/constraint_indexes.sql
	qConstraintIndexes string
	//go:embed queries/constraints.sql
	qConstraints string
	//go:embed queries/foreign_key_refs.sql
	qForeignKeyRefs string
	//go:embed queries/identity_columns.sql
	qIdentityColumns string
	//go:embed queries/index_columns.sql
	qIndexColumns string
	//go:embed queries/indexes.sql
	qIndexes string
	//go:embed queries/jobs.sql
	qJobs string
	//go:embed queries/partition_keys.sql
	qPartitionKeys string
	//go:embed queries/partition_tables.sql
	qPartitionTables string
	//go:embed queries/partitions.sql
	qPartitions string
	//go:embed queries/sequences.sql
	qSequences string
	//go:embed queries/source.sql
	qSource string
	//go:embed queries/tables.sql
	qTables string
	//go:embed queries/view_columns.sql
	qViewColumns string
	//go:embed queries/views.sql
	qViews string
)

// 주석 줄과 끝의 ; 를 뗀다. (드라이버는 ; 를 받지 않고, go-ora 는 문장 첫 단어로 조회문을 판단한다)
func sqlText(q string) string {
	var b strings.Builder
	for _, line := range strings.Split(q, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		b.WriteString(line)
		b.WriteByte('\n')
	}
	return strings.TrimSuffix(strings.TrimSpace(b.String()), ";")
}
