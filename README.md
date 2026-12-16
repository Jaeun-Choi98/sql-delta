# sqldelta

두 DB 스키마를 비교해서, 타겟(TARGET)을 기준(SOURCE)과 같게 만드는 DDL 스크립트를 생성하는 도구입니다.
같은 종류의 DB끼리만 비교합니다 (MariaDB ↔ MariaDB, Oracle ↔ Oracle).

- 웹 서버 `cmd/server`: 브라우저에서 접속 정보를 입력하고 비교 결과 확인, 스크립트 다운로드
- CLI `cmd/sqldelta`: 설정 파일의 접속 정보로 비교하고 스크립트를 파일로 저장

## 요구 사항

- Go 1.24 이상
- Node.js 20 이상 (웹 화면을 다시 빌드할 때만. 빌드 결과물은 `cmd/server/build/`에 포함되어 있음)
- 비교 대상 DB: MariaDB 10.3 이상, Oracle 12c 이상
- Oracle Instant Client는 필요 없습니다 (순수 Go 드라이버 go-ora 사용)

## 빌드

빌드는 인터넷이 되는 개발 장비에서 합니다 (Go 모듈을 내려받음). 폐쇄망에는 빌드한 바이너리와 `cmd/server/build/`만 가져갑니다.

```sh
go build -o sqldelta-server ./cmd/server   # 웹 서버
go build -o sqldelta ./cmd/sqldelta        # CLI
```

### 로그인 계정

웹 로그인 계정은 설정 파일이 아니라 바이너리에 고정됩니다. 기본값은 `admin` / `admin1234`입니다.
운영 배포 전에 빌드 옵션으로 바꾸십시오.

```sh
go build \
  -ldflags "-X sqldelta/internal/config.AdminID=<아이디> -X sqldelta/internal/config.AdminPassword=<비밀번호>" \
  -o sqldelta-server ./cmd/server
```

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

`cmd/server/` 폴더에서 실행합니다 (`env.ini`, `build/`, `log/`를 상대 경로로 찾습니다).

```sh
cp example.env.ini cmd/server/env.ini   # [REST] PORT 등 확인
cd cmd/server
./sqldelta-server
```

브라우저에서 `http://<서버>:<PORT>/`로 접속해 로그인합니다.
DB 비밀번호는 서버와 브라우저 어디에도 저장하지 않습니다 (호스트, 계정 등은 브라우저에 기억).
`[DEPLOY_STAGE] MODE = 1`이면 비정상 종료 시 자동으로 재시작합니다.

Oracle 비교 결과 화면에서는 테이블/인덱스 테이블스페이스를 입력하고 "적용"을 누르면 스크립트만 다시 만듭니다 (DB를 다시 읽지 않음).
비교 결과는 서버 메모리에 1시간 보관되며, 서버를 재시작하면 다시 비교해야 합니다.

## 실행: CLI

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

타겟에만 있는 객체의 DROP 문은 기본적으로 주석으로 출력됩니다. 검토한 뒤 주석을 해제해서 실행하십시오.
실행문으로 받으려면 `[OUTPUT] DROP_MODE = execute`로 설정합니다.

### Oracle 테이블스페이스

`[OUTPUT] TABLE_TABLESPACE`, `INDEX_TABLESPACE`를 지정하면 **새로 만드는 객체에만** `TABLESPACE` 절을 붙입니다.
비워 두면 생략되어 타겟 계정의 기본 테이블스페이스에 만들어집니다. 기존 객체를 옮기는 `MOVE`/`REBUILD`는 생성하지 않습니다.

| 설정 | 적용 대상 |
| --- | --- |
| `TABLE_TABLESPACE` | `CREATE TABLE` (파티션 테이블 포함) |
| `INDEX_TABLESPACE` | `CREATE INDEX`, PK/UNIQUE 제약의 `USING INDEX` |

## 의존성 변경

`go.mod`에서 라이브러리를 추가하거나 버전을 바꾼 뒤에는 `go mod tidy`를 실행합니다.
