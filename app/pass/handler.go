package pass

import (
	"net/http"

	"github.com/labstack/echo/v4"

	"backend/app"
	"backend/middleware"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Offers(c echo.Context) error {
	resp, err := h.svc.Offers(c.Request().Context(), middleware.UserID(c))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) CreateOffer(c echo.Context) error {
	var req OfferRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.CreateOffer(c.Request().Context(), middleware.UserID(c), req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) UpdateOffer(c echo.Context) error {
	id, ok := app.IDParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	var req OfferRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.UpdateOffer(c.Request().Context(), middleware.UserID(c), id, req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) DeleteOffer(c echo.Context) error {
	id, ok := app.IDParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	if err := h.svc.DeleteOffer(c.Request().Context(), middleware.UserID(c), id); err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(struct{}{}))
}

func (h *Handler) HostPasses(c echo.Context) error {
	resp, err := h.svc.HostPasses(c.Request().Context(), middleware.UserID(c))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) LinkOffers(c echo.Context) error {
	resp, err := h.svc.LinkOffers(c.Request().Context(), c.Param("handle"), c.Param("link"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Buy(c echo.Context) error {
	id, ok := app.IDParam(c, "id")
	if !ok {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	var req BuyRequest
	if err := c.Bind(&req); err != nil {
		return c.JSON(http.StatusBadRequest, app.NewErrorResponse(&app.Err_InvalidRequest))
	}

	resp, err := h.svc.Buy(c.Request().Context(), c.Param("handle"), id, req)
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Info(c echo.Context) error {
	resp, err := h.svc.Info(c.Request().Context(), c.Param("code"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}

func (h *Handler) Cancel(c echo.Context) error {
	resp, err := h.svc.Cancel(c.Request().Context(), c.Param("code"))
	if err != nil {
		return c.JSON(http.StatusInternalServerError, app.NewErrorResponse(err))
	}

	return c.JSON(http.StatusOK, app.HTTPSuccessResponse(resp))
}
