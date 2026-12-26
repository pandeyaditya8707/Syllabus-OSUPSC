package ai

import (
	"net/http"
	"strconv"

	"github.com/syllabusos/backend/internal/middleware"
)

type Handler struct {
	svc *Service
}

func NewHandler(svc *Service) *Handler {
	return &Handler{svc: svc}
}

func (h *Handler) Chat(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var input ChatInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.Chat(r.Context(), userID, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) PlanRecommendation(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var input PlanRecommendationInput
	if err := middleware.DecodeJSONFlexible(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.RecommendPlan(r.Context(), userID, input.Reason)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) GenerateQuestions(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var input GenerateQuestionsInput
	if err := middleware.DecodeJSON(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.GenerateQuestions(r.Context(), userID, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) GenerateAnswerPrompt(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var input AnswerPromptInput
	if err := middleware.DecodeJSONFlexible(r, &input); err != nil {
		middleware.WriteError(w, err)
		return
	}
	res, err := h.svc.GenerateAnswerPrompt(r.Context(), userID, input)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

type EvaluateProfileInput struct {
	Trigger string `json:"trigger"`
}

func (h *Handler) EvaluateProfile(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	var input EvaluateProfileInput
	_ = middleware.DecodeJSONFlexible(r, &input)
	if input.Trigger == "" {
		input.Trigger = "manual"
	}
	res, err := h.svc.EvaluateAndUpdateProfile(r.Context(), userID, input.Trigger)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) GetProfileEvaluation(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	res, err := h.svc.GetProfileEvaluation(userID)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) ListRuns(w http.ResponseWriter, r *http.Request) {
	userID := middleware.UserIDFromContext(r.Context())
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	res, err := h.svc.ListRuns(userID, limit)
	if err != nil {
		middleware.WriteError(w, err)
		return
	}
	middleware.WriteJSON(w, http.StatusOK, res)
}

func (h *Handler) Status(w http.ResponseWriter, r *http.Request) {
	res := h.svc.Status(r.Context())
	middleware.WriteJSON(w, http.StatusOK, res)
}
