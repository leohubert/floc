// Package auth : authentification « foyer » par sessions serveur (cookie
// HttpOnly) + interceptor Connect. Pas de JWT/OIDC (§6, O-4). L'interceptor lit
// le cookie de session sur chaque requête, résout l'utilisateur et le pose dans
// le contexte ; les handlers Login/Setup/Logout posent/effacent le cookie.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"net/http"
	"time"

	"connectrpc.com/connect"

	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/store"
)

// CookieName : nom du cookie de session. HttpOnly côté serveur.
const CookieName = "floc_session"

// SessionTTL : durée de vie d'une session (~30 jours).
const SessionTTL = 30 * 24 * time.Hour

// publicProcedures : liste blanche des procédures autorisées SANS session valide.
// Tout le reste exige une session (fail loud : Unauthenticated par défaut).
var publicProcedures = map[string]bool{
	"/floc.iam.v1.IamService/GetSetupStatus": true,
	"/floc.iam.v1.IamService/Setup":          true,
	"/floc.iam.v1.IamService/Login":          true,
}

// ctxKey : clé typée non exportée pour stocker l'utilisateur dans le contexte
// (évite toute collision avec d'autres packages).
type ctxKey struct{}

// WithUser pose l'utilisateur courant dans le contexte.
func WithUser(ctx context.Context, u store.User) context.Context {
	return context.WithValue(ctx, ctxKey{}, u)
}

// UserFromContext récupère l'utilisateur courant. ok=false si absent (procédure
// publique ou contexte sans auth). Le business l'utilise pour l'attribution et
// les contrôles admin.
func UserFromContext(ctx context.Context) (store.User, bool) {
	u, ok := ctx.Value(ctxKey{}).(store.User)
	return u, ok
}

// NewToken génère un token de session aléatoire (256 bits, base64url sans
// padding). crypto/rand : imprévisible, suffisant comme secret de session.
func NewToken() (string, error) {
	var b [32]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b[:]), nil
}

// SessionResolver : ce dont l'interceptor a besoin pour résoudre une session.
// Implémenté par *store.Store. Interface explicite → testable sans base réelle.
type SessionResolver interface {
	SessionUser(ctx context.Context, token string) (store.User, error)
}

// Interceptor : lit le cookie de session de l'en-tête de la requête, résout
// l'utilisateur et le pose dans le contexte. Les procédures publiques passent
// sans cookie ; toute autre procédure sans session valide → Unauthenticated.
func Interceptor(resolver SessionResolver) connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (connect.AnyResponse, error) {
			proc := req.Spec().Procedure

			token := tokenFromHeader(req.Header())
			if token != "" {
				if u, err := resolver.SessionUser(ctx, token); err == nil {
					ctx = WithUser(ctx, u)
				}
			}

			// Procédure publique : autorisée même sans session valide.
			if publicProcedures[proc] {
				return next(ctx, req)
			}

			// Procédure protégée : exige un utilisateur résolu (fail loud, message
			// générique — ne révèle pas si le cookie était absent, inconnu ou expiré).
			if _, ok := UserFromContext(ctx); !ok {
				return nil, apperr.Unauthenticatedf("authentification requise")
			}
			return next(ctx, req)
		}
	}
}

// tokenFromHeader extrait le token de session de l'en-tête Cookie de la requête.
func tokenFromHeader(h http.Header) string {
	// http.Request.Cookies a besoin d'un *http.Request ; on en fabrique un léger
	// portant uniquement l'en-tête Cookie pour réutiliser le parseur standard.
	req := &http.Request{Header: http.Header{"Cookie": h.Values("Cookie")}}
	c, err := req.Cookie(CookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

// SessionCookie construit le cookie de session à poser après Login/Setup.
// Secure N'EST PAS activé : l'instance tourne souvent en HTTP sur LAN/localhost
// (cf. README §12) ; l'activer inconditionnellement casserait login et dev.
func SessionCookie(token string) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Expires:  time.Now().Add(SessionTTL),
		MaxAge:   int(SessionTTL / time.Second),
	}
}

// ClearCookie construit un cookie expiré pour effacer la session (logout).
func ClearCookie() *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	}
}

// TokenFromHeader expose l'extraction du token (utilisée par le handler Logout
// pour connaître la session à révoquer).
func TokenFromHeader(h http.Header) string { return tokenFromHeader(h) }
