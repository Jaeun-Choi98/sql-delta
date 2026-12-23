// authgen: 웹 서버에 포함할 관리자 계정 파일(internal/config/auth.json)을 만든다.
// 저장소 루트에서 실행하고, 만든 뒤 웹 서버를 다시 빌드한다.
//
//	go run ./cmd/authgen [-out internal/config/auth.json]
//
// 이름, 아이디, 비밀번호는 표준 입력으로 한 줄씩 받는다 (명령행 인자로 받지 않는다).
// 파일이 이미 있으면 idHashKey 는 그대로 둔다. 바꾸면 data/user.json 의 모든 사용자를 찾을 수 없게 된다.
package main

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"sqldelta/internal/config"
)

func main() {
	out := flag.String("out", filepath.Join("internal", "config", config.AuthFile), "만들 파일")
	flag.Parse()
	if err := run(*out, os.Stdin, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "오류:", err)
		os.Exit(1)
	}
}

func run(out string, stdin io.Reader, msg io.Writer) error {
	key, err := existingKey(out)
	if err != nil {
		return err
	}
	if key == "" {
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return err
		}
		key = hex.EncodeToString(b)
		fmt.Fprintln(msg, "새 idHashKey 를 만듭니다.")
	} else {
		fmt.Fprintln(msg, "기존 idHashKey 를 그대로 씁니다 (등록된 사용자 유지).")
	}

	in := bufio.NewReader(stdin)
	name, err := prompt(in, msg, "관리자 이름 (비우면 관리자): ")
	if err != nil {
		return err
	}
	if name = strings.TrimSpace(name); name == "" {
		name = "관리자"
	}
	id, err := prompt(in, msg, "관리자 아이디: ")
	if err != nil {
		return err
	}
	if config.NormalizeID(id) == "" {
		return errors.New("아이디가 비어 있습니다")
	}
	fmt.Fprintln(msg, "주의: 비밀번호가 화면에 보입니다. 다른 사람이 보지 않는 곳에서 입력하십시오.")
	pw, err := prompt(in, msg, "비밀번호: ")
	if err != nil {
		return err
	}
	if err := config.ValidatePassword(pw); err != nil {
		return err
	}
	pw2, err := prompt(in, msg, "비밀번호 확인: ")
	if err != nil {
		return err
	}
	if pw != pw2 {
		return errors.New("비밀번호가 일치하지 않습니다")
	}

	auth, err := config.NewAuth(key)
	if err != nil {
		return err
	}
	pwdHash, err := config.HashPassword(pw)
	if err != nil {
		return err
	}
	auth.Admin = config.Account{Name: name, IDHash: auth.IDHash(id), PwdHash: pwdHash}

	data, err := json.MarshalIndent(auth, "", "  ")
	if err != nil {
		return err
	}
	if _, err := config.ParseAuth(data); err != nil {
		return err
	}
	if err := os.WriteFile(out, append(data, '\n'), 0o600); err != nil {
		return err
	}
	fmt.Fprintf(msg, "%s 을 만들었습니다. 웹 서버를 다시 빌드하십시오.\n", out)
	return nil
}

func existingKey(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	var a config.Auth
	if err := json.Unmarshal(data, &a); err != nil {
		return "", fmt.Errorf("%s 을 해석할 수 없습니다. 고치거나 지운 뒤 다시 실행하십시오: %w", path, err)
	}
	if _, err := config.NewAuth(a.IDHashKey); err != nil {
		return "", fmt.Errorf("%s: %w", path, err)
	}
	return a.IDHashKey, nil
}

// 한 줄을 읽는다. 줄 끝의 \r\n 만 떼고 비밀번호는 그대로 둔다.
func prompt(in *bufio.Reader, msg io.Writer, label string) (string, error) {
	fmt.Fprint(msg, label)
	line, err := in.ReadString('\n')
	if err != nil && !(errors.Is(err, io.EOF) && line != "") {
		return "", errors.New("입력이 끝났습니다")
	}
	return strings.TrimRight(line, "\r\n"), nil
}
