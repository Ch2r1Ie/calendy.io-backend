package app

import (
	"strconv"

	"github.com/labstack/echo/v4"
)

// IDParam reads a numeric path parameter such as ":id".
func IDParam(c echo.Context, name string) (int64, bool) {
	id, err := strconv.ParseInt(c.Param(name), 10, 64)
	return id, err == nil
}
