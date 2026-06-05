package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"time"

	"connectrpc.com/connect"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	iamv1 "github.com/floc/floc/gen/floc/iam/v1"
	"github.com/floc/floc/internal/apperr"
	"github.com/floc/floc/internal/store"
)

// stubResolver : SessionResolver de test. Renvoie un user fixe pour un token
// connu, NotFound sinon (comme le store réel pour une session inconnue/expirée).
type stubResolver struct {
	validToken string
	user       store.User
}

func (r stubResolver) SessionUser(_ context.Context, token string) (store.User, error) {
	if token == r.validToken {
		return r.user, nil
	}
	return store.User{}, apperr.NotFoundf("session inconnue")
}

// Ces specs verrouillent l'INTENTION de l'interceptor : (1) une procédure de la
// liste blanche passe SANS cookie ; (2) une procédure protégée sans cookie (ou
// avec un cookie invalide) est rejetée en Unauthenticated (fail loud, pas de
// fuite sur la cause) ; (3) un cookie valide pose l'utilisateur en contexte.
var _ = Describe("Interceptor", func() {
	const (
		publicProc    = "/floc.iam.v1.IamService/GetSetupStatus"
		protectedProc = "/floc.iam.v1.IamService/GetCurrentUser"
		validToken    = "jeton-valide"
	)

	var (
		srv        *httptest.Server
		seenUser   store.User
		seenUserOK bool
	)

	BeforeEach(func() {
		resolver := stubResolver{validToken: validToken, user: store.User{ID: "u1", Email: "chef@f.fr"}}
		interceptors := connect.WithInterceptors(apperr.Interceptor(), Interceptor(resolver))
		seenUser, seenUserOK = store.User{}, false

		// Handler qui capture l'utilisateur du contexte (preuve qu'il a été posé).
		capture := func(ctx context.Context, _ *connect.Request[iamv1.GetCurrentUserRequest]) (*connect.Response[iamv1.GetCurrentUserResponse], error) {
			seenUser, seenUserOK = UserFromContext(ctx)
			return connect.NewResponse(&iamv1.GetCurrentUserResponse{}), nil
		}
		statusOK := func(_ context.Context, _ *connect.Request[iamv1.GetSetupStatusRequest]) (*connect.Response[iamv1.GetSetupStatusResponse], error) {
			return connect.NewResponse(&iamv1.GetSetupStatusResponse{}), nil
		}

		mux := http.NewServeMux()
		mux.Handle(protectedProc, connect.NewUnaryHandler(protectedProc, capture, interceptors))
		mux.Handle(publicProc, connect.NewUnaryHandler(publicProc, statusOK, interceptors))
		srv = httptest.NewServer(mux)
		DeferCleanup(srv.Close)
	})

	// call émet une requête Connect (POST proto) sur procEndpoint, avec un cookie
	// de session optionnel, et renvoie le code Connect (ou OK).
	call := func(procedure, token string) connect.Code {
		client := connect.NewClient[iamv1.GetSetupStatusRequest, iamv1.GetSetupStatusResponse](
			srv.Client(), srv.URL+procedure,
		)
		req := connect.NewRequest(&iamv1.GetSetupStatusRequest{})
		if token != "" {
			c := &http.Cookie{Name: CookieName, Value: token}
			req.Header().Set("Cookie", c.String())
		}
		_, err := client.CallUnary(context.Background(), req)
		if err == nil {
			return 0
		}
		return connect.CodeOf(err)
	}

	It("laisse passer une procédure publique sans cookie", func() {
		Expect(call(publicProc, "")).To(BeZero())
	})

	It("rejette une procédure protégée sans cookie (Unauthenticated)", func() {
		Expect(call(protectedProc, "")).To(Equal(connect.CodeUnauthenticated))
	})

	It("rejette une procédure protégée avec un cookie invalide (Unauthenticated)", func() {
		Expect(call(protectedProc, "jeton-bidon")).To(Equal(connect.CodeUnauthenticated))
	})

	It("pose l'utilisateur en contexte sur cookie valide", func() {
		// On passe par le vrai handler typé pour vérifier le contexte côté serveur.
		client := iamClient(srv)
		req := connect.NewRequest(&iamv1.GetCurrentUserRequest{})
		req.Header().Set("Cookie", (&http.Cookie{Name: CookieName, Value: validToken}).String())
		_, err := client.GetCurrentUser(context.Background(), req)
		Expect(err).NotTo(HaveOccurred())
		Expect(seenUserOK).To(BeTrue())
		Expect(seenUser.ID).To(Equal("u1"))
	})

	It("construit un cookie de session HttpOnly/Lax non Secure", func() {
		// Pourquoi : Secure casserait login & dev en HTTP sur LAN (cf. README §12).
		c := SessionCookie("abc")
		Expect(c.HttpOnly).To(BeTrue())
		Expect(c.Secure).To(BeFalse())
		Expect(c.SameSite).To(Equal(http.SameSiteLaxMode))
		Expect(c.Path).To(Equal("/"))
		Expect(c.Expires).To(BeTemporally(">", time.Now()))
	})
})

// iamClient : client typé minimal pour appeler GetCurrentUser sur le serveur de
// test (le handler protégé est monté sous la procédure réelle GetCurrentUser).
func iamClient(srv *httptest.Server) interface {
	GetCurrentUser(context.Context, *connect.Request[iamv1.GetCurrentUserRequest]) (*connect.Response[iamv1.GetCurrentUserResponse], error)
} {
	return &getCurrentUserClient{
		c: connect.NewClient[iamv1.GetCurrentUserRequest, iamv1.GetCurrentUserResponse](
			srv.Client(), srv.URL+"/floc.iam.v1.IamService/GetCurrentUser",
		),
	}
}

type getCurrentUserClient struct {
	c *connect.Client[iamv1.GetCurrentUserRequest, iamv1.GetCurrentUserResponse]
}

func (g *getCurrentUserClient) GetCurrentUser(ctx context.Context, req *connect.Request[iamv1.GetCurrentUserRequest]) (*connect.Response[iamv1.GetCurrentUserResponse], error) {
	return g.c.CallUnary(ctx, req)
}
