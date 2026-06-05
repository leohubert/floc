// Package apperr : erreurs de domaine typées, mappées automatiquement vers les
// codes Connect/gRPC. Réimplémentation locale du contrat errtb (Floc ne dépend
// pas de la toolbox privée). Un seul type d'erreur traverse toutes les couches ;
// l'interceptor Connect fait la traduction + rattrape les panics de Must.
package apperr

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"connectrpc.com/connect"
)

type Kind int

const (
	Internal Kind = iota
	NotFound
	BadRequest
	Conflict
	PermissionDenied
	Unauthenticated
	Transient
)

// DomainError porte un Kind (→ code transport) et l'erreur sous-jacente.
type DomainError struct {
	Kind Kind
	Err  error
}

func (e *DomainError) Error() string { return e.Err.Error() }
func (e *DomainError) Unwrap() error { return e.Err }

func wrap(k Kind, format string, a ...any) *DomainError {
	return &DomainError{Kind: k, Err: fmt.Errorf(format, a...)}
}

func NotFoundf(format string, a ...any) *DomainError   { return wrap(NotFound, format, a...) }
func BadRequestf(format string, a ...any) *DomainError { return wrap(BadRequest, format, a...) }
func Conflictf(format string, a ...any) *DomainError   { return wrap(Conflict, format, a...) }
func PermissionDeniedf(format string, a ...any) *DomainError {
	return wrap(PermissionDenied, format, a...)
}

func Unauthenticatedf(format string, a ...any) *DomainError {
	return wrap(Unauthenticated, format, a...)
}
func Transientf(format string, a ...any) *DomainError { return wrap(Transient, format, a...) }

// KindOf extrait le Kind d'une erreur de domaine. Renvoie Internal si l'erreur
// n'est pas (ou n'enveloppe pas) un *DomainError. Utile pour distinguer les cas
// sans fuiter de détail au client (ex. Login : NotFound traité comme générique).
func KindOf(err error) Kind {
	var de *DomainError
	if errors.As(err, &de) {
		return de.Kind
	}
	return Internal
}

// connectCode mappe un Kind vers un code Connect (= code gRPC).
func connectCode(k Kind) connect.Code {
	switch k {
	case NotFound:
		return connect.CodeNotFound
	case BadRequest:
		return connect.CodeInvalidArgument
	case Conflict:
		return connect.CodeAlreadyExists
	case PermissionDenied:
		return connect.CodePermissionDenied
	case Unauthenticated:
		return connect.CodeUnauthenticated
	case Transient:
		return connect.CodeUnavailable
	default:
		return connect.CodeInternal
	}
}

// Must panique sur erreur (rattrapé par l'interceptor / le bootstrap). À utiliser
// là où un échec doit interrompre l'appel ou le démarrage de façon bruyante.
func Must[T any](v T, err error) T {
	if err != nil {
		panic(err)
	}
	return v
}

func Must0(err error) {
	if err != nil {
		panic(err)
	}
}

// toConnect traduit une erreur (domaine ou non) en *connect.Error.
func toConnect(ctx context.Context, err error) error {
	if err == nil {
		return nil
	}
	var ce *connect.Error
	if errors.As(err, &ce) {
		return err // déjà un code Connect explicite → laisser passer
	}
	var de *DomainError
	if errors.As(err, &de) {
		return connect.NewError(connectCode(de.Kind), de.Err)
	}
	// Erreur non typée → interne, journalisée (on ne fuite pas le détail au client).
	slog.ErrorContext(ctx, "erreur interne non typée", slog.Any("err", err))
	return connect.NewError(connect.CodeInternal, errors.New("internal error"))
}

// Interceptor : rattrape les panics de Must et traduit les erreurs de domaine en
// codes Connect. À enregistrer sur tous les handlers (connect.WithInterceptors).
func Interceptor() connect.UnaryInterceptorFunc {
	return func(next connect.UnaryFunc) connect.UnaryFunc {
		return func(ctx context.Context, req connect.AnyRequest) (resp connect.AnyResponse, err error) {
			defer func() {
				if r := recover(); r != nil {
					if e, ok := r.(error); ok {
						err = toConnect(ctx, e)
					} else {
						err = toConnect(ctx, fmt.Errorf("panic: %v", r))
					}
				}
			}()
			resp, err = next(ctx, req)
			if err != nil {
				err = toConnect(ctx, err)
			}
			return resp, err
		}
	}
}
