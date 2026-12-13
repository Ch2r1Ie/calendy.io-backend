package app

type Response[T any] struct {
	HeaderResp
	Data T `json:"data,omitempty"`
}

type HeaderResp struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func HTTPSuccessResponse[T any](data T) Response[T] {
	return Response[T]{
		HeaderResp: HeaderResp(HTTPStatusSuccess),
		Data:       data,
	}
}
