package auth

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/syllabusos/backend/internal/config"
	"github.com/syllabusos/backend/internal/middleware"
	"github.com/syllabusos/backend/internal/models"
	"golang.org/x/crypto/argon2"
	"gorm.io/gorm"
)

const (
	maxPasswordBytes  = 128
	dummyPasswordHash = "$argon2id$v=19$m=65536,t=1,p=4$c29tZXNhbHR2YWx1ZTE2Yg$AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
)

var errTokenReuseDetected = errors.New("refresh token reuse detected")

type Service struct {
	db  *gorm.DB
	cfg *config.Config
}

func NewService(db *gorm.DB, cfg *config.Config) *Service {
	return &Service{db: db, cfg: cfg}
}

type RegisterInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name"`
}

type LoginInput struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RefreshInput struct {
	RefreshToken string `json:"refresh_token"`
}

type AuthTokens struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	ExpiresIn    int64        `json:"expires_in"`
	User         *models.User `json:"user"`
}

type jwtClaims struct {
	UserID string `json:"uid"`
	Role   string `json:"role"`
	Email  string `json:"email"`
	jwt.RegisteredClaims
}

func (s *Service) Register(input RegisterInput, ip string) (*AuthTokens, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	fullName := strings.TrimSpace(input.FullName)

	if email == "" || !strings.Contains(email, "@") || len(email) > 254 {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_email", "Please provide a valid email address")
	}
	if len(input.Password) < 8 {
		return nil, middleware.NewAppError(http.StatusBadRequest, "weak_password", "Password must be at least 8 characters long")
	}
	if len(input.Password) > maxPasswordBytes {
		return nil, middleware.NewAppError(http.StatusBadRequest, "password_too_long", "Password must not exceed 128 bytes")
	}
	if fullName == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "invalid_name", "Full name is required")
	}

	var existing int64
	if err := s.db.Model(&models.User{}).Where("email = ?", email).Count(&existing).Error; err != nil {
		return nil, err
	}
	if existing > 0 {
		return nil, middleware.NewAppError(http.StatusConflict, "email_exists", "An account with this email already exists")
	}

	hash, err := hashPassword(input.Password)
	if err != nil {
		return nil, err
	}

	now := time.Now().UTC()
	user := &models.User{
		ID:                  models.NewUUID(),
		Email:               email,
		PasswordHash:        hash,
		FullName:            fullName,
		Role:                "aspirant",
		IsActive:            true,
		OnboardingCompleted: false,
		LastLoginAt:         &now,
	}

	err = s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(user).Error; err != nil {
			return err
		}
		pref := &models.UserPreference{
			ID:                     models.NewUUID(),
			UserID:                 user.ID,
			Theme:                  "light",
			DailyStudyHours:        6.0,
			WeeklyAvailabilityJSON: `{"mon":6,"tue":6,"wed":6,"thu":6,"fri":6,"sat":6,"sun":4}`,
			PreferredSchedule:      "morning",
			PreparationStage:       "beginner",
			PreferredResourcesJSON: "[]",
			RevisionIntervalsJSON:  "[1,7,21,45,90]",
			BufferDayOfWeek:        0,
		}
		if err := tx.Create(pref).Error; err != nil {
			return err
		}
		streak := &models.UserStreak{
			ID:     models.NewUUID(),
			UserID: user.ID,
		}
		if err := tx.Create(streak).Error; err != nil {
			return err
		}
		metaBytes, _ := json.Marshal(map[string]any{
			"email": user.Email,
			"role":  user.Role,
		})
		return tx.Create(&models.AuditLog{
			ID:           models.NewUUID(),
			UserID:       &user.ID,
			Action:       "user_registered",
			EntityType:   "user",
			EntityID:     user.ID,
			MetadataJSON: string(metaBytes),
			IPAddress:    ip,
		}).Error
	})
	if err != nil {
		if isDuplicateKeyError(err) {
			return nil, middleware.NewAppError(http.StatusConflict, "email_exists", "An account with this email already exists")
		}
		return nil, err
	}

	return s.issueTokens(user, "")
}

func (s *Service) Login(input LoginInput, ip string) (*AuthTokens, error) {
	email := strings.ToLower(strings.TrimSpace(input.Email))
	if email == "" || input.Password == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "missing_credentials", "Email and password are required")
	}
	if len(input.Password) > maxPasswordBytes {
		return nil, middleware.NewAppError(http.StatusBadRequest, "password_too_long", "Password must not exceed 128 bytes")
	}

	var user models.User
	if err := s.db.Where("email = ?", email).First(&user).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			_, _ = verifyPassword(input.Password, dummyPasswordHash)
			return nil, middleware.NewAppError(http.StatusUnauthorized, "invalid_credentials", "Invalid email or password")
		}
		return nil, err
	}

	ok, err := verifyPassword(input.Password, user.PasswordHash)
	if err != nil || !ok {
		return nil, middleware.NewAppError(http.StatusUnauthorized, "invalid_credentials", "Invalid email or password")
	}
	if !user.IsActive {
		return nil, middleware.NewAppError(http.StatusForbidden, "account_disabled", "This account has been deactivated")
	}

	now := time.Now().UTC()
	if err := s.db.Model(&user).Update("last_login_at", now).Error; err != nil {
		return nil, err
	}
	user.LastLoginAt = &now

	metaBytes, _ := json.Marshal(map[string]any{
		"email": user.Email,
		"role":  user.Role,
	})
	if err := s.db.Create(&models.AuditLog{
		ID:           models.NewUUID(),
		UserID:       &user.ID,
		Action:       "user_login",
		EntityType:   "user",
		EntityID:     user.ID,
		MetadataJSON: string(metaBytes),
		IPAddress:    ip,
	}).Error; err != nil {
		return nil, err
	}

	return s.issueTokens(&user, "")
}

func (s *Service) Refresh(rawToken string) (*AuthTokens, error) {
	if strings.TrimSpace(rawToken) == "" {
		return nil, middleware.NewAppError(http.StatusBadRequest, "missing_refresh_token", "Refresh token is required")
	}
	hash := hashToken(rawToken)
	now := time.Now().UTC()

	var familyID string
	var tokens *AuthTokens
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var stored models.RefreshToken
		if err := tx.Where("token_hash = ?", hash).First(&stored).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return middleware.NewAppError(http.StatusUnauthorized, "invalid_refresh_token", "Invalid refresh token")
			}
			return err
		}
		familyID = stored.FamilyID
		if stored.RevokedAt != nil {
			return errTokenReuseDetected
		}
		if now.After(stored.ExpiresAt) {
			return middleware.NewAppError(http.StatusUnauthorized, "refresh_token_expired", "Refresh token has expired")
		}

		var user models.User
		if err := tx.Where("id = ?", stored.UserID).First(&user).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return middleware.NewAppError(http.StatusUnauthorized, "user_not_found", "Account not found")
			}
			return err
		}
		if !user.IsActive {
			return middleware.NewAppError(http.StatusForbidden, "account_disabled", "Account is disabled")
		}

		plainRefresh, newHash, err := generateRefreshToken()
		if err != nil {
			return err
		}
		newID := models.NewUUID()
		res := tx.Model(&models.RefreshToken{}).
			Where("id = ? AND revoked_at IS NULL", stored.ID).
			Updates(map[string]any{"revoked_at": now, "replaced_by": newID})
		if res.Error != nil {
			return res.Error
		}
		if res.RowsAffected == 0 {
			return errTokenReuseDetected
		}
		newRec := &models.RefreshToken{
			ID:        newID,
			UserID:    user.ID,
			TokenHash: newHash,
			FamilyID:  stored.FamilyID,
			ExpiresAt: now.Add(s.cfg.JWTRefreshTTL),
		}
		if err := tx.Create(newRec).Error; err != nil {
			return err
		}
		access, expSec, err := s.signAccessToken(&user)
		if err != nil {
			return err
		}
		tokens = &AuthTokens{
			AccessToken:  access,
			RefreshToken: plainRefresh,
			ExpiresIn:    expSec,
			User:         &user,
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, errTokenReuseDetected) {
			if familyID != "" {
				_ = s.db.Model(&models.RefreshToken{}).
					Where("family_id = ? AND revoked_at IS NULL", familyID).
					Update("revoked_at", now).Error
			}
			return nil, middleware.NewAppError(http.StatusUnauthorized, "token_reuse_detected", "Refresh token has already been rotated or revoked")
		}
		return nil, err
	}
	return tokens, nil
}

func (s *Service) Logout(rawToken, bearerToken, ip string) error {
	now := time.Now().UTC()
	var userID string
	var revokedCount int64

	if strings.TrimSpace(rawToken) != "" {
		hash := hashToken(rawToken)
		var stored models.RefreshToken
		if err := s.db.Where("token_hash = ?", hash).First(&stored).Error; err == nil {
			userID = stored.UserID
		} else if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		res := s.db.Model(&models.RefreshToken{}).
			Where("token_hash = ? AND revoked_at IS NULL", hash).
			Update("revoked_at", now)
		if res.Error != nil {
			return res.Error
		}
		revokedCount = res.RowsAffected
	}

	if userID == "" && strings.TrimSpace(bearerToken) != "" {
		if claims, err := s.VerifyAccessToken(bearerToken); err == nil && claims.UserID != "" {
			userID = claims.UserID
		}
	}

	if userID != "" {
		metaBytes, _ := json.Marshal(map[string]any{
			"refresh_token_revoked": revokedCount > 0,
		})
		if err := s.db.Create(&models.AuditLog{
			ID:           models.NewUUID(),
			UserID:       &userID,
			Action:       "user_logout",
			EntityType:   "user",
			EntityID:     userID,
			MetadataJSON: string(metaBytes),
			IPAddress:    ip,
		}).Error; err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) VerifyAccessToken(tokenString string) (*middleware.AuthClaims, error) {
	parsed, err := jwt.ParseWithClaims(tokenString, &jwtClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(s.cfg.JWTSecret), nil
	}, jwt.WithValidMethods([]string{"HS256"}), jwt.WithIssuer("syllabusos"))
	if err != nil || !parsed.Valid {
		return nil, errors.New("invalid token")
	}
	claims, ok := parsed.Claims.(*jwtClaims)
	if !ok || claims.UserID == "" {
		return nil, errors.New("invalid claims")
	}
	return &middleware.AuthClaims{
		UserID: claims.UserID,
		Role:   claims.Role,
		Email:  claims.Email,
	}, nil
}

func (s *Service) issueTokens(user *models.User, familyID string) (*AuthTokens, error) {
	if familyID == "" {
		familyID = models.NewUUID()
	}
	plainRefresh, refreshHash, err := generateRefreshToken()
	if err != nil {
		return nil, err
	}
	rec := &models.RefreshToken{
		ID:        models.NewUUID(),
		UserID:    user.ID,
		TokenHash: refreshHash,
		FamilyID:  familyID,
		ExpiresAt: time.Now().UTC().Add(s.cfg.JWTRefreshTTL),
	}
	if err := s.db.Create(rec).Error; err != nil {
		return nil, err
	}
	access, expSec, err := s.signAccessToken(user)
	if err != nil {
		return nil, err
	}
	return &AuthTokens{
		AccessToken:  access,
		RefreshToken: plainRefresh,
		ExpiresIn:    expSec,
		User:         user,
	}, nil
}

func (s *Service) signAccessToken(user *models.User) (string, int64, error) {
	now := time.Now().UTC()
	exp := now.Add(s.cfg.JWTAccessTTL)
	claims := jwtClaims{
		UserID: user.ID,
		Role:   user.Role,
		Email:  user.Email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   user.ID,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
			Issuer:    "syllabusos",
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := t.SignedString([]byte(s.cfg.JWTSecret))
	if err != nil {
		return "", 0, err
	}
	return signed, int64(s.cfg.JWTAccessTTL.Seconds()), nil
}

func generateRefreshToken() (string, string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	plain := base64.RawURLEncoding.EncodeToString(b)
	return plain, hashToken(plain), nil
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func HashPasswordForSeed(password string) (string, error) {
	return hashPassword(password)
}

func hashPassword(password string) (string, error) {
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hash := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, 32)
	b64Salt := base64.RawStdEncoding.EncodeToString(salt)
	b64Hash := base64.RawStdEncoding.EncodeToString(hash)
	return fmt.Sprintf("$argon2id$v=19$m=65536,t=1,p=4$%s$%s", b64Salt, b64Hash), nil
}

func verifyPassword(password, encoded string) (bool, error) {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false, errors.New("invalid hash format")
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false, err
	}
	expected, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil {
		return false, err
	}
	actual := argon2.IDKey([]byte(password), salt, 1, 64*1024, 4, uint32(len(expected)))
	return subtle.ConstantTimeCompare(actual, expected) == 1, nil
}

func isDuplicateKeyError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, gorm.ErrDuplicatedKey) {
		return true
	}
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "unique") || strings.Contains(msg, "duplicate")
}
