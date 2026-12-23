package response

import userstore "sqldelta/internal/repository/user-store"

// 로그인, 내 정보
type MeResponse struct {
	Name  string `json:"name"`
	Admin bool   `json:"admin"`
}

// 관리자용 사용자 목록. pwdHash 는 넣지 않는다.
type UserResponse struct {
	Name   string `json:"name"`
	IDHash string `json:"idHash"`
}

func NewUserListResponse(users []userstore.User) []UserResponse {
	out := make([]UserResponse, 0, len(users))
	for _, u := range users {
		out = append(out, UserResponse{Name: u.Name, IDHash: u.IDHash})
	}
	return out
}
