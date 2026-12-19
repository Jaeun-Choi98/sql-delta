package tibero

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"sqldelta/internal/config"
)

func TestConnectionString(t *testing.T) {
	got := ConnectionString(config.DefaultTiberoConnection,
		config.DatabaseConfig{Host: "10.0.0.1", Port: 8629, Name: "tibero", User: "app", Passwd: "a;b}%USER%"})
	want := "DRIVER={Tibero 7 ODBC Driver};SERVER=10.0.0.1;PORT=8629;DB=tibero;UID=app;PWD={a;b}}%USER%}"
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

func TestFormatType(t *testing.T) {
	for _, c := range []struct{ typ, length, p, s, cl, used, want string }{
		{"VARCHAR", "30", "", "", "10", "C", "VARCHAR2(10 CHAR)"},
		{"VARCHAR2", "30", "", "", "30", "B", "VARCHAR2(30 BYTE)"},
		{"NVARCHAR", "20", "", "", "10", "", "NVARCHAR2(10)"},
		{"NUMBER", "22", "", "", "0", "", "NUMBER"},
		{"NUMBER", "22", "10", "0", "0", "", "NUMBER(10)"},
		{"NUMBER", "22", "12", "2", "0", "", "NUMBER(12,2)"},
		{"RAW", "1e+03", "", "", "", "", "RAW(1000)"},
		{"TIMESTAMP", "", "", "6", "", "", "TIMESTAMP(6)"},
		{"TIMESTAMP(3) WITH TIME ZONE", "", "", "3", "", "", "TIMESTAMP(3) WITH TIME ZONE"},
		{"DATE", "8", "", "", "", "", "DATE"},
	} {
		if got := formatType(c.typ, c.length, c.p, c.s, c.cl, c.used); got != c.want {
			t.Errorf("%+v = %s", c, got)
		}
	}
}

func TestBoundValue(t *testing.T) {
	for in, want := range map[string]string{
		"VALUES LESS THAN (TO_DATE('2025','YYYY'))": "TO_DATE('2025','YYYY')",
		"VALUES ('A', 'B')":                         "'A', 'B'",
		"10, MAXVALUE":                              "10, MAXVALUE",
	} {
		if got := boundValue(in); got != want {
			t.Errorf("%s = %s", in, got)
		}
	}
}

// 꺼져 있거나 접속 프로그램이 없거나 시작하지 못하면 이유를 알려 준다 (본체는 계속 동작)
func TestHelperErrors(t *testing.T) {
	defer Configure(config.TiberoConfig{})
	check := func(cfg config.TiberoConfig, want string) {
		t.Helper()
		Configure(cfg)
		if _, err := NewTibero(config.DatabaseConfig{Timeout: 5}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("err = %v, want %q", err, want)
		}
	}
	check(config.TiberoConfig{}, "꺼져 있습니다")
	check(config.TiberoConfig{Enable: true, Helper: filepath.Join(t.TempDir(), "none")}, "접속 프로그램이 없습니다")
	if runtime.GOOS != "windows" {
		p := filepath.Join(t.TempDir(), "h")
		script := "#!/bin/sh\necho 'error while loading shared libraries: libodbc.so.2' >&2\nexit 127\n"
		if err := os.WriteFile(p, []byte(script), 0o755); err != nil {
			t.Fatal(err)
		}
		check(config.TiberoConfig{Enable: true, Helper: p}, "unixODBC 를 설치하십시오")
	}
}
