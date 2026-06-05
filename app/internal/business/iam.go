package business

import (
	"context"

	"golang.org/x/crypto/bcrypt"

	iamv1 "github.com/floc/floc/gen/floc/iam/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/auth"
	"github.com/floc/floc/internal/store"
)

// minPasswordLen : longueur minimale d'un mot de passe (garde-fou basique).
const minPasswordLen = 8

// currentUserID renvoie l'id de l'utilisateur courant pour l'attribution
// (added_by_user_id), lu du contexte posé par l'interceptor d'auth. Sous
// interceptor toute écriture est authentifiée ; chaîne vide en dernier recours.
func currentUserID(ctx context.Context) string {
	if u, ok := auth.UserFromContext(ctx); ok {
		return u.ID
	}
	return ""
}

// hashPassword hache un mot de passe avec bcrypt (coût par défaut).
func hashPassword(password string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(h), nil
}

// checkPassword compare un mot de passe en clair au hash stocké.
func checkPassword(hash, password string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// validatePassword applique la règle de longueur (fail loud côté écriture).
func validatePassword(password string) error {
	if len(password) < minPasswordLen {
		return apperr.BadRequestf("le mot de passe doit faire au moins %d caractères", minPasswordLen)
	}
	return nil
}

// openSession crée une session pour un utilisateur et renvoie son token. Le
// handler en fait un cookie (l'interceptor ne pose pas Set-Cookie aisément).
func (b *business) openSession(ctx context.Context, userID string) (string, error) {
	token, err := auth.NewToken()
	if err != nil {
		return "", err
	}
	if err := b.Store.CreateSession(ctx, token, userID, auth.SessionTTL); err != nil {
		return "", err
	}
	return token, nil
}

// requireAdmin récupère l'utilisateur courant du contexte et exige le rôle admin.
// Aucun utilisateur en contexte → Unauthenticated (ne devrait pas arriver sous
// interceptor) ; non-admin → PermissionDenied (fail loud).
func (b *business) requireAdmin(ctx context.Context) (store.User, error) {
	u, ok := auth.UserFromContext(ctx)
	if !ok {
		return store.User{}, apperr.Unauthenticatedf("authentification requise")
	}
	if !u.IsAdmin {
		return store.User{}, apperr.PermissionDeniedf("action réservée à l'administrateur du foyer")
	}
	return u, nil
}

// GetSetupStatus indique si l'instance n'a encore aucun compte (→ écran Setup).
func (b *business) GetSetupStatus(ctx context.Context, _ *iamv1.GetSetupStatusRequest) (*iamv1.GetSetupStatusResponse, error) {
	n, err := b.Store.CountUsers(ctx)
	if err != nil {
		return nil, err
	}
	return &iamv1.GetSetupStatusResponse{NeedsSetup: n == 0}, nil
}

// Setup crée le tout premier compte (admin du foyer) et ouvre une session.
// Refusé si un compte existe déjà (fail loud : Conflict) — empêche le détournement
// de l'amorçage sur une instance déjà configurée.
func (b *business) Setup(ctx context.Context, req *iamv1.SetupRequest) (*iamv1.SetupResponse, string, error) {
	n, err := b.Store.CountUsers(ctx)
	if err != nil {
		return nil, "", err
	}
	if n > 0 {
		return nil, "", apperr.Conflictf("l'instance est déjà configurée")
	}
	if req.Name == "" || req.Email == "" {
		return nil, "", apperr.BadRequestf("nom et email requis")
	}
	if err := validatePassword(req.Password); err != nil {
		return nil, "", err
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		return nil, "", err
	}
	u, err := b.Store.CreateUser(ctx, req.Name, req.Email, hash, true)
	if err != nil {
		return nil, "", err
	}
	token, err := b.openSession(ctx, u.ID)
	if err != nil {
		return nil, "", err
	}
	return &iamv1.SetupResponse{User: store.UserProto(u)}, token, nil
}

// Login vérifie email+mot de passe et ouvre une session. Identifiants invalides →
// Unauthenticated avec un message GÉNÉRIQUE : on ne révèle jamais si l'email
// existe (anti-énumération de comptes).
func (b *business) Login(ctx context.Context, req *iamv1.LoginRequest) (*iamv1.LoginResponse, string, error) {
	u, err := b.Store.GetUserByEmail(ctx, req.Email)
	if err != nil {
		// NotFound (email inconnu) → même réponse générique que mot de passe faux.
		if apperr.KindOf(err) == apperr.NotFound {
			return nil, "", apperr.Unauthenticatedf("email ou mot de passe incorrect")
		}
		return nil, "", err
	}
	if !checkPassword(u.PasswordHash, req.Password) {
		return nil, "", apperr.Unauthenticatedf("email ou mot de passe incorrect")
	}
	token, err := b.openSession(ctx, u.ID)
	if err != nil {
		return nil, "", err
	}
	return &iamv1.LoginResponse{User: store.UserProto(u)}, token, nil
}

// Logout révoque la session portée par le token (extrait du cookie par le
// handler). Token vide → no-op (idempotent).
func (b *business) Logout(ctx context.Context, token string) (*iamv1.LogoutResponse, error) {
	if token != "" {
		if err := b.Store.DeleteSession(ctx, token); err != nil {
			return nil, err
		}
	}
	return &iamv1.LogoutResponse{}, nil
}

// GetCurrentUser renvoie l'utilisateur courant (posé par l'interceptor).
func (b *business) GetCurrentUser(ctx context.Context, _ *iamv1.GetCurrentUserRequest) (*iamv1.GetCurrentUserResponse, error) {
	u, ok := auth.UserFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticatedf("authentification requise")
	}
	return &iamv1.GetCurrentUserResponse{User: store.UserProto(u)}, nil
}

// ChangePassword change le mot de passe de l'utilisateur courant. L'ancien mot de
// passe est requis et vérifié → mauvais ancien mot de passe = Unauthenticated.
func (b *business) ChangePassword(ctx context.Context, req *iamv1.ChangePasswordRequest) (*iamv1.ChangePasswordResponse, error) {
	u, ok := auth.UserFromContext(ctx)
	if !ok {
		return nil, apperr.Unauthenticatedf("authentification requise")
	}
	// On relit le hash en base (le contexte le porte mais on reste robuste).
	current, err := b.Store.GetUser(ctx, u.ID)
	if err != nil {
		return nil, err
	}
	if !checkPassword(current.PasswordHash, req.CurrentPassword) {
		return nil, apperr.Unauthenticatedf("mot de passe actuel incorrect")
	}
	if err := validatePassword(req.NewPassword); err != nil {
		return nil, err
	}
	hash, err := hashPassword(req.NewPassword)
	if err != nil {
		return nil, err
	}
	if err := b.Store.UpdatePassword(ctx, u.ID, hash); err != nil {
		return nil, err
	}
	return &iamv1.ChangePasswordResponse{}, nil
}

// ListUsers liste les comptes du foyer. Réservé à l'admin (gestion des membres).
func (b *business) ListUsers(ctx context.Context, _ *iamv1.ListUsersRequest) (*iamv1.ListUsersResponse, error) {
	if _, err := b.requireAdmin(ctx); err != nil {
		return nil, err
	}
	users, err := b.Store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]*iamv1.User, 0, len(users))
	for _, u := range users {
		out = append(out, store.UserProto(u))
	}
	return &iamv1.ListUsersResponse{Users: out}, nil
}

// CreateUser ajoute un membre du foyer. Réservé à l'admin. Email dupliqué →
// Conflict (remonté par le store).
func (b *business) CreateUser(ctx context.Context, req *iamv1.CreateUserRequest) (*iamv1.CreateUserResponse, error) {
	if _, err := b.requireAdmin(ctx); err != nil {
		return nil, err
	}
	if req.Name == "" || req.Email == "" {
		return nil, apperr.BadRequestf("nom et email requis")
	}
	if err := validatePassword(req.Password); err != nil {
		return nil, err
	}
	hash, err := hashPassword(req.Password)
	if err != nil {
		return nil, err
	}
	// Les membres ajoutés ne sont pas admin (pas de rôles fins, §6 O-4).
	u, err := b.Store.CreateUser(ctx, req.Name, req.Email, hash, false)
	if err != nil {
		return nil, err
	}
	return &iamv1.CreateUserResponse{User: store.UserProto(u)}, nil
}

// DeleteUser retire un membre. Réservé à l'admin. Garde-fous (fail loud) :
//   - on ne peut pas supprimer son propre compte (BadRequest) ;
//   - on ne peut pas supprimer le dernier admin (Conflict) — sinon l'instance
//     deviendrait ingérable.
func (b *business) DeleteUser(ctx context.Context, req *iamv1.DeleteUserRequest) (*iamv1.DeleteUserResponse, error) {
	admin, err := b.requireAdmin(ctx)
	if err != nil {
		return nil, err
	}
	if req.Id == "" {
		return nil, apperr.BadRequestf("id requis")
	}
	if req.Id == admin.ID {
		return nil, apperr.BadRequestf("impossible de supprimer son propre compte")
	}
	target, err := b.Store.GetUser(ctx, req.Id)
	if err != nil {
		return nil, err
	}
	if target.IsAdmin {
		count, err := b.Store.CountAdmins(ctx)
		if err != nil {
			return nil, err
		}
		if count <= 1 {
			return nil, apperr.Conflictf("impossible de supprimer le dernier administrateur")
		}
	}
	if err := b.Store.DeleteUser(ctx, req.Id); err != nil {
		return nil, err
	}
	return &iamv1.DeleteUserResponse{}, nil
}
