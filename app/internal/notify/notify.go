// Package notify : envoi de notifications via Shoutrrr (un URL = un canal :
// Telegram, Slack, e-mail SMTP, webhook générique…). Pure Go, aucun service
// externe à héberger. L'envoi est synchrone et fail loud : toute erreur (URL
// invalide, canal injoignable) est remontée à l'appelant.
package notify

import (
	"context"

	"github.com/containrrr/shoutrrr"
	"github.com/containrrr/shoutrrr/pkg/types"
)

// Sender abstrait l'envoi pour permettre un double en test (la logique métier
// ne dépend jamais d'un réseau réel).
type Sender interface {
	Send(ctx context.Context, url, title, message string) error
}

// Shoutrrr : implémentation réelle au-dessus de la lib Shoutrrr.
type Shoutrrr struct{}

func New() Shoutrrr { return Shoutrrr{} }

// Send envoie message (préfixé du titre) vers le canal décrit par url. L'URL
// Shoutrrr porte toute la config du canal ; le titre est passé en paramètre
// "title" (les services qui le supportent l'affichent en sujet/gras).
func (Shoutrrr) Send(_ context.Context, url, title, message string) error {
	sender, err := shoutrrr.CreateSender(url)
	if err != nil {
		return err
	}
	// SendItem renvoie une erreur par destinataire ; on remonte la première.
	params := types.Params{"title": title}
	for _, e := range sender.Send(message, &params) {
		if e != nil {
			return e
		}
	}
	return nil
}
