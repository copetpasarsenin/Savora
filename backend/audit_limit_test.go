package main

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/saveplate/backend/services"
)

// freshAuditLimit memasang hitungan audit log kosong khusus tes ini, dengan jam yang dimajukan lewat advance.
func freshAuditLimit(t *testing.T) (advance func(time.Duration)) {
	t.Helper()
	var offset atomic.Int64
	old := services.AuditLimit
	services.AuditLimit = services.NewAuditLimiter(func() time.Time { return time.Now().Add(time.Duration(offset.Load())) })
	t.Cleanup(func() { services.AuditLimit = old })
	return func(d time.Duration) { offset.Add(int64(d)) }
}
