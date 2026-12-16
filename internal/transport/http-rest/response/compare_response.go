package response

import diffservice "sqldelta/internal/service/diff-service"

type CompareResponse struct {
	ID          string               `json:"id"`          // 스크립트 재생성(POST /api/compare/:id/script)에 사용
	DBType      string               `json:"dbType"`      // maria, oracle
	GeneratedAt string               `json:"generatedAt"` // YYYY-MM-DD HH:mm:ss
	FileName    string               `json:"fileName"`
	Script      string               `json:"script"`
	Changes     []diffservice.Change `json:"changes"`
	Warnings    []string             `json:"warnings"`
}

// TABLESPACE 를 바꿔 다시 만든 스크립트
type ScriptResponse struct {
	Script   string   `json:"script"`
	Warnings []string `json:"warnings"`
}

func NewScriptResponse(out *diffservice.Output) ScriptResponse {
	return ScriptResponse{Script: out.Script, Warnings: nonNil(out.Warnings)}
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func NewCompareResponse(id string, out *diffservice.Output) CompareResponse {
	changes := diffservice.Changes(out.Result)
	if changes == nil {
		changes = []diffservice.Change{}
	}
	return CompareResponse{
		ID:          id,
		DBType:      string(out.Result.Source.DBType),
		GeneratedAt: out.GeneratedAt.Format("2006-01-02 15:04:05"),
		FileName:    out.FileName,
		Script:      out.Script,
		Changes:     changes,
		Warnings:    nonNil(out.Warnings),
	}
}
