package handlers

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// freshLoginLimit memasang hitungan login kosong khusus tes ini, dengan jam yang dimajukan lewat advance.
func freshLoginLimit(t *testing.T) (advance func(time.Duration)) {
	t.Helper()
	var offset atomic.Int64
	start := time.Now()
	old := loginLimit
	loginLimit = newLoginLimiter(func() time.Time { return start.Add(time.Duration(offset.Load())) })
	t.Cleanup(func() { loginLimit = old })
	return func(d time.Duration) { offset.Add(int64(d)) }
}

// Lima kegagalan dihitung dalam rentang 15 menit mana pun, bukan per jendela tetap.
func TestLoginLimiterSlidingWindow(t *testing.T) {
	now := time.Now()
	l := newLoginLimiter(func() time.Time { return now })
	try := func(after time.Duration, want time.Duration) {
		t.Helper()
		now = now.Add(after)
		if _, wait := l.begin("a@test.com", "10.0.0.1"); wait != want {
			t.Errorf("wait=%v, want %v", wait, want)
		}
	}
	try(0, 0)
	for range 3 {
		try(4*time.Minute, 0) // menit 4, 8, 12
	}
	try(3*time.Minute, 0) // menit 15: kegagalan pertama sudah lewat, jadi ini yang keempat
	try(0, 0)             // kelima
	try(0, loginWindow)
	try(14*time.Minute, time.Minute) // dihitung dari kegagalan kelima, bukan dari yang pertama
	try(time.Minute, 0)
	if got := len(l.accounts); got != 1 {
		t.Errorf("akun tersimpan = %d, want 1", got)
	}
}

// Hitungan yang kedaluwarsa dibuang, dan percobaan yang ditolak tidak menambah isi memori.
func TestLoginLimiterMemory(t *testing.T) {
	now := time.Now()
	l := newLoginLimiter(func() time.Time { return now })
	for i := range 1000 {
		l.begin(fmt.Sprintf("%d@test.com", i), fmt.Sprintf("10.0.%d.%d", i/250, i%250))
	}
	if len(l.accounts) != 1000 || len(l.ips) != 1000 {
		t.Fatalf("akun=%d ip=%d, want 1000", len(l.accounts), len(l.ips))
	}
	now = now.Add(loginWindow)
	for i := range 100 {
		l.begin(fmt.Sprintf("lain%d@test.com", i), "10.1.0.1")
	}
	if len(l.accounts) != maxIPLoginFailures || len(l.ips) != 1 {
		t.Errorf("akun=%d ip=%d, want %d dan 1", len(l.accounts), len(l.ips), maxIPLoginFailures)
	}
}

func TestLoginLimiterConcurrent(t *testing.T) {
	l := newLoginLimiter(time.Now)
	var allowed atomic.Int64
	var wg sync.WaitGroup
	for range 200 {
		wg.Go(func() {
			if _, wait := l.begin("a@test.com", "10.0.0.1"); wait == 0 {
				allowed.Add(1)
			}
		})
	}
	wg.Wait()
	if allowed.Load() != maxAccountLoginFailures {
		t.Errorf("lolos = %d, want %d", allowed.Load(), maxAccountLoginFailures)
	}
}
