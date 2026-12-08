package acceptance_test

import (
	"fmt"
	"github.com/cucumber/godog"
	"net/url"
)

func (w *world) accountSteps(sc *godog.ScenarioContext) {
	sc.Step("^I have registered a pseudonymous account$", func() error { return w.loginOrRegister("register") })
	sc.Step("^the service returns HTTP ([0-9]+)$", w.expect)
	sc.Step("^I check my session$", func() error { return w.call("GET", "/auth/me", nil, false) })
	sc.Step("^my handle is returned$", func() error {
		if e := w.ok(); e != nil {
			return e
		}
		if w.response["handle"] != alias {
			return fmt.Errorf("missing account alias")
		}
		return nil
	})
	sc.Step("^I sign out and replay the previous session cookie$", func() error {
		endpoint, e := url.Parse(w.server.URL + "/api/auth/me")
		if e != nil {
			return e
		}
		cookies := w.client.Jar.Cookies(endpoint)
		if len(cookies) == 0 {
			return fmt.Errorf("missing session cookie")
		}
		if e = w.call("POST", "/auth/logout", map[string]string{}, false); e != nil {
			return e
		}
		if e = w.ok(); e != nil {
			return e
		}
		for _, cookie := range cookies {
			cookie.Path = "/"
		}
		w.client.Jar.SetCookies(endpoint, cookies)
		return w.call("GET", "/auth/me", nil, false)
	})
	sc.Step("^I sign out and log back in$", func() error {
		if e := w.call("POST", "/auth/logout", map[string]string{}, false); e != nil {
			return e
		}
		if e := w.ok(); e != nil {
			return e
		}
		return w.loginOrRegister("login")
	})
	sc.Step("^I request a profile for a missing landlord$", func() error {
		return w.call("POST", "/requests", map[string]any{"kind": "profile", "details": "Please check whether Juniper Test Partners manages rentals in this city."}, false)
	})
	sc.Step("^I request a correction to the Maryland landlord$", func() error {
		return w.call("POST", "/requests", map[string]any{"kind": "correction", "landlord_id": w.maryland, "details": "The public record for the test address appears to list a former management company."}, false)
	})
	sc.Step("^a (profile|correction) request awaits staff review$", func(kind string) error {
		if e := w.ok(); e != nil {
			return e
		}
		var count int
		e := w.pool.QueryRow(w.ctx, "SELECT count(*) FROM moderation_reports WHERE kind=$1 AND status='open'", kind).Scan(&count)
		if e != nil {
			return e
		}
		if count != 1 {
			return fmt.Errorf("expected one open request, found %d", count)
		}
		return nil
	})
	sc.Step("^no public landlord profile was created$", func() error { return w.count("SELECT count(*) FROM landlords", 2) })
	sc.Step("^I try to respond as the Maryland landlord$", func() error {
		return w.call("POST", fmt.Sprintf("/reviews/%d/response", w.review), map[string]string{"body": "We have received your feedback about this maintenance experience."}, false)
	})
}
