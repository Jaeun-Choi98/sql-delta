package response

import diffservice "sqldelta/internal/service/diff-service"

type CompareResponse struct {
	GeneratedAt string               `json:"generatedAt"` // YYYY-MM-DD HH:mm:ss
	FileName    string               `json:"fileName"`
	Script      string               `json:"script"`
	Changes     []diffservice.Change `json:"changes"`
	Warnings    []string             `json:"warnings"`
}

func NewCompareResponse(out *diffservice.Output) CompareResponse {
	changes := diffservice.Changes(out.Result)
	if changes == nil {
		changes = []diffservice.Change{}
	}
	warnings := out.Warnings
	if warnings == nil {
		warnings = []string{}
	}
	return CompareResponse{
		GeneratedAt: out.GeneratedAt.Format("2006-01-02 15:04:05"),
		FileName:    out.FileName,
		Script:      out.Script,
		Changes:     changes,
		Warnings:    warnings,
	}
}
