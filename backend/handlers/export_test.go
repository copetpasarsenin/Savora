package handlers

// Pembantu tes yang dibuka untuk paket luar handlers_test. Tes yang memasang routes.SetupRoutes harus
// berada di paket luar karena paket routes mengimpor handlers.
var (
	RequireTestDB         = requireTestDB
	CreateApprovalUser    = createApprovalUser
	CreateApprovalProfile = createApprovalProfile
	WaitAuditBy           = waitAuditBy
)
