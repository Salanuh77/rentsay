package acceptance_test

import (
	"context"
	"fmt"
	"github.com/Salanuh77/landlord-atlas/internal/mailnotify"
	"net/textproto"
	"testing"
)

func TestTransactionalStaffNotifications(t *testing.T) {
	admin := testDatabase(t)
	w := world{}
	t.Cleanup(func() {
		if e := w.close(admin); e != nil {
			t.Error(e)
		}
	})
	if e := w.open(t.Context(), admin); e != nil {
		t.Fatal(e)
	}
	if e := w.fixture(); e != nil {
		t.Fatal(e)
	}
	if e := w.loginOrRegister("register"); e != nil {
		t.Fatal(e)
	}
	request := func() {
		t.Helper()
		if e := w.call("POST", "/requests", map[string]string{"kind": "profile", "details": "Tenant confidential case details only for moderation."}, false); e != nil {
			t.Fatal(e)
		}
		if e := w.expect(201); e != nil {
			t.Fatal(e)
		}
	}
	assertCount := func(where string, want int) {
		t.Helper()
		if e := w.count("SELECT count(*) FROM staff_mail_outbox "+where, want); e != nil {
			t.Fatal(e)
		}
	}
	request()
	assertCount("", 0)
	called := 0
	sendErr := error(nil)
	worker := mailnotify.Worker{DB: w.pool, Config: mailnotify.Config{Enabled: true, From: "no-reply@example.invalid", To: "staff@example.invalid"}, Send: func(_ context.Context, id string) error {
		called++
		if len(id) != 36 {
			t.Errorf("unstable message ID %s", id)
		}
		return sendErr
	}}
	configure := func() {
		t.Helper()
		if e := worker.Configure(w.ctx); e != nil {
			t.Fatal(e)
		}
	}
	deliver := func(want bool) {
		t.Helper()
		did, e := worker.Deliver(w.ctx)
		if e != nil || did != want {
			t.Fatalf("delivered=%v, want %v, err=%v", did, want, e)
		}
	}
	configure()
	assertCount("", 0)
	// Fail category validation only after INSERT reviews has fired its notification trigger.
	invalid := w.reviewPayload()
	invalid["scores"] = map[string]int{"missing": 5}
	if e := w.submit(invalid); e != nil {
		t.Fatal(e)
	}
	if e := w.expect(400); e != nil {
		t.Fatal(e)
	}
	assertCount("", 0)
	if e := w.submit(w.reviewPayload()); e != nil {
		t.Fatal(e)
	}
	if e := w.expect(201); e != nil {
		t.Fatal(e)
	}
	deliver(true)
	assertCount("WHERE state='sent' AND kind='review' AND attempts=1", 1)
	deliver(false)
	if e := w.moderate("published", true); e != nil {
		t.Fatal(e)
	}
	if e := w.ok(); e != nil {
		t.Fatal(e)
	}
	if _, e := w.pool.Exec(w.ctx, "INSERT INTO landlord_responses(review_id,account_id,body) SELECT $1,id,'A private unscreened response.' FROM accounts WHERE handle=$2", w.review, alias); e != nil {
		t.Fatal(e)
	}
	sendErr = &textproto.Error{Code: 450, Msg: "transient recipient-specific text"}
	deliver(true)
	deliver(false)
	for i := 1; i < 6; i++ {
		if _, e := w.pool.Exec(w.ctx, "UPDATE staff_mail_outbox SET due=now() WHERE state='pending'"); e != nil {
			t.Fatal(e)
		}
		deliver(true)
	}
	assertCount("WHERE state='dead' AND kind='response' AND attempts=6 AND last_error='SMTP delivery failed'", 1)
	request()
	sendErr = &textproto.Error{Code: 550, Msg: "invalid staff mailbox"}
	deliver(true)
	assertCount("WHERE kind='request' AND state='dead' AND attempts=1", 1)
	request()
	worker.Config.To = "new-staff@example.invalid"
	configure()
	assertCount("WHERE state='cancelled'", 1)
	deliver(false)
	worker.Config.Enabled = false
	configure()
	prior := called
	request()
	deliver(false)
	if called != prior {
		t.Fatal(fmt.Errorf("disabled route attempted SMTP delivery"))
	}
	assertCount("", 4)
}
