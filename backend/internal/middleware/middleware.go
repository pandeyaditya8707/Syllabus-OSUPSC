package middleware

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"runtime/debug"
	"strings"
	"sync"
	"time"
)

type contextKey string

const (
	UserIDKey   contextKey = "user_id"
	UserRoleKey contextKey = "user_role"
	UserEmailKey contextKey = "user_email"
)

type AuthClaims struct {
	UserID string
	Role   string
	Email  string
}

type TokenVerifier interface {
	VerifyAccessToken(tokenString string) (*AuthClaims, error)
}

type AppError struct {
	Status  int    `json:"-"`
	Code    string `json:"code"`
	Message string `json:"message"`
	Details any    `json:"details,omitempty"`
}

func (e *AppError) Error() string {
	return e.Message
}

func NewAppError(status int, code, message string) *AppError {
	return &AppError{Status: status, Code: code, Message: message}
}

type Envelope struct {
	Success bool      `json:"success"`
	Data    any       `json:"data,omitempty"`
	Error   *AppError `json:"error,omitempty"`
}

func WriteJSON(w http.ResponseWriter, status int, data any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(Envelope{
		Success: status >= 200 && status < 300,
		Data:    data,
	})
}

func WriteError(w http.ResponseWriter, err error) {
	var appErr *AppError
	if errors.As(err, &appErr) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(appErr.Status)
		_ = json.NewEncoder(w).Encode(Envelope{
			Success: false,
			Error:   appErr,
		})
		return
	}
	slog.Error("unhandled internal error", "error", err)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusInternalServerError)
	_ = json.NewEncoder(w).Encode(Envelope{
		Success: false,
		Error: &AppError{
			Status:  http.StatusInternalServerError,
			Code:    "internal_error",
			Message: "An unexpected internal error occurred",
		},
	})
}

func DecodeJSON(r *http.Request, dst any) error {
	if r.Body == nil {
		return NewAppError(http.StatusBadRequest, "empty_body", "Request body is required")
	}
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return NewAppError(http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds maximum allowed size")
		}
		if errors.Is(err, io.EOF) {
			return NewAppError(http.StatusBadRequest, "empty_body", "Request body cannot be empty")
		}
		return NewAppError(http.StatusBadRequest, "invalid_json", fmt.Sprintf("Invalid JSON payload: %v", err))
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return NewAppError(http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds maximum allowed size")
		}
		return NewAppError(http.StatusBadRequest, "invalid_json", "Request body must contain a single JSON value")
	}
	return nil
}

func DecodeJSONFlexible(r *http.Request, dst any) error {
	if r.Body == nil {
		return NewAppError(http.StatusBadRequest, "empty_body", "Request body is required")
	}
	dec := json.NewDecoder(r.Body)
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return NewAppError(http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds maximum allowed size")
		}
		if errors.Is(err, io.EOF) {
			return NewAppError(http.StatusBadRequest, "empty_body", "Request body cannot be empty")
		}
		return NewAppError(http.StatusBadRequest, "invalid_json", fmt.Sprintf("Invalid JSON payload: %v", err))
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		var maxErr *http.MaxBytesError
		if errors.As(err, &maxErr) {
			return NewAppError(http.StatusRequestEntityTooLarge, "payload_too_large", "Request body exceeds maximum allowed size")
		}
		return NewAppError(http.StatusBadRequest, "invalid_json", "Request body must contain a single JSON value")
	}
	return nil
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (sw *statusWriter) WriteHeader(code int) {
	sw.status = code
	sw.ResponseWriter.WriteHeader(code)
}

func LoggingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		slog.Info("http request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", sw.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", ClientIP(r),
		)
	})
}

func RecoverMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				slog.Error("panic recovered", "panic", rec, "stack", string(debug.Stack()))
				WriteError(w, NewAppError(http.StatusInternalServerError, "panic", "Internal server error"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func SecurityHeadersMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		next.ServeHTTP(w, r)
	})
}

func MaxBytesMiddleware(maxBytes int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Body != nil && !strings.HasPrefix(r.Header.Get("Content-Type"), "multipart/form-data") {
				r.Body = http.MaxBytesReader(w, r.Body, maxBytes)
			}
			next.ServeHTTP(w, r)
		})
	}
}

func AuthMiddleware(verifier TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			authHeader := r.Header.Get("Authorization")
			if authHeader == "" || !strings.HasPrefix(authHeader, "Bearer ") {
				WriteError(w, NewAppError(http.StatusUnauthorized, "unauthorized", "Missing or invalid Authorization header"))
				return
			}
			token := strings.TrimSpace(strings.TrimPrefix(authHeader, "Bearer "))
			claims, err := verifier.VerifyAccessToken(token)
			if err != nil {
				WriteError(w, NewAppError(http.StatusUnauthorized, "invalid_token", "Invalid or expired access token"))
				return
			}
			ctx := context.WithValue(r.Context(), UserIDKey, claims.UserID)
			ctx = context.WithValue(ctx, UserRoleKey, claims.Role)
			ctx = context.WithValue(ctx, UserEmailKey, claims.Email)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func RequireRole(roles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]bool, len(roles))
	for _, r := range roles {
		allowed[r] = true
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(UserRoleKey).(string)
			if !allowed[role] {
				WriteError(w, NewAppError(http.StatusForbidden, "forbidden", "Insufficient permissions for this resource"))
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func UserIDFromContext(ctx context.Context) string {
	v, _ := ctx.Value(UserIDKey).(string)
	return v
}

func UserRoleFromContext(ctx context.Context) string {
	v, _ := ctx.Value(UserRoleKey).(string)
	return v
}

var (
	proxyMu           sync.RWMutex
	trustAllProxies   bool
	trustedProxyCIDRs []*net.IPNet
)

func ConfigureTrustedProxies(trustProxy bool, cidrsCSV string) error {
	var nets []*net.IPNet
	for _, raw := range strings.Split(cidrsCSV, ",") {
		entry := strings.TrimSpace(raw)
		if entry == "" {
			continue
		}
		_, ipNet, err := net.ParseCIDR(entry)
		if err != nil {
			return fmt.Errorf("invalid trusted proxy CIDR %q: %w", entry, err)
		}
		nets = append(nets, ipNet)
	}
	proxyMu.Lock()
	trustAllProxies = trustProxy
	trustedProxyCIDRs = nets
	proxyMu.Unlock()
	return nil
}

func ipInCIDRs(ip net.IP, cidrs []*net.IPNet) bool {
	if ip == nil {
		return false
	}
	for _, cidr := range cidrs {
		if cidr.Contains(ip) {
			return true
		}
	}
	return false
}

func ClientIP(r *http.Request) string {
	remoteHost, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		remoteHost = strings.TrimSpace(r.RemoteAddr)
	}

	proxyMu.RLock()
	trustAll := trustAllProxies
	cidrs := trustedProxyCIDRs
	proxyMu.RUnlock()

	if !trustAll && len(cidrs) == 0 {
		return remoteHost
	}
	if !trustAll && !ipInCIDRs(net.ParseIP(remoteHost), cidrs) {
		return remoteHost
	}

	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return remoteHost
	}
	parts := strings.Split(xff, ",")

	if len(cidrs) > 0 {
		for i := len(parts) - 1; i >= 0; i-- {
			ip := net.ParseIP(strings.TrimSpace(parts[i]))
			if ip == nil {
				break
			}
			if ipInCIDRs(ip, cidrs) {
				continue
			}
			return ip.String()
		}
		return remoteHost
	}

	var rightmostValid net.IP
	for i := len(parts) - 1; i >= 0; i-- {
		ip := net.ParseIP(strings.TrimSpace(parts[i]))
		if ip == nil {
			break
		}
		if rightmostValid == nil {
			rightmostValid = ip
		}
		if ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
			continue
		}
		return ip.String()
	}
	if rightmostValid != nil {
		return rightmostValid.String()
	}
	return remoteHost
}

const maxRateLimitEntries = 10000

type rateEntry struct {
	count   int
	resetAt time.Time
}

type RateLimiter struct {
	mu        sync.Mutex
	entries   map[string]*rateEntry
	limit     int
	window    time.Duration
	lastSweep time.Time
}

func NewRateLimiter(limit int, window time.Duration) *RateLimiter {
	return &RateLimiter{
		entries:   make(map[string]*rateEntry),
		limit:     limit,
		window:    window,
		lastSweep: time.Now(),
	}
}

func (rl *RateLimiter) evictExpiredLocked(now time.Time) {
	for k, v := range rl.entries {
		if now.After(v.resetAt) {
			delete(rl.entries, k)
		}
	}
	rl.lastSweep = now
}

func (rl *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := ClientIP(r) + ":" + r.URL.Path
		now := time.Now()

		sweepEvery := rl.window
		if sweepEvery <= 0 {
			sweepEvery = 50 * time.Millisecond
		}

		rl.mu.Lock()
		if now.Sub(rl.lastSweep) >= sweepEvery {
			rl.evictExpiredLocked(now)
		}
		entry, ok := rl.entries[key]
		if !ok {
			if len(rl.entries) >= maxRateLimitEntries {
				rl.evictExpiredLocked(now)
				if len(rl.entries) >= maxRateLimitEntries {
					evicted := 0
					for k := range rl.entries {
						delete(rl.entries, k)
						evicted++
						if evicted >= 64 {
							break
						}
					}
				}
			}
			rl.entries[key] = &rateEntry{count: 1, resetAt: now.Add(rl.window)}
			rl.mu.Unlock()
			next.ServeHTTP(w, r)
			return
		}
		if now.After(entry.resetAt) {
			entry.count = 1
			entry.resetAt = now.Add(rl.window)
			rl.mu.Unlock()
			next.ServeHTTP(w, r)
			return
		}
		if entry.count >= rl.limit {
			rl.mu.Unlock()
			WriteError(w, NewAppError(http.StatusTooManyRequests, "rate_limited", "Too many requests; please try again shortly"))
			return
		}
		entry.count++
		rl.mu.Unlock()
		next.ServeHTTP(w, r)
	})
}
