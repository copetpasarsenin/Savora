# Audit Kesesuaian Aplikasi Savora terhadap Jurnal AC-MFR

- **Spesifikasi:** `Docs/juita_alia/naskah_juita_savora_draf_Front-II_EN_v28_fix.docx` (10 Des 2026, 12 halaman, 31 referensi). Persamaan dibaca dari OMML docx.
- **Kode:** repo `Savora`, branch `chore/rebrand-saveplate-xendit`, HEAD `7649dea`.
- **Sifat audit:** read-only. Tidak ada perubahan kode, DB, atau commit. `go test ./services/acmfr/` lulus (16 tes, termasuk parity dengan referensi Python dan stress test ST-1..ST-6).
- **Aturan proyek:** jurnal = spesifikasi. Bila berbeda, kode yang menyesuaikan.

Status: **SESUAI** · **BEDA** (kode berperilaku lain dari jurnal) · **SEBAGIAN** (rumus ada, tetapi input tidak terisi dari data nyata atau hanya sebagian jalurnya hidup) · **BELUM ADA**.

Path relatif ke `Savora/`.

### Status pembaruan (14 Des 2026)

Bagian lain dokumen ini adalah hasil audit pada `7649dea`. Kolom status di §2, §3, dan §6 sudah diperbarui untuk gap di bawah. Gap yang tidak tercantum di tabel ini statusnya belum berubah.

| Gap | Status | Commit / file |
|---|---|---|
| G2 | **SELESAI** | `23f5376`. `displayedRecommendations` (`frontend/src/lib/marketplace.js`) menampilkan hasil `ranker = acmfr` sesuai urutan ranker, tanpa saringan Food Score dan tanpa diisi ulang selector lokal. Dipakai di `frontend/src/app/marketplace/page.js`. Tes: `frontend/tests/marketplace.test.js`. |
| G3 | **SELESAI** | `139dee0`. `acmfrMuGlobal` (`backend/services/acmfr_adapter.go`) = rerata seluruh review DB bila `n ≥ 1`, tanpa ambang 30, sama dengan `data_loader` Python. Konstanta 4.0 hanya dipakai bila DB belum punya review sama sekali (`n = 0`, kasus yang tidak diatur jurnal maupun referensi). |
| G5 | **SELESAI** | `139dee0`. `acmfrQBarCat` = rerata stok saat ini (`q > 0`) per klaster, sama dengan `augmenter.py`. Konstanta 12.0 dihapus. Klaster tanpa stok > 0 memakai 1.0, dan nilai ini tidak memengaruhi skor karena semua produknya ber-`q = 0` (`U_stock = 0` untuk `q̄` berapa pun). |
| G7 | **SELESAI (veto GAWAT + deadline)** | GAWAT: `23f5376`. `backend/services/safety_gate.go` (sumber dan aturan `safety_s` sama dengan adapter) dipakai di list katalog, detail produk, checkout (`backend/services/order.go`), dan rekomendasi legacy. Tes: `backend/handlers/safety_gate_test.go`, `frontend/tests/safety-gate.test.js`. Deadline: `services.DeadlineUnreachable` (`backend/services/pickup_window.go`) = syarat `DEADLINE_UNREACHABLE` Pers. (1) dengan `t_travel = 0` (cabang `COARSE_LOCATION` Table II), yaitu `t_now + t_buf > t_deadline,i` dengan `t_deadline` = `pickup_deadline`, fallback `expires_at`. Katalog, detail, dan checkout tidak menerima lokasi pembeli, jadi `t_travel` per pembeli tidak bisa dihitung; karena `t_travel ≥ 0`, produk yang diveto di sini juga diveto ranker untuk pembeli mana pun, sedangkan produk yang hanya tak terkejar oleh pembeli jauh tetap tampil di katalog (ranker tetap memvetonya). Dipakai di list, rekomendasi legacy, detail (409 `DEADLINE_UNREACHABLE`), dan `CreateOrder` (409 `DEADLINE_UNREACHABLE`); keranjang menandai produk yang hilang dari list sebagai tidak tersedia. Pemilik (`GET /products/umkm/:id`) dan admin (`GET /admin/products`) tetap melihat produk dengan field `deadline_unreachable`. Tes: `backend/handlers/deadline_gate_test.go` (termasuk kesamaan hasil dengan `acmfr.Rank` untuk pembeli tanpa GPS), `frontend/tests/deadline-gate.test.js`. |
| G4 | **SELESAI** | `83e6092`. Kolom `customer_profiles.food_interests` (`backend/migrations/customer_onboarding_up/down.sql`), `GET/PUT /api/me/preferences` (`backend/handlers/preferences.go`), UI `frontend/src/app/akun/preferensi/page.js`, adapter mengisi `Ctx.PInitU` (`acmfrInitVec`). Cabang `USER_COLD_START_ONBOARDING`, `w_init = 0.15`, dan blend `USER_WARM_UP` sekarang tercapai. |
| G8 | **SELESAI** | Commit log AC-MFR (`backend/handlers/recommendation_acmfr.go`). `acmfrLogLine.items[]` memuat untuk tiap item Top-K: `S_final`, `S_base`, `S_rep`, `S_urg`, `S_prox`, `S_pref`, `w_pref`, `R_hat_i`, `EPP_hat_s`, `P_curr`, `unit_price`, `urgency_level`, `review_flag`, `status_flags`, `d_us`. Status cold start per item = `review_flag` + `status_flags` (`NEW_SELLER_NEUTRAL_EPP`, `ESTIMATED_STOCK_RATIO`, `COARSE_LOCATION`). Status user ada di `user_status`. Berlaku di mode `acmfr` dan `shadow`. |
| G9 | **SELESAI** | Commit yang sama. `acmfr.Options.OnBlock` (`backend/services/acmfr/types.go`) dipanggil `Rank` di setiap titik veto (`backend/services/acmfr/rank.go`, `l1Block`). Log `blocked[]` = `{id, code, reason}` dengan kode `CITY_MISMATCH`, `GAWAT`, `INACTIVE`, `NO_STOCK`, `OUT_OF_RADIUS`, `DEADLINE_UNREACHABLE`. Bila satu produk gagal di beberapa syarat, yang dicatat syarat pertama sesuai urutan cek. |
| G10 | **SELESAI** | Commit yang sama. Quality floor dicatat per produk dengan kode `LOW_QUALITY_BLOCKED` di `blocked[]`. |
| Block codes di respons (Table II `EMPTY_ELIGIBLE_SET`) | **SELESAI** | `backend/handlers/recommendation_acmfr.go` (`acmfrBlockCounts`). Bila hasil AC-MFR kosong (`EMPTY_ELIGIBLE_SET` atau `EMPTY_AFTER_QUALITY_GATE`), respons membawa `reason_code` dan `block_codes` = jumlah produk per kode dari log `blocked[]` (mis. `{"CITY_MISMATCH": 3, "OUT_OF_RADIUS": 2}`), tanpa id produk, alasan teks, user id, koordinat, maupun `food_interests`. Respons tidak kosong tidak berubah (`TestACMFRResponseNonEmptyUnchangedByBlocked`). Frontend marketplace memilih pesan kosong dari kode terbanyak selain `CITY_MISMATCH` (`acmfrEmptyMessage`, `frontend/src/lib/marketplace.js`; tes `frontend/tests/marketplace.test.js`). |

Perubahan log tidak mengubah skor, urutan, respons API, maupun `AuditCounts`. Golden parity (6 fixture, 2886 item, |d| ≤ 1e-12) tetap lulus tanpa perubahan fixture. `TestOnBlockMatchesAuditGolden` memastikan jumlah kode blokir sama dengan `blocked_l1` dan `low_quality_blocked`, dan hasil Rank identik dengan atau tanpa hook. Log tidak memuat `food_interests`, `p_u^init`, user id, maupun koordinat mentah (`TestACMFRLogItemsAndBlocked`).

---

## 1. Ringkasan

Inti ranker (`backend/services/acmfr/`) cocok simbol per simbol dengan Pers. (1)–(13), Table I, dan aturan tie-break. Gap utamanya ada di luar rumus:

1. **AC-MFR belum menjadi ranker aktif.** Default `RANKER=legacy`. Ranker legacy adalah weighted linear sum tanpa veto GAWAT, persis desain yang dikritik jurnal. Mode "produk serupa" selalu legacy.
2. **Frontend menyaring ulang hasil AC-MFR** dengan Food Score, sehingga Top-K yang tampil bisa berbeda dari keluaran ranker.
3. **Vektor onboarding `p_u^init` tidak pernah terisi.** Tidak ada UI, endpoint, maupun kolom. Akibatnya cabang onboarding Pers. (11), `w_init = 0.15`, dan aturan `USER_COLD_START_ONBOARDING` tidak pernah tercapai.
4. **`μ_global`** memakai konstanta 4.0 bila review < 30. Konstanta ini tidak ada di jurnal.
5. **Audit log belum memuat komponen skor per item.** Komponen hanya ada di respons API, tidak tersimpan di log.

Tidak ada data riset Yelp/Amazon yang dipakai aplikasi (§5).

---

## 2. Tabel kesesuaian

### 2.1 Layer 1: EPF dan proximity

| Item jurnal | Lokasi kode | Status | Catatan / bukti |
|---|---|---|---|
| (1) `I(city_u = city_s)` | `backend/services/acmfr/rank.go:87`; kota buyer dari `?city=` atau `customer_profiles.city` (`backend/handlers/recommendation_acmfr.go:140-148`), dinormalisasi `models.NormalizeCity` (`backend/services/acmfr_adapter.go:369-372`); kota seller = `umkm_profiles.city` | SESUAI | Kota kosong menghasilkan `EMPTY_ELIGIBLE_SET`. Frontend lalu meminta kota (`frontend/src/app/marketplace/page.js:312`). |
| (1) `I(d(u,s) ≤ R_max)` | `rank.go:96-101` | SESUAI | Hanya dicek bila ada GPS buyer. Tanpa GPS, cabang COARSE berlaku (Table II). |
| (1) `I(safety_s ≠ GAWAT)` | `rank.go:87` | SESUAI | Data: lihat §3 (safety). |
| (1) `I(is_active_i = 1)` | `rank.go:87`; definisi di `acmfr_adapter.go:282-294` | SESUAI | `is_active` = status `Aktif` + profil UMKM `APPROVED` + user `ACTIVE` + kota/lat/lon UMKM lengkap. |
| (1) `I(q_i > 0)` | `rank.go:87` | SESUAI | `q_i = products.stock`. |
| (1) `t_now + t̂_travel + t_buf ≤ t_deadline,i` | `rank.go:109-112` | SESUAI | `t_deadline` = `pickup_deadline`, fallback `expires_at` (`backend/services/pickup_window.go:26-31`, `backend/services/pricing.go:67-71`). Produk tanpa keduanya tidak dikirim ke Rank (`acmfr_adapter.go:299-301, 388-392`, dicatat `excluded.NO_DEADLINE`). |
| WASPADA lolos tanpa penalti, dicatat | `rank.go:92-94, 113-115` (flag + `audit.waspada_passed`) | SESUAI | Frontend menampilkan badge ⚠ WASPADA (`marketplace/page.js:42-55, 794, 902`). Badge hanya tampilan dan tidak memengaruhi skor. |
| Haversine, `R⊕ = 6371` | `rank.go:8, 17-23` | SESUAI | |
| `t̂_travel = d/v_avg` | `rank.go:102` | SESUAI | |
| (2) `S_prox = exp(−γ_d·d/R_max)` | `rank.go:103` | SESUAI | |

### 2.2 Layer 2: reputasi, urgensi, harga, fusi

| Item jurnal | Lokasi kode | Status | Catatan / bukti |
|---|---|---|---|
| `μ_global` = rerata rating data | `acmfrMuGlobal` (`acmfr_adapter.go`) | SESUAI (G3 selesai, `139dee0`) | Rerata semua review DB bila ada ≥ 1 review. Konstanta 4.0 hanya bila DB belum punya review sama sekali. |
| `μ_epp = 0.88` | `acmfr_adapter.go:18` | SESUAI | |
| (3) `R̂_s = (v_s·r̄_s + m_s·μ_global)/(v_s + m_s)` | `rank.go:156` | SESUAI | `r̄_s, v_s` = AVG/COUNT semua review ber-`target_id` seller (`acmfr_adapter.go:166-172`). |
| (3) `R̂_i = (v_i·r̄_i + m_p·R̂_s)/(v_i + m_p)` | `rank.go:157` | SESUAI | `r̄_i, v_i` = review JOIN orders per `product_id` (`acmfr_adapter.go:174-182`). Invarian `v_s ≥ Σv_j` terpenuhi karena review produk juga ber-`target_id` seller. |
| Quality floor: blok bila `v_s ≥ θ_min ∧ R̂_i < r_floor` | `rank.go` (`BlockLowQuality`) | SESUAI | Jumlah di `audit.low_quality_blocked`; per produk di log `blocked[]` dengan kode `LOW_QUALITY_BLOCKED` (G10 selesai). |
| Label review SUFFICIENT / SELLER_FALLBACK / INSUFFICIENT_REVIEW_DATA | `rank.go:50-58, 214` | SESUAI | Kasus `0 < v_i < θ_p, v_s = 0` mustahil karena invarian. |
| `S_rat = clip((R̂_i − 1)/4, 0, 1)` | `rank.go:170` | SESUAI | |
| (4) `EPP̂_s = (o_s⁺ + m_e·μ_epp)/(o_s + m_e)` | `rank.go:174` | SESUAI | Data dari order nyata (`acmfr_adapter.go:184-204`): `o_s` = order `COMPLETED` + `HELP_REQUESTED`; `o_s⁺` = `COMPLETED` tanpa help ticket dan tanpa keyword review GAWAT. `NO_SHOW` tidak dihitung. |
| (4) `S_rep = ρ·S_rat + (1−ρ)·EPP̂_s` | `rank.go:175` | SESUAI | |
| (5) `U_time = 1 − min(1, Δt/H_c)^γ_t` | `backend/services/acmfr/price.go:22-29` | SESUAI | `Δt` di-clamp ≥ 0. Clamp ini hanya berpengaruh di luar Rank (L1 sudah membuang `Δt ≤ t_buf`). |
| `H_c(i)` per kategori, 4–24 jam | `acmfr_adapter.go:42-48`; kategori ke klaster di `backend/models/category.go:18-74` | SESUAI | Nilai 4/6/6/10/12 jam, di dalam rentang Table I. 8 kategori form dipetakan ke 5 klaster. Kategori tak dikenal masuk Main Course (H terpendek). |
| (6) `U_stock = min(1, q/q_0)` bila `q_0 > 0` | `price.go:31-32` | SESUAI | `q_0` = `products.initial_stock`, diisi = stok saat create (`backend/handlers/product.go:371`) dan naik saat restock (`product.go:168-176, 494-496`). Tidak bisa di-set dari payload. |
| (6) `U_stock = 1 − exp(−q/q̄_c)` bila `q_0` kosong/≤0 | `price.go:33-39` | SESUAI (G5 selesai, `139dee0`) | `q̄_c` = rerata stok saat ini (`q > 0`) per klaster (`acmfrQBarCat`), sama dengan referensi Python. Konstanta 12.0 dihapus. Produk lama (q_0 = 0) tetap lewat cabang ini. |
| (7) `S_urg = U_time·[η + (1−η)·U_stock]` | `price.go:41` | SESUAI | |
| Label Normal / Moderate / High Urgency (τ1, τ2) | `rank.go:40-48`; frontend `frontend/src/lib/marketplace.js:163-181` | SESUAI | |
| Jadwal D2 `g_disc`: 0 / 0.50 / 1.00 | `rank.go:27-38` | SESUAI | Default `tiered`. Varian linear hanya lewat opsi internal, sesuai jurnal (ST-5). |
| (8) `P_curr = max(P_min, P_orig − (P_orig − P_min)·g_disc(S_urg))` | `price.go:55-71`; pemetaan di `pricing.go:63-85` | SESUAI (lihat §4) | Tambahan aplikasi: pembulatan ke Rp1 dan clamp `[ceil(P_min), P_orig]` (`price.go:73-77`); saklar off per produk / kill switch / `min_price` tidak sah membuat `P_min := P_orig`. Bentuk (8) tetap dipakai. |
| `P_curr` one-way, tidak masuk skor | `rank.go:177-185` (Rank hanya memakai `price.SUrg`) | SESUAI | `S_urg` tidak bergantung pada status off harga. Satu fungsi harga dipakai list, rekomendasi, dan checkout (`backend/services/order.go:155-167`). |
| (9) WHM + ε, `clip(Σβ/Σ(β/(S+ε)) − ε, 0, 1)` | `rank.go:136-141, 187-197` | SESUAI | Tanpa GPS, `β_prox = 0` dan `β_rep, β_urg` dinormalisasi ulang (Table II). |

### 2.3 Layer 3: personalisasi

| Item jurnal | Lokasi kode | Status | Catatan / bukti |
|---|---|---|---|
| `H_u` = transaksi berbayar terdeduplikasi | `backend/services/purchase_history.go:23-64` | SESUAI | `payment_status = PAID`, status bukan CANCELLED/EXPIRED, unik per order, maksimal 500 (batas pengaman tambahan). `t_e = paid_at`, fallback `created_at`. |
| `x_e` untuk riwayat | `acmfr_adapter.go:414-420` | SESUAI (catatan) | `x_e` dibangun dari kategori/tag produk **saat ini**, bukan snapshot saat beli. Jika UMKM mengubah tag, profil historis ikut berubah. Gap G15. |
| (10) `w_u,a = Σ x_e,a·exp(−λ(t_now − t_e))`, `λ = ln2/T_½`, `p̂_hist = w/‖w‖` | `backend/services/acmfr/profile.go:23-44, 63-66` | SESUAI | Event dengan `t_e > t_now` diabaikan (sesuai `t_e ≤ t_now`). |
| (11) `α(n_u) = n_u/(n_u + κ)` | `profile.go:49` | SESUAI | |
| (11) profil 4 cabang | `profile.go:51-78` | SESUAI (G4 selesai, `83e6092`) | Adapter mengisi `PInitU` dari `customer_profiles.food_interests` (`acmfrInitVec`), sehingga keempat cabang bisa tercapai. |
| `x_i ∈ {0,1}^D` | `acmfr_adapter.go:253-269` | SESUAI | D = 11: one-hot 5 klaster + 6 tag (`backend/models/tags.go:9`). Tag diisi UMKM di form produk (`frontend/src/app/produk/tambah/page.js:1291, 2259`), divalidasi `NormalizeTags`. |
| (12) cosine `S_pref` | `rank.go:200-206` | SESUAI | 0 bila salah satu norma 0. |
| (13) `w_pref = w_init + (w_max − w_init)·α`, 0 bila `‖p_u‖ = 0` | `profile.go:80-88` | SESUAI (G4 selesai) | `w_init = 0` tanpa onboarding, `0.15` dengan onboarding. `w_pref` per item tercatat di log (G8). |
| (13) `S_final = (1 − w_pref)·S_base + w_pref·S_pref` | `rank.go:207` | SESUAI | |
| Tie-break dalam 1e-9: `S_urg`↓, `S_rep`↓, `d`↑, product ID↑ | `backend/services/acmfr/sort.go:9-47`; ID `%010d` (`acmfr_adapter.go:250`) | SESUAI | Urutan string ID = urutan angka. Klaster tie berbasis anchor, sama dengan referensi. |

### 2.4 Table I

| Simbol | Jurnal | `config.go:44-54` | Status |
|---|---|---|---|
| R_max, v_avg, t_buf, γ_d | 10.0 km, 20.0 km/h, 0.25 h, 1.0 | sama | SESUAI |
| m_s, m_p, m_e | 10, 5, 10 | sama | SESUAI |
| θ_p, θ_min, r_floor | 5, 10, 2.5 | sama | SESUAI |
| ρ, γ_t, η | 0.5, 0.5, 0.6 | sama | SESUAI |
| τ1, τ2 | 0.35, 0.70 | sama | SESUAI |
| β_rep, β_urg, β_prox, ε | 0.40, 0.45, 0.15, 0.001 | sama | SESUAI |
| T_½, κ | 30 hari, 5 tx | sama | SESUAI |
| w_init, w_max | 0.00 (atau 0.15), 0.50 | `WInit 0.0`, `WInitOnboard 0.15`, `WMax 0.50` | SESUAI (0.15 tercapai sejak G4) |
| H_c | per kategori, 4–24 h | `acmfr_adapter.go:42-48` | SESUAI |
| K | parameter query ≥ 1 | `?k=`, default 8, maksimal 30 (`recommendation_acmfr.go:31-32, 97-103`); frontend mengirim `k=4` (`frontend/src/lib/marketplace.js:336`) | SEBAGIAN: batas 30 tidak ada di jurnal (G13) |
| Rentang valid | dinyatakan per baris | tidak divalidasi; `DefaultConfig()` dipakai apa adanya, tanpa override env | SEBAGIAN (G12). Saat ini aman karena config tidak bisa diubah. |

### 2.5 Table II: sepuluh aturan fallback

| Kode | Lokasi | Status | Catatan |
|---|---|---|---|
| COARSE_LOCATION | `rank.go:104-108, 136-141` | SESUAI | `d = 0`, `t_travel = 0`, `β_prox = 0` dinormalisasi ulang. Seller tanpa koordinat sudah dibuat `is_active = 0` oleh adapter, jadi cabang ini hanya untuk buyer tanpa GPS. |
| EMPTY_ELIGIBLE_SET | `rank.go`; `reason_code` + `block_codes` di respons; frontend tidak mengisi ulang (`displayedRecommendations`) | SESUAI (G9 selesai) | "Never relax gates" terpenuhi. Block codes per produk (`CITY_MISMATCH`, `GAWAT`, `INACTIVE`, `NO_STOCK`, `OUT_OF_RADIUS`, `DEADLINE_UNREACHABLE`) tercatat di log `blocked[]`; respons kosong membawa jumlahnya per kode (`block_codes`), tanpa id produk. Ada kode tambahan `EMPTY_AFTER_QUALITY_GATE` yang tidak ada di Table II (G11). |
| SUFFICIENT | `rank.go:52-53` | SESUAI | |
| SELLER_FALLBACK | `rank.go:54-55` | SESUAI | |
| INSUFFICIENT_REVIEW_DATA | `rank.go:57`, prior via (3) | SESUAI | Kecuali nilai `μ_global` (G3). |
| NEW_SELLER_NEUTRAL_EPP | `rank.go:171-174` | SESUAI | |
| ESTIMATED_STOCK_RATIO | `rank.go:182-184`, `price.go:33-39` | SESUAI | Kecuali konstanta `q̄_c = 12` (G5). |
| USER_COLD_START_BASE | `profile.go:60-61` | SESUAI | |
| USER_COLD_START_ONBOARDING | `profile.go:54-59` | SESUAI (G4 selesai) | Tercapai bila pembeli mengisi minat dan belum punya transaksi. |
| USER_WARM_UP | `profile.go:62-77` | SESUAI (G4 selesai) | Campuran `p_init`/`p_hist` via α berlaku bila pembeli punya minat onboarding. |

### 2.6 Skor dapat diaudit

| Item | Lokasi | Status | Catatan |
|---|---|---|---|
| Komponen skor per item di keluaran | respons `acmfr` block (`recommendation_acmfr.go:194-206, 269-273`) | SESUAI | `s_final, s_base, s_rep, s_urg, s_prox, s_pref, urgency_level, review_flag, status_flags, distance_km, safety`. |
| Komponen ter-log | `acmfrLogLine` (`recommendation_acmfr.go`, `items[]`, `blocked[]`) | SESUAI (G8–G10 selesai) | Per item: `S_final, S_base, S_rep, S_urg, S_prox, S_pref, w_pref, R_hat_i, EPP_hat_s, P_curr, unit_price, urgency_level, review_flag, status_flags, d_us`. Per produk terblokir: `id, code, reason`. Log keluar di mode `acmfr` dan `shadow`. `U_time`, `U_stock`, `S_rat`, `g_disc` tidak di-log terpisah; nilainya bisa diturunkan dari `S_urg`, `R_hat_i`, `urgency_level`. |

---

## 3. Apakah input benar-benar terisi dari data nyata

| Input jurnal | Sumber di aplikasi | Terisi? |
|---|---|---|
| `safety_s` AMAN/WASPADA/GAWAT | Dihitung ulang tiap query dari `review_keywords` 30 hari (`acmfr_adapter.go:206-230`) dengan aturan `KeywordSafetyLevel` (`backend/services/review.go:313-321`): GAWAT bila ≥ 3 keyword GAWAT dari ≥ 2 customer; WASPADA bila ≥ 3 WARNING atau ≥ 1 GAWAT. Keyword berasal dari review pembeli. | Ya, dari review nyata. Seller tanpa review = AMAN. Tidak ada jalur manual/admin untuk men-set safety. Jurnal tidak mensyaratkannya. |
| `is_active_i` | Status produk, verifikasi profil, status user, lokasi UMKM | Ya |
| `q_i`, `q_0,i` | `stock`, `initial_stock` (create + restock) | Ya untuk produk baru. Produk lama (`initial_stock = 0`) memakai estimasi. |
| `t_deadline,i` | `pickup_deadline` (form produk, `produk/tambah/page.js:2258`), fallback `expires_at` | Ya |
| Kategori + `H_c` | Dropdown kategori kanonik → klaster → tabel konstanta | Ya |
| Koordinat buyer | `useBuyerLocation` → `?lat&lon` (`marketplace/page.js:134-141`, `lib/marketplace.js:337-341`) | Ya bila izin lokasi diberikan; tanpa itu COARSE. |
| Koordinat seller | `umkm_profiles.latitude/longitude` (LocationPicker di `app/gabung-umkm`, `app/profil`) | Ya. Profil tanpa koordinat dikeluarkan dari eligible (`meta.blocked_no_seller_location`). |
| Rating seller/produk + jumlah review | Tabel `reviews` (+ `orders` untuk produk) | Ya |
| `o_s`, `o_s⁺` | `orders`, `help_tickets`, `review_keywords` | Ya |
| `H_u` | `orders` PAID | Ya |
| `p_u^init` (onboarding) | `customer_profiles.food_interests`, diisi pembeli lewat `/akun/preferensi` (`PUT /api/me/preferences`) | Ya (G4 selesai, `83e6092`). Kosong bila pembeli melewati onboarding. |
| `x_i` biner | Kategori + tag produk | Ya |
| `μ_global` | DB bila ≥ 1 review; 4.0 hanya bila DB tanpa review | Ya (G3 selesai) |
| `q̄_c` | Rerata stok saat ini per klaster; klaster tanpa stok tidak memengaruhi skor | Ya (G5 selesai) |

---

## 4. Kasus khusus

### 4.1 `min_price = 0`

- **Jurnal:** (8) memperlakukan `P_min,i` sebagai lantai harga yang selalu diketahui. Dengan `P_min = 0` dan `S_urg ≥ τ2`, `g_disc = 1` sehingga `P_curr = max(0, P_orig − P_orig) = 0`. Jurnal tidak mengenal keadaan "P_min belum diisi" dan tidak menetapkan nilai `P_min`.
- **Aplikasi:** `0 < min_price ≤ rescue_price` wajib saat harga dinamis aktif pada produk baru (`backend/handlers/product.go:94-105, 335`), dan saat edit bila field harga disentuh (`product.go:475`). Nilai 0 hanya tersisa pada produk lama. Untuk produk lama itu, runtime memakai `P_min := P_orig` (`pricing.go:34-52, 73-76`) sehingga harga tetap `rescue_price`. CHECK DB mengizinkan 0 sebagai "belum diisi" (`backend/migrations/price_check_up.sql:28-30`).
- **Penilaian:** Rumus (8) dijalankan persis. `P_min := P_orig` adalah input sah untuk (8) (diskon nol). Yang bukan dari jurnal hanya **arti** nilai 0. Membaca 0 secara harfiah (gratis saat High Urgency) juga tidak diminta jurnal, karena jurnal tidak pernah menetapkan `P_min = 0`. Ranking tidak terpengaruh dalam kedua tafsiran (one-way).
- **Saran:** pertahankan 0 = belum diisi, tetapi tutup celahnya: setiap listing aktif dengan harga dinamis on harus punya `0 < P_min ≤ P_orig`. Caranya: backfill atau tandai produk lama lalu minta UMKM mengisinya (WP-7). Alasannya, harga Rp0 bertentangan dengan alur pembayaran Xendit dan bukan perilaku yang dirancang jurnal. Dengan begitu setiap listing live benar-benar menjalankan (8) dengan lantai yang ditetapkan penjual.

### 4.2 `P_orig = rescue_price`

- **Jurnal:** "the display price P_curr(i) ranges from the original price P_orig,i down to the floor price P_min,i". Jurnal tidak menyebut field Savora mana pun.
- **Aplikasi:** `P_orig = rescue_price`, bukan `original_price` (`pricing.go:64, 82`; keputusan di `USULAN_INTEGRASI_ACMFR_2026-12-09.md` baris 207, 219).
- **Penilaian:** SESUAI menurut definisi fungsional, yaitu harga listing sebelum diskon dinamis. Di Savora itu `rescue_price`. Kalau `original_price` yang dipakai, produk berurgensi Normal (`g = 0`) akan dijual pada harga ritel penuh, lebih mahal dari harga rescue saat ini.
- **Risiko yang perlu diketahui:** kata "original price" di jurnal secara harfiah mirip nama field `original_price`. Konfigurasi eksperimen juga memakai rasio `P_min/P_orig` 0.35–0.60 (`experiments/src/config.py` `PMIN_RATIO_RANGES`), yang lebih cocok dengan harga normal daripada harga yang sudah didiskon. Rasio itu tidak tercantum di naskah, jadi bukan spesifikasi.
- **Saran:** pertahankan `rescue_price`, dan catat pemetaan ini sebagai definisi resmi. Mengganti ke `original_price` mengubah harga yang dibayar pembeli tanpa dasar teks jurnal. Bila pembimbing menafsirkan lain, cukup satu baris yang perlu diganti (`pricing.go:82`).

### 4.3 `RANKER=legacy|acmfr|shadow`

- Default `legacy` (`recommendation_acmfr.go:37, 53-64`). Runbook menaikkan bertahap legacy → shadow → acmfr (`docs/RELEASE_RUNBOOK.md:128, 172-191`).
- **Legacy = weighted linear sum**, cocok dengan deskripsi jurnal di Introduction: `0.40·contentSim + 0.25·urgency + 0.15·discount + 0.20·safety` (dengan profil) atau `0.45·urgency + 0.25·discount + 0.30·safety` (tanpa profil) (`backend/services/recommendation.go:351-357`). GAWAT hanya diberi bobot 0 (`recommendation.go:202-213`) dan **tidak diveto**. Seller tanpa review mendapat 0.85, di bawah AMAN 1.0. Ketiga masalah yang disebut jurnal ada di sini.
- `shadow` menjalankan AC-MFR dan hanya menulis log. Respons tetap dari legacy (`recommendation.go:87-89`, `recommendation_acmfr.go:384-413`).
- Mode produk serupa (`?product_id=`) **selalu legacy**, apa pun nilai `RANKER` (`recommendation_acmfr.go:67-70`).
- Di bawah aturan "jurnal = spesifikasi", hanya `RANKER=acmfr` yang sesuai. Lihat G1.

---

## 5. Data riset Yelp/Amazon

`git grep -niE "yelp|amazon"` di seluruh repo (kecuali `.md`) hanya menemukan:

- `backend/services/acmfr/stress_test.go:16, 26, 29`: nama variabel tes `horizonYelp`.
- `backend/services/acmfr/parity_test.go:14`: komentar "synthetic catalogs, no Yelp/Amazon data".
- `backend/models/category_test.go:84`, `backend/services/acmfr_adapter.go:41`: komentar yang menyebut `HORIZON_YELP`.

Tidak ada dataset, file review, atau prior hasil hitung dari Yelp/Amazon yang dibaca aplikasi. `μ_global`, `μ_epp`, rating, EPP, dan `q̄_c` semuanya dari DB Savora atau konstanta. Satu-satunya jejak adalah **tabel `H_c`** yang disalin dari konstanta `HORIZON_YELP` di config eksperimen (`experiments/src/config.py:33-40`, "N13b frozen table"). Isinya angka konstanta, bukan data yang dibaca dari dataset, tetapi namanya bisa menimbulkan kesan sebaliknya. Gap kosmetik G14.

**Kesimpulan: aturan proyek terpenuhi.**

---

## 6. Daftar gap menurut prioritas

### P0: mengubah hasil ranking yang dilihat pembeli

| # | Gap | Dampak | Usulan |
|---|---|---|---|
| G1 | Ranker live = legacy (default), dan mode produk serupa selalu legacy | Pembeli melihat urutan weighted sum tanpa veto GAWAT/deadline, bukan AC-MFR | Jadikan `acmfr` target akhir rilis. Jalankan mode produk serupa lewat AC-MFR, atau minimal pasang L1 EPF di depan legacy. |
| G2 | **SELESAI (`23f5376`)**. Frontend menyaring hasil AC-MFR dengan Food Score > 0 (`marketplace/page.js:299-304`) | Item yang lolos L1 dan masuk Top-K bisa hilang dari tampilan, sehingga Top-K yang tampil ≠ keluaran ranker | Untuk `isAcmfr`, tampilkan hasil apa adanya (paling jauh buang item yang timer-nya sudah habis di sisi klien) |
| G3 | **SELESAI (`139dee0`)**. `μ_global = 4.0` bila review < 30 | Mengubah `R̂` seller/produk baru dan `S_rep`, sehingga urutan berubah | Ikuti jurnal: `μ_global` = rerata seluruh review DB. Konstanta hanya dipakai saat DB belum punya review sama sekali (jurnal tidak mengatur kasus ini). Catatan: tanpa ambang, beberapa review awal bisa membuat μ bising. Bila ambang 30 ingin dipertahankan, itu keputusan di luar jurnal yang perlu disetujui. |

### P1: input/data belum terisi

| # | Gap | Dampak | Usulan |
|---|---|---|---|
| G4 | **SELESAI (`83e6092`)**. Onboarding `p_u^init` tidak ada | Cabang onboarding (11), `w_init = 0.15`, `USER_COLD_START_ONBOARDING`, dan blend `USER_WARM_UP` mati. Pembeli baru selalu dapat `w_pref = 0`. | Simpan pilihan minat pembeli (klaster + tag, D = 11), sediakan endpoint baca/tulis dan UI, lalu isi `PInitU` di adapter |
| G5 | **SELESAI (`139dee0`)**. `q̄_c = 12` bila klaster belum punya data; produk lama `q_0 = 0` | `U_stock` produk lama memakai konstanta yang tidak ada di jurnal | Isi `q̄_c` dari rerata stok awal kategori. Bila nol data, pakai rerata seluruh katalog, bukan 12. Dorong UMKM me-restock/mengonfirmasi stok awal produk lama. |
| G7 | **SELESAI untuk veto GAWAT (`23f5376`) dan veto deadline dengan `t_travel = 0`** (lihat tabel status di atas). Grid "Semua Makanan", detail, dan checkout tidak menerapkan veto L1 (GAWAT tetap tampil dan bisa dibeli; diurut `created_at desc`, `backend/handlers/product.go:288`) | Di luar rumus ranking jurnal, tetapi bertentangan dengan tujuan veto | **Perlu keputusan:** apakah veto GAWAT/deadline juga berlaku untuk katalog dan checkout. Saran: ya, minimal veto GAWAT di list dan checkout, karena jurnal menyebut listing GAWAT sebagai masalah yang harus dicegah. |

### P2: log dan kosmetik

| # | Gap | Usulan |
|---|---|---|
| G8 | **SELESAI** (log `items[]`). Log tidak memuat komponen skor per item | Tambah array per item `{id, S_final, S_base, S_rep, S_urg, S_prox, S_pref, R_hat_i, EPP_hat_s, review_flag, status_flags, d_us}` ke `acmfrLogLine` |
| G9 | **SELESAI** (log `blocked[]`, hook `Options.OnBlock`; `AuditCounts` tidak diubah agar parity tetap). Respons `EMPTY_ELIGIBLE_SET` sekarang membawa `block_codes` | Pecah `blocked_l1` per alasan (CITY, GAWAT, INACTIVE, STOCK, RADIUS, DEADLINE) di `AuditCounts` |
| G10 | **SELESAI** (log `blocked[]`). `LOW_QUALITY_BLOCKED` hanya berupa jumlah | Catat ID produk yang diblok (log saja, tidak di respons) |
| G11 | Kode `EMPTY_AFTER_QUALITY_GATE` tidak ada di Table II | Pertahankan karena referensi Python juga punya; dokumentasikan sebagai turunan `EMPTY_ELIGIBLE_SET` |
| G12 | Rentang valid Table I tidak divalidasi | `Config.Validate()` + tes. Perlu bila config kelak bisa diubah lewat env. |
| G13 | `k` dibatasi 30, default 8 (cfg.K = 10 tidak dipakai) | Dokumentasikan. Jurnal hanya mensyaratkan K ≥ 1. |
| G14 | Nama `HORIZON_YELP` / `horizonYelp` | Ganti nama menjadi `acmfrHCat`/`horizonDefault` di komentar dan tes |
| G15 | `x_e` riwayat dari atribut produk saat ini | Snapshot kategori + tag ke order saat bayar. Prioritas rendah. |

---

## 7. Paket kerja (bisa dikerjakan satu per satu)

Urutan disarankan: WP-1 → WP-2 → WP-3 → WP-4 → sisanya. Setiap WP berdiri sendiri dan punya tes sendiri.

| WP | Gap | Isi | Perkiraan file |
|---|---|---|---|
| WP-1 | G2 | Untuk `rec.ranker === "acmfr"`, jangan saring hasil dengan Food Score. Paling jauh, buang item yang `cardTimer(...).ended`. Tambah tes unit. | `frontend/src/app/marketplace/page.js` (±5 baris), tes e2e/unit marketplace |
| WP-2 | G3 | `acmfrMuGlobal`: rerata DB bila `n ≥ 1`, konstanta hanya bila `n = 0`. Ubah tes adapter. Tunggu keputusan soal ambang 30. | `backend/services/acmfr_adapter.go:19-20, 330-335`, `acmfr_adapter_test.go` |
| WP-3 | G1 (bagian kode) | Mode `product_id`: lewatkan AC-MFR, atau minimal saring kandidat legacy dengan L1 (GAWAT, deadline + t_buf, stok, aktif). | `backend/handlers/recommendation_acmfr.go:67-77`, `backend/handlers/recommendation.go`, tes handler |
| WP-4 | G1 (rilis) | Ikuti runbook sampai `RANKER=acmfr`. Tambah kriteria "selesai" di runbook: mode acmfr = target sesuai jurnal. Tanpa perubahan kode. | `docs/RELEASE_RUNBOOK.md` |
| WP-5 | G8 | Tambah `Items []acmfrLogItem` ke `acmfrLogLine`, diisi dari `r.Ranked`. Tes snapshot log. | `backend/handlers/recommendation_acmfr.go:324-371`, tes handler |
| WP-6 | G9, G10 | Tambah hitungan per alasan veto L1 dan daftar ID floor-blocked ke `AuditCounts`. Golden parity hanya membandingkan field lama, jadi field baru tidak perlu ada di referensi Python. Cek ulang `parity_test.go`. | `backend/services/acmfr/types.go:82-89`, `rank.go:87-112, 166-169`, `parity_test.go` |
| WP-7 | §4.1 | Laporan produk aktif dengan harga dinamis on dan `min_price = 0`. Notifikasi/UI agar UMKM mengisi `min_price`. Opsional: setelah tenggat, nonaktifkan flag harga dinamis produk tersebut secara eksplisit (jujur di UI), bukan off diam-diam. | query/skrip admin read-only, `frontend/src/app/produk/page.js`, `backend/handlers/product.go` |
| WP-8 | G4 (data) | Migrasi kolom `customer_profiles.onboarding_prefs jsonb` (daftar klaster + tag), model, endpoint `GET/PUT` preferensi customer, validasi ke `acmfrClusters` + `AllowedProductTags`. | `backend/migrations/*_onboarding_up/down.sql`, `backend/models/customer_profile.go`, handler customer + route, tes |
| WP-9 | G4 (UI) | Langkah pilih minat setelah daftar dan/atau di tab profil. Kirim ke endpoint WP-8. | `frontend/src/app/profil/page.js`, halaman daftar/onboarding, `frontend/src/lib/*` |
| WP-10 | G4 (adapter) | Muat preferensi customer dan bentuk vektor D = 11 lewat `acmfrFeatVec`, isi `Ctx.PInitU`. Tes: status `USER_COLD_START_ONBOARDING` dan `w_pref = 0.15` tercapai. | `backend/services/acmfr_adapter.go:85-91, 421-424`, `acmfr_adapter_test.go` |
| WP-11 | G5 | `acmfrQBarCat`: fallback = rerata seluruh katalog (`initial_stock > 0`); konstanta hanya bila katalog kosong. | `backend/services/acmfr_adapter.go:21, 338-353`, tes |
| WP-12 | G7 | Setelah keputusan: veto GAWAT (dan deadline) di list marketplace dan `CreateOrder`. | `backend/handlers/product.go:~288`, `backend/services/order.go:~150`, tes |
| WP-13 | G12, G13, G11 | `Config.Validate()` + tes rentang; dokumentasi batas `k` dan `EMPTY_AFTER_QUALITY_GATE`. | `backend/services/acmfr/config.go`, tes baru, dokumen ini |
| WP-14 | G14, G15 | Ganti nama `horizonYelp`/komentar; opsional snapshot atribut produk di order. | `stress_test.go`, `category_test.go`, `acmfr_adapter.go:41`; (G15) `models/order.go` + migrasi |

---

## 8. Konflik jurnal vs `docs/CLAUDE.md` / PRD (perlu keputusan tim)

`docs/CLAUDE.md` §10 meminta konflik PRD vs kode ditandai sebagai pertanyaan. Dengan aturan baru "jurnal = spesifikasi", konflik berikut perlu diputuskan dan PRD/CLAUDE.md diperbarui:

| Aturan PRD / CLAUDE.md | Jurnal | Kode sekarang |
|---|---|---|
| §5.7 Dynamic discount rule-based dari status Food Trust Index (Fresh 10–20%, Layak 20–35%, Segera 35–50%) | (8): diskon dari `S_urg` dengan jadwal D2 0 / 0.5 / 1.0 antara `P_orig` dan `P_min` | Mengikuti jurnal (`acmfr.PriceFor`). Aturan FTI §5.7 tidak dipakai untuk harga. |
| §5.2 `subtotal = rescue_price × quantity` | Harga yang ditampilkan = `P_curr` | `subtotal = unit_price × qty`, dengan `unit_price` dari `P_curr` (`backend/services/order.go:159-167`) |
| §5.1 Food Score Decay sebagai indikator urgensi | Urgensi = `S_urg` (5)–(7). Food Score tidak ada di jurnal. | Keduanya ada. Food Score juga dipakai frontend sebagai saringan hasil AC-MFR (G2). |

Saran: perbarui PRD (revisi baru) agar §5.2 dan §5.7 merujuk ke (8). Pertahankan Food Score hanya sebagai indikator tampilan, bukan penyaring ranking.

---

## 9. Yang tidak dicek

- Isi DB Supabase dan nilai env produksi (`RANKER` aktif) tidak dibaca, sesuai batasan audit. Status "terisi" di §3 berarti jalur pengisiannya ada di kode, bukan bahwa data produksi sudah lengkap.
- Classifier keyword review (`ClassifyKeyword`, ML review classifier) tidak diaudit akurasinya. Kualitas `safety_s` bergantung padanya.
- Halaman selain marketplace (beranda `app/page.js`, detail produk) hanya dicek sekilas untuk pemakaian `pricing`.
