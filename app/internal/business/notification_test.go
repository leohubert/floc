package business

import (
	"context"
	"errors"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	bottlev1 "github.com/floc/floc/gen/floc/bottle/v1"
	notificationv1 "github.com/floc/floc/gen/floc/notification/v1"
	stdv1 "github.com/floc/floc/gen/floc/std/v1"
	"github.com/floc/floc/internal/apogee"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/auth"
	"github.com/floc/floc/internal/store"
)

// apogeeForTest : moteur d'apogée réduit à son socle de types (la table complète
// vient du dump en prod) ; le socle « type » couvre 100 % donc tout vin rouge
// résout vers un palier connu.
func apogeeForTest() *apogee.Table { return apogee.New(apogee.Options{}) }

// testBottle : une bouteille de rouge en cave, millésime ancien pour garantir
// un palier déterminé (≠ UNKNOWN/UNSPECIFIED) à l'année courante.
func testBottle(userID string) *bottlev1.CellarBottle {
	return &bottlev1.CellarBottle{
		Wine: &bottlev1.WineRefSummary{
			DisplayName: "Rouge de test",
			WineType:    stdv1.WineType_WINE_TYPE_STILL,
			Color:       stdv1.WineColor_WINE_COLOR_RED,
		},
		Vintage: 2015, Quantity: 1, AddedByUserId: userID,
	}
}

// fakeSender : double de notify.Sender qui mémorise les envois et peut simuler
// une erreur de canal (URL invalide / injoignable). Aucun réseau.
type fakeSender struct {
	sent []sentMsg
	fail error
}

type sentMsg struct{ url, title, message string }

func (f *fakeSender) Send(_ context.Context, url, title, message string) error {
	if f.fail != nil {
		return f.fail
	}
	f.sent = append(f.sent, sentMsg{url, title, message})
	return nil
}

// Ces specs verrouillent l'INTENTION du service de notifications :
//   - isolation stricte par utilisateur (un agent d'autrui est invisible) ;
//   - l'URL Shoutrrr est un secret (jamais renvoyée ; conservée si l'update
//     l'omet) — même garantie que la clé VLM ;
//   - fail loud sur un test d'envoi cassé.
//
// On utilise un Store réel (SQLite temporaire) : la sérialisation des triggers
// et le scoping par user_id sont inséparables de la persistance.
var _ = Describe("Notifications", func() {
	var b *business
	var sender *fakeSender
	var ctx context.Context

	newBusiness := func() *business {
		dir := GinkgoT().TempDir()
		st, err := store.New(store.Options{DBPath: filepath.Join(dir, "notif.db")})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = st.Close() })
		sender = &fakeSender{}
		return &business{Options: Options{Store: st, Notify: sender}}
	}

	// userCtx crée un compte et renvoie un contexte portant ce user (comme
	// l'interceptor d'auth après authentification).
	userCtx := func(name, email string, admin bool) (context.Context, store.User) {
		hash, err := hashPassword("motdepasse1")
		Expect(err).NotTo(HaveOccurred())
		u, err := b.Store.CreateUser(ctx, name, email, hash, admin)
		Expect(err).NotTo(HaveOccurred())
		return auth.WithUser(ctx, u), u
	}

	BeforeEach(func() {
		b = newBusiness()
		ctx = context.Background()
	})

	Describe("CRUD scopé par utilisateur", func() {
		It("crée un agent, ne renvoie JAMAIS l'URL et expose configured=true", func() {
			// Pourquoi : l'URL Shoutrrr est un secret (cf. clé VLM) — sa fuite
			// donnerait à un tiers le canal de notification de l'utilisateur.
			uctx, _ := userCtx("Alice", "alice@f.fr", true)
			res, err := b.CreateAgent(uctx, &notificationv1.CreateAgentRequest{
				Name: "Mon Telegram", Kind: "telegram",
				Url: "telegram://token@telegram?chats=123", Enabled: true,
				Triggers: []stdv1.MaturityStatus{stdv1.MaturityStatus_MATURITY_STATUS_DRINK_NOW},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.Agent.Configured).To(BeTrue())
			// Le message Agent n'a pas de champ url : on vérifie côté liste aussi.
			list, err := b.ListAgents(uctx, &notificationv1.ListAgentsRequest{})
			Expect(err).NotTo(HaveOccurred())
			Expect(list.Agents).To(HaveLen(1))
			Expect(list.Agents[0].Configured).To(BeTrue())
			Expect(list.Agents[0].Triggers).To(ConsistOf(stdv1.MaturityStatus_MATURITY_STATUS_DRINK_NOW))
		})

		It("refuse une création sans URL (fail loud : BadRequest)", func() {
			// Pourquoi : sans URL l'agent ne peut rien émettre — autant le refuser.
			uctx, _ := userCtx("Alice", "alice@f.fr", true)
			_, err := b.CreateAgent(uctx, &notificationv1.CreateAgentRequest{Name: "X", Url: ""})
			Expect(apperr.KindOf(err)).To(Equal(apperr.BadRequest))
		})

		It("conserve l'URL existante quand l'update l'omet", func() {
			// Pourquoi : le client ne reçoit jamais l'URL, il ne peut donc pas la
			// renvoyer ; une URL vide à l'update DOIT conserver le secret.
			uctx, _ := userCtx("Alice", "alice@f.fr", true)
			created, err := b.CreateAgent(uctx, &notificationv1.CreateAgentRequest{
				Name: "T", Url: "telegram://a@telegram?chats=1", Enabled: true,
			})
			Expect(err).NotTo(HaveOccurred())
			_, err = b.UpdateAgent(uctx, &notificationv1.UpdateAgentRequest{
				Id: created.Agent.Id, Name: "T renommé", Url: "", Enabled: true,
			})
			Expect(err).NotTo(HaveOccurred())
			// L'URL est toujours là (configured) et le test d'envoi l'utilise.
			_, err = b.TestAgent(uctx, &notificationv1.TestAgentRequest{Id: created.Agent.Id})
			Expect(err).NotTo(HaveOccurred())
			Expect(sender.sent).To(HaveLen(1))
			Expect(sender.sent[0].url).To(Equal("telegram://a@telegram?chats=1"))
		})

		It("masque l'existence des agents d'autrui (NotFound, pas PermissionDenied)", func() {
			// Pourquoi : isolation par foyer-membre — révéler PermissionDenied
			// confirmerait l'existence d'un agent appartenant à un autre.
			aliceCtx, _ := userCtx("Alice", "alice@f.fr", true)
			created, err := b.CreateAgent(aliceCtx, &notificationv1.CreateAgentRequest{
				Name: "T", Url: "telegram://a@telegram?chats=1",
			})
			Expect(err).NotTo(HaveOccurred())

			bobCtx, _ := userCtx("Bob", "bob@f.fr", false)
			_, err = b.UpdateAgent(bobCtx, &notificationv1.UpdateAgentRequest{Id: created.Agent.Id, Name: "hack"})
			Expect(apperr.KindOf(err)).To(Equal(apperr.NotFound))
			_, err = b.DeleteAgent(bobCtx, &notificationv1.DeleteAgentRequest{Id: created.Agent.Id})
			Expect(apperr.KindOf(err)).To(Equal(apperr.NotFound))
			_, err = b.TestAgent(bobCtx, &notificationv1.TestAgentRequest{Id: created.Agent.Id})
			Expect(apperr.KindOf(err)).To(Equal(apperr.NotFound))
			// Bob ne voit pas l'agent d'Alice dans sa liste.
			list, err := b.ListAgents(bobCtx, &notificationv1.ListAgentsRequest{})
			Expect(err).NotTo(HaveOccurred())
			Expect(list.Agents).To(BeEmpty())
		})

		It("remonte un test d'envoi cassé en BadRequest (fail loud)", func() {
			uctx, _ := userCtx("Alice", "alice@f.fr", true)
			created, err := b.CreateAgent(uctx, &notificationv1.CreateAgentRequest{
				Name: "T", Url: "telegram://a@telegram?chats=1",
			})
			Expect(err).NotTo(HaveOccurred())
			sender.fail = errors.New("canal injoignable")
			_, err = b.TestAgent(uctx, &notificationv1.TestAgentRequest{Id: created.Agent.Id})
			Expect(apperr.KindOf(err)).To(Equal(apperr.BadRequest))
		})

		It("exige une authentification (Unauthenticated hors contexte user)", func() {
			_, err := b.ListAgents(ctx, &notificationv1.ListAgentsRequest{})
			Expect(apperr.KindOf(err)).To(Equal(apperr.Unauthenticated))
		})
	})

	Describe("planNotifications (fonction pure)", func() {
		const drinkNow = stdv1.MaturityStatus_MATURITY_STATUS_DRINK_NOW
		const toKeep = stdv1.MaturityStatus_MATURITY_STATUS_TO_KEEP

		bottles := []bottleStatus{{BottleID: "b1", Label: "Margaux 2015", Status: drinkNow}}

		It("alerte sur un palier surveillé non encore notifié", func() {
			agents := []agentTrigger{{URL: "u", UserID: "alice", Triggers: []stdv1.MaturityStatus{drinkNow}}}
			alerts := planNotifications(agents, bottles, func(string, string, stdv1.MaturityStatus) bool { return false })
			Expect(alerts).To(HaveLen(1))
			Expect(alerts[0].UserID).To(Equal("alice"))
			Expect(alerts[0].BottleID).To(Equal("b1"))
			Expect(alerts[0].Status).To(Equal(drinkNow))
		})

		It("n'alerte pas si déjà dans le ledger (anti-spam)", func() {
			// Pourquoi : sans le ledger, chaque passe (quotidienne) ré-alerterait.
			agents := []agentTrigger{{URL: "u", UserID: "alice", Triggers: []stdv1.MaturityStatus{drinkNow}}}
			alerts := planNotifications(agents, bottles, func(string, string, stdv1.MaturityStatus) bool { return true })
			Expect(alerts).To(BeEmpty())
		})

		It("n'alerte pas si le palier n'est pas surveillé", func() {
			agents := []agentTrigger{{URL: "u", UserID: "alice", Triggers: []stdv1.MaturityStatus{toKeep}}}
			alerts := planNotifications(agents, bottles, func(string, string, stdv1.MaturityStatus) bool { return false })
			Expect(alerts).To(BeEmpty())
		})

		It("n'alerte pas sans agent (un agent disabled est filtré en amont)", func() {
			alerts := planNotifications(nil, bottles, func(string, string, stdv1.MaturityStatus) bool { return false })
			Expect(alerts).To(BeEmpty())
		})
	})

	// Test d'intégration léger de la passe complète : le ledger empêche le
	// re-spam d'une passe à l'autre (idempotence de bout en bout).
	Describe("EvaluateNotifications (ledger de bout en bout)", func() {
		It("n'émet qu'une fois pour le même triplet sur deux passes", func() {
			uctx, u := userCtx("Alice", "alice@f.fr", true)
			// Agent surveillant tous les paliers réalistes.
			_, err := b.CreateAgent(uctx, &notificationv1.CreateAgentRequest{
				Name: "T", Url: "telegram://a@telegram?chats=1", Enabled: true,
				Triggers: []stdv1.MaturityStatus{
					stdv1.MaturityStatus_MATURITY_STATUS_TO_KEEP,
					stdv1.MaturityStatus_MATURITY_STATUS_APPROACHING_PEAK,
					stdv1.MaturityStatus_MATURITY_STATUS_DRINK_NOW,
					stdv1.MaturityStatus_MATURITY_STATUS_DRINK_SOON,
					stdv1.MaturityStatus_MATURITY_STATUS_PAST_PEAK,
				},
			})
			Expect(err).NotTo(HaveOccurred())
			b.Apogee = apogeeForTest()
			// Une bouteille en cave (le palier exact dépend de la table ; peu
			// importe : seule l'idempotence inter-passes est testée ici).
			_, err = b.Store.AddBottle(ctx, testBottle(u.ID))
			Expect(err).NotTo(HaveOccurred())

			Expect(b.EvaluateNotifications(ctx)).To(Succeed())
			first := len(sender.sent)
			Expect(first).To(BeNumerically(">=", 1))

			// 2e passe immédiate : ledger plein → aucun nouvel envoi.
			Expect(b.EvaluateNotifications(ctx)).To(Succeed())
			Expect(sender.sent).To(HaveLen(first))
		})
	})
})
