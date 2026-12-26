package practice

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/syllabusos/backend/internal/middleware"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) ListQuestions(w http.ResponseWriter, r *http.Request) {
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	q := QuestionQuery{
		SubjectID: r.URL.Query().Get("subject_id"),
		TopicID:   r.URL.Query().Get("topic_id"),
		ExamStage: r.URL.Query().Get("exam_stage"),
		IsPYQ:     r.URL.Query().Get("is_pyq"),
		Limit:     limit,
	}
	res, err := h.svc.ListQuestions(q)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) CreateQuiz(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var input CreateQuizInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.CreateQuiz(userID, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) SubmitQuiz(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	var input SubmitQuizInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.SubmitQuiz(userID, id, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) GetQuizResult(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	res, err := h.svc.GetQuizResult(userID, id)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) QuizHistory(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	res, err := h.svc.History(userID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) ListMocks(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	res, err := h.svc.ListMocks(userID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) CreateMock(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var input CreateMockInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.CreateMock(userID, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) StartMock(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	res, err := h.svc.StartMock(userID, id)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusCreated, res)
}

func (h *Handler) SubmitMock(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	id := chi.URLParam(r, "id")
	var input SubmitQuizInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.SubmitMock(userID, id, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) MockHistory(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	res, err := h.svc.MockHistory(userID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}
