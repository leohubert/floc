package store

import (
	"context"
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	iamv1 "github.com/floc/floc/gen/floc/iam/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/database"
)

// User : représentation interne d'un compte du foyer. Le hash n'est JAMAIS
// converti vers le proto (cf. userProto) — il ne quitte pas la couche store.
type User struct {
	ID           string
	Name         string
	Email        string
	PasswordHash string
	IsAdmin      bool
	CreatedAt    int64
}

func userFromRow(u database.User) User {
	return User{
		ID: u.ID, Name: u.Name, Email: u.Email, PasswordHash: u.PasswordHash,
		IsAdmin: u.IsAdmin != 0, CreatedAt: u.CreatedAt,
	}
}

// userProto mappe vers le message proto SANS le hash (jamais exposé au client).
func userProto(u User) *iamv1.User {
	return &iamv1.User{
		Id: u.ID, Name: u.Name, Email: u.Email, IsAdmin: u.IsAdmin,
		CreatedAt: timestamppb.New(time.Unix(u.CreatedAt, 0)),
	}
}

// UserProto expose la conversion proto (sans hash) à la couche business.
func UserProto(u User) *iamv1.User { return userProto(u) }

// CountUsers : nombre total de comptes (sert au verrou de Setup).
func (s *Store) CountUsers(ctx context.Context) (int64, error) {
	return s.db.CountUsers(ctx)
}

// CountAdmins : nombre de comptes admin (garde-fou « dernier admin »).
func (s *Store) CountAdmins(ctx context.Context) (int64, error) {
	return s.db.CountAdmins(ctx)
}

// CreateUser insère un compte. Email dupliqué → Conflict (fail loud).
func (s *Store) CreateUser(ctx context.Context, name, email, passwordHash string, isAdmin bool) (User, error) {
	id := newID()
	admin := int64(0)
	if isAdmin {
		admin = 1
	}
	err := s.db.CreateUser(ctx, database.CreateUserParams{
		ID: id, Name: name, Email: email, PasswordHash: passwordHash,
		IsAdmin: admin, CreatedAt: time.Now().Unix(),
	})
	if isUniqueViolation(err) {
		return User{}, apperr.Conflictf("un compte existe déjà avec cet email")
	}
	if err != nil {
		return User{}, err
	}
	return s.GetUser(ctx, id)
}

// GetUser récupère un compte par identifiant.
func (s *Store) GetUser(ctx context.Context, id string) (User, error) {
	u, err := s.db.GetUser(ctx, id)
	if database.IsNoRows(err) {
		return User{}, apperr.NotFoundf("compte %s introuvable", id)
	}
	if err != nil {
		return User{}, err
	}
	return userFromRow(u), nil
}

// GetUserByEmail récupère un compte par email. NotFound si absent — l'appelant
// (Login) NE DOIT PAS révéler la distinction email inconnu / mot de passe faux.
func (s *Store) GetUserByEmail(ctx context.Context, email string) (User, error) {
	u, err := s.db.GetUserByEmail(ctx, email)
	if database.IsNoRows(err) {
		return User{}, apperr.NotFoundf("compte introuvable")
	}
	if err != nil {
		return User{}, err
	}
	return userFromRow(u), nil
}

// ListUsers : tous les comptes du foyer, ordonnés par date de création.
func (s *Store) ListUsers(ctx context.Context) ([]User, error) {
	rows, err := s.db.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	users := make([]User, 0, len(rows))
	for _, u := range rows {
		users = append(users, userFromRow(u))
	}
	return users, nil
}

// UpdatePassword change le hash du compte.
func (s *Store) UpdatePassword(ctx context.Context, id, passwordHash string) error {
	n, err := s.db.UpdatePassword(ctx, database.UpdatePasswordParams{ID: id, PasswordHash: passwordHash})
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.NotFoundf("compte %s introuvable", id)
	}
	return nil
}

// DeleteUser supprime un compte et toutes ses sessions (révocation immédiate),
// dans une même transaction. Les bouteilles attribuées (added_by_user_id) ne
// sont pas touchées — l'attribution historique est conservée.
func (s *Store) DeleteUser(ctx context.Context, id string) error {
	txdb, tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback() //nolint:errcheck

	if err := txdb.DeleteUserSessions(ctx, id); err != nil {
		return err
	}
	n, err := txdb.DeleteUser(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return apperr.NotFoundf("compte %s introuvable", id)
	}
	return tx.Commit()
}

// CreateSession enregistre une session (token déjà généré par l'appelant).
func (s *Store) CreateSession(ctx context.Context, token, userID string, ttl time.Duration) error {
	now := time.Now()
	return s.db.CreateSession(ctx, database.CreateSessionParams{
		Token: token, UserID: userID,
		CreatedAt: now.Unix(), ExpiresAt: now.Add(ttl).Unix(),
	})
}

// SessionUser résout une session valide (non expirée) vers son utilisateur.
// Token inconnu ou session expirée → NotFound (l'appelant le mappe en
// Unauthenticated, sans révéler la cause exacte). La session expirée est purgée.
func (s *Store) SessionUser(ctx context.Context, token string) (User, error) {
	sess, err := s.db.GetSession(ctx, token)
	if database.IsNoRows(err) {
		return User{}, apperr.NotFoundf("session inconnue")
	}
	if err != nil {
		return User{}, err
	}
	if sess.ExpiresAt <= time.Now().Unix() {
		_ = s.db.DeleteSession(ctx, token) // purge opportuniste
		return User{}, apperr.NotFoundf("session expirée")
	}
	return s.GetUser(ctx, sess.UserID)
}

// DeleteSession révoque une session (logout).
func (s *Store) DeleteSession(ctx context.Context, token string) error {
	return s.db.DeleteSession(ctx, token)
}
