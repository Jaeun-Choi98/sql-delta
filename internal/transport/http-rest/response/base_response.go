package response

// 모든 API 응답의 공통 형식. Result 가 0 이 아니면 Data 에 사용자에게 보여줄 오류 메시지(string)를 담는다.
type BaseResponse struct {
	Result int `json:"result"`
	Data   any `json:"data"`
}

var (
	SUCCESS         = NewBaseResponse(0)
	FAIL            = NewBaseResponse(1)
	INVAILD_DATA    = NewBaseResponse(5)
	INVALID_TOKEN   = NewBaseResponse(6)
	NO_PERMISSION   = NewBaseResponse(7)
	DB_CONNECT_ERR  = NewBaseResponse(30)
	COMPARE_EXPIRED = NewBaseResponse(40) // 보관한 비교 결과가 없음 (만료/서버 재시작)
	INVALID_LOGIN   = NewBaseResponse(100)
	TOO_MANY_LOGIN  = NewBaseResponse(101) // 같은 IP 에서 연속 실패
	USER_DUPLICATE  = NewBaseResponse(110)
	USER_NOT_FOUND  = NewBaseResponse(111)
)

func NewBaseResponse(result int) *BaseResponse {
	return &BaseResponse{
		Result: result,
	}
}

func (r *BaseResponse) Add(data any) *BaseResponse {
	n := NewBaseResponse(r.Result)
	n.Data = data
	return n
}
