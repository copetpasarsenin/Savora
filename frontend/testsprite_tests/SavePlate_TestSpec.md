# SavePlate (Savora Proyek 3) — Frontend E2E Product Specification

## 1. Product Overview
SavePlate is an Indonesian food rescue marketplace connecting UMKM food merchants (surplus food sellers) with customers to reduce food waste and widen access to affordable surplus meals.

- **Frontend**: Next.js (production mode) at `http://localhost:3000`
- **Backend API**: Go REST API at `http://localhost:3001` (`NEXT_PUBLIC_API_BASE_URL=http://localhost:3001`)
- **Language**: Indonesian UI (`id`)
- **Seeded Database State**: Pre-seeded non-destructively via `cmd/seed_presentation/main.go`.

## 2. Seeded Test Accounts (3 Core Roles Only)
- **CUSTOMER**: `customer@savora.com` / `customer123`
- **UMKM**: `umkm@savora.com` / `umkm123`
- **ADMIN**: `admin@savora.com` / `admin123`

## 3. In-Scope Features & Active Routes

### Public & Authentication
- `/` — Landing page
- `/login` — Email/password login for CUSTOMER, UMKM, and ADMIN
- `/register` — User registration
- `/tentang` — About SavePlate
- `/mitra` — Partner information
- `/help-center` — Help center

### CUSTOMER Role
- `/marketplace` — Browse, search, and filter surplus food listings, including **Smart Ranking & Recommended Surplus Products** (`/api/products/recommended`)
- `/marketplace/[id]` — Product detail, merchant info, customer reviews, and **NLP Food Safety Review Classification** (`Aman` / `Warning` / `Gawat` with confidence badge)
- `/cart` — Shopping cart management (add, update quantity, remove items)
- `/marketplace/checkout` — Checkout initiation and local order creation
- `/orders/[id]/pay` — Local order payment/invoice status page (verify page render and local invoice/order status only)
- `/akun` and `/profil-saya` — Customer account profile, order history, order status tracking, `pickup_code` display, and review submission

### UMKM Role
- `/dashboard` and `/dashboard/orders` — UMKM overview dashboard and recent orders
- `/produk` and `/produk/tambah` — Surplus product CRUD (list, create, edit, stock/expiry management)
- `/pesanan` — Incoming customer orders and pickup verification
- `/analitik` — Analytics dashboard with real listing metrics (`/api/analytics/listing-metrics/:umkm_id`)
- `/insight` — AI/ML business & food-rescue insights (`/api/analytics/insight/:umkm_id`)
- `/profil`, `/gabung-umkm`, `/verifikasi-umkm` — UMKM business profile and verification status

### ADMIN Role
- `/admin/dashboard` — Platform administration overview
- `/admin/verifikasi` and `/admin/verifikasi-umkm` — UMKM merchant verification queue
- `/admin/moderasi`, `/admin/moderasi-listing`, and `/admin/listings` — Listing & food safety review moderation
- `/admin/umkm` and `/admin/customers` — Merchant and customer directory
- `/admin/keuangan` — Platform finance overview
- `/admin/pengaturan` and `/admin/help-center` — Admin settings and help center

## 4. Explicit Out-of-Scope & Exclusions
1. **Pruned Modules (DO NOT TEST)**:
   - Iklan UMKM (UMKM Ads)
   - Mitra Donasi (Donation Partners)
   - Mitra Pengolah (Waste Processing Partners)
2. **External Xendit Payment Pages (DO NOT COMPLETE)**:
   - Do not navigate to or attempt to complete payment on external Xendit pages (`checkout-staging.xendit.co` or `xendit.co`).
   - Stop payment E2E tests at local order creation or `/orders/[id]/pay` render verification.
3. **Database Reset**:
   - Do not assume or trigger destructive seeding (`cmd/seed/main.go`).
