# 카탈로그 조회 쿼리

> 이 파일은 `internal/db/db-handler/{maria,oracle}/queries/*.sql` 에서 자동으로 만듭니다. 직접 고치지 마십시오.
> 쿼리나 설명을 바꾸려면 .sql 파일을 고친 뒤 `go generate ./internal/db/db-handler` 를 실행합니다.

비교와 추출은 아래 쿼리로 스키마 정보를 읽습니다. 쿼리는 서버/CLI 바이너리에 포함되어 있고,
웹 화면의 "쿼리" 메뉴에서도 같은 내용을 볼 수 있습니다.

## 직접 실행하는 방법

- MariaDB: `?` 자리에 데이터베이스 이름을 문자열로 넣습니다. 예: `WHERE TABLE_SCHEMA = 'app'`
- Oracle: `:1`, `:2` 자리에 스키마(OWNER) 이름을 **대문자** 문자열로 넣습니다. 예: `WHERE OWNER = 'APP'`
  `ALL_*` 뷰는 접속한 계정이 접근할 수 있는 객체만 보여 주므로, 도구와 같은 계정으로 실행해야 같은 결과가 나옵니다.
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
