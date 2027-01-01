package handlers

import (
	"crypto/sha256"
	"slices"
	"strings"
	"sync"
	"time"
)

// Batas percobaan login gagal (temuan F-06).
const (
	loginWindow             = 15 * time.Minute
	maxAccountLoginFailures = 5
	maxIPLoginFailures      = 20
)

// loginLimiter menyimpan waktu kegagalan 15 menit terakhir, per akun dan per IP.
// shortcut: hitungan di memori proses, hilang saat restart dan tidak dibagi antar-server; pindahkan ke penyimpanan bersama bila server lebih dari satu.
type loginLimiter struct {
	mu        sync.Mutex
	now       func() time.Time
	accounts  map[string][]time.Time
	ips       map[string][]time.Time
	lastSweep time.Time
}

func newLoginLimiter(now func() time.Time) *loginLimiter {
	return &loginLimiter{now: now, accounts: map[string][]time.Time{}, ips: map[string][]time.Time{}, lastSweep: now()}
}

var loginLimit = newLoginLimiter(time.Now)

// loginAttempt: satu percobaan yang sudah dihitung gagal sampai terbukti sebaliknya.
type loginAttempt struct {
	limiter     *loginLimiter
	account, ip string
	at          time.Time
}

// begin mencatat percobaan sebelum password dicek, supaya request bersamaan tidak lolos dari batas.
// wait > 0 berarti ditolak; percobaan yang ditolak tidak dihitung.
func (l *loginLimiter) begin(email, ip string) (attempt loginAttempt, wait time.Duration) {
	// Hash: ukuran kunci tetap walau email yang dikirim sangat panjang.
	sum := sha256.Sum256([]byte(strings.ToLower(strings.TrimSpace(email))))
	account := string(sum[:])

	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	l.sweep(now)
	wait = max(lockLeft(l.accounts[account], maxAccountLoginFailures, now), lockLeft(l.ips[ip], maxIPLoginFailures, now))
	if wait > 0 {
		return loginAttempt{}, wait
	}
	l.accounts[account] = append(recentFailures(l.accounts[account], now), now)
	l.ips[ip] = append(recentFailures(l.ips[ip], now), now)
	return loginAttempt{limiter: l, account: account, ip: ip, at: now}, 0
}

// cancel membatalkan hitungan percobaan ini saja.
func (a loginAttempt) cancel() {
	a.limiter.mu.Lock()
	defer a.limiter.mu.Unlock()
	removeFailure(a.limiter.accounts, a.account, a.at)
	removeFailure(a.limiter.ips, a.ip, a.at)
}

// succeed menghapus hitungan akun. Kegagalan IP sebelumnya tetap dihitung.
func (a loginAttempt) succeed() {
	a.limiter.mu.Lock()
	defer a.limiter.mu.Unlock()
	delete(a.limiter.accounts, a.account)
	removeFailure(a.limiter.ips, a.ip, a.at)
}

// lockLeft: sisa waktu penolakan, dihitung dari kegagalan yang mencapai batas.
func lockLeft(failures []time.Time, limit int, now time.Time) time.Duration {
	if len(failures) < limit {
		return 0
	}
	return max(0, failures[len(failures)-1].Add(loginWindow).Sub(now))
}

// recentFailures: kegagalan dalam 15 menit terakhir. Isinya selalu urut waktu.
func recentFailures(failures []time.Time, now time.Time) []time.Time {
	i := slices.IndexFunc(failures, func(at time.Time) bool { return now.Sub(at) < loginWindow })
	if i < 0 {
		return nil
	}
	return failures[i:]
}

func removeFailure(failures map[string][]time.Time, key string, at time.Time) {
	if i := slices.Index(failures[key], at); i >= 0 {
		failures[key] = slices.Delete(failures[key], i, i+1)
	}
}

// sweep membuang akun dan IP yang semua hitungannya sudah kedaluwarsa, paling sering sekali per 15 menit.
func (l *loginLimiter) sweep(now time.Time) {
	if now.Sub(l.lastSweep) < loginWindow {
		return
	}
	l.lastSweep = now
	for _, failures := range []map[string][]time.Time{l.accounts, l.ips} {
		for key, times := range failures {
			if len(times) == 0 || now.Sub(times[len(times)-1]) >= loginWindow {
				delete(failures, key)
			}
		}
	}
}
