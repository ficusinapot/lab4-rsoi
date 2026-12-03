package bookings

import (
	"context"
	"encoding/json"
	"log/slog"
	"mime"
	"net/http"

	"lab2/gateway/internal/models/coreifc"
	"lab2/gateway/internal/models/entities"
	"lab2/gateway/internal/rest/bookings/api"
	"lab2/platform/rest"

	"github.com/go-chi/chi/v5"
	"github.com/samber/oops"
)

type handler struct {
	service coreifc.Bookings
	logger  *slog.Logger
}

var _ api.StrictServerInterface = (*handler)(nil)

func Register(router chi.Router, service coreifc.Bookings, logger *slog.Logger, cfg rest.Config) {
	h := &handler{service: service, logger: logger}
	strictHandler := api.NewStrictHandlerWithOptions(h, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			h.writeValidationError(w, r, "validation failed", err)
		},
		ResponseErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			h.writeServiceError(w, r, err)
		},
	})
	requestBodyLimits := api.MiddlewareFunc(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodPost {
				mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
				if err != nil || mediaType != "application/json" {
					h.writeValidationError(w, r, "invalid content type", nil)
					return
				}
			}
			r.Body = http.MaxBytesReader(w, r.Body, cfg.MaxBodyBytes)
			next.ServeHTTP(w, r)
		})
	})
	api.HandlerWithOptions(strictHandler, api.ChiServerOptions{
		BaseRouter:  router,
		Middlewares: []api.MiddlewareFunc{requestBodyLimits},
		ErrorHandlerFunc: func(w http.ResponseWriter, r *http.Request, err error) {
			h.writeValidationError(w, r, "validation failed", err)
		},
	})
}

func (h *handler) writeValidationError(w http.ResponseWriter, r *http.Request, message string, err error) {
	response := api.ValidationErrorResponse{Message: new(message)}
	if err != nil {
		errorMessage := err.Error()
		details := []api.ErrorDescription{{Error: new(errorMessage)}}
		response.Errors = new(details)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusBadRequest)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		h.logger.DebugContext(r.Context(), "write validation response", "error", err)
	}
}

func (h *handler) writeServiceError(w http.ResponseWriter, r *http.Request, err error) {
	status, response := serviceError(r.Context(), h.logger, err)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(response); err != nil {
		h.logger.DebugContext(r.Context(), "write service error response", "error", err)
	}
}

func (h *handler) GetApiV1Hotels(
	ctx context.Context,
	request api.GetApiV1HotelsRequestObject,
) (api.GetApiV1HotelsResponseObject, error) {
	result, err := h.service.Hotels(ctx, entities.PageQuery{
		Page: request.Params.Page, Size: request.Params.Size,
	})
	if err != nil {
		return nil, oops.Wrapf(err, "list hotels")
	}
	return api.GetApiV1Hotels200JSONResponse(pageResponse(result)), nil
}

func (h *handler) GetApiV1Loyalty(
	ctx context.Context,
	request api.GetApiV1LoyaltyRequestObject,
) (api.GetApiV1LoyaltyResponseObject, error) {
	result, err := h.service.Loyalty(ctx, request.Params.XUserName)
	if err != nil {
		return nil, oops.Wrapf(err, "get loyalty")
	}
	return api.GetApiV1Loyalty200JSONResponse(loyaltyResponse(result)), nil
}

func (h *handler) GetApiV1Me(
	ctx context.Context,
	request api.GetApiV1MeRequestObject,
) (api.GetApiV1MeResponseObject, error) {
	result, err := h.service.Me(ctx, request.Params.XUserName)
	if err != nil {
		return nil, oops.Wrapf(err, "get user info")
	}
	if result.Loyalty.Status == "" {
		return partialUserInfo{Reservations: reservationResponses(result.Reservations)}, nil
	}
	return api.GetApiV1Me200JSONResponse(userInfoResponse(result)), nil
}

func (h *handler) GetApiV1Reservations(
	ctx context.Context,
	request api.GetApiV1ReservationsRequestObject,
) (api.GetApiV1ReservationsResponseObject, error) {
	result, err := h.service.List(ctx, request.Params.XUserName)
	if err != nil {
		return nil, oops.Wrapf(err, "list reservations")
	}
	return api.GetApiV1Reservations200JSONResponse(reservationResponses(result)), nil
}

func (h *handler) GetApiV1ReservationsReservationUid(
	ctx context.Context,
	request api.GetApiV1ReservationsReservationUidRequestObject,
) (api.GetApiV1ReservationsReservationUidResponseObject, error) {
	result, err := h.service.Get(ctx, request.ReservationUid, request.Params.XUserName)
	if err != nil {
		return nil, oops.Wrapf(err, "get reservation")
	}
	return api.GetApiV1ReservationsReservationUid200JSONResponse(reservationResponse(result)), nil
}

func (h *handler) PostApiV1Reservations(
	ctx context.Context,
	request api.PostApiV1ReservationsRequestObject,
) (api.PostApiV1ReservationsResponseObject, error) {
	result, err := h.service.Create(ctx, request.Params.XUserName, entities.CreateRequest{
		HotelUID: request.Body.HotelUid, StartDate: request.Body.StartDate.Time, EndDate: request.Body.EndDate.Time,
	})
	if err != nil {
		return nil, oops.Wrapf(err, "create reservation")
	}
	return api.PostApiV1Reservations200JSONResponse(createdResponse(result)), nil
}

func (h *handler) DeleteApiV1ReservationsReservationUid(
	ctx context.Context,
	request api.DeleteApiV1ReservationsReservationUidRequestObject,
) (api.DeleteApiV1ReservationsReservationUidResponseObject, error) {
	if err := h.service.Cancel(ctx, request.ReservationUid, request.Params.XUserName); err != nil {
		return nil, oops.Wrapf(err, "cancel reservation")
	}
	return api.DeleteApiV1ReservationsReservationUid204Response{}, nil
}

type partialUserInfo struct {
	Reservations []api.ReservationResponse `json:"reservations"`
	Loyalty      struct{}                  `json:"loyalty"`
}

func (response partialUserInfo) VisitGetApiV1MeResponse(w http.ResponseWriter) error {
	w.Header().Set("Content-Type", "application/json")
	return oops.Wrapf(json.NewEncoder(w).Encode(response), "write partial user info")
}
