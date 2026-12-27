package response

import (
	diffservice "sqldelta/internal/service/diff-service"
	transformservice "sqldelta/internal/service/transform-service"
)

type CompareResponse struct {
	ID          string               `json:"id"`          // 스크립트 재생성(POST /api/compare/:id/script)에 사용
	DBType      string               `json:"dbType"`      // maria, oracle, postgres, tibero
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

type ERDResponse struct {
	Title     string `json:"title"`
	Code      string `json:"code"`
	FileName  string `json:"fileName"`
	Tables    int    `json:"tables"`
	Relations int    `json:"relations"`
}

func newERDResponses(files []diffservice.ERDFile) []ERDResponse {
	out := make([]ERDResponse, 0, len(files))
	for _, d := range files {
		out = append(out, ERDResponse{Title: d.Title, Code: d.Code, FileName: d.FileName, Tables: d.Tables, Relations: d.Rels})
	}
	return out
}

type ExtractResponse struct {
	DBType      string                  `json:"dbType"`
	GeneratedAt string                  `json:"generatedAt"`
	FileName    string                  `json:"fileName"`
	Script      string                  `json:"script"`
	ERDs        []ERDResponse           `json:"erds"`       // Mermaid ERD (테이블과 관계). 한도를 넘으면 여러 개
	ERDColumns  []ERDResponse           `json:"erdColumns"` // 컬럼까지 넣은 ERD
	Objects     []diffservice.KindCount `json:"objects"`    // 종류별 객체 수 (0 인 종류 제외)
	Warnings    []string                `json:"warnings"`
}

func NewExtractResponse(out *diffservice.Output) ExtractResponse {
	objects := diffservice.ObjectCounts(out.Result)
	if objects == nil {
		objects = []diffservice.KindCount{}
	}
	return ExtractResponse{
		DBType:      string(out.Result.Source.DBType),
		GeneratedAt: out.GeneratedAt.Format("2006-01-02 15:04:05"),
		FileName:    out.FileName,
		Script:      out.Script,
		ERDs:        newERDResponses(out.ERDs),
		ERDColumns:  newERDResponses(out.ERDColumns),
		Objects:     objects,
		Warnings:    nonNil(out.Warnings),
	}
}

type TransformResponse struct {
	Script     string   `json:"script"`
	Statements int      `json:"statements"` // 전체 문장 수
	Changed    int      `json:"changed"`    // 바뀐 문장 수
	Warnings   []string `json:"warnings"`
}

func NewTransformResponse(r *transformservice.Result) TransformResponse {
	return TransformResponse{Script: r.Script, Statements: r.Statements, Changed: r.Changed, Warnings: nonNil(r.Warnings)}
}
