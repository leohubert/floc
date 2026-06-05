package business

import (
	"context"
	"path/filepath"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	iamv1 "github.com/floc/floc/gen/floc/iam/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/auth"
	"github.com/floc/floc/internal/store"
)

// Ces specs verrouillent l'INTENTION de l'IAM « foyer » : sécurité (pas de fuite
// d'info sur Login, garde-fous admin) et fail loud (Setup unique, dernier admin
// protégé). On utilise un Store réel (SQLite temporaire) car la logique de hash,
// d'unicité et de session est inséparable de la persistance.
var _ = Describe("IAM", func() {
	var b *business
	var ctx context.Context

	newBusiness := func() *business {
		dir := GinkgoT().TempDir()
		st, err := store.New(store.Options{DBPath: filepath.Join(dir, "iam.db")})
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(func() { _ = st.Close() })
		return &business{Options: Options{Store: st}}
	}

	// adminCtx amorce l'instance (1er compte admin) et renvoie un contexte portant
	// cet admin, comme l'interceptor le ferait après authentification.
	adminCtx := func() context.Context {
		res, _, err := b.Setup(ctx, &iamv1.SetupRequest{Name: "Chef", Email: "chef@foyer.fr", Password: "motdepasse1"})
		Expect(err).NotTo(HaveOccurred())
		u, err := b.Store.GetUser(ctx, res.User.Id)
		Expect(err).NotTo(HaveOccurred())
		return auth.WithUser(ctx, u)
	}

	BeforeEach(func() {
		b = newBusiness()
		ctx = context.Background()
	})

	Describe("Setup", func() {
		It("crée le 1er compte en admin et ouvre une session", func() {
			// Pourquoi : le 1er compte est le propriétaire du foyer (seul admin).
			res, token, err := b.Setup(ctx, &iamv1.SetupRequest{Name: "Chef", Email: "chef@foyer.fr", Password: "motdepasse1"})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.User.IsAdmin).To(BeTrue())
			Expect(token).NotTo(BeEmpty())
			// La session ouverte doit résoudre vers l'admin.
			u, err := b.Store.SessionUser(ctx, token)
			Expect(err).NotTo(HaveOccurred())
			Expect(u.ID).To(Equal(res.User.Id))
		})

		It("refuse un 2e Setup (fail loud : instance déjà configurée)", func() {
			// Pourquoi : empêche le détournement de l'amorçage sur une instance déjà
			// en service.
			_, _, err := b.Setup(ctx, &iamv1.SetupRequest{Name: "A", Email: "a@f.fr", Password: "motdepasse1"})
			Expect(err).NotTo(HaveOccurred())
			_, _, err = b.Setup(ctx, &iamv1.SetupRequest{Name: "B", Email: "b@f.fr", Password: "motdepasse1"})
			Expect(apperr.KindOf(err)).To(Equal(apperr.Conflict))
		})

		It("refuse un mot de passe trop court (BadRequest)", func() {
			_, _, err := b.Setup(ctx, &iamv1.SetupRequest{Name: "A", Email: "a@f.fr", Password: "court"})
			Expect(apperr.KindOf(err)).To(Equal(apperr.BadRequest))
		})
	})

	Describe("Login", func() {
		BeforeEach(func() {
			_, _, err := b.Setup(ctx, &iamv1.SetupRequest{Name: "Chef", Email: "chef@foyer.fr", Password: "motdepasse1"})
			Expect(err).NotTo(HaveOccurred())
		})

		It("réussit avec les bons identifiants", func() {
			res, token, err := b.Login(ctx, &iamv1.LoginRequest{Email: "chef@foyer.fr", Password: "motdepasse1"})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.User.Email).To(Equal("chef@foyer.fr"))
			Expect(token).NotTo(BeEmpty())
		})

		It("échoue en Unauthenticated sur mauvais mot de passe", func() {
			_, _, err := b.Login(ctx, &iamv1.LoginRequest{Email: "chef@foyer.fr", Password: "mauvais!!!"})
			Expect(apperr.KindOf(err)).To(Equal(apperr.Unauthenticated))
		})

		It("échoue en Unauthenticated sur email inconnu (pas de fuite d'info)", func() {
			// Pourquoi (sécurité) : email inconnu et mot de passe faux DOIVENT donner
			// la même erreur, sinon on permet l'énumération des comptes.
			_, _, errUnknown := b.Login(ctx, &iamv1.LoginRequest{Email: "inconnu@f.fr", Password: "motdepasse1"})
			_, _, errWrong := b.Login(ctx, &iamv1.LoginRequest{Email: "chef@foyer.fr", Password: "mauvais!!!"})
			Expect(apperr.KindOf(errUnknown)).To(Equal(apperr.Unauthenticated))
			Expect(errUnknown.Error()).To(Equal(errWrong.Error()))
		})
	})

	Describe("ChangePassword", func() {
		It("change le mot de passe quand l'ancien est correct", func() {
			ac := adminCtx()
			_, err := b.ChangePassword(ac, &iamv1.ChangePasswordRequest{CurrentPassword: "motdepasse1", NewPassword: "nouveaupass2"})
			Expect(err).NotTo(HaveOccurred())
			_, _, err = b.Login(ctx, &iamv1.LoginRequest{Email: "chef@foyer.fr", Password: "nouveaupass2"})
			Expect(err).NotTo(HaveOccurred())
		})

		It("refuse en Unauthenticated si l'ancien mot de passe est faux", func() {
			ac := adminCtx()
			_, err := b.ChangePassword(ac, &iamv1.ChangePasswordRequest{CurrentPassword: "faux!!!!!", NewPassword: "nouveaupass2"})
			Expect(apperr.KindOf(err)).To(Equal(apperr.Unauthenticated))
		})
	})

	Describe("CreateUser", func() {
		It("crée un membre non-admin quand l'appelant est admin", func() {
			ac := adminCtx()
			res, err := b.CreateUser(ac, &iamv1.CreateUserRequest{Name: "Membre", Email: "m@f.fr", Password: "motdepasse1"})
			Expect(err).NotTo(HaveOccurred())
			Expect(res.User.IsAdmin).To(BeFalse())
		})

		It("refuse en PermissionDenied si l'appelant n'est pas admin", func() {
			ac := adminCtx()
			created, err := b.CreateUser(ac, &iamv1.CreateUserRequest{Name: "Membre", Email: "m@f.fr", Password: "motdepasse1"})
			Expect(err).NotTo(HaveOccurred())
			member, err := b.Store.GetUser(ctx, created.User.Id)
			Expect(err).NotTo(HaveOccurred())
			memberCtx := auth.WithUser(ctx, member)
			_, err = b.CreateUser(memberCtx, &iamv1.CreateUserRequest{Name: "X", Email: "x@f.fr", Password: "motdepasse1"})
			Expect(apperr.KindOf(err)).To(Equal(apperr.PermissionDenied))
		})

		It("refuse en Conflict sur email dupliqué", func() {
			ac := adminCtx()
			_, err := b.CreateUser(ac, &iamv1.CreateUserRequest{Name: "M", Email: "m@f.fr", Password: "motdepasse1"})
			Expect(err).NotTo(HaveOccurred())
			_, err = b.CreateUser(ac, &iamv1.CreateUserRequest{Name: "M2", Email: "m@f.fr", Password: "motdepasse1"})
			Expect(apperr.KindOf(err)).To(Equal(apperr.Conflict))
		})
	})

	Describe("DeleteUser", func() {
		It("refuse de supprimer son propre compte (BadRequest)", func() {
			ac := adminCtx()
			admin, _ := auth.UserFromContext(ac)
			_, err := b.DeleteUser(ac, &iamv1.DeleteUserRequest{Id: admin.ID})
			Expect(apperr.KindOf(err)).To(Equal(apperr.BadRequest))
		})

		It("réussit à supprimer un admin tant qu'il en reste un autre", func() {
			// Pourquoi : la garde « dernier admin » ne doit pas bloquer la suppression
			// d'un admin parmi plusieurs — c'est une opération légitime.
			ac := adminCtx()
			second, err := b.Store.CreateUser(ctx, "Admin2", "a2@f.fr", "hash", true)
			Expect(err).NotTo(HaveOccurred())
			_, err = b.DeleteUser(ac, &iamv1.DeleteUserRequest{Id: second.ID})
			Expect(err).NotTo(HaveOccurred())
		})

		It("refuse en Conflict de supprimer le dernier admin", func() {
			// Pourquoi (fail loud) : laisser l'instance sans aucun admin la rendrait
			// ingérable. On cible directement la garde : un admin (second) supprime
			// l'unique AUTRE admin restant alors qu'il serait le dernier. On construit
			// l'état avec deux admins, second supprime le premier (il reste second,
			// OK), puis on vérifie qu'un nouvel admin ne peut pas supprimer second
			// lorsqu'il serait le dernier — via une cible non-self qui est seul admin.
			ac := adminCtx()
			admin, _ := auth.UserFromContext(ac)
			// Un non-admin agissant n'est pas le sujet ici ; on garde deux admins puis
			// on ramène à un et on tente la suppression du dernier depuis lui-même
			// n'est pas possible (propre compte). On teste donc la garde via un admin
			// supprimant un autre admin quand CountAdmins vaut 1 : on force cet état en
			// supprimant l'admin courant côté store, laissant `admin` orphelin du compte.
			second, err := b.Store.CreateUser(ctx, "Admin2", "a2@f.fr", "hash", true)
			Expect(err).NotTo(HaveOccurred())
			// second supprime l'admin initial : il reste second (seul admin).
			secondCtx := auth.WithUser(ctx, second)
			_, err = b.DeleteUser(secondCtx, &iamv1.DeleteUserRequest{Id: admin.ID})
			Expect(err).NotTo(HaveOccurred())
			// admin initial existe encore en contexte mais plus en base : il tente de
			// supprimer second, l'unique admin restant → Conflict (dernier admin).
			_, err = b.DeleteUser(ac, &iamv1.DeleteUserRequest{Id: second.ID})
			Expect(apperr.KindOf(err)).To(Equal(apperr.Conflict))
		})
	})
})
