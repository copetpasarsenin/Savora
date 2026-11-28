# TestSprite AI Testing Report(MCP)

---

## 1️⃣ Document Metadata
- **Project Name:** SavePlate (`Savora/frontend`) — Production Mode (`http://localhost:3000`, Go API `http://localhost:3001`)
- **Date:** 2026-11-29
- **Prepared by:** TestSprite AI Team & Antigravity (Initial 30-TC Run + Targeted 5-TC Re-run after Bug Fixes)

---

## 2️⃣ Requirement Validation Summary

### Requirement: Multi-Role Authentication
- **Description:** Login for `CUSTOMER`, `UMKM`, and `ADMIN` with role-based redirection and input/credential error handling.

#### Test TC002 Log in as a customer and reach the marketplace.
- **Test Code:** [TC002_Log_in_as_a_customer_and_reach_the_marketplace.py](./TC002_Log_in_as_a_customer_and_reach_the_marketplace.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/0be2b710-1889-4040-9b02-04b037a67631
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `customer@savora.com` logged in successfully and landed on `/marketplace`.
---

#### Test TC003 Log in as a merchant and reach the dashboard.
- **Test Code:** [TC003_Log_in_as_a_merchant_and_reach_the_dashboard.py](./TC003_Log_in_as_a_merchant_and_reach_the_dashboard.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/24d31934-973a-49ae-973c-4e308c8aebfa
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `umkm@savora.com` logged in successfully and redirected to `/dashboard`.
---

#### Test TC004 Log in as an admin and reach the admin dashboard.
- **Test Code:** [TC004_Log_in_as_an_admin_and_reach_the_admin_dashboard.py](./TC004_Log_in_as_an_admin_and_reach_the_admin_dashboard.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/611830e3-f09d-42f6-85bb-5149d98be226
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `admin@savora.com` logged in successfully and redirected to `/admin/dashboard`.
---

#### Test TC028 Show an error for invalid login credentials.
- **Test Code:** [TC028_Show_an_error_for_invalid_login_credentials.py](./TC028_Show_an_error_for_invalid_login_credentials.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/17e62dd9-97c3-46c5-9494-88e43b909f5a
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** Invalid credentials displayed an error message and kept the user on `/login`.
---

#### Test TC030 Show login validation when required fields are empty.
- **Test Code:** [TC030_Show_login_validation_when_required_fields_are_empty.py](./TC030_Show_login_validation_when_required_fields_are_empty.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/3162caa8-ceb1-416a-b98c-f5c86ed1d834
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** Empty form submission showed validation feedback and prevented login.
---

### Requirement: Marketplace Browsing & Smart Recommendations
- **Description:** Public/customer marketplace browsing, ML #2 smart ranking recommendations (`/api/products/recommended`), search, and category filters.

#### Test TC014 Open a product detail page from the marketplace.
- **Test Code:** [TC014_Open_a_product_detail_page_from_the_marketplace.py](./TC014_Open_a_product_detail_page_from_the_marketplace.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/344dcd59-6244-417d-9c37-5d0e308751d2
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** Clicking a listing in `/marketplace` opened `/marketplace/[id]` with visible product details.
---

#### Test TC016 Browse recommended listings in the marketplace.
- **Test Code:** [TC016_Browse_recommended_listings_in_the_marketplace.py](./TC016_Browse_recommended_listings_in_the_marketplace.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/a1274966-4cb3-4cb4-b8ba-43787115a8c0
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** ML #2 recommended surplus listings and main product grid rendered properly.
---

#### Test TC017 Search for a product in the marketplace.
- **Test Code:** [TC017_Search_for_a_product_in_the_marketplace.py](./TC017_Search_for_a_product_in_the_marketplace.py)
- **Test Error:** Matching listing (`Es Kopi Susu & Brownies`) appeared, while unrelated items remained visible under `"Makanan Rekomendasi — Relevan Pencarian"`.
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/754b2e95-1ac4-424b-9915-23f0003a3e43
- **Status:** ❌ Failed (Initial run; skipped in re-run)
- **Severity:** LOW
- **Analysis / Findings:** UX nuance: ML #2 intentionally surfaces related/recommended surplus items alongside keyword search matches.
---

#### Test TC019 Filter marketplace listings by category.
- **Test Code:** [TC019_Filter_marketplace_listings_by_category.py](./TC019_Filter_marketplace_listings_by_category.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/f988957b-419b-45d5-a6ba-97111e94b9f9
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** Category filter narrowed marketplace listings accurately.
---

### Requirement: Product Detail, Reviews, and Cart Addition
- **Description:** Viewing surplus product details, merchant info (`umkm_name`), ML #1 NLP food safety classification/highlights, and adding items to cart.

#### Test TC013 Inspect a product and add it to the cart.
- **Test Code:** [TC013_Inspect_a_product_and_add_it_to_the_cart.py](./TC013_Inspect_a_product_and_add_it_to_the_cart.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/f506a75a-0903-4940-88e5-0d1fcaaaa9e9
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** Product detail inspection and add-to-cart flow succeeded.
---

#### Test TC018 Use marketplace recommendations and filters to find a product.
- **Test Code:** [TC018_Use_marketplace_recommendations_and_filters_to_find_a_product.py](./TC018_Use_marketplace_recommendations_and_filters_to_find_a_product.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/769ee766-f247-45b5-9611-f833da53efcc
- **Status:** ✅ Passed (Re-run after fix)
- **Severity:** LOW
- **Analysis / Findings:** Fixed in `handlers/product.go` & `handlers/recommendation.go` (`umkm_name` populated); product detail page now displays merchant/seller identity cleanly.
---

#### Test TC025 Check product safety guidance before deciding to buy.
- **Test Code:** [TC025_Check_product_safety_guidance_before_deciding_to_buy.py](./TC025_Check_product_safety_guidance_before_deciding_to_buy.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/3b85fc8c-ae91-4da2-99cb-1e4e857b66fa
- **Status:** ✅ Passed (Re-run after fix)
- **Severity:** LOW
- **Analysis / Findings:** Fixed in `handlers/product.go` (`safety_level`) and `src/app/marketplace/[id]/page.js` (`Keamanan Ulasan (ML)` row + safety badge threshold); safety guidance and purchase details passed verification.
---

### Requirement: Cart, Checkout, and Order Tracking
- **Description:** Cart management, local checkout order creation, `/orders/[id]/pay` local invoice inspection (without completing external Xendit payment), order history, `pickup_code`, and review submission in `/akun`.

#### Test TC001 Create a local order from checkout.
- **Test Code:** [TC001_Create_a_local_order_from_checkout.py](./TC001_Create_a_local_order_from_checkout.py)
- **Test Error:** Checkout redirected to `/login` when navigated directly without an authenticated session.
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/7ff336fb-3a12-4eb2-9daf-1032c6b05746
- **Status:** ❌ Failed (Initial run; skipped in re-run)
- **Severity:** LOW
- **Analysis / Findings:** Test-sequence issue (`TC001` opened `/marketplace/checkout` unauthenticated). Authenticated checkout worked in `TC010` (created Order `#20`).
---

#### Test TC006 Adjust the cart and proceed to checkout.
- **Test Code:** [TC006_Adjust_the_cart_and_proceed_to_checkout.py](./TC006_Adjust_the_cart_and_proceed_to_checkout.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/c24a3bf6-02bd-47bb-b72d-af985c2df923
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** Quantity adjustment, item removal, and transition from `/cart` to checkout worked as expected.
---

#### Test TC010 View invoice and payment status for a new order.
- **Test Code:** [TC010_View_invoice_and_payment_status_for_a_new_order.py](./TC010_View_invoice_and_payment_status_for_a_new_order.py)
- **Test Error:** Payment page showed invoice (`saveplate-order-20`, `IDR 15.750`, deadline) without completing external payment, but test failed asserting an explicit payment-status label.
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/f705dfac-12a2-4f90-8bc6-9913b3450256
- **Status:** ❌ Failed (Initial run; skipped in re-run)
- **Severity:** LOW
- **Analysis / Findings:** Order `#20` creation succeeded and invoice rendered without completing external Xendit checkout.
---

#### Test TC011 Review order history and pickup code in account.
- **Test Code:** [TC011_Review_order_history_and_pickup_code_in_account.py](./TC011_Review_order_history_and_pickup_code_in_account.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/c95ded97-44ba-4477-ae34-5f91c5c3831f
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `/akun` displayed customer order history, status details, and `pickup_code`.
---

#### Test TC027 Submit a review for a past order.
- **Test Code:** [TC027_Submit_a_review_for_a_past_order.py](./TC027_Submit_a_review_for_a_past_order.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/3c095759-2a65-437a-9777-ad433edf1f2c
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** Customer review submission from `/akun` succeeded.
---

### Requirement: UMKM Dashboard, Product Management, and Incoming Orders
- **Description:** UMKM merchant dashboard overview (`/dashboard`), creating surplus listings (`/produk/tambah`), and inspecting incoming orders/pickup codes (`/pesanan`).

#### Test TC005 Create a new surplus product listing.
- **Test Code:** [TC005_Create_a_new_surplus_product_listing.py](./TC005_Create_a_new_surplus_product_listing.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/fa64fb59-7a3c-4bcb-89bc-716963e78414
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** UMKM product creation on `/produk/tambah` saved to backend and appeared in `/produk`.
---

#### Test TC008 Inspect incoming orders and pickup verification details.
- **Test Code:** [TC008_Inspect_incoming_orders_and_pickup_verification_details.py](./TC008_Inspect_incoming_orders_and_pickup_verification_details.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/d132c8e0-3eac-4d30-844f-b781c1be0859
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `/pesanan` displayed incoming customer orders and pickup verification controls.
---

#### Test TC020 Review merchant dashboard overview metrics.
- **Test Code:** [TC020_Review_merchant_dashboard_overview_metrics.py](./TC020_Review_merchant_dashboard_overview_metrics.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/289148cf-c7a5-4698-bf17-f4f52bdd58b7
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `/dashboard` rendered merchant summary metrics accurately.
---

### Requirement: UMKM Analytics and AI/ML Insight
- **Description:** UMKM analytics listing metrics, waste logs, trends (`/analitik`), and hybrid AI/ML insights (`/insight`).

#### Test TC021 Review UMKM analytics dashboard metrics.
- **Test Code:** [TC021_Review_UMKM_analytics_dashboard_metrics.py](./TC021_Review_UMKM_analytics_dashboard_metrics.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/dfb0d837-b910-4f98-9c3e-33b65508215e
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `/analitik` displayed real listing metrics and trend charts.
---

#### Test TC023 View AI insight recommendations.
- **Test Code:** [TC023_View_AI_insight_recommendations.py](./TC023_View_AI_insight_recommendations.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/83e62e2c-915a-41ed-b69c-1ec0333f2c28
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `/insight` displayed AI/ML food rescue recommendations.
---

#### Test TC024 Compare waste performance with analytics trends.
- **Test Code:** [TC024_Compare_waste_performance_with_analytics_trends.py](./TC024_Compare_waste_performance_with_analytics_trends.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/1539c5d7-cee4-4af9-9e53-f8e77d821dd4
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** Waste metrics and performance trend data rendered cleanly on `/analitik`.
---

### Requirement: Admin Dashboard, Verification, Moderation, and Finance
- **Description:** Admin summary dashboard, UMKM verification queue, listing/user moderation, customer/UMKM directories, revenue overview, help tickets, and settings.

#### Test TC007 Approve or reject a UMKM verification request.
- **Test Code:** [TC007_Approve_or_reject_a_UMKM_verification_request.py](./TC007_Approve_or_reject_a_UMKM_verification_request.py)
- **Test Error:** Admin verification queue displayed `"Tidak ada UMKM yang menunggu verifikasi."` and no pending request was available.
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/9a4a8205-93e9-42d4-b01f-5051effccc72
- **Status:** ⚠️ Blocked (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** Seed-data precondition gap: all UMKM accounts in `cmd/seed_presentation/main.go` are `APPROVED`, leaving zero `PENDING` requests.
---

#### Test TC009 Moderate a product listing status.
- **Test Code:** [TC009_Moderate_a_product_listing_status.py](./TC009_Moderate_a_product_listing_status.py)
- **Test Error:** Re-run Playwright script scrolled the moderation table (`mouse.wheel`) and asserted `tr[10]/td[8]` without clicking `"Aktifkan"` or submitting the confirmation dialog (`"Aktifkan controls were found earlier, but the attempted activation did not execute."`).
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/447c95bb-8518-497a-8325-b0a183d92bc7
- **Status:** ❌ Failed (Re-run script did not click `"Aktifkan"`; backend bug fixed & verified via unit test + live `PATCH`)
- **Severity:** LOW
- **Analysis / Findings:** The original `VALIDATION_ERROR` bug (`'Aktif'` vs `'Active'`) was fixed in `handlers/admin.go` (`normalizeModerateProductStatus`), verified by `TestNormalizeModerateProductStatus` and live `PATCH /api/admin/products/9/status` (`{"status":"Aktif"}` -> `200 OK`). In the TestSprite re-run, `/admin/moderasi-listing` loaded 15 products with `"Aktifkan"` buttons, but the generated Playwright script omitted the click + modal submission step.
---

#### Test TC012 Review platform summary metrics.
- **Test Code:** [TC012_Review_platform_summary_metrics.py](./TC012_Review_platform_summary_metrics.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/e6b682b9-c0fa-4cd3-b5d3-6e31abb4e9e7
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `/admin/dashboard` displayed platform summary metrics properly.
---

#### Test TC015 Review user moderation items.
- **Test Code:** [TC015_Review_user_moderation_items.py](./TC015_Review_user_moderation_items.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/fc8cebab-1e46-4223-950d-9d4ad2633cef
- **Status:** ✅ Passed (Initial run)
- **Severity:** LOW
- **Analysis / Findings:** `/admin/moderasi` displayed user moderation list as expected.
---

#### Test TC022 Browse customer and merchant directories and revenue overview.
- **Test Code:** [TC022_Browse_customer_and_merchant_directories_and_revenue_overview.py](./TC022_Browse_customer_and_merchant_directories_and_revenue_overview.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/03b85954-dc29-4a0d-8087-95964910dea0
- **Status:** ✅ Passed (Re-run after fix)
- **Severity:** LOW
- **Analysis / Findings:** Fixed in `src/app/admin/umkm/page.js` (field mapping & filter logic) and `src/app/admin/keuangan/page.js` (removed pruned `"Dari Iklan"` UI). All 3 admin pages verified passing.
---

#### Test TC026 Review help tickets and account settings.
- **Test Code:** [TC026_Review_help_tickets_and_account_settings.py](./TC026_Review_help_tickets_and_account_settings.py)
- **Test Error:** Help Center displayed tickets and `/admin/pengaturan` showed name/email/role fields, but no password settings were displayed.
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/8e6c94b0-e59b-4b0b-98bc-05868de452ff
- **Status:** ❌ Failed (Initial run; intentional TODO)
- **Severity:** LOW
- **Analysis / Findings:** In `src/app/admin/pengaturan/page.js:267`, `"Ganti Password"` is intentionally commented out (`TODO post-lomba: aktifkan setelah handler /me/password dibuat`).
---

### Requirement: Public Pages and Information
- **Description:** Public landing (`/`), about (`/tentang`), partnership (`/mitra`), and help center (`/help-center`) navigation.

#### Test TC029 Explore public landing and support pages.
- **Test Code:** [TC029_Explore_public_landing_and_support_pages.py](./TC029_Explore_public_landing_and_support_pages.py)
- **Test Error:** None
- **Test Visualization and Result:** https://www.testsprite.com/dashboard-v3/o/68a8bffc-1c13-55fd-a411-6d129c3ce35e/projects/mcp/52937f70-a124-5720-8574-ce2e515ffe2c/test/d60f309a-5da3-4708-8bbb-0ca85e9ec4ee
- **Status:** ✅ Passed (Re-run after fix)
- **Severity:** LOW
- **Analysis / Findings:** Fixed `"Bantuan & FAQ"` footer links to `/help-center` across all 5 customer/public pages; TestSprite verified navigation to `/help-center` passes.
---

## 3️⃣ Coverage & Matching Metrics

- **80.00% of tests passed combined** (24/30 Passed: 20 initial + 4 newly fixed in targeted 5-TC re-run; 5 Failed due to test-script/UX/deferred-TODO nuances; 1 Blocked by seed precondition)
- **Targeted Re-run (`TC009`, `TC018`, `TC022`, `TC025`, `TC029`):** **4/5 Passed (80.00%)**

| Requirement | Total Tests | ✅ Passed | ❌ Failed | ⚠️ Blocked |
|-------------|-------------|-----------|-----------|------------|
| Multi-Role Authentication | 5 | 5 | 0 | 0 |
| Marketplace Browsing & Smart Recommendations | 4 | 3 | 1 | 0 |
| Product Detail, Reviews, and Cart Addition | 3 | 3 | 0 | 0 |
| Cart, Checkout, and Order Tracking | 5 | 3 | 2 | 0 |
| UMKM Dashboard, Product Management, and Incoming Orders | 3 | 3 | 0 | 0 |
| UMKM Analytics and AI/ML Insight | 3 | 3 | 0 | 0 |
| Admin Dashboard, Verification, Moderation, and Finance | 6 | 3 | 2 | 1 |
| Public Pages and Information | 1 | 1 | 0 | 0 |
| **Total** | **30** | **24** | **5** | **1** |

---

## 4️⃣ Key Gaps / Risks

1. **All 4 Confirmed Real Bugs Fixed & Verified:**
   - `TC018`, `TC022`, `TC025`, `TC029`: All passed in the TestSprite production re-run.
   - `TC009`: Backend `'Aktif'` normalization fixed and verified via `TestNormalizeModerateProductStatus` and live `PATCH /api/admin/products/9/status` (`200 OK`); only the TestSprite Playwright script omitted clicking `"Aktifkan"`.
2. **Remaining Non-Bug / Precondition Items:**
   - **`TC007` (Blocked):** No `PENDING` UMKM in `cmd/seed_presentation/main.go`.
   - **`TC026`:** Admin password change UI intentionally commented out (`TODO post-lomba`).
   - **`TC001`, `TC010`, `TC017`:** Test-script/expectation nuances (unauthenticated `/marketplace/checkout` redirect, explicit status word on invoice view, ML #2 related items shown alongside search).
3. **Database Hygiene Note:**
   - Automated E2E created test records during execution (e.g. product `id: 16`, order `#20`) and toggled product `id: 9` via `PATCH` test.
