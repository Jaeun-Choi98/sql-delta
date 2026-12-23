# STORAGE.md: 데이터 저장 규칙

Go + Gin 프로젝트에서 데이터를 파일 또는 DB에 저장할 때 따르는 공통 규칙이다.
저장 방식은 `env.ini`로 선택하며, 다시 빌드하지 않고 바꿀 수 있어야 한다.

## 1. 핵심 원칙

| 모드 | 저장 위치 | 용도 |
|---|---|---|
| `file` (기본값) | `./data/*.json` | 소규모 데이터, DB가 없는 환경 |
| `db` | MariaDB (기본 DBMS) | 데이터가 많거나 조회·집계가 필요한 환경 |

- 핸들러와 서비스는 현재 모드를 몰라야 한다. 모드 분기는 서버 시작 시 저장소를 만드는 한 곳에만 둔다.
- 두 모드는 같은 입력에 같은 결과와 같은 오류를 반환한다.
- `db` 모드에서 연결에 실패해도 `file` 모드로 자동 전환하지 않는다. 데이터가 두 곳으로 갈라진다.
- 로그나 센서 이력처럼 계속 쌓이는 데이터는 `file` 모드로 저장하지 않는다. JSON은 저장할 때마다 파일 전체를 다시 쓴다.

## 2. 폴더 구조

```
프로젝트/
├── env.ini               # 커밋하지 않음
├── example.env.ini       # 커밋
└── data/
    ├── user.json         # 실행 중 생성, 커밋하지 않음
    ├── <이름>.json
    └── db/               # 소스 코드, 커밋
        ├── embed.go
        ├── schema.sql
        └── migrations/   # 배포 후 첫 스키마 변경 때 추가
```

- `env.ini`와 `./data`의 기준은 실행 파일이 있는 폴더다. 작업 디렉터리를 기준으로 하지 않는다. 서비스나 작업 스케줄러로 실행하면 작업 디렉터리가 달라진다.
- `go run`은 실행 파일을 임시 폴더에 만든다. 개발할 때는 `-base-dir .` 플래그로 기준 폴더를 지정한다.
- `data/`를 정적 파일로 제공하지 않는다.
- SQL은 바이너리에 포함되므로 배포할 때 `data/db/`를 복사하지 않아도 된다.

```gitignore
env.ini
data/*
!data/db/
```

## 3. env.ini

```ini
[STORAGE]
MODE=file         # file, db
DATADIR=./data    # for file

[DB]
TYPE=maria        # maria, oracle, postgres
HOST=
PORT=
NAME=             # for mysql/maria
USER=
PASSWD=
DBHEARTBEAT=30    # DB 연결 확인 주기, 초
TIMEOUT=10
CHARSET=utf8mb4
TIMEZONE=Asia%2FSeoul
PARSETIME=true    # for mysql/maria
SERVICENAME=      # for oracle
TNS=              # for oracle
SSLMODE=disable   # for postgres: disable, require, verify-ca, verify-full
DRIVER=           # for odbc
DSN=              # for odbc
```

- `[DB]`의 키 이름은 app-folder-template의 `go/gin`과 같다. 이름을 바꾸거나 같은 뜻의 키를 새로 만들지 않는다.
- `MODE`가 없으면 `file`로 처리한다. `file`과 `db` 이외의 값이면 오류를 남기고 종료한다.
- `MODE=file`이면 `[DB]` 값을 검증하지 않고 DB에 연결하지 않는다.
- `MODE=db`이면 `TYPE`에 필요한 값만 검증하고, 비어 있으면 어떤 키인지 알리고 종료한다. `maria`는 `HOST`, `PORT`, `NAME`, `USER`, `PASSWD`가 필수다.
- `TIMEOUT`은 DB 연결 제한 시간이며 단위는 초다.
- `TIMEZONE`은 URL 인코딩된 값이다. DSN 문자열에 직접 넣을 때는 그대로 쓰고, `time.LoadLocation`에 넘길 때는 `url.QueryUnescape`로 푼다.
- 값에 `#`이나 `;`가 있으면 그 뒤가 주석으로 잘린다. 비밀번호에 들어 있다면 백틱으로 감싼다. 예: ``PASSWD=`ab#12` ``
- 비밀번호는 로그에 남기지 않는다. 환경 변수 `DB_PASSWD`가 있으면 `env.ini`보다 우선한다.
- 서버 시작 시 선택된 모드와 저장 위치(파일 경로 또는 DB 호스트와 이름)를 로그로 남긴다.

## 4. 저장소 인터페이스

데이터 종류마다 인터페이스 하나와 구현체 두 개(파일, DB)를 만든다.

```go
var (
    ErrNotFound  = errors.New("not found")
    ErrDuplicate = errors.New("duplicate")
)

func NewUserStore(cfg *config.Configuration, db *sql.DB) (UserStore, error) {
    switch cfg.StorageMode {
    case "file":
        return newUserFileStore(filepath.Join(cfg.DataDir, "user.json"))
    case "db":
        return newUserDBStore(db), nil
    default:
        return nil, fmt.Errorf("알 수 없는 STORAGE.MODE: %q", cfg.StorageMode)
    }
}
```

- `sql.ErrNoRows`는 `ErrNotFound`로, MariaDB 중복 키 오류(1062)는 `ErrDuplicate`로 바꿔 반환한다. DB 드라이버 오류를 핸들러까지 노출하지 않는다.
- 자동 증가 ID가 필요하면 저장소 구현체가 부여한다. 두 모드 모두 삭제된 ID를 다시 쓰지 않는다.
- 시각은 두 모드 모두 `TIMEZONE` 기준, 밀리초 단위로 저장한다. JSON은 시간대가 포함된 RFC 3339(예: `2026-01-02T15:04:05.000+09:00`), DB는 `DATETIME(3)`을 쓴다.
- 시각 값은 Go에서 만들어 전달한다. SQL의 `NOW()`는 DB 서버의 시간대를 따르므로 쓰지 않는다.
- 목록의 정렬 순서를 명시한다. DB의 기본 순서에 의존하지 않는다.

## 5. file 모드

- 데이터 종류마다 파일 하나를 쓴다. 함께 저장되어야 하는 데이터는 같은 파일에 둔다. 여러 파일을 한 번에 안전하게 바꿀 수 없다.
- `data/` 폴더가 없으면 만든다. 파일이 없으면 빈 데이터로 시작한다.
- 파일이 손상되어 파싱할 수 없으면 오류를 남기고 종료한다. 빈 데이터로 덮어쓰지 않는다.
- 읽기와 쓰기는 `sync.RWMutex`로 보호한다. 중복 확인부터 저장까지 하나의 쓰기 잠금 안에서 처리한다.
- 저장은 같은 폴더의 임시 파일에 쓴 뒤 `os.Rename`으로 교체한다. 실패하면 메모리 상태도 바꾸지 않는다.
- 파일 권한은 `0600`으로 한다. Windows에서는 폴더 ACL로 제한한다.
- 같은 `data/` 폴더를 두 프로세스가 동시에 쓰지 않는다. 서버를 여러 대 띄우려면 `db` 모드를 쓴다.
- 사용자 계정은 `data/user.json`에 둔다. 필드와 해시 규칙은 AUTH.md를 따른다.

## 6. db 모드

### 연결

- 드라이버는 `github.com/go-sql-driver/mysql`을 쓴다. 
- DSN은 문자열을 직접 이어 붙이지 않고 `mysql.NewConfig()`와 `FormatDSN()`으로 만든다. 비밀번호의 특수문자로 깨지는 것을 막는다.
- `PARSETIME`, `TIMEZONE`, `CHARSET`, `TIMEOUT` 값을 DSN에 반영한다.
- Windows나 최소 구성 컨테이너에는 시간대 정보가 없을 수 있으므로 `main` 패키지에 `import _ "time/tzdata"`를 추가한다.
- `DBHEARTBEAT` 주기마다 `Ping`으로 상태를 확인하고, 상태가 바뀔 때 로그를 남긴다. `sql.DB`가 스스로 재연결하므로 `sql.Open`을 다시 호출하지 않는다.
- 시작할 때 연결에 실패하면 최대 60초 동안 재시도한 뒤 종료한다. 재부팅 직후에는 DB가 서버보다 늦게 뜰 수 있다.
- 실행 중 DB 연결이 끊기면 요청에 `503`을 반환하고 프로세스는 유지한다.
- 모든 쿼리는 `context`를 받고, 값은 `?` 자리표시자로 전달한다. SQL에 값을 이어 붙이지 않는다.
- 여러 테이블을 함께 바꾸는 작업은 트랜잭션으로 묶는다.

### 스키마 임베딩

`go:embed`는 상위 폴더의 파일을 포함할 수 없으므로 `data/db/` 안에 Go 파일을 둔다.

```go
// data/db/embed.go
package db

import _ "embed"

//go:embed schema.sql
var Schema string
```

```sql
-- data/db/schema.sql
CREATE TABLE IF NOT EXISTS schema_version (
    version    INT         NOT NULL PRIMARY KEY,
    applied_at DATETIME(3) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;

CREATE TABLE IF NOT EXISTS users (
    id_hash  CHAR(64)     NOT NULL PRIMARY KEY,
    name     VARCHAR(100) NOT NULL,
    pwd_hash VARCHAR(255) NOT NULL
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4;
```

- `schema.sql`에는 항상 최신 전체 스키마를 둔다.
- 모든 테이블은 `CREATE TABLE IF NOT EXISTS`로 만든다. `DROP`, `TRUNCATE`는 넣지 않는다.
- `DELIMITER`는 쓰지 않는다. DB 클라이언트 전용 명령이라 드라이버로 실행하면 오류가 난다.
- 데이터베이스와 DB 계정은 운영자가 미리 만든다. 서버는 테이블만 만든다.
- DB 계정에는 해당 데이터베이스에 대한 권한만 준다. `root`를 쓰지 않는다.

### 스키마 적용

서버 시작 시 다음 순서로 처리한다.

1. 스키마 적용 전용 연결을 하나 연다. 여러 문장을 실행하기 위한 `MultiStatements = true`는 이 연결에만 켠다.
2. `GET_LOCK`으로 잠가 여러 서버가 동시에 적용하지 않게 한다. 잠금은 연결 단위이므로 끝까지 같은 연결을 쓴다.
3. `schema_version`이 없거나 비어 있으면 `schema.sql`을 실행하고 최신 버전을 기록한다. 최초 버전은 1이다.
4. 기록된 버전이 최신보다 낮으면 이후 마이그레이션을 순서대로 실행하고, 하나가 끝날 때마다 버전을 기록한다.
5. 기록된 버전이 프로그램이 아는 최신보다 높으면 종료한다. 구버전 프로그램을 실행한 것이다.
6. 실패하면 어떤 버전에서 실패했는지 남기고 종료한다.

### 배포 후 스키마 변경

`CREATE TABLE IF NOT EXISTS`는 이미 있는 테이블의 컬럼을 바꾸지 않는다. 배포한 뒤에는 다음 두 가지를 함께 수정한다.

1. `schema.sql`을 최신 상태로 고친다. 새로 설치하는 환경용이다.
2. `migrations/0002_add_department.sql`처럼 변경 SQL을 추가한다. 이미 운영 중인 환경용이다.

- 첫 마이그레이션을 추가할 때 `embed.go`에 `//go:embed migrations/*.sql`과 `embed.FS` 변수를 추가한다. 일치하는 파일이 없으면 빌드가 실패하므로 미리 넣지 않는다.
- 배포한 마이그레이션 파일은 수정하지 않는다. 고칠 것이 있으면 새 파일을 추가한다.
- MariaDB의 DDL은 트랜잭션으로 되돌릴 수 없다. `ADD COLUMN IF NOT EXISTS`처럼 다시 실행해도 안전하게 작성한다.
- 컬럼이나 테이블을 삭제하는 변경은 적용 전에 백업한다.

### 다른 DBMS

MariaDB 이외의 DBMS는 프로젝트에 필요할 때만 추가한다. `TYPE` 값, 구현체, 스키마 파일(예: `schema.tibero.sql`)을 함께 추가하고 `schema.sql`은 MariaDB용으로 유지한다.

## 7. 모드 전환

- `MODE`를 바꿔도 기존 데이터는 옮겨지지 않는다.
- 운영 데이터를 옮겨야 하면 별도 CLI 명령으로 만든다. 서버 시작 시 자동으로 옮기지 않는다.
- 이전 명령은 대상이 비어 있을 때만 실행하고, 끝나면 양쪽 건수를 비교한다. 원본은 지우지 않는다.

## 8. 완료 체크리스트

공통:

- [ ] `env.ini`의 `MODE`만 바꿔 재빌드 없이 저장 방식이 바뀐다
- [ ] 잘못된 `MODE` 값이면 서버가 시작되지 않는다
- [ ] 같은 저장소 테스트를 파일과 DB 구현체 모두 통과한다
- [ ] 다른 작업 디렉터리에서 실행해도 같은 `env.ini`와 `data/`를 쓴다

file 모드:

- [ ] `data/` 폴더 없이 시작해도 동작한다
- [ ] 동시에 여러 번 저장해도 데이터가 손상되거나 누락되지 않는다
- [ ] 손상된 JSON을 덮어쓰지 않는다

db 모드:

- [ ] `#`이 포함된 비밀번호로 연결된다
- [ ] 저장한 시각을 다시 읽어도 같은 시각이다
- [ ] 빈 데이터베이스에서 테이블이 자동으로 만들어진다
- [ ] 서버를 다시 시작해도 기존 데이터가 유지된다
- [ ] 바이너리와 `env.ini`만 복사해도 실행된다
- [ ] DB에 연결할 수 없을 때 파일 모드로 전환되지 않는다
- [ ] 이전 버전 스키마에서 시작하면 마이그레이션이 적용된다
