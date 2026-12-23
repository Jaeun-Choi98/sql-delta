# 카탈로그 조회 쿼리

> 이 파일은 `internal/repository/repo/{maria,oracle,postgres,tibero}/queries/*.sql` 에서 자동으로 만듭니다. 직접 고치지 마십시오.
> 쿼리나 설명을 바꾸려면 .sql 파일을 고친 뒤 `go generate ./internal/repository/repo` 를 실행합니다.

비교와 추출은 아래 쿼리로 스키마 정보를 읽습니다. 쿼리는 서버/CLI 바이너리에 포함되어 있고,
웹 화면의 "쿼리" 메뉴에서도 같은 내용을 볼 수 있습니다.

## 직접 실행하는 방법

- MariaDB: `?` 자리에 데이터베이스 이름을 문자열로 넣습니다. 예: `WHERE TABLE_SCHEMA = 'app'`
- Oracle: `:1`, `:2` 자리에 스키마(OWNER) 이름을 **대문자** 문자열로 넣습니다. 예: `WHERE OWNER = 'APP'`
  `ALL_*` 뷰는 접속한 계정이 접근할 수 있는 객체만 보여 주므로, 도구와 같은 계정으로 실행해야 같은 결과가 나옵니다.
- Tibero: `?` 자리에 스키마(OWNER) 이름을 **대문자** 문자열로 넣습니다. 예: `WHERE OWNER = 'APP'`
- PostgreSQL: `$1` 자리에 스키마 이름을 문자열로 넣습니다. 예: `WHERE n.nspname = 'public'`
  먼저 `SET search_path TO 스키마;` 를 실행해야 정의에 나오는 자기 스키마 이름이 도구와 같이 생략됩니다.
- `%s` 가 있는 쿼리는 식별자를 넣는 형식입니다. 각 쿼리의 안내를 따라 값을 바꿔 넣습니다.

## MariaDB

### 1. 테이블과 시퀀스 목록, 테이블 코멘트

`tables.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT TABLE_NAME, TABLE_TYPE, TABLE_COMMENT
  FROM information_schema.TABLES
 WHERE TABLE_SCHEMA = ? AND TABLE_TYPE IN ('BASE TABLE', 'SEQUENCE');
```

### 2. 컬럼 정의 (타입, NULL, 기본값, auto_increment, 가상 컬럼, 코멘트)

`columns.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT TABLE_NAME, COLUMN_NAME, COLUMN_TYPE, IS_NULLABLE, COLUMN_DEFAULT,
       EXTRA, COLUMN_COMMENT, IS_GENERATED, GENERATION_EXPRESSION
  FROM information_schema.COLUMNS
 WHERE TABLE_SCHEMA = ?
 ORDER BY TABLE_NAME, ORDINAL_POSITION;
```

### 3. 인덱스와 PK/UNIQUE (컬럼 순서, prefix 길이, 정렬)

`indexes.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT TABLE_NAME, INDEX_NAME, NON_UNIQUE, COLUMN_NAME, SUB_PART, INDEX_TYPE, COLLATION
  FROM information_schema.STATISTICS
 WHERE TABLE_SCHEMA = ?
 ORDER BY TABLE_NAME, INDEX_NAME, SEQ_IN_INDEX;
```

### 4. 외래키 (참조 테이블/컬럼, ON UPDATE/DELETE)

`foreign_keys.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT k.TABLE_NAME, k.CONSTRAINT_NAME, k.COLUMN_NAME,
       k.REFERENCED_TABLE_SCHEMA, k.REFERENCED_TABLE_NAME, k.REFERENCED_COLUMN_NAME,
       r.UPDATE_RULE, r.DELETE_RULE
  FROM information_schema.KEY_COLUMN_USAGE k
  JOIN information_schema.REFERENTIAL_CONSTRAINTS r
    ON r.CONSTRAINT_SCHEMA = k.CONSTRAINT_SCHEMA
   AND r.TABLE_NAME = k.TABLE_NAME
   AND r.CONSTRAINT_NAME = k.CONSTRAINT_NAME
 WHERE k.TABLE_SCHEMA = ? AND k.REFERENCED_TABLE_NAME IS NOT NULL
 ORDER BY k.TABLE_NAME, k.CONSTRAINT_NAME, k.ORDINAL_POSITION;
```

### 5. CHECK 제약

`checks.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT TABLE_NAME, CONSTRAINT_NAME, CHECK_CLAUSE
  FROM information_schema.CHECK_CONSTRAINTS
 WHERE CONSTRAINT_SCHEMA = ?
 ORDER BY TABLE_NAME, CONSTRAINT_NAME;
```

### 6. 파티션 (방식, 키 식, 경계값)

`partitions.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT TABLE_NAME, PARTITION_NAME, PARTITION_METHOD, PARTITION_EXPRESSION,
       PARTITION_DESCRIPTION, SUBPARTITION_METHOD
  FROM information_schema.PARTITIONS
 WHERE TABLE_SCHEMA = ? AND PARTITION_NAME IS NOT NULL
   AND (SUBPARTITION_ORDINAL_POSITION IS NULL OR SUBPARTITION_ORDINAL_POSITION = 1)
 ORDER BY TABLE_NAME, PARTITION_ORDINAL_POSITION;
```

### 7. 뷰/프로시저/함수/트리거/이벤트 정의, LIST 파티션 테이블의 DEFAULT 파티션 확인

`show_create.sql`  
치환: 순서대로 종류(TABLE, VIEW, PROCEDURE, FUNCTION, TRIGGER, EVENT), `스키마`, `객체 이름`

```sql
SHOW CREATE %s %s.%s;
```

### 8. 시퀀스 하나의 설정 (시퀀스마다 실행)

`sequence.sql`  
치환: %s.%s = `스키마`.`시퀀스` (식별자라 바인드 대신 문자열로 넣음)

```sql
SELECT start_value, minimum_value, maximum_value, increment, cache_size, cycle_option
FROM %s.%s;
```

### 9. 프로시저/함수 목록 (정의는 show_create.sql)

`routines.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT ROUTINE_NAME, ROUTINE_TYPE
  FROM information_schema.ROUTINES
 WHERE ROUTINE_SCHEMA = ? AND ROUTINE_TYPE IN ('PROCEDURE', 'FUNCTION');
```

### 10. 뷰 목록 (정의는 show_create.sql)

`views.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT TABLE_NAME
FROM information_schema.VIEWS
WHERE TABLE_SCHEMA = ?;
```

### 11. 트리거 목록 (정의는 show_create.sql)

`triggers.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT TRIGGER_NAME
FROM information_schema.TRIGGERS
WHERE TRIGGER_SCHEMA = ?;
```

### 12. 이벤트 목록 (정의는 show_create.sql)

`events.sql`  
바인드: ? = 스키마(데이터베이스) 이름

```sql
SELECT EVENT_NAME
FROM information_schema.EVENTS
WHERE EVENT_SCHEMA = ?;
```

## Oracle

### 1. 테이블 목록과 코멘트 (materialized view, 휴지통 제외)

`tables.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT t.TABLE_NAME, t.TEMPORARY, c.COMMENTS
  FROM ALL_TABLES t
  LEFT JOIN ALL_TAB_COMMENTS c ON c.OWNER = t.OWNER AND c.TABLE_NAME = t.TABLE_NAME
 WHERE t.OWNER = :1
   AND t.NESTED = 'NO' AND t.SECONDARY = 'N' AND t.DROPPED = 'NO'
   AND (t.IOT_TYPE IS NULL OR t.IOT_TYPE = 'IOT')
   AND NOT EXISTS (SELECT 1 FROM ALL_MVIEWS m WHERE m.OWNER = t.OWNER AND m.MVIEW_NAME = t.TABLE_NAME);
```

### 2. 컬럼 정의 (타입, 길이, NULL, 기본값, 가상 컬럼)

`columns.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, COLUMN_NAME, DATA_TYPE, DATA_LENGTH, DATA_PRECISION, DATA_SCALE,
       CHAR_LENGTH, CHAR_USED, NULLABLE, DATA_DEFAULT, VIRTUAL_COLUMN
  FROM ALL_TAB_COLS
 WHERE OWNER = :1 AND HIDDEN_COLUMN = 'NO'
 ORDER BY TABLE_NAME, COLUMN_ID;
```

### 3. 컬럼 코멘트

`column_comments.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, COLUMN_NAME, COMMENTS FROM ALL_COL_COMMENTS
 WHERE OWNER = :1 AND COMMENTS IS NOT NULL;
```

### 4. IDENTITY 컬럼 (12c 이상. 11g 는 뷰가 없어 건너뜀)

`identity_columns.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, COLUMN_NAME, GENERATION_TYPE FROM ALL_TAB_IDENTITY_COLS WHERE OWNER = :1;
```

### 5. PK/UNIQUE/CHECK/FK 제약

`constraints.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, CONSTRAINT_NAME, CONSTRAINT_TYPE, SEARCH_CONDITION, DELETE_RULE, GENERATED
  FROM ALL_CONSTRAINTS
 WHERE OWNER = :1 AND CONSTRAINT_TYPE IN ('P', 'U', 'R', 'C')
 ORDER BY TABLE_NAME, CONSTRAINT_NAME;
```

### 6. 제약조건 컬럼 순서

`constraint_columns.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT CONSTRAINT_NAME, COLUMN_NAME FROM ALL_CONS_COLUMNS
 WHERE OWNER = :1 ORDER BY CONSTRAINT_NAME, POSITION;
```

### 7. 외래키가 참조하는 테이블/컬럼

`foreign_key_refs.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT c.CONSTRAINT_NAME, r.OWNER, r.TABLE_NAME, rc.COLUMN_NAME
  FROM ALL_CONSTRAINTS c
  JOIN ALL_CONSTRAINTS r ON r.OWNER = c.R_OWNER AND r.CONSTRAINT_NAME = c.R_CONSTRAINT_NAME
  JOIN ALL_CONS_COLUMNS rc ON rc.OWNER = r.OWNER AND rc.CONSTRAINT_NAME = r.CONSTRAINT_NAME
 WHERE c.OWNER = :1 AND c.CONSTRAINT_TYPE = 'R'
 ORDER BY c.CONSTRAINT_NAME, rc.POSITION;
```

### 8. 인덱스 목록 (종류, UNIQUE, LOCAL 파티션 여부)

`indexes.sql`  
바인드: :1, :2 = 스키마(OWNER) 이름, 대문자

```sql
SELECT i.TABLE_NAME, i.INDEX_NAME, i.INDEX_TYPE, i.UNIQUENESS, i.GENERATED, p.LOCALITY
  FROM ALL_INDEXES i
  LEFT JOIN ALL_PART_INDEXES p ON p.OWNER = i.OWNER AND p.INDEX_NAME = i.INDEX_NAME
 WHERE i.OWNER = :1 AND i.TABLE_OWNER = :2
   AND i.INDEX_TYPE NOT IN ('LOB', 'IOT - TOP', 'CLUSTER')
 ORDER BY i.TABLE_NAME, i.INDEX_NAME;
```

### 9. 인덱스 컬럼 순서, 정렬, 함수 기반 인덱스 식

`index_columns.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT ic.INDEX_NAME, ic.COLUMN_NAME, ic.DESCEND, ie.COLUMN_EXPRESSION
  FROM ALL_IND_COLUMNS ic
  LEFT JOIN ALL_IND_EXPRESSIONS ie
    ON ie.INDEX_OWNER = ic.INDEX_OWNER AND ie.INDEX_NAME = ic.INDEX_NAME
   AND ie.COLUMN_POSITION = ic.COLUMN_POSITION
 WHERE ic.INDEX_OWNER = :1
 ORDER BY ic.INDEX_NAME, ic.COLUMN_POSITION;
```

### 10. PK/UNIQUE 제약이 쓰는 인덱스

`constraint_indexes.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT INDEX_NAME, TABLE_NAME, CONSTRAINT_NAME, CONSTRAINT_TYPE FROM ALL_CONSTRAINTS
 WHERE OWNER = :1 AND CONSTRAINT_TYPE IN ('P', 'U') AND INDEX_NAME IS NOT NULL;
```

### 11. 파티션 방식, 서브파티션 방식, INTERVAL

`partition_tables.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, PARTITIONING_TYPE, SUBPARTITIONING_TYPE, INTERVAL
  FROM ALL_PART_TABLES WHERE OWNER = :1;
```

### 12. 파티션 키 컬럼

`partition_keys.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT NAME, COLUMN_NAME FROM ALL_PART_KEY_COLUMNS
 WHERE OWNER = :1 AND OBJECT_TYPE = 'TABLE' ORDER BY NAME, COLUMN_POSITION;
```

### 13. 파티션별 경계값 (INTERVAL 로 자동 생성된 파티션 포함)

`partitions.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, PARTITION_NAME, HIGH_VALUE, INTERVAL
  FROM ALL_TAB_PARTITIONS WHERE TABLE_OWNER = :1
 ORDER BY TABLE_NAME, PARTITION_POSITION;
```

### 14. 시퀀스 (LAST_NUMBER 를 시작값으로 사용)

`sequences.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT SEQUENCE_NAME, TO_CHAR(MIN_VALUE), TO_CHAR(MAX_VALUE), TO_CHAR(INCREMENT_BY),
       CYCLE_FLAG, TO_CHAR(CACHE_SIZE), TO_CHAR(LAST_NUMBER)
  FROM ALL_SEQUENCES
 WHERE SEQUENCE_OWNER = :1 AND SEQUENCE_NAME NOT LIKE 'ISEQ$$%';
```

### 15. 뷰 쿼리

`views.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT VIEW_NAME, TEXT FROM ALL_VIEWS WHERE OWNER = :1;
```

### 16. 뷰 컬럼 목록

`view_columns.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT c.TABLE_NAME, c.COLUMN_NAME
  FROM ALL_TAB_COLUMNS c
  JOIN ALL_VIEWS v ON v.OWNER = c.OWNER AND v.VIEW_NAME = c.TABLE_NAME
 WHERE c.OWNER = :1 ORDER BY c.TABLE_NAME, c.COLUMN_ID;
```

### 17. 프로시저/함수/패키지/트리거 본문

`source.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT TYPE, NAME, TEXT FROM ALL_SOURCE
 WHERE OWNER = :1 AND TYPE IN ('PROCEDURE', 'FUNCTION', 'PACKAGE', 'PACKAGE BODY', 'TRIGGER')
   AND NAME NOT LIKE 'BIN$%'
 ORDER BY TYPE, NAME, LINE;
```

### 18. DBMS_SCHEDULER 잡

`jobs.sql`  
바인드: :1 = 스키마(OWNER) 이름, 대문자

```sql
SELECT JOB_NAME, JOB_TYPE, JOB_ACTION, REPEAT_INTERVAL, ENABLED, COMMENTS,
       PROGRAM_NAME, SCHEDULE_NAME, NUMBER_OF_ARGUMENTS
  FROM ALL_SCHEDULER_JOBS WHERE OWNER = :1;
```

## PostgreSQL

### 1. 사용자 정의 타입 (ENUM, DOMAIN, 복합 타입)

`types.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT t.typtype::text, t.typname,
       CASE t.typtype
         WHEN 'd' THEN format_type(t.typbasetype, t.typtypmod)
              || COALESCE(' DEFAULT ' || t.typdefault, '')
              || CASE WHEN t.typnotnull THEN ' NOT NULL' ELSE '' END
              || COALESCE((SELECT string_agg(' CONSTRAINT ' || quote_ident(con.conname) || ' '
                                             || pg_get_constraintdef(con.oid), '' ORDER BY con.conname)
                             FROM pg_constraint con WHERE con.contypid = t.oid AND con.contype = 'c'), '')
         WHEN 'c' THEN (SELECT string_agg(quote_ident(a.attname) || ' ' || format_type(a.atttypid, a.atttypmod),
                                          ', ' ORDER BY a.attnum)
                          FROM pg_attribute a
                         WHERE a.attrelid = t.typrelid AND a.attnum > 0 AND NOT a.attisdropped)
       END,
       array_to_json(ARRAY(SELECT e.enumlabel::text FROM pg_enum e
                            WHERE e.enumtypid = t.oid ORDER BY e.enumsortorder))::text
  FROM pg_type t
  JOIN pg_namespace n ON n.oid = t.typnamespace
  LEFT JOIN pg_class c ON c.oid = t.typrelid
 WHERE n.nspname = $1 AND (t.typtype IN ('e', 'd') OR t.typtype = 'c' AND c.relkind = 'c')
   AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_type'::regclass AND d.objid = t.oid AND d.deptype = 'e')
 ORDER BY t.typname;
```

### 2. 테이블 목록, 코멘트, 파티션 키 (파티션 자식 테이블, 확장이 만든 테이블 제외)

`tables.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT c.relname, COALESCE(obj_description(c.oid, 'pg_class'), ''),
       CASE WHEN c.relkind = 'p' THEN pg_get_partkeydef(c.oid) ELSE '' END
  FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1 AND c.relkind IN ('r', 'p') AND NOT c.relispartition
   AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')
 ORDER BY c.relname;
```

### 3. 컬럼 정의 (타입, NULL, 기본값, IDENTITY, 계산 컬럼, 코멘트, 컬럼이 소유한 시퀀스)

`columns.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT c.relname, a.attname, format_type(a.atttypid, a.atttypmod), a.attnotnull,
       COALESCE(pg_get_expr(ad.adbin, ad.adrelid), ''), a.attidentity::text, a.attgenerated::text,
       COALESCE(col_description(c.oid, a.attnum), ''),
       COALESCE((SELECT s.relname
                   FROM pg_depend d
                   JOIN pg_class s ON s.oid = d.objid AND s.relkind = 'S' AND s.relnamespace = c.relnamespace
                  WHERE d.classid = 'pg_class'::regclass AND d.refclassid = 'pg_class'::regclass
                    AND d.refobjid = c.oid AND d.refobjsubid = a.attnum AND d.deptype = 'a'
                  ORDER BY s.relname LIMIT 1), '')
  FROM pg_attribute a
  JOIN pg_class c ON c.oid = a.attrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
  LEFT JOIN pg_attrdef ad ON ad.adrelid = a.attrelid AND ad.adnum = a.attnum
 WHERE n.nspname = $1 AND c.relkind IN ('r', 'p') AND NOT c.relispartition
   AND a.attnum > 0 AND NOT a.attisdropped
 ORDER BY c.relname, a.attnum;
```

### 4. PK/UNIQUE/CHECK/FK/EXCLUDE 제약

`constraints.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT c.relname, con.conname, con.contype::text, pg_get_constraintdef(con.oid),
       array_to_json(ARRAY(SELECT a.attname::text
                             FROM unnest(con.conkey) WITH ORDINALITY k(num, ord)
                             JOIN pg_attribute a ON a.attrelid = con.conrelid AND a.attnum = k.num
                            ORDER BY k.ord))::text,
       COALESCE(rn.nspname, ''), COALESCE(rc.relname, ''),
       array_to_json(ARRAY(SELECT a.attname::text
                             FROM unnest(con.confkey) WITH ORDINALITY k(num, ord)
                             JOIN pg_attribute a ON a.attrelid = con.confrelid AND a.attnum = k.num
                            ORDER BY k.ord))::text
  FROM pg_constraint con
  JOIN pg_class c ON c.oid = con.conrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
  LEFT JOIN pg_class rc ON rc.oid = con.confrelid
  LEFT JOIN pg_namespace rn ON rn.oid = rc.relnamespace
 WHERE n.nspname = $1 AND NOT c.relispartition
   AND con.contype IN ('p', 'u', 'c', 'f', 'x') AND con.conparentid = 0
 ORDER BY c.relname, con.conname;
```

### 5. 인덱스 (PK/UNIQUE/EXCLUDE 제약이 만든 인덱스 제외)

`indexes.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT c.relname, ic.relname, i.indisunique, am.amname,
       (SELECT string_agg(pg_get_indexdef(i.indexrelid, k, true), ', ' ORDER BY k)
          FROM generate_series(1, i.indnkeyatts::int) k),
       pg_get_indexdef(i.indexrelid, 0, true)
  FROM pg_index i
  JOIN pg_class ic ON ic.oid = i.indexrelid
  JOIN pg_am am ON am.oid = ic.relam
  JOIN pg_class c ON c.oid = i.indrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1 AND c.relkind IN ('r', 'p') AND NOT c.relispartition
   AND NOT EXISTS (SELECT 1 FROM pg_constraint con
                    WHERE con.conindid = i.indexrelid AND con.contype IN ('p', 'u', 'x'))
 ORDER BY c.relname, ic.relname;
```

### 6. 파티션 자식 테이블과 경계값 (마지막 컬럼이 true 면 서브파티션이 있음)

`partitions.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT p.relname, c.relname, pg_get_expr(c.relpartbound, c.oid), c.relkind = 'p'
  FROM pg_inherits i
  JOIN pg_class p ON p.oid = i.inhparent
  JOIN pg_class c ON c.oid = i.inhrelid
  JOIN pg_namespace n ON n.oid = p.relnamespace
 WHERE n.nspname = $1 AND p.relkind = 'p' AND NOT p.relispartition
 ORDER BY p.relname, c.relname;
```

### 7. 시퀀스 (IDENTITY 컬럼이 내부에서 쓰는 시퀀스 제외)

`sequences.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT c.relname, format_type(s.seqtypid, NULL), s.seqstart::text, s.seqincrement::text,
       s.seqmin::text, s.seqmax::text, s.seqcache::text, s.seqcycle
  FROM pg_sequence s
  JOIN pg_class c ON c.oid = s.seqrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1
   AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype IN ('i', 'e'))
 ORDER BY c.relname;
```

### 8. 함수/프로시저 정의 (인자 타입이 다르면 다른 함수)

`functions.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT p.prokind::text, p.proname, oidvectortypes(p.proargtypes), pg_get_functiondef(p.oid),
       pg_get_function_arguments(p.oid) || ' -> ' || COALESCE(pg_get_function_result(p.oid), '')
  FROM pg_proc p
  JOIN pg_namespace n ON n.oid = p.pronamespace
 WHERE n.nspname = $1 AND p.prokind IN ('f', 'p', 'w')
   AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
 ORDER BY p.proname, 3;
```

### 9. 뷰/구체화된 뷰 정의 (구체화된 뷰는 인덱스 포함)

`views.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT c.relkind::text, c.relname, pg_get_viewdef(c.oid, true),
       (SELECT string_agg(a.attname || ' ' || format_type(a.atttypid, a.atttypmod), ', ' ORDER BY a.attnum)
          FROM pg_attribute a WHERE a.attrelid = c.oid AND a.attnum > 0 AND NOT a.attisdropped),
       COALESCE((SELECT string_agg(pg_get_indexdef(i.indexrelid, 0, true), E';\n' ORDER BY ic.relname)
                   FROM pg_index i JOIN pg_class ic ON ic.oid = i.indexrelid
                  WHERE i.indrelid = c.oid), '')
  FROM pg_class c
  JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1 AND c.relkind IN ('v', 'm')
   AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_class'::regclass AND d.objid = c.oid AND d.deptype = 'e')
 ORDER BY c.relname;
```

### 10. 트리거 (파티션 자식에 복제된 트리거 제외)

`triggers.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT t.tgname, c.relname, pg_get_triggerdef(t.oid, true)
  FROM pg_trigger t
  JOIN pg_class c ON c.oid = t.tgrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1 AND NOT t.tgisinternal AND NOT c.relispartition
 ORDER BY c.relname, t.tgname;
```

### 11. 비교하지 않는 객체 (주의 문구로 알림)

`unsupported.sql`  
바인드: $1 = 스키마 이름

```sql
SELECT '집계 함수', p.proname::text
  FROM pg_proc p JOIN pg_namespace n ON n.oid = p.pronamespace
 WHERE n.nspname = $1 AND p.prokind = 'a'
   AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_proc'::regclass AND d.objid = p.oid AND d.deptype = 'e')
UNION ALL
SELECT '외부 테이블', c.relname::text
  FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1 AND c.relkind = 'f'
UNION ALL
SELECT '범위 타입', t.typname::text
  FROM pg_type t JOIN pg_namespace n ON n.oid = t.typnamespace
 WHERE n.nspname = $1 AND t.typtype = 'r'
   AND NOT EXISTS (SELECT 1 FROM pg_depend d
                    WHERE d.classid = 'pg_type'::regclass AND d.objid = t.oid AND d.deptype = 'e')
UNION ALL
SELECT '테이블 상속(INHERITS)', c.relname::text
  FROM pg_inherits i
  JOIN pg_class c ON c.oid = i.inhrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1 AND c.relkind = 'r' AND NOT c.relispartition
UNION ALL
SELECT '행 보안 정책(RLS)', c.relname || '.' || pol.polname
  FROM pg_policy pol
  JOIN pg_class c ON c.oid = pol.polrelid
  JOIN pg_namespace n ON n.oid = c.relnamespace
 WHERE n.nspname = $1
 ORDER BY 1, 2;
```

## Tibero

### 1. 테이블 목록과 코멘트 (materialized view, 휴지통 제외)

`tables.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT t.TABLE_NAME, t.TEMPORARY, c.COMMENTS
  FROM ALL_TABLES t
  LEFT JOIN ALL_TAB_COMMENTS c ON c.OWNER = t.OWNER AND c.TABLE_NAME = t.TABLE_NAME
 WHERE t.OWNER = ? AND t.DROPPED = 'NO'
   AND (t.IOT_TYPE IS NULL OR t.IOT_TYPE = 'IOT')
   AND NOT EXISTS (SELECT 1 FROM ALL_MVIEWS m WHERE m.OWNER = t.OWNER AND m.MVIEW_NAME = t.TABLE_NAME);
```

### 2. 컬럼 정의 (타입, 길이, NULL, 기본값, 가상 컬럼)

`columns.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, COLUMN_NAME, DATA_TYPE, DATA_LENGTH, DATA_PRECISION, DATA_SCALE,
       CHAR_LENGTH, CHAR_USED, NULLABLE, DATA_DEFAULT, VIRTUAL_COLUMN, HIDDEN_COLUMN
  FROM ALL_TAB_COLS
 WHERE OWNER = ?
 ORDER BY TABLE_NAME, COLUMN_ID;
```

### 3. 컬럼 코멘트

`column_comments.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, COLUMN_NAME, COMMENTS FROM ALL_COL_COMMENTS
 WHERE OWNER = ? AND COMMENTS IS NOT NULL;
```

### 4. IDENTITY 컬럼과 내부 시퀀스 (Tibero 7 FS02 이상)

`identity_columns.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, COLUMN_NAME, GENERATION_TYPE, SEQUENCE_NAME FROM ALL_TAB_IDENTITY_COLS WHERE OWNER = ?;
```

### 5. PK/UNIQUE/CHECK/FK 제약 (NOT NULL 은 컬럼 속성으로 비교)

`constraints.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, CONSTRAINT_NAME, CONSTRAINT_TYPE, SEARCH_CONDITION, DELETE_RULE, GENERATED
  FROM ALL_CONSTRAINTS
 WHERE OWNER = ? AND CONSTRAINT_TYPE IN ('P', 'U', 'R', 'C') AND CON_TYPE <> 'NOT NULL'
 ORDER BY TABLE_NAME, CONSTRAINT_NAME;
```

### 6. 제약조건 컬럼 순서

`constraint_columns.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT CONSTRAINT_NAME, COLUMN_NAME FROM ALL_CONS_COLUMNS
 WHERE OWNER = ? ORDER BY CONSTRAINT_NAME, POSITION;
```

### 7. 외래키가 참조하는 테이블/컬럼

`foreign_key_refs.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT c.CONSTRAINT_NAME, r.OWNER, r.TABLE_NAME, rc.COLUMN_NAME
  FROM ALL_CONSTRAINTS c
  JOIN ALL_CONSTRAINTS r ON r.OWNER = c.R_OWNER AND r.CONSTRAINT_NAME = c.R_CONSTRAINT_NAME
  JOIN ALL_CONS_COLUMNS rc ON rc.OWNER = r.OWNER AND rc.CONSTRAINT_NAME = r.CONSTRAINT_NAME
 WHERE c.OWNER = ? AND c.CONSTRAINT_TYPE = 'R'
 ORDER BY c.CONSTRAINT_NAME, rc.POSITION;
```

### 8. 인덱스 목록 (종류, UNIQUE, LOCAL 파티션 여부)

`indexes.sql`  
바인드: ? (2개) = 스키마(OWNER) 이름, 대문자

```sql
SELECT i.TABLE_NAME, i.INDEX_NAME, i.INDEX_TYPE, i.UNIQUENESS, i.GENERATED_BY_SYSTEM, p.LOCALITY
  FROM ALL_INDEXES i
  LEFT JOIN ALL_PART_INDEXES p ON p.OWNER = i.OWNER AND p.INDEX_NAME = i.INDEX_NAME
 WHERE i.OWNER = ? AND i.TABLE_OWNER = ? AND i.INDEX_TYPE <> 'LOB'
 ORDER BY i.TABLE_NAME, i.INDEX_NAME;
```

### 9. 인덱스 컬럼 순서, 정렬, 함수 기반 인덱스 식

`index_columns.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT ic.INDEX_NAME, ic.COLUMN_NAME, ic.DESCEND, ie.COLUMN_EXPRESSION
  FROM ALL_IND_COLUMNS ic
  LEFT JOIN ALL_IND_EXPRESSIONS ie
    ON ie.INDEX_OWNER = ic.INDEX_OWNER AND ie.INDEX_NAME = ic.INDEX_NAME
   AND ie.COLUMN_POSITION = ic.COLUMN_POSITION
 WHERE ic.INDEX_OWNER = ?
 ORDER BY ic.INDEX_NAME, ic.COLUMN_POSITION;
```

### 10. PK/UNIQUE 제약이 쓰는 인덱스

`constraint_indexes.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT INDEX_NAME, TABLE_NAME, CONSTRAINT_NAME, CONSTRAINT_TYPE FROM ALL_CONSTRAINTS
 WHERE OWNER = ? AND CONSTRAINT_TYPE IN ('P', 'U') AND INDEX_NAME IS NOT NULL;
```

### 11. 파티션 방식, 서브파티션 방식, INTERVAL

`partition_tables.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, PARTITIONING_TYPE, SUBPARTITIONING_TYPE, INTERVAL
  FROM ALL_PART_TABLES WHERE OWNER = ?;
```

### 12. 파티션 키 컬럼

`partition_keys.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT NAME, COLUMN_NAME FROM ALL_PART_KEY_COLUMNS
 WHERE OWNER = ? AND OBJECT_TYPE = 'TABLE' ORDER BY NAME, COLUMN_POSITION;
```

### 13. 파티션별 경계값 (INTERVAL 로 자동 생성된 파티션 포함)

`partitions.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT TABLE_NAME, PARTITION_NAME, BOUND
  FROM ALL_TBL_PARTITIONS WHERE OWNER = ?
 ORDER BY TABLE_NAME, PARTITION_NO;
```

### 14. 시퀀스 (LAST_NUMBER 를 시작값으로 사용. IDENTITY 내부 시퀀스는 identity_columns 결과로 제외)

`sequences.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT SEQUENCE_NAME, TO_CHAR(MIN_VALUE), TO_CHAR(MAX_VALUE), TO_CHAR(INCREMENT_BY),
       CYCLE_FLAG, TO_CHAR(CACHE_SIZE), TO_CHAR(LAST_NUMBER)
  FROM ALL_SEQUENCES
 WHERE SEQUENCE_OWNER = ?;
```

### 15. 뷰 쿼리

`views.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT VIEW_NAME, TEXT FROM ALL_VIEWS WHERE OWNER = ?;
```

### 16. 뷰 컬럼 목록

`view_columns.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT c.TABLE_NAME, c.COLUMN_NAME
  FROM ALL_TAB_COLUMNS c
  JOIN ALL_VIEWS v ON v.OWNER = c.OWNER AND v.VIEW_NAME = c.TABLE_NAME
 WHERE c.OWNER = ? ORDER BY c.TABLE_NAME, c.COLUMN_ID;
```

### 17. 프로시저/함수/패키지/트리거 본문

`source.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT TYPE, NAME, TEXT FROM ALL_SOURCE
 WHERE OWNER = ? AND TYPE IN ('PROCEDURE', 'FUNCTION', 'PACKAGE', 'PACKAGE BODY', 'TRIGGER')
   AND NAME NOT LIKE 'BIN$%'
 ORDER BY TYPE, NAME, LINE;
```

### 18. DBMS_SCHEDULER 잡

`jobs.sql`  
바인드: ? = 스키마(OWNER) 이름, 대문자

```sql
SELECT JOB_NAME, JOB_TYPE, JOB_ACTION, REPEAT_INTERVAL, ENABLED, COMMENTS,
       PROGRAM_NAME, SCHEDULE_NAME, NUMBER_OF_ARGUMENTS
  FROM ALL_SCHEDULER_JOBS WHERE OWNER = ?;
```
