package goals

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/syllabusos/backend/internal/middleware"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var input CreateGoalInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.Create(userID, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) GetCurrent(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	res, err := h.svc.GetCurrent(userID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	goalID := chi.URLParam(r, "id")
	var input UpdateGoalInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.Update(userID, goalID, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}
