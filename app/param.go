package app

import (
	"net/http"
	"strconv"

	"github.com/labstack/echo/v4"
)

// IDParam reads a numeric path parameter such as ":id".
func IDParam(c echo.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	return id, err == nil
}

// Respond writes the standard success envelope, or the error envelope if err is set.
func Respond(c echo.Context, resp any, err error) error {
	if err != nil {
		return c.JSON(http.StatusInternalServerError, NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, HTTPSuccessResponse(resp))
}
