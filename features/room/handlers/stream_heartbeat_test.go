// Room SSE stream heartbeat keepalive and Leave/Rejoin interaction tests.
package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/calionauta/gogogo/config"
	"github.com/calionauta/gogogo/internal/auth"
	"github.com/calionauta/gogogo/internal/db"
	dbgen "github.com/calionauta/gogogo/internal/db/sqlcgen"
	"github.com/calionauta/gogogo/internal/dbschema"
	appgoakt "github.com/calionauta/gogogo/internal/goakt"
	"github.com/calionauta/gogogo/internal/queue"
)

const tabHeartbeatClient = "tab-hb"

func (f *fakeRooms) heartbeatCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	count := 0
	for _, m := range f.told {
		if hb, ok := m.(appgoakt.RoomHeartbeat); ok && hb.ClientID == tabHeartbeatClient {
			count++
		}
	}
	return count
}

// TestRoomStreamHeartbeatRefreshesGrainAndRespectsLeave pins both halves of
// stream keepalive:
//  1. A live stream sends RoomHeartbeat with its clientID so silent tabs do not
//     expire after goakt.StaleAfter.
//  2. Clicking Leave marks the watcher left so heartbeats stop (no resurrection)
//     and Rejoin resumes them.
func TestRoomStreamHeartbeatRefreshesGrainAndRespectsLeave(t *testing.T) {
	sqlDB, err := db.OpenAt(t.TempDir() + "/hb.db")
	if err != nil {
		t.Fatalf("db open: %v", err)
	}
	t.Cleanup(func() { sqlDB.Close() })
	if merr := dbschema.Migrate(sqlDB); merr != nil {
		t.Fatalf("db migrate: %v", merr)
	}
	a, err := auth.New(dbgen.New(sqlDB), false)
	if err != nil {
		t.Fatalf("auth new: %v", err)
	}
	fake := &fakeRooms{roster: appgoakt.Roster{Members: []appgoakt.Member{{Name: roomEmailA}}}}
	h := NewHandler(config.Load(), a, fake, queue.NewSSEHub())
	h.heartbeatInterval = 15 * time.Millisecond

	mux := http.NewServeMux()
	mux.Handle("/api/auth/", a.Routes())
	mux.Handle("/", h.Routes())
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	cookie := roomSignup(t, mux, roomEmailA)
	events, closeStream := openRoomStream(t, server, cookie, "hb", "tab-hb")
	defer closeStream()
	waitRoster(t, events, func(e rosterEvent) bool { return e.has(roomEmailA) }, "initial connect")

	waitHeartbeats := func(want int, what string) {
		t.Helper()
		ticker := time.NewTicker(10 * time.Millisecond)
		defer ticker.Stop()
		timer := time.NewTimer(2 * time.Second)
		defer timer.Stop()
		for {
			if fake.heartbeatCount() >= want {
				return
			}
			select {
			case <-timer.C:
				t.Fatalf("timed out waiting for %s (got %d heartbeats)", what, fake.heartbeatCount())
			case <-ticker.C:
			}
		}
	}

	waitHeartbeats(2, "live SSE stream heartbeats")

	leaveReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		server.URL+"/room/leave?room=hb&clientID=tab-hb", nil)
	if err != nil {
		t.Fatalf("leave request: %v", err)
	}
	leaveReq.AddCookie(cookie)
	leaveResp, lerr := http.DefaultClient.Do(leaveReq)
	if lerr != nil {
		t.Fatalf("leave: %v", lerr)
	}
	leaveResp.Body.Close()

	afterLeave := fake.heartbeatCount()
	quietTimer := time.NewTimer(75 * time.Millisecond)
	defer quietTimer.Stop()
	<-quietTimer.C
	if got := fake.heartbeatCount(); got != afterLeave {
		t.Fatalf("heartbeat continued after Leave (%d -> %d): leaver would be resurrected", afterLeave, got)
	}

	joinReq, err := http.NewRequestWithContext(context.Background(), http.MethodPost,
		server.URL+"/room/join?room=hb&clientID=tab-hb", nil)
	if err != nil {
		t.Fatalf("join request: %v", err)
	}
	joinReq.AddCookie(cookie)
	joinResp, jerr := http.DefaultClient.Do(joinReq)
	if jerr != nil {
		t.Fatalf("join: %v", jerr)
	}
	joinResp.Body.Close()

	waitHeartbeats(afterLeave+2, "heartbeats to resume after Rejoin")
}
