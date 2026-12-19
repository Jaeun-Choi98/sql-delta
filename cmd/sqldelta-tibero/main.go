//go:build tibero

// sqldelta-tibero: 티베로 접속 프로그램. 본체(sqldelta, sqldelta-server)가 [TIBERO] ENABLE = 1 일 때만 실행한다.
// ODBC 를 링크하므로 본체와 따로 빌드한다: go build -tags tibero ./cmd/sqldelta-tibero
//
// stdin 으로 tibero.Request(JSON)를 받아 stdout 으로 tibero.Response(JSON)를 낸다.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"os"

	"sqldelta/internal/db/db-handler/tibero"

	_ "github.com/alexbrainman/odbc"
)

func main() {
	var res tibero.Response
	if err := run(&res); err != nil {
		res = tibero.Response{Error: err.Error()}
	}
	if err := json.NewEncoder(os.Stdout).Encode(res); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(res *tibero.Response) error {
	var req tibero.Request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		return fmt.Errorf("본체가 실행하는 프로그램입니다. 직접 실행하지 마십시오 (%w)", err)
	}
	db, err := sql.Open("odbc", tibero.ConnectionString(req.Connection, req.Database))
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	ctx := context.Background() // 시간 초과와 취소는 본체가 프로세스를 끝내 처리한다
	if err := db.PingContext(ctx); err != nil {
		return err
	}
	if !req.Extract {
		return nil
	}
	res.Schema, err = tibero.ExtractSchema(ctx, db, req.Database.Schema)
	return err
}
