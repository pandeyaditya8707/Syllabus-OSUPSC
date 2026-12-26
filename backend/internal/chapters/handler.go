package chapters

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

func (h *Handler) GetChapter(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	key := chi.URLParam(r, "id")
	res, err := h.svc.GetByTopicOrSlug(userID, key)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) UpdateSectionState(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	topicID := chi.URLParam(r, "topicId")
	var input SectionActionInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.UpdateSectionState(userID, topicID, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) AttachResource(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	topicID := chi.URLParam(r, "topicId")
	var input AttachResourceInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.AttachResource(userID, topicID, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, res)
}
