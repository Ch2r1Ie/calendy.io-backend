package app

import (
	"errors"
	"fmt"
)

var (
	Err_Technical = AppError{Code: "2000", Message: "please contact tech support"}

	Err_InvalidRequest    = AppError{Code: "1001", Message: "invalid request"}
	Err_Unauthorized      = AppError{Code: "1005", Message: "unauthorized"}
	Err_Forbidden         = AppError{Code: "1006", Message: "forbidden"}
	Err_TooManyRequests   = AppError{Code: "1007", Message: "too many requests"}
	Err_NotFound          = AppError{Code: "1010", Message: "not found"}
	Err_Conflict          = AppError{Code: "1011", Message: "conflict"}
	Err_MFARequired       = AppError{Code: "1012", Message: "mfa required"}
	Err_MFAPending        = AppError{Code: "1016", Message: "mfa pending"}
	Err_SlotUnavailable   = AppError{Code: "1017", Message: "slot unavailable"}
	Err_HandleTaken       = AppError{Code: "1018", Message: "username taken"}
	Err_CalendarAuth      = AppError{Code: "1019", Message: "calendar access expired"}
	Err_PaymentFailed     = AppError{Code: "1020", Message: "payment unavailable"}
	Err_StripeConnected   = AppError{Code: "1021", Message: "disconnect Stripe before deleting your account"}
	Err_UnsettledPayments = AppError{Code: "1022", Message: "resolve outstanding payments before deleting your account"}

	Err_Unknown = AppError{Code: "9999", Message: "please contact admin"}
)

var (
	HTTPStatusSuccess = AppError{Code: "0000", Message: "Success"}
)

type AppError struct {
	Code    string
	Message string
}

func (e *AppError) Error() string {
	return fmt.Sprintf("app error:%s|%s", e.Code, e.Message)
}

type ErrorResponse HeaderResp

func NewErrorResponse(err error) ErrorResponse {
	appErr := &Err_Unknown
	errors.As(err, &appErr)
	return ErrorResponse{
		Code:    appErr.Code,
		Message: appErr.Message,
	}
}
