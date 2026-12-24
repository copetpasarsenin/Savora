package handlers

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/saveplate/backend/database"
	"github.com/saveplate/backend/models"
)

// cleanupHelpTicket removes the ticket and its audit logs after the test
func cleanupHelpTicket(t *testing.T, id uint) {
	cleanupSQL(t, "DELETE FROM help_tickets WHERE id = ?", id)
	cleanupSQL(t, "DELETE FROM audit_logs WHERE target_type = 'HELP_TICKET' AND target_id = ?", id)
}

// Tiket dengan order_id tersimpan sebagai OPEN milik pelapor dan mengubah pesanan menjadi HELP_REQUESTED.
func TestCreateHelpTicket_OrderStatusChange(t *testing.T) {
	requireTestDB(t)
	owner := createApprovalUser(t, models.RoleUmkm, models.StatusActive)
	customer := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	product := createNotifProduct(t, owner.ID)
	order := models.Order{ProductID: product.ID, CustomerID: customer.ID, Quantity: 1, Subtotal: 10000, ServiceFee: 500,
		TotalPrice: 10500, PaymentMethod: "XENDIT_SANDBOX", PaymentStatus: "PAID", Status: "COMPLETED", ReservedUntil: time.Now()}
	if err := database.DB.Create(&order).Error; err != nil {
		t.Fatal(err)
	}
	cleanupSQL(t, "DELETE FROM orders WHERE id = ?", order.ID)
	cleanupSQL(t, "DELETE FROM help_tickets WHERE order_id = ?", order.ID)

	req := CreateTicketRequest{OrderID: &order.ID, Category: models.CategoryNotMatchDescription,
		Description: "Produk yang diterima tidak sesuai dengan deskripsi.", ProofURL: "http://example.com/proof.jpg"}
	code, data, message := callAs(t, customer, http.MethodPost, "/help-tickets", "/help-tickets", CreateTicketHandler, req)
	if code != http.StatusCreated {
		t.Fatalf("code=%d message=%q, want 201", code, message)
	}
	created, _ := data["ticket"].(map[string]interface{})
	id, ok := created["id"].(float64)
	if !ok {
		t.Fatalf("data.ticket.id tidak ada di respons: %v", data)
	}

	var ticket models.HelpTicket
	if err := database.DB.First(&ticket, uint(id)).Error; err != nil {
		t.Fatal(err)
	}
	if ticket.OrderID == nil || *ticket.OrderID != order.ID {
		t.Errorf("order_id=%v, want %d", ticket.OrderID, order.ID)
	}
	if ticket.ReporterID != customer.ID || ticket.Status != models.TicketStatusOpen || ticket.Category != req.Category ||
		ticket.Description != req.Description || ticket.ProofURL != req.ProofURL {
		t.Errorf("tiket tersimpan tidak sesuai: %+v", ticket)
	}

	var got models.Order
	if err := database.DB.First(&got, order.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != "HELP_REQUESTED" {
		t.Errorf("status pesanan=%q, want HELP_REQUESTED", got.Status)
	}
}

// Admin menyelesaikan tiket: status dan catatan tersimpan, dan tepat satu audit log tercatat.
func TestUpdateHelpTicketStatus_AdminAction(t *testing.T) {
	requireTestDB(t)
	admin := createApprovalUser(t, models.RoleAdmin, models.StatusActive)
	owner := createApprovalUser(t, models.RoleUmkm, models.StatusActive)
	customer := createApprovalUser(t, models.RoleCustomer, models.StatusActive)
	ticket := createNotifTicket(t, createNotifProduct(t, owner.ID).ID, customer.ID)

	note := "Masalah telah diselesaikan. Produk diganti dengan yang sesuai."
	code, _, message := callAs(t, admin, http.MethodPatch, "/help-tickets/:id/status", fmt.Sprintf("/help-tickets/%d/status", ticket.ID),
		UpdateTicketStatusHandler, UpdateTicketStatusRequest{Status: models.TicketStatusResolved, AdminNote: note})
	if code != http.StatusOK {
		t.Fatalf("code=%d message=%q, want 200", code, message)
	}

	var got models.HelpTicket
	if err := database.DB.First(&got, ticket.ID).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != models.TicketStatusResolved || got.AdminNote != note {
		t.Errorf("status=%q admin_note=%q, want RESOLVED dan %q", got.Status, got.AdminNote, note)
	}

	waitAuditBy(t, admin.ID, 1)
	var audit models.AuditLog
	if err := database.DB.Where("actor_id = ?", admin.ID).First(&audit).Error; err != nil {
		t.Fatal(err)
	}
	if audit.Action != "UPDATE_HELP_TICKET_STATUS" || audit.TargetType != "HELP_TICKET" || audit.TargetID != ticket.ID || audit.Note != note {
		t.Errorf("audit log tidak sesuai: %+v", audit)
	}
}
