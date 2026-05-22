package server

import (
	"context"
	"net/http"
	"strings"

	"git.subcult.tv/PatrickFanella/llama-line/internal/config"
)

type contextKey string

const ClientNameKey contextKey = "client_name"

// AuthMiddleware validates Bearer tokens and attaches ClientName to context.
// Returns 401 on missing or invalid token.
func AuthMiddleware(keys []config.APIKey, next http.Handler) http.Handler {
	keyMap := make(map[string]string, len(keys))
	for _, k := range keys {
		keyMap[k.Key] = k.Name
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		token, found := strings.CutPrefix(auth, "Bearer ")
		if !found || token == "" {
			writeError(w, http.StatusUnauthorized, "unauthorized", 0, 0)
			return
		}
		name, ok := keyMap[token]
		if !ok {
			writeError(w, http.StatusUnauthorized, "unauthorized", 0, 0)
			return
		}
		ctx := context.WithValue(r.Context(), ClientNameKey, name)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// clientNameFromCtx extracts the client name from context, or returns "unknown".
func clientNameFromCtx(ctx context.Context) string {
	if name, ok := ctx.Value(ClientNameKey).(string); ok {
		return name
	}
	return "unknown"
}
