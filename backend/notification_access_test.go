package main

import (
	"strings"
	"testing"
)

// Temuan F-05: keempat endpoint notifikasi wajib login, diuji lewat route asli (ditolak sebelum menyentuh DB).
func TestNotificationRoutesNeedLogin(t *testing.T) {
	app := routeApp(t)
	for _, e := range []struct{ method, path string }{
		{"GET", "/api/notifications/user/1"},
		{"GET", "/api/notifications/unread/1"},
		{"PUT", "/api/notifications/1/read"},
		{"PUT", "/api/notifications/read-all/1"},
	} {
		if status, body := request(t, app, e.method, e.path, ""); status != 401 || !strings.Contains(body, "UNAUTHORIZED") {
			t.Errorf("%s %s: status=%d body=%s, want 401", e.method, e.path, status, body)
		}
	}
}
