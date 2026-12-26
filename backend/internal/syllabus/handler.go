package syllabus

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

func (h *Handler) GetSyllabus(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	q := TopicQuery{
		Search:     r.URL.Query().Get("search"),
		StageCode:  r.URL.Query().Get("stage"),
		PaperID:    r.URL.Query().Get("paper_id"),
		SubjectID:  r.URL.Query().Get("subject_id"),
		Status:     r.URL.Query().Get("status"),
		Difficulty: r.URL.Query().Get("difficulty"),
	}
	res, err := h.svc.GetFullSyllabus(userID, q)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) ListPapers(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	res, err := h.svc.ListPapers(userID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) ListSubjects(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	res, err := h.svc.ListSubjects(userID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) ListTopics(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	q := TopicQuery{
		Search:     r.URL.Query().Get("search"),
		StageCode:  r.URL.Query().Get("stage"),
		PaperID:    r.URL.Query().Get("paper_id"),
		SubjectID:  r.URL.Query().Get("subject_id"),
		Status:     r.URL.Query().Get("status"),
		Difficulty: r.URL.Query().Get("difficulty"),
	}
	res, err := h.svc.ListTopics(userID, q)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) GetTopic(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	res, err := h.svc.GetTopic(userID, id)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) GetTopicResources(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	res, err := h.svc.GetTopicResources(userID, id)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}
