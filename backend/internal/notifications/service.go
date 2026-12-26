package notifications

import (
	"errors"
	"net/http"
	"time"

	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type Service struct {
	db *gorm.DB
}

func NewService(db *gorm.DB) *Service {
	return &Service{db: db}
}

func (s *Service) List(userID string, unreadOnly bool) ([]models.Notification, error) {
	var list []models.Notification
	q := s.db.Where("user_id = ?", userID)
	if unreadOnly {
		q = q.Where("is_read = ?", false)
	}
	if err := q.Order("created_at DESC").Limit(50).Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) MarkRead(userID, id string) (*models.Notification, error) {
	var n models.Notification
	if err := s.db.Where("id = ? AND user_id = ?", id, userID).First(&n).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "notification_not_found", "Notification not found")
		}
		return nil, err
	}
	now := time.Now().UTC()
	if err := s.db.Model(&n).Updates(map[string]any{"is_read": true, "read_at": now}).Error; err != nil {
		return nil, err
	}
	_ = s.db.Where("id = ?", id).First(&n).Error
	return &n, nil
}

func (s *Service) MarkAllRead(userID string) error {
	now := time.Now().UTC()
	return s.db.Model(&models.Notification{}).
		Where("user_id = ? AND is_read = ?", userID, false).
		Updates(map[string]any{"is_read": true, "read_at": now}).Error
}

func CreateIdempotent(tx *gorm.DB, userID, nType, title, message, linkURL, dedupeKey string) error {
	if dedupeKey != "" {
		var count int64
		_ = tx.Model(&models.Notification{}).Where("user_id = ? AND dedupe_key = ?", userID, dedupeKey).Count(&count).Error
		if count > 0 {
			return nil
		}
	}
	var dk *string
	if dedupeKey != "" {
		dk = &dedupeKey
	}
	return tx.Create(&models.Notification{
		ID:               models.NewUUID(),
		UserID:           userID,
		NotificationType: nType,
		Title:            title,
		Message:          message,
		LinkURL:          linkURL,
		IsRead:           false,
		DedupeKey:        dk,
	}).Error
}
