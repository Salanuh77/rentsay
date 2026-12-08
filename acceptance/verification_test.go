package acceptance_test

import (
	"context"
	"fmt"
	"net/http/httptest"
	"net/url"
	"strings"

	"github.com/Salanuh77/landlord-atlas/internal/api"
	"github.com/Salanuh77/landlord-atlas/internal/mailnotify"
	"github.com/cucumber/godog"
)

type verificationInbox struct{ token string }

func (m *verificationInbox) SendVerification(_ context.Context, _, recipient, link string) error {
	u, err := url.Parse(link)
	if err != nil {
		return err
	}
	if recipient != "renter@example.invalid" || u.Host != "rentsay.example" || u.Path != "/account/verify" || !strings.HasPrefix(u.Fragment, "token=") {
		return fmt.Errorf("unexpected verification delivery")
	}
	m.token = strings.TrimPrefix(u.Fragment, "token=")
	return nil
}

func (w *world) verificationSteps(sc *godog.ScenarioContext) {
	inbox := &verificationInbox{}
	suggestion := func(status int) error {
		if err := w.call("POST", "/submissions", map[string]string{"address": "18 Fiction Road", "city": "Baltimore", "state": "MD", "zip": "21201"}, false); err != nil {
			return err
		}
		return w.expect(status)
	}
	sc.Step("^email verification is enabled for new accounts$", func() error {
		w.server.Close()
		w.server = httptest.NewServer(api.New(w.pool, api.Config{EmailVerification: true}))
		return nil
	})
	sc.Step("^I register with a public handle and a private email$", func() error {
		if err := w.call("POST", "/auth/register", map[string]string{"handle": alias, "password": password, "email": "renter@example.invalid"}, false); err != nil {
			return err
		}
		return w.expect(201)
	})
	sc.Step("^my account requires email confirmation$", func() error {
		if err := w.call("GET", "/auth/me", nil, false); err != nil {
			return err
		}
		if w.response["verification_required"] != true || w.response["email_verified"] != false {
			return fmt.Errorf("incorrect private verification status")
		}
		return nil
	})
	sc.Step("^my rental suggestion is held until I confirm$", func() error { return suggestion(403) })
	sc.Step("^the mail worker delivers my confirmation to a test inbox$", func() error {
		ok, err := (mailnotify.VerificationWorker{DB: w.pool, Origin: "https://rentsay.example", Sender: inbox}).DeliverOne(w.ctx)
		if err == nil && !ok {
			return fmt.Errorf("no queued verification message")
		}
		return err
	})
	confirm := func(code int) error {
		if err := w.call("POST", "/auth/email/verify", map[string]string{"token": inbox.token}, false); err != nil {
			return err
		}
		return w.expect(code)
	}
	sc.Step("^I confirm the link while signed into that account$", func() error { return confirm(200) })
	sc.Step("^the same confirmation link is spent$", func() error { return confirm(400) })
	sc.Step("^my account can submit a rental suggestion$", func() error { return suggestion(201) })
	sc.Step("^I registered before email verification was enabled$", func() error {
		if err := w.call("POST", "/auth/register", map[string]string{"handle": alias, "password": password}, false); err != nil {
			return err
		}
		return w.expect(201)
	})
	sc.Step("^I request the sign-in options without provider credentials$", func() error { return w.call("GET", "/auth/options", nil, false) })
	sc.Step("^password registration is available without email and Google is disabled$", func() error {
		if w.response["google"] != false || w.response["email_verification"] != false {
			return fmt.Errorf("unconfigured provider advertised")
		}
		return nil
	})
}
