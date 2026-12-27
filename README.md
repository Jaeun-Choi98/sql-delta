# sqldelta

MariaDB/Oracle/PostgreSQL/Tibero 스키마 DDL 도구입니다. 같은 종류의 DB끼리만 다룹니다 (예: MariaDB ↔ MariaDB).

- **비교**: 타겟(TARGET)을 기준(SOURCE)과 같게 만드는 동기화 스크립트 생성
- **쿼리**: 비교·추출에 쓰는 카탈로그 조회 쿼리 가이드 (`cmd/server/QUERIES.md`와 같은 내용)
- **추출**: 한 스키마의 객체를 생성 순서대로 DDL 로 추출 (스키마 접두어, 테이블스페이스 없는 순수 이름)
- **스크립트 변환**: DDL 스크립트에 테이블/인덱스 테이블스페이스(Oracle, Tibero)와 스키마 식별자를 넣기 (MariaDB, Oracle, Tibero)

웹 서버 `cmd/server`(화면 상단 메뉴)와 CLI `cmd/sqldelta`(`-mode`) 양쪽에서 쓸 수 있습니다.

## 요구 사항

- Go 1.24 이상
- Node.js 20 이상 (웹 화면을 다시 빌드할 때만. 빌드 결과물은 `cmd/server/build/`에 포함되어 있음)
- 비교 대상 DB: MariaDB 10.3 이상, Oracle 12c 이상, PostgreSQL 12 이상, Tibero 7
- Oracle Instant Client는 필요 없습니다 (순수 Go 드라이버 go-ora 사용)
- Tibero를 쓰는 장비에만 Tibero ODBC 드라이버가 필요합니다 (리눅스는 unixODBC도). 쓰지 않으면 없어도 실행됩니다. 아래 "Tibero 접속" 참고

## 빌드

빌드는 인터넷이 되는 개발 장비에서 합니다 (Go 모듈을 내려받음). 폐쇄망에는 빌드한 바이너리와 `cmd/server/build/`만 가져갑니다.
웹 서버는 먼저 관리자 계정 파일을 만들어야 합니다 (아래 "관리자 계정").

```sh
go run ./cmd/authgen                                 # 처음 한 번 (internal/config/auth.json)
go build -o cmd/server/sqldelta-server ./cmd/server  # 웹 서버
go build -o sqldelta ./cmd/sqldelta                  # CLI
```

### Tibero 접속

Tibero는 ODBC로만 접속할 수 있어, ODBC를 쓰는 부분을 별도 실행 파일 `sqldelta-tibero`로 나눴습니다.
웹 서버와 CLI는 ODBC를 포함하지 않으므로 ODBC 드라이버나 unixODBC가 없는 장비에서도 실행됩니다.

1. 접속 프로그램을 빌드해 웹 서버/CLI 실행 파일과 **같은 폴더**에 둡니다.
   ```sh
   # Windows 용 (다른 OS 에서도 빌드 가능)
   GOOS=windows GOARCH=amd64 go build -tags tibero -o sqldelta-tibero.exe ./cmd/sqldelta-tibero
   # 리눅스용: 리눅스에서 빌드 (gcc, unixodbc-dev 필요. 실행할 장비보다 새로운 배포판에서 빌드하면 glibc 버전 오류가 날 수 있음)
   go build -tags tibero -o sqldelta-tibero ./cmd/sqldelta-tibero
   ```
2. Tibero ODBC 드라이버를 설치합니다. 리눅스는 unixODBC를 설치하고 `odbcinst.ini`에 드라이버를 등록합니다.
   ```ini
   [Tibero 7 ODBC Driver]
   Driver = /home/tibero7/client/lib/libtbodbc.so
   ```

`sqldelta-tibero`가 있으면 바로 쓸 수 있고, 켜고 끄는 설정은 없습니다. 다른 폴더에 두려면 `env.ini`의 `[TIBERO] HELPER`에 경로를 적습니다.

드라이버 이름이 다르거나 DSN을 쓰려면 `[TIBERO] CONNECTION`을 지정합니다. `;`가 들어가므로 전체를 백틱으로 감쌉니다.
예: ``CONNECTION = `DSN=Tibero7;UID=%USER%;PWD=%PASSWORD%` `` (이때 화면의 호스트, 포트, 데이터베이스는 쓰이지 않습니다)

한글이 깨진다는 오류가 나면 환경변수 `TB_NLS_LANG`을 확인합니다 (지정하지 않으면 `UTF8`로 실행).

### 관리자 계정

관리자 계정은 `internal/config/auth.json`에 해시로만 저장되어 웹 서버 바이너리에 포함됩니다 (평문 ID, 비밀번호는 남지 않음).
이 파일은 커밋하지 않으므로 **웹 서버를 빌드하기 전에** 저장소 루트에서 만듭니다. 이름, 아이디, 비밀번호를 차례로 입력합니다.

```sh
go run ./cmd/authgen          # internal/config/auth.json 생성 (비밀번호는 8자 이상, 72바이트 이하)
go build -o cmd/server/sqldelta-server ./cmd/server
```

- `auth.json`이 없거나 예시 값 그대로면 웹 서버가 시작되지 않습니다. 기본 계정은 없습니다.
- 관리자 계정을 바꾸려면 `authgen`을 다시 실행하고 다시 빌드합니다.
- `authgen`은 기존 `auth.json`의 `idHashKey`를 그대로 씁니다. 이 키가 바뀌면 등록된 사용자를 모두 찾을 수 없게 되므로, 빌드 장비를 옮길 때는 `auth.json`을 함께 보관하십시오.
- 입력한 비밀번호가 화면에 보입니다. 다른 사람이 보지 않는 곳에서 실행하십시오.

### 사용자 관리

관리자로 로그인하면 상단의 "사용자 관리"에서 일반 사용자를 추가·삭제하고 비밀번호를 재설정합니다.
일반 사용자는 비교, 추출, 변환, 쿼리 화면을 쓸 수 있고 사용자 관리는 할 수 없습니다.
역할과 권한 기능(AUTH.md 6절)은 적용하지 않기로 했습니다 (2026-12-24 결정). 로그인한 일반 사용자는 사용자 관리를 제외한 모든 기능을 씁니다.

- 사용자는 실행 파일 폴더의 `data/user.json`에 저장됩니다 (`[STORAGE] DATADIR`로 변경). 이 파일도 ID와 비밀번호는 해시만 저장합니다.
- 비밀번호를 잊으면 관리자가 재설정합니다. 기존 비밀번호는 확인할 수 없습니다.
- 삭제하거나 재설정하면 그 사용자는 즉시 로그아웃됩니다.
- 로그인 세션은 서버 메모리에 있어 서버를 다시 시작하면 다시 로그인해야 합니다. 유효 시간은 `[AUTH] SESSION_HOURS`(기본 8시간)입니다.
- 세션 쿠키 이름은 `[AUTH] SESSION_COOKIE`(기본 `sqldelta-session`)입니다. 쿠키는 포트를 구분하지 않으므로 같은 호스트에 sqldelta를 두 개 띄우면 `sqldelta-dev-session`처럼 서로 다르게 지정하십시오. 형식은 `<영문 소문자·숫자·하이픈>-session`이며, 틀리면 서버가 시작되지 않습니다.
- 같은 IP에서 로그인에 5번 연속 실패하면 1분 동안 로그인할 수 없습니다.
- `data/user.json`은 백업 대상입니다. Windows에서는 파일 권한이 적용되지 않으므로 폴더 권한으로 다른 계정의 접근을 막으십시오.
- 같은 `data/` 폴더를 웹 서버 두 개가 함께 쓰면 안 됩니다.

### 웹 화면 빌드

`web/`을 수정했을 때만 필요합니다. 결과물은 `cmd/server/build/`에 생성됩니다.
`npm install`은 인터넷이 되는 개발 장비에서 실행합니다.

```sh
cd web
npm install
npm run build        # tsc --noEmit + vite build
```

개발 중에는 Go 서버(포트 8080)를 띄운 상태에서 `npm run dev`를 실행하면 `/api` 요청이 Go 서버로 전달됩니다.

### 다른 OS용 빌드

cgo를 쓰지 않으므로 개발 장비에서 바로 크로스 컴파일할 수 있습니다.

```sh
# Linux
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o sqldelta ./cmd/sqldelta

# Windows
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -o sqldelta.exe ./cmd/sqldelta
```

### 테스트

```sh
go vet ./...
go test ./...
```

## 실행: 웹 서버

`env.ini`, `build/`, `data/`, `log/`는 **실행 파일이 있는 폴더**에서 찾습니다. 어느 폴더에서 실행하든, 서비스나 작업 스케줄러로 실행하든 같습니다.
배포할 때는 실행 파일, `env.ini`, `build/`를 한 폴더에 둡니다. `data/`와 `log/`는 실행 중에 만들어집니다.

```sh
cp example.env.ini cmd/server/env.ini   # [REST] PORT 등 확인
./cmd/server/sqldelta-server
```

`go run`은 실행 파일을 임시 폴더에 만들므로, 개발할 때는 기준 폴더를 지정합니다.

```sh
cd cmd/server && go run . -base-dir .
```

브라우저에서 `http://<서버>:<PORT>/`로 접속해 로그인합니다.
DB 비밀번호는 서버와 브라우저 어디에도 저장하지 않습니다 (호스트, 계정 등은 브라우저에 기억).
`[DEPLOY_STAGE] MODE = 1`이면 비정상 종료 시 자동으로 재시작합니다.

Oracle 비교 결과 화면에서는 테이블/인덱스 테이블스페이스를 입력하고 "적용"을 누르면 스크립트만 다시 만듭니다 (DB를 다시 읽지 않음).
비교 결과는 서버 메모리에 1시간 보관되며, 서버를 재시작하면 다시 비교해야 합니다.

## 실행: CLI (비교)

1. `example.env.ini`를 실행 위치에 `env.ini`로 복사하고 `[SOURCE]`, `[TARGET]` 접속 정보를 채웁니다.
2. 실행합니다.

```sh
./sqldelta -config env.ini
```

| 옵션 | 설명 | 기본값 |
| --- | --- | --- |
| `-config` | 설정 파일 경로 | `env.ini` |
| `-out` | 출력 스크립트 경로 | `[OUTPUT] DIR/sync_<source>_to_<target>_<시각>.sql` |

생성된 스크립트는 **TARGET DB에서** 실행합니다.

- MariaDB: 스크립트에 `DELIMITER`가 들어 있으므로 `mariadb` (또는 `mysql`) CLI로 실행합니다.
  ```sh
  mariadb -u <user> -p <target_db> < output/sync_xxx.sql
  ```
- Oracle: SQL*Plus 또는 SQLcl로 실행합니다. PL/SQL 블록은 `/`로 끝납니다.
  ```sh
  sqlplus <user>/<password>@//<host>:<port>/<service> @output/sync_xxx.sql
  ```

- PostgreSQL: `psql`로 실행합니다. 맨 앞의 `SET search_path`가 타겟 스키마를 지정하므로 나눠서 실행할 때는 이 문장을 먼저 실행합니다.
  ```sh
  psql -v ON_ERROR_STOP=1 -h <host> -U <user> -d <target_db> -f output/sync_xxx.sql
  ```
  `ALTER TYPE ... ADD VALUE`로 추가한 ENUM 값은 같은 트랜잭션에서 쓸 수 없으므로 `--single-transaction`은 쓰지 마십시오.

- Tibero: tbSQL로 실행합니다. PSM 블록은 `/`로 끝납니다.
  ```sh
  tbsql <user>/<password>@<dsn> @output/sync_xxx.sql
  ```

타겟에만 있는 객체의 DROP 문은 기본적으로 주석으로 출력됩니다. 검토한 뒤 주석을 해제해서 실행하십시오.
실행문으로 받으려면 `[OUTPUT] DROP_MODE = execute`로 설정합니다.

### PostgreSQL 비교 범위

- 대상: 테이블(RANGE/LIST/HASH 파티션, IDENTITY, serial, 계산 컬럼), 제약조건(EXCLUDE 포함), 인덱스, 시퀀스, ENUM/복합 타입, 도메인, 뷰, 구체화된 뷰, 함수, 프로시저, 트리거
- 비교하지 않음(결과에 주의로 표시): 서브파티션, 집계 함수, 외부 테이블, 범위 타입, 테이블 상속(INHERITS), 행 보안 정책
- 비교하지 않음(표시 없음): 권한, 소유자, 테이블스페이스, 저장 옵션, 뷰/함수 코멘트, 확장(extension)
- 컬럼 타입이 바뀌면 그 컬럼을 쓰는 뷰를 지웠다가 다시 만듭니다. 뷰에 준 권한과 코멘트는 다시 지정해야 합니다.
- ENUM은 값 추가만 변환합니다. 값 삭제와 순서 변경, 도메인/복합 타입 변경은 주의로 표시합니다.

### Oracle, Tibero 테이블스페이스

`[OUTPUT] TABLE_TABLESPACE`, `INDEX_TABLESPACE`를 지정하면 **새로 만드는 객체에만** `TABLESPACE` 절을 붙입니다.
비워 두면 생략되어 타겟 계정의 기본 테이블스페이스에 만들어집니다. 기존 객체를 옮기는 `MOVE`/`REBUILD`는 생성하지 않습니다.

| 설정 | 적용 대상 |
| --- | --- |
| `TABLE_TABLESPACE` | `CREATE TABLE` (파티션 테이블 포함) |
| `INDEX_TABLESPACE` | `CREATE INDEX`, PK/UNIQUE 제약의 `USING INDEX` |

## 추출

추출 대상은 비교 대상과 같습니다: 테이블(파티션 포함), 컬럼, 제약조건, 인덱스, 시퀀스, 뷰, 함수, 프로시저, 트리거,
MariaDB 이벤트, Oracle/Tibero 패키지/잡, PostgreSQL 타입/도메인/구체화된 뷰. 객체 이름에는 스키마와 `TABLESPACE`를 붙이지 않으며, 뷰·프로시저 본문 안의 자기 스키마 접두어도 지웁니다.

- 웹: "추출" 메뉴에서 접속 정보를 입력하고 "추출". 결과 화면에서 테이블스페이스/스키마를 입력하고 "적용"하면 스크립트 변환을 거친 결과를 받을 수 있습니다 (MariaDB, Oracle, Tibero).
- ERD: 추출하면 테이블과 외래키 관계를 Mermaid `erDiagram` 코드로도 만듭니다. 기본은 테이블과 관계만이고, 웹의 "컬럼 표시"나 CLI의 `-erd-columns`로 컬럼(타입, PK/FK/UK, 설명)도 넣을 수 있습니다. 인덱스는 넣지 않습니다.
  관계를 왼쪽에서 오른쪽으로 놓아(`direction LR`) 한 테이블을 참조하는 테이블들이 세로로 쌓이므로, 그림이 옆으로 길어지지 않고 아래로 길어집니다. 웹은 결과 화면의 "ERD (Mermaid)"에서 복사하거나 `.mmd`로 내려받고, CLI는 스크립트와 같은 폴더에 `.mmd` 파일로 저장합니다.
  Mermaid는 다이어그램 하나가 50,000자를 넘으면 "Maximum text size in diagram exceeded"로 그리지 않습니다. 이를 넘으면 외래키로 이어진 테이블끼리 묶어 40,000자 이하의 여러 다이어그램으로 나눕니다.
  웹은 "다이어그램" 목록에서 골라 하나씩 받고, CLI는 `<이름>_erd.mmd`(나뉘면 `<이름>_erd1.mmd`, `<이름>_erd2.mmd` ..., 컬럼 표시는 `_erd_columns`)로 저장합니다. 한 묶음이 혼자 한도를 넘으면 관계선 순서대로 자르며, 경계의 테이블은 양쪽 그림에 모두 나옵니다.
  관계선은 NULL 허용 여부로 0..1/1, PK·UNIQUE 여부로 1:1/1:N, FK가 PK에 포함되는지로 실선/점선을 구분합니다.
  뷰, 시퀀스, 프로시저 등은 넣지 않고, 다른 스키마를 참조하는 외래키는 주석으로만 남깁니다.
- CLI: `env.ini`의 `[SOURCE]`를 추출합니다. 변환 옵션을 함께 줄 수 있습니다 (MariaDB, Oracle, Tibero).
  ```sh
  ./sqldelta -mode extract -config env.ini [-out output/app.sql] [-schema DST] [-table-ts APP_DATA] [-index-ts APP_IDX]
  ```

## 스크립트 변환

붙여 넣거나 파일로 연 DDL 스크립트에서 **지원하는 문장의 머리 부분만** 바꿉니다. 해석하지 못한 문장은 그대로 둡니다.

| 옵션 | 적용 위치 |
| --- | --- |
| 테이블 테이블스페이스 (Oracle) | `CREATE TABLE` (임시 테이블, `AS SELECT` 제외). 이미 있는 테이블 수준 `TABLESPACE`는 바꾸고, 파티션/LOB 개별 지정은 유지 |
| 인덱스 테이블스페이스 (Oracle) | `CREATE INDEX`, PK/UNIQUE 제약의 `USING INDEX` (기존 인덱스 이름을 쓰는 `USING INDEX 이름`은 제외) |
| 스키마 (Oracle) / 데이터베이스 (MariaDB) | `CREATE`/`ALTER`/`DROP`/`TRUNCATE`/`COMMENT ON`의 대상 이름, `INDEX ... ON 테이블`, `REFERENCES 테이블`, 트리거의 `ON 테이블`, Oracle `DBMS_SCHEDULER.CREATE_JOB/DROP_JOB`의 잡 이름 |

- 뷰 쿼리와 프로시저/트리거 본문 안의 참조는 바꾸지 않습니다.
- MariaDB는 뷰 정의 안의 이름을 실행 시점의 기본 데이터베이스에서 찾으므로, 스키마를 지정하면 스크립트 맨 앞에 ``USE `이름`;``을 넣습니다 (이미 `USE` 문이 있으면 그 이름을 바꿈).
- 입력은 최대 32MB입니다.

```sh
./sqldelta -mode transform -type oracle|tibero -in app.sql [-out app_dst.sql] [-schema DST] [-table-ts APP_DATA] [-index-ts APP_IDX]
```

`-out`을 생략하면 `<입력 파일>.transformed.sql`로 저장합니다.

## 카탈로그 조회 쿼리

비교와 추출은 같은 쿼리로 스키마를 읽습니다. 쿼리는 `.sql` 파일로 두고 빌드할 때 바이너리에 포함합니다 (`go:embed`).

- MariaDB: `internal/repository/repo/maria/queries/` (`information_schema`, `SHOW CREATE`)
- Oracle: `internal/repository/repo/oracle/queries/` (`ALL_*` 딕셔너리 뷰)
- PostgreSQL: `internal/repository/repo/postgres/queries/` (`pg_catalog`)
- Tibero: `internal/repository/repo/tibero/queries/` (`ALL_*` 정적 뷰)

쿼리 전체를 정리한 가이드는 `cmd/server/QUERIES.md`이고, 웹 화면 상단의 "쿼리" 메뉴에서도 볼 수 있습니다
(스키마 이름을 입력하면 바인드 자리를 그 값으로 바꿔 보여 주고, 쿼리별로 복사할 수 있습니다).
`QUERIES.md`는 `.sql` 파일에서 자동으로 만듭니다. `.sql`을 고친 뒤 `go generate ./internal/repository/repo`를 실행하십시오
(다시 만들지 않으면 `go test`가 실패합니다). 순서는 `internal/repository/repo/queries.go`의 `queryOrder`를 따릅니다.

각 파일 머리 주석의 첫 줄은 제목, 나머지 줄은 바인드 안내입니다. 바인드 자리(MariaDB `?`, Oracle `:1`/`:2`, PostgreSQL `$1`, Tibero `?`)에 스키마 이름(Oracle, Tibero 는 대문자)을
넣으면 `mariadb`/`sqlplus`/`psql`에서 그대로 실행해 볼 수 있습니다. `sequence.sql`, `show_create.sql`은 식별자를 `%s` 자리에 넣는 형식입니다.
쿼리를 고친 뒤에는 다시 빌드해야 반영됩니다.

## 의존성 변경

`go.mod`에서 라이브러리를 추가하거나 버전을 바꾼 뒤에는 `go mod tidy`를 실행합니다.
