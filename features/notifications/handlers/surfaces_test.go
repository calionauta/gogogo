// Inbox page surfaces at the handler level: the State panel and the shell
// patches a read/schedule writes outside #inbox.
package handlers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/internal/delivery"
)

// TestInboxStatePanelDescribesTheEngine pins the panel's remaining rows. The
// per-channel delivery accounting left for the engine's console, so the page
// must not pretend to own it any more — that is the assertion, not a layout.
func TestInboxStatePanelDescribesTheEngine(t *testing.T) {
	h, _, _, _ := newFixtureWith(t, delivery.NewRouter(nil))
	server, cookie := signedInServer(t, h, "panel@demo.app")

	req, rerr := http.NewRequestWithContext(context.Background(), http.MethodGet,
		server.URL+"/notifications", nil)
	if rerr != nil {
		t.Fatalf("build GET: %v", rerr)
	}
	req.AddCookie(cookie)
	resp, gerr := http.DefaultClient.Do(req)
	if gerr != nil {
		t.Fatalf("GET /notifications: %v", gerr)
	}
	defer resp.Body.Close()
	raw, berr := io.ReadAll(resp.Body)
	if berr != nil {
		t.Fatalf("read page: %v", berr)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("GET /notifications status = %d", resp.StatusCode)
	}
	html := string(raw)
	if !strings.Contains(html, "Delivery pipeline") {
		t.Error("state panel is gone: the page no longer says who stores the message")
	}
	if strings.Contains(html, "Delivery rows") {
		t.Error("the page still owns the per-channel accounting the engine records")
	}
}

// TestReadAndRemindPatchTheShellSurfaces pins the two surfaces the inbox writes
// outside #inbox: the rail's count bubble on both read actions, and the toast
// that confirms a scheduled reminder. Both are easy to drop in a refactor
// because the page still renders without them.
func TestReadAndRemindPatchTheShellSurfaces(t *testing.T) {
	h, inbox, q := newFixture(t)
	h.SetRunStarter(stubRunStarter{})
	server, cookie := signedInServer(t, h, "surfaces@demo.app")
	u, err := q.GetUserByEmail(context.Background(), "surfaces@demo.app")
	if err != nil {
		t.Fatalf("get user: %v", err)
	}
	if err := h.Deliver(context.Background(), Delivery{
		Owner: u.ID, TransactionID: "surfaces:1", Workflow: "reminder",
		Subject: "Unread row", Body: "counts once",
	}); err != nil {
		t.Fatalf("deliver: %v", err)
	}

	readAll := postForm(t, server, cookie, "/api/notifications/read-all?clientID=tab-test", "")
	for _, want := range []string{
		"data: selector #inbox\n", "event: datastar-patch-signals",
		`data: signals {"inboxUnread":0}`,
	} {
		if !strings.Contains(readAll, want) {
			t.Errorf("read-all patch missing %q:\n%s", want, readAll)
		}
	}

	// Mark-unread reverses the read: the same message returns to the unread
	// pile and the count goes back to one. The write is scoped by the session
	// owner, so the route cannot move another account's message.
	rows, lerr := inbox.List(context.Background(), u.ID, 10)
	if lerr != nil || len(rows) != 1 {
		t.Fatalf("inbox rows = %+v, %v, want exactly one", rows, lerr)
	}
	unread := postForm(t, server, cookie, "/api/notifications/"+rows[0].ID+"/unread?clientID=tab-test", "")
	for _, want := range []string{
		"data: selector #inbox\n", "event: datastar-patch-signals",
		`data: signals {"inboxUnread":1}`, "Mark read",
	} {
		if !strings.Contains(unread, want) {
			t.Errorf("mark-unread patch missing %q:\n%s", want, unread)
		}
	}
	if strings.Contains(unread, "Mark unread") {
		t.Errorf("mark-unread patch still offers Mark unread on a now-unread row:\n%s", unread)
	}

	remind := postForm(t, server, cookie, "/api/notifications/remind", "text=Drink+water&delay=1m")
	for _, want := range []string{
		"data: selector #inbox\n", "data: selector #toast-container\n",
		"data: mode append\n", "Reminder scheduled.", "toastmsg_",
		// The mark-unread above restored the count, so the remind patch
		// reports the live value, not zero.
		`data: signals {"inboxUnread":1}`,
	} {
		if !strings.Contains(remind, want) {
			t.Errorf("remind patch missing %q:\n%s", want, remind)
		}
	}
	// The confirmation rides the toast frame, never the inbox frame: an inline
	// notice would keep the sentence on the page after the toast is gone.
	for frame := range strings.SplitSeq(remind, "event: datastar-patch-elements") {
		if strings.Contains(frame, "selector #inbox") && strings.Contains(frame, "Reminder scheduled.") {
			t.Errorf("the inbox patch still carries the scheduled notice:\n%s", frame)
		}
	}
}
