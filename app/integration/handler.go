package integration

import (
	"net/http"
	"time"

	"backend/app"
	"backend/middleware"

	"github.com/labstack/echo/v4"
)

type Handler struct {
	svc          *Service
	cookieSecure bool
}

func NewHandler(svc *Service, cookieSecure bool) *Handler {
	return &Handler{svc: svc, cookieSecure: cookieSecure}
}

func (h *Handler) List(c echo.Context) error {
	v, err := h.svc.List(c.Request().Context(), middleware.UserID(c))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(v))
}

func (h *Handler) Start(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	u, cookie, err := h.svc.Start(middleware.UserID(c), c.Param("provider"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	c.SetCookie(app.StateCookie(cookieName, cookiePath, cookie, int(stateTTL/time.Second), h.cookieSecure))
	resp := StartResponse{URL: u}
	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Callback(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")
	value := ""

	if ck, err := c.Cookie(cookieName); err == nil {
		value = ck.Value
	}

	dest := h.svc.Callback(
		c.Request().Context(),
		c.Param("provider"),
		c.QueryParam("code"),
		c.QueryParam("error"),
		c.QueryParam("state"),
		value,
	)

	c.SetCookie(app.StateCookie(cookieName, cookiePath, "", -1, h.cookieSecure))
	return c.Redirect(http.StatusFound, dest)
}

func (h *Handler) Disconnect(c echo.Context) error {
	err := h.svc.Disconnect(c.Request().Context(), middleware.UserID(c), c.Param("provider"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(struct{}{}))
}

type adoptResponse struct {
	Connected bool `json:"connected"`
}

type adoptRequest struct {
	RefreshToken string `json:"refreshToken"`
}

func (h *Handler) Adopt(c echo.Context) error {
	c.Response().Header().Set("Cache-Control", "no-store")

	var req adoptRequest

	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	connected, err := h.svc.Adopt(c.Request().Context(), middleware.UserID(c), c.Param("provider"), req.RefreshToken)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(adoptResponse{Connected: connected}))
}
