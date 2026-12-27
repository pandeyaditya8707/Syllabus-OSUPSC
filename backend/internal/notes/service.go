package notes

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"gorm.io/gorm"
)

type Service struct {
	db  *gorm.DB
	cfg *config.Config
}

func NewService(db *gorm.DB, cfg *config.Config) *Service {
	return &Service{db: db, cfg: cfg}
}

type CreateNoteInput struct {
	TopicID         *string  `json:"topic_id"`
	ChapterID       *string  `json:"chapter_id"`
	Title           string   `json:"title"`
	ContentMarkdown string   `json:"content_markdown"`
	Category        string   `json:"category"`
	Tags            []string `json:"tags"`
	IsPinned        bool     `json:"is_pinned"`
}

type UpdateNoteInput struct {
	TopicID         *string  `json:"topic_id"`
	Title           *string  `json:"title"`
	ContentMarkdown *string  `json:"content_markdown"`
	Category        *string  `json:"category"`
	Tags            []string `json:"tags"`
	IsPinned        *bool    `json:"is_pinned"`
}

type ToggleBookmarkInput struct {
	EntityType string `json:"entity_type"`
	EntityID   string `json:"entity_id"`
	Label      string `json:"label"`
}

func (s *Service) List(userID, search, topicID, category string) ([]models.UserNote, error) {
	var list []models.UserNote
	q := s.db.Where("user_id = ?", userID)
	if topicID != "" {
		q = q.Where("topic_id = ?", topicID)
	}
	if category != "" {
		q = q.Where("category = ?", category)
	}
	if strings.TrimSpace(search) != "" {
		like := "%" + strings.ToLower(strings.TrimSpace(search)) + "%"
		q = q.Where("LOWER(title) LIKE ? OR LOWER(content_markdown) LIKE ?", like, like)
	}
	if err := q.Order("is_pinned DESC, updated_at DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) Create(userID string, input CreateNoteInput) (*models.UserNote, error) {
	if strings.TrimSpace(input.Title) == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_title", "Note title is required")
	}
	if input.Category == "" {
		input.Category = "personal_notes"
	}
	tagsBytes, _ := json.Marshal(input.Tags)
	if len(input.Tags) == 0 {
		tagsBytes = []byte("[]")
	}
	note := &models.UserNote{
		ID:              models.NewUUID(),
		UserID:          userID,
		TopicID:         input.TopicID,
		ChapterID:       input.ChapterID,
		Title:           strings.TrimSpace(input.Title),
		ContentMarkdown: input.ContentMarkdown,
		Category:        input.Category,
		TagsJSON:        string(tagsBytes),
		IsPinned:        input.IsPinned,
	}
	if err := s.db.Create(note).Error; err != nil {
		return nil, err
	}
	return note, nil
}

func (s *Service) Update(userID, id string, input UpdateNoteInput) (*models.UserNote, error) {
	var note models.UserNote
	if err := s.db.Where("id = ? AND user_id = ?", id, userID).First(&note).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, middleware.NewAppError(http.StatusNotFound, "note_not_found", "Note not found")
		}
		return nil, err
	}
	updates := map[string]any{}
	if input.TopicID != nil {
		updates["topic_id"] = *input.TopicID
	}
	if input.Title != nil && strings.TrimSpace(*input.Title) != "" {
		updates["title"] = strings.TrimSpace(*input.Title)
	}
	if input.ContentMarkdown != nil {
		updates["content_markdown"] = *input.ContentMarkdown
	}
	if input.Category != nil {
		updates["category"] = *input.Category
	}
	if input.Tags != nil {
		b, _ := json.Marshal(input.Tags)
		updates["tags_json"] = string(b)
	}
	if input.IsPinned != nil {
		updates["is_pinned"] = *input.IsPinned
	}
	if len(updates) > 0 {
		if err := s.db.Model(&note).Updates(updates).Error; err != nil {
			return nil, err
		}
		_ = s.db.Where("id = ?", id).First(&note).Error
	}
	return &note, nil
}

func (s *Service) Delete(userID, id string) error {
	res := s.db.Where("id = ? AND user_id = ?", id, userID).Delete(&models.UserNote{})
	if res.Error != nil {
		return res.Error
	}
	if res.RowsAffected == 0 {
		return middleware.NewAppError(http.StatusNotFound, "note_not_found", "Note not found")
	}
	return nil
}

func (s *Service) ToggleBookmark(userID string, input ToggleBookmarkInput) (map[string]any, error) {
	if input.EntityType == "" || input.EntityID == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_bookmark", "entity_type and entity_id are required")
	}
	var existing models.Bookmark
	err := s.db.Where("user_id = ? AND entity_type = ? AND entity_id = ?", userID, input.EntityType, input.EntityID).First(&existing).Error
	if err == nil {
		if delErr := s.db.Delete(&existing).Error; delErr != nil {
			return nil, delErr
		}
		return map[string]any{"bookmarked": false}, nil
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	bm := &models.Bookmark{
		ID:         models.NewUUID(),
		UserID:     userID,
		EntityType: input.EntityType,
		EntityID:   input.EntityID,
		Label:      input.Label,
	}
	if err := s.db.Create(bm).Error; err != nil {
		return nil, err
	}
	return map[string]any{"bookmarked": true, "bookmark": bm}, nil
}

func (s *Service) ListBookmarks(userID string) ([]models.Bookmark, error) {
	var list []models.Bookmark
	if err := s.db.Where("user_id = ?", userID).Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func isValidUTF8Prefix(b []byte, mightTruncate bool) bool {
	if utf8.Valid(b) {
		return true
	}
	if !mightTruncate || len(b) == 0 {
		return false
	}
	for trim := 1; trim <= 3 && trim <= len(b); trim++ {
		prefix := b[:len(b)-trim]
		if utf8.Valid(prefix) {
			return utf8.RuneStart(b[len(b)-trim])
		}
	}
	return false
}

func (s *Service) UploadFile(userID string, topicID *string, category, origName, mimeType string, body io.Reader, maxBytes int64) (*models.UploadedFile, error) {
	ext := strings.ToLower(filepath.Ext(origName))
	if ext != ".pdf" && ext != ".md" && ext != ".txt" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "unsupported_file_type", "Only PDF, Markdown, and TXT files are allowed")
	}

	sniffBuf := make([]byte, 512)
	headLen, readErr := io.ReadFull(io.LimitReader(body, maxBytes+1), sniffBuf)
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		var maxBytesErr *http.MaxBytesError
		if errors.As(readErr, &maxBytesErr) {
			return nil, middleware.NewAppError(http.StatusRequestEntityTooLarge, "file_too_large", "Uploaded file exceeds size limit")
		}
		return nil, readErr
	}
	head := sniffBuf[:headLen]
	detectedMIME := http.DetectContentType(head)
	if ext == ".pdf" {
		if !bytes.HasPrefix(head, []byte("%PDF-")) {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_file_content", "File content does not match PDF header")
		}
		detectedMIME = "application/pdf"
	} else {
		if bytes.IndexByte(head, 0) >= 0 || !isValidUTF8Prefix(head, headLen == 512) || !strings.HasPrefix(detectedMIME, "text/") {
			return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_file_content", "Text/Markdown file must contain valid UTF-8 text without binary bytes")
		}
	}

	if err := os.MkdirAll(s.cfg.UploadDir, 0o750); err != nil {
		return nil, err
	}
	storedName := fmt.Sprintf("%s%s", models.NewUUID(), ext)
	fullPath := filepath.Join(s.cfg.UploadDir, storedName)

	f, err := os.OpenFile(fullPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return nil, err
	}

	src := io.MultiReader(bytes.NewReader(head), body)
	limited := io.LimitReader(src, maxBytes+1)
	n, err := io.Copy(f, limited)
	closeErr := f.Close()
	if err != nil {
		_ = os.Remove(fullPath)
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return nil, middleware.NewAppError(http.StatusRequestEntityTooLarge, "file_too_large", "Uploaded file exceeds size limit")
		}
		return nil, err
	}
	if closeErr != nil {
		_ = os.Remove(fullPath)
		return nil, closeErr
	}
	if n > maxBytes {
		_ = os.Remove(fullPath)
		return nil, middleware.NewAppError(http.StatusRequestEntityTooLarge, "file_too_large", "Uploaded file exceeds size limit")
	}

	if category == "" {
		category = "personal_notes"
	}
	rec := &models.UploadedFile{
		ID:               models.NewUUID(),
		UserID:           userID,
		TopicID:          topicID,
		OriginalFilename: filepath.Base(origName),
		StoredFilename:   storedName,
		MimeType:         detectedMIME,
		SizeBytes:        n,
		Category:         category,
	}
	if err := s.db.Create(rec).Error; err != nil {
		_ = os.Remove(fullPath)
		return nil, err
	}
	return rec, nil
}

func (s *Service) ListFiles(userID string) ([]models.UploadedFile, error) {
	var list []models.UploadedFile
	if err := s.db.Where("user_id = ?", userID).Order("created_at DESC").Find(&list).Error; err != nil {
		return nil, err
	}
	return list, nil
}

func (s *Service) GetFileForDownload(userID, fileID string) (*models.UploadedFile, string, error) {
	var uf models.UploadedFile
	if err := s.db.Where("id = ? AND user_id = ?", fileID, userID).First(&uf).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, "", middleware.NewAppError(http.StatusNotFound, "file_not_found", "File not found")
		}
		return nil, "", err
	}
	baseDir := filepath.Clean(s.cfg.UploadDir)
	targetPath := filepath.Clean(filepath.Join(baseDir, uf.StoredFilename))
	rel, err := filepath.Rel(baseDir, targetPath)
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, "", middleware.NewAppError(http.StatusBadRequest, "invalid_file_path", "Invalid file path")
	}
	return &uf, targetPath, nil
}
