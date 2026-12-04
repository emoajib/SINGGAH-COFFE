# Bug Registry — Singgah Coffee POS

Sumber kebenaran tunggal untuk bug/temuan. Setiap bug wajib punya ID sebelum diperbaiki.
Konvensi ID: `Axx` (audit awal), `BUG-xxx` (baru), atau ID backlog (`SEC-xx`, `DB-xx`, …).

**Aturan:**
1. Bug baru → tambah baris dengan status `Open` sebelum coding.
2. Setiap fix wajib mengisi `Fix commit` dan `Test regresi`.
3. Reviewer menolak PR yang memperbaiki bug tanpa entri registry.
4. Status: `Open`, `Fixed`, `Verified`, `By design`, `Won't fix`.

Last synced commit: `b9617d9` (Batch 1–3 + Iterasi Baru + Bug-H-01 s/d H-03, Missing-M-01 s/d M-02)

---

## Audit Awal (A1–A13)

| ID | Severity | Gejala / Temuan | Root cause (file:line) | Fix commit | Test regresi | Guardrail | Status |
|---|---|---|---|---|---|---|---|
| A1 | Kritis | Ganti password UI selalu gagal (405/404) | `web-dashboard/src/hooks/useAuth.ts:44` (PUT vs POST) | AUDIT_REPORT sesi | `useAuth` (tsc) | tsc/build | Fixed |
| A2 | Kritis | OutletID tidak dipersist/dibaca di user repo → multi-outlet mati | `backend/internal/repository/postgres/user_repo.go:73-90` | `1d2ac18` + `6597da3` | `TestAuthUsecase_RegisterSuccess`, `TestAuthMiddleware_*` | go test | Fixed (parsial → A9) |
| A3 | Tinggi | Blacklist token fail-open pada error repo | `backend/internal/delivery/middleware/auth_middleware.go:34-43` | AUDIT_REPORT sesi | middleware tests | go test | Fixed |
| A4 | Tinggi | Webhook callback-token fail-open | `backend/internal/usecase/webhook_usecase.go:48-53` | AUDIT_REPORT sesi | webhook tests | go test | Fixed |
| A5 | Sedang | Cache dashboard global → bocor antar-outlet | `backend/internal/usecase/report_usecase.go:19-23,97-100` | AUDIT_REPORT sesi | report tests | go test | Fixed |
| A6 | Sedang | Tombol void tampil untuk cashier | `web-dashboard/src/pages/Sales.tsx:135-144` | AUDIT_REPORT sesi | tsc/build | role gate | Fixed |
| A7 | Sedang | SQL dummy merujuk kolom tak ada | `cleanup_dummy_test_data.sql:10` | AUDIT_REPORT sesi | manual SQL | — | Fixed |
| A8 | Tinggi (runtime) | Driver DB MySQL vs DSN PostgreSQL + query PG-only/MySQL-only | `backend/internal/database/database.go`, `order_repo.go`, `setting_repo.go` | AUDIT_REPORT sesi | go build/test | CI integration | Fixed (MySQL) |
| A9 | Sedang | Tidak ada switch outlet di UI / header X-Outlet-ID | `web-dashboard/src/services/api.ts` | `6597da3` | tsc/build | — | Fixed |
| A10 | Rendah | Gate role frontend vs backend | `Sidebar.tsx`, routes | by design | — | — | By design |
| A11 | Rendah | Inventory GetByID tanpa scope outlet | `inventory_usecase.go` | `6597da3` | inventory tests | go test | Fixed |
| A12 | Rendah | Setting global (tanpa outlet scoping) | `setting_repo.go` FindAll | by design | — | — | By design |
| A13 | Perlu cek | Register role owner | `routes.go:56` | by design | — | — | By design |

## Bug Historis (known-issues.md)

| ID | Severity | Gejala | Root cause | Fix commit | Test regresi | Guardrail | Status |
|---|---|---|---|---|---|---|---|
| KI-01 | Tinggi | `Error 1064 ... near 'key = ?'` | `key` reserved word MySQL | AUDIT_REPORT sesi | setting tests | go test | Fixed |
| KI-02 | Kritis | `panic: empty dsn` / driver mismatch | Import driver postgres | AUDIT_REPORT sesi | go build | CI | Fixed (A8) |
| KI-03 | Tinggi | Backend serve index.html salah | Relative static dir | ops runbook | manual | deploy checklist | Fixed (ops) |
| KI-04 | Kritis | `fatal error: newosproc` | GOMAXPROCS / raw DB conn | constraint guard | check-constraints | CI guard | Mitigated |
| KI-05 | Sedang | 429 retry storm | Rate limiter terlalu rendah | AUDIT_REPORT sesi | rate limiter test | — | Fixed |
| KI-06 | Sedang | PWA service worker cache lama | SW cache | ops runbook | manual | deploy checklist | Mitigated |
| KI-07 | Sedang | Vite port conflict | Port 3000 dipakai | config | manual | — | Mitigated |
| KI-08 | Tinggi | MariaDB 12.2.x crash | Bug server + DSN localhost | MITIGATION_PLAN | manual | docs | Mitigated |

## Backlog Selesai (referensi)

| ID | Deskripsi singkat | Status |
|---|---|---|
| SEC-01 | Hapus default admin password | Fixed |
| FIN-01 | Exclude raw material dari BEP cost | Fixed (`c34fd39`) |
| FIN-02 | Propagate P&L query errors | Fixed (`ccefb5c`) |
| OPS-01 | Safe dotenv parsing backup script | Fixed (`c6e3219`) |
| DB-01 | Disable AutoMigrate default | Fixed (`4c2d201`) |
| QR-02 | Reject feedback token invalid | Fixed (`fb4436f`) |
| QR-03 | Body size limit + rate limiter | Fixed (`96afc0d`) |
| QR-05 | ETag menu | Fixed (`36538d1`) |
| QR-07 | Scope feedback reply by outlet | Fixed (`104d709`) |
| QR-08 | Truncate feedback by rune | Fixed (`238478f`) |
| B1–B4, C1–C4, D1–D3, E1–E2, G1–G2 | Outlet scoping, idempotency, cash book atomic, backup safety | Fixed (lihat git log) |

## Bug Baru (template)

| ID | Severity | Gejala | Root cause | Fix commit | Test regresi | Guardrail | Status |
|---|---|---|---|---|---|---|---|
| BUG-001 | — | (contoh) | (file:line) | (sha) | (test) | (guard) | Open |
| BUG-002 | Sedang | Cache dashboard memakai hash 32-bit (risiko collision antar-outlet/periode) | `backend/internal/usecase/report_usecase.go` (`cacheKey`/`hashString`) | `4c4fba0` | `TestReportUsecase_DashboardCache_IsolatedPerOutletAndPeriod` | go test | Fixed |
| BUG-003 | Rendah | Seed default pajak 10% & service 5% padahal Singgah Coffee tidak menerapkan pajak/service | `backend/internal/database/database.go:186-187` | `4c4fba0` | verifikasi seed DB baru | go test/manual | Fixed |
| BUG-004 | Sedang | Dashboard summary mengabaikan `end` untuk total sales/COGS/expense (hanya `since`) | `backend/internal/usecase/report_usecase.go:GetDashboardSummary` | `4c4fba0` | `TestReportUsecase_DashboardCache_IsolatedPerOutletAndPeriod` | go test | Fixed |
| BUG-005 | Sedang | Kehadiran barista di Jadwal & Shift tidak tersinkron ke Attendance JSON Bagi Hasil (manual input ulang) | `backend/internal/usecase/profit_sharing_usecase.go` (belum ada bridge) | `ffe4353` | `TestSyncAttendanceFromOps` | go test | Fixed |
| BUG-006 | Sedang | Manajer tidak bisa melihat angka Bagi Hasil & Kasbon (padahal perlu tahu jatahnya); sebaliknya endpoint orang periode belum di-scope outlet | `backend/internal/routes/routes.go` (GET profit-sharing owner-only), `profit_sharing_usecase.go:GetPeople` | `96883c1` | `TestGetPeople_OutletScope` | go test + role gate UI | Fixed |
| BUG-007 | Tinggi | Dashboard summary menghitung ganda `Bahan Baku (HPP)` pada `TotalExpenses` dan `NetProfit` dibanding Laporan Laba Rugi | `backend/internal/usecase/report_usecase.go:GetDashboardSummary` | `9938109` | `TestReportUsecase_GetDashboardSummary_ExcludesBahanBakuFromExpenses` | go test | Fixed |
| BUG-008 | Tinggi | `GetOperationalTotalsRange` menghitung modal laci kasir (`cash_register_open:%`) dan tukar uang (`exchange:%`) ke pendapatan/beban operasional | `backend/internal/repository/postgres/cash_book_repo.go:GetOperationalTotalsRange` | `f4ffbc7` | `TestCashBookRepo_GetOperationalTotalsRange_ExcludesFloatAndExchange` | go test | Fixed |
| BUG-009 | Tinggi | Filter tanggal akhir laporan PSAK tidak inklusif seharian penuh, `FindByAccountID`/`GetBalanceByAccount` duplikat JOIN `psak_journal_entries`, dan `order.completed` memakai `time.Now()` alih-alih `order_time` | `backend/internal/repository/postgres/journal_item_repo.go`, `journal_repo.go`, `psak/journal_handler.go`, `usecase/order_usecase.go` | `2ddc809` | `TestJournalDateFilter_EndInclusiveAndSingleJoin`, `TestJournalEventHandler_UsesOrderTime` | go test | Fixed |
| BUG-010 | Sedang | Pengaturan modal awal, masa amortisasi BEP, dan kategori pengecualian bagi hasil ditolak validasi `SettingsUsecase` | `backend/internal/usecase/settings_usecase.go:validateSetting` | `db4644c` | `TestSettingsUsecase_AllowsBEPAndSharingKeys` | go test | Fixed |
| BUG-011 | Tinggi | Kasbon yang lebih besar dari potongan 50% langsung ditandai lunas sehingga sisa utang hilang; tidak ada status partial/carry-over | `backend/internal/usecase/profit_sharing_usecase.go` (`settlePeriodCashbons`, `restorePeriodCashbons`), `repository/postgres/cashbon_repo.go` | `8efd71d` | `TestSettlePeriodCashbons_PartialSettlementKeepsRemainingBalance`, `TestRestorePeriodCashbons_RestoresExactly`, `TestCashbonRepository_FindOutstandingIncludesPartial` | go test + migrasi `2026-12-02_add_cashbon_period_settled_amount.sql` | Fixed |
| BUG-012 | Tinggi | Rincian beban bagi hasil memakai filter hardcoded (beda dengan perhitungan) dan expense pembayaran bagi hasil periode sebelumnya ikut memotong dasar periode berikutnya (potong ganda) | `backend/internal/usecase/profit_sharing_usecase.go`, `repository/postgres/profit_sharing_repo.go` | `9293a06` | `TestProfitSharingExpenses_ExcludePreviousPayouts` | go test | Fixed |
| BUG-013 | Tinggi | Kasbon & pembayaran bagi hasil tidak menghasilkan jurnal PSAK (tidak ada piutang karyawan, beban gaji, maupun prive owner) | `backend/internal/psak/journal_handler.go`, `usecase/cashbon_usecase.go`, `usecase/profit_sharing_usecase.go`, `repository/postgres/cash_book_repo.go` | `d747ec3` | `TestJournalEventHandler_CashbonCreatedJournal`, `TestJournalEventHandler_CashbonSettledJournal`, `TestJournalEventHandler_OwnerPayoutJournal`, `TestCashbonUsecase_CreateWritesPSAKOutbox` | go test | Fixed |
| BUG-013b | Tinggi | Periode bagi hasil yang sudah dibayar sebelum outbox PSAK tidak memiliki jurnal (kasbon, beban gaji, prive owner) — data historis tidak tercakup oleh fix BUG-013 | `backend/cmd/backfill/main.go` (Phase 4: `backfillProfitSharingPeriods`) — query people memakai `AND outlet_id = ?` padahal kolom tidak ada (Error 1054, backfill 0 periode) | `4ac96c5` | `TestPeopleByPeriodQuery_HasNoOutletFilter`, `TestIsValidPeriodEnd` | Query people = konstanta `peopleByPeriodQuery` (1 placeholder), `isValidPeriodEnd` menolak `0000-00-00`, idempoten via `hasDuplicate` | Fixed |
| BUG-014 | Tinggi | GetPublicMenu memakai KedaiStock+WarehouseStock untuk ketersediaan produk, sehingga produk dengan bahan hanya di gudang tampil tersedia padahal order creation menolak (KedaiStock kurang) | `backend/internal/usecase/product_usecase.go` | `149064e` | `TestProductUsecase_GetPublicMenu_UsesKedaiStockOnly` | go test | Fixed |
| BUG-015 | Tinggi | order.completed payload mengirim tax_amount=0 & service_amount=0 di jalur pelunasan (CompletePaymentWithMethod/Webhook), sehingga jurnal 2102/4102 hilang; tax/service tidak tersimpan di order | `backend/internal/usecase/order_usecase.go`, `usecase/webhook_usecase.go`, `models.Order`, `entity.Order` | `e52dc92` | `TestOrderUsecase_CompletePayment_PreservesTaxAndServiceInPSAKPayload` | go test + migrasi `2026-12-02_add_order_tax_service_amounts.sql` | Fixed |
| BUG-016 | Tinggi | ShiftInstance.Close hanya potong biaya bertanda shift_instance_id (BiayaLangsung), tidak alokasi beban bersama (Operasional, Marketing) proporsional revenue → angka owner/pool shift berbeda dengan Bagi Hasil periode yang sama | `backend/internal/usecase/shift_close.go`, `usecase/profit_sharing_usecase.go` (`sharingExcludedCategories` diekspor) | `ab2ae4c` | `TestShiftInstance_Close_AllocatesSharedExpensesLikeProfitSharing` | go test | Fixed |
| BUG-017 | Tinggi | Tautan kasbon↔barista hanya via nama (EqualFold); penggantian nama barista memutus tautan historis. matchesBarista bandingkan cb.PersonID (baristas PK) dengan person.ID (profit_sharing_people row ID) — tabel berbeda, never match | `backend/internal/usecase/profit_sharing_usecase.go` (`matchesBarista`), `usecase/cashbon_usecase.go`, `repository/postgres/barista_repo.go` (`FindByName`), `entity/models.ProfitSharingPerson` (PersonID field) | `289af50` | `TestCashbonUsecase_CreateResolvesPersonID`, `TestMatchesBarista_PersonIDTakesPrecedence`, `TestMatchesBarista_NameFallback` | go test + migrasi `2026-12-02_add_profit_sharing_people_person_id.sql` | Fixed |
| BUG-018 | Tinggi | Loyalty Redeem hanya buat Expense (Marketing), tidak membuat entri Buku Kas & outbox PSAK expense.created → Buku Kas & jurnal beban marketing tidak lengkap | `backend/internal/usecase/loyalty_usecase.go` | `6140f17` | `TestLoyaltyUsecase_RedeemReward_WritesCashBookAndOutbox` | go test | Fixed |
| BUG-019 | Tinggi | Stock Opname hanya mencatat data, tidak membuat StockMutation ADJ_ADD/ADJ_SUB nor menyesuaikan KedaiStock bahan baku → stok sistem tidak sinkron dengan opname fisik | `backend/internal/usecase/stock_opname_usecase.go` | `6140f17` | `TestStockOpnameUsecase_Create_CreatesADJMutations` | go test | Fixed |
| BUG-020 | Tinggi | Public self-order dibuat tanpa outlet_id (OutletID=0) sehingga hilang dari laporan per outlet & profit sharing | `backend/internal/delivery/handler/public_order_handler.go` | `b9617d9` | Uji order public muncul di laporan outlet | Endpoint publik selalu lewat outlet default (1) | Fixed |
| BUG-021 | Tinggi | ProfitSharingUsecase.Delete tidak pakai database transaction → korupsi data bila penghapusan gagal setengah jalan | `backend/internal/usecase/profit_sharing_usecase.go` | `b9617d9` | Uji Delete atomic (rollback saat gagal) | Mirror pola transaction Recalculate | Fixed |
| BUG-022 | Tinggi | CompletePaymentWithMethod tidak memvalidasi actualMethod → metode pembayaran tidak tersimpan dengan benar | `backend/internal/usecase/order_usecase.go` | `b9617d9` | Uji validasi payment method di CompletePaymentWithMethod | Pakai validPaymentMethods map seperti UpdatePaymentMethod | Fixed |
| BUG-023 | Sedang | OrderUsecase.GetByID tanpa parameter outletID → potensi IDOR (akses order lintas outlet) | `backend/internal/usecase/order_usecase.go` | `b9617d9` | Uji GetByID dengan outlet filter | assertOutletAccess pada semua GetByID | Fixed |
| BUG-024 | Sedang | Xendit webhook cari order via raw SQL tanpa outlet scope | `backend/internal/usecase/webhook_usecase.go`, `repository/postgres/order_repo.go` | `b9617d9` | Uji webhook order lookup via FindByOrderNumber | Order number format globally unique | Fixed |
| BUG-025 | Tinggi | Backfill PSAK membuat jurnal untuk data yang sudah dihapus (soft delete): query `orders`/`expenses`/`profit_sharing_periods`/`profit_sharing_people` tidak memfilter `deleted_at IS NULL`. Terbukti di produksi: periode id 1, 10, 19 berstatus `paid` tetapi `deleted_at` terisi — bila nominalnya tidak nol, jurnal akan ikut dibuat | `backend/cmd/backfill/main.go` (semua query phase 1–4 + `syncOrderTotalAmount`) | `8504ce6` | `TestBackfillQueries_ExcludeSoftDeleted` | Query backfill diekstrak ke konstanta (`ordersCompletedByOutletQuery`, `ordersVoidByOutletQuery`, `expensesByOutletQuery`, `paidPeriodsByOutletQuery`, `peopleByPeriodQuery`, `syncOrderTotalBaseQuery`) dan test mewajibkan `deleted_at IS NULL` | Fixed |
| BUG-026 | Tinggi | Upload gambar: batas ukuran produk 10MB, ekstensi berbahaya hanya "diganti" tanpa dicek ulang, dan direktori `uploads` (symlink ke `public_html/uploads`) dapat mengeksekusi skrip — celah F-03 | `backend/internal/delivery/handler/product_handler.go`, `settings_handler.go`, `upload_validation.go`, `uploads/.htaccess`, `api-proxy.php`, `update-webhosting.sh` | `3aa242b` | `TestValidateImageUpload_RejectsNonImage`, `TestValidateImageUpload_SizeLimits`, `TestSafeImageExtension`, `TestUploadValidation_RejectsScriptExtension` | `validateImageUpload` (5MB/2MB, MIME dari isi berkas) + `.htaccess` uploads dibuat idempoten saat deploy + proxy menolak body > 16MB | Fixed |
| BUG-027 | Sedang | Tidak ada header keamanan (`X-Content-Type-Options`, `X-Frame-Options`, `Referrer-Policy`, `Permissions-Policy`, HSTS) — celah F-05 | `.htaccess` | `3aa242b` | Verifikasi header via `curl -I https://sosiomen.com` setelah deploy | Blok `IfModule mod_headers.c` di `.htaccess`; CSP ditunda sampai dashboard diuji | Fixed |
| BUG-028 | Sedang | CI tidak memindai rahasia sehingga kredensial bisa ter-commit tanpa terdeteksi — celah F-06 | `.github/workflows/main.yml` | `3aa242b` | Job `Secret Scan (gitleaks)` wajib hijau sebelum `publish-deploy-package` | gitleaks `--no-git` (working tree) memblokir deploy; dependency scan tetap informasional karena hutang `xlsx` | Fixed |
| BUG-029 | Tinggi | Angka dashboard tidak sinkron: "Total Penjualan (Periode)" Rp 1.435.000 dengan 77 transaksi, tetapi "Detail Penjualan per Menu" hanya 10 cup / Rp 109.000. Root cause: query GORM memakai `scopeOutlet()` yang ikut menghitung `outlet_id = 0 / NULL` (data legacy), sedangkan query RAW SQL menu memakai `outletWhere()` yang strict `outlet_id = ?`. Selain itu owner global tanpa header `X-Outlet-ID` menulis transaksi baru dengan `outlet_id = 0` | `backend/internal/repository/postgres/order_item_repo.go` (`outletWhere`), `backend/internal/delivery/middleware/auth_middleware.go` | `2f358e8` | `TestOutletWhere_MatchesScopeOutlet`, `TestReportUsecase_DashboardTotalsMatchMenuBreakdown_LegacyOutletZero`, `TestAuthMiddleware_GlobalOwnerSingleOutlet_FallsBackToOutlet` | Klausa scope outlet RAW SQL WAJIB identik dengan `scopeOutlet()`; owner global pada instalasi satu outlet tidak boleh menghasilkan `outlet_id = 0` | Verified |
| BUG-030 | Sedang | "Top Selling Items" menampilkan angka sepanjang masa (905/897 sold) sementara kartu lain memakai periode terpilih, dan label UI menulis "today". `GetCategoryBreakdown` juga tanpa filter tanggal | `backend/internal/repository/postgres/order_item_repo.go`, `backend/internal/usecase/report_usecase.go`, `web-dashboard/src/components/dashboard/TopSellingItems.tsx` | `2f358e8` | `TestMenuQueries_UseSameDateFilter` | Semua query rincian menu (kategori, top products, volume) wajib memakai filter tanggal yang sama dengan `GetTotalSalesRange` | Fixed |
| BUG-031 | Tinggi | MarkAsPaid gagal Error 1062 Duplicate entry 'profit-sharing:<id>' pada periode dengan >1 orang (owner + banyak barista). Root cause: semua barista pakai reference Buku Kas yang sama, unique index ux_cash_books_reference menolak entri ke-2 | `backend/internal/usecase/profit_sharing_usecase.go` (MarkAsPaid), `backend/internal/repository/postgres/cash_book_repo.go` (CreateIfAbsentTx), `backend/internal/repository/interfaces.go` | `e64ed4c` | TestMarkAsPaid_MultiplePeople_NoDuplicateReference | Setiap barista pakai reference unik profit-sharing:<id>:person:<personID>; insert lewat CreateIfAbsentTx (ON DUPLICATE KEY) dalam tx | Fixed |
| BUG-032 | Tinggi | Periode legacy (outlet_id = 0, sebelum scope outlet berlaku) ditolak setiap aksi dengan \"tidak punya akses ke periode ini\", sehingga mustahil dibersihkan | `backend/internal/usecase/profit_sharing_usecase.go` (resolvePeriodOutlet, periodReadableBy) | `e64ed4c` | TestResolvePeriodOutlet_LegacyAdoption, TestPeriodReadableBy | Periode legacy diadopsi ke outlet aktif saat mutasi; readable dari outlet mana pun untuk baca | Fixed |
| BUG-033 | Sedang | "Jatah Barista" selalu Rp0 di tabel & detail periode Bagi Hasil saat mode multi-person (owner + banyak barista). Root cause: `calcFinancials` mengosongkan `result.KeeperAmount = 0` (di-override per-person), sehingga kolom `keeper_amount` di DB selalu 0; frontend menampilkan `period.keeper_amount` langsung | `backend/internal/usecase/profit_sharing_usecase.go` (calcFinancials), `web-dashboard/src/pages/ProfitSharing.tsx` | `6863fec` | (frontend display fix — backend `result.KeeperAmount` kini di-set ke jumlah total amount semua barista) | `keeper_amount` di DB WAJIB mewakili total jatah barista, bukan 0; frontend hitung dari `period.people` dengan fallback ke `keeper_amount` | Fixed |
| BUG-034 | Sedang | Estimasi biaya belanja Kebutuhan Stok memakai defisit murni x cost/unit, bukan jumlah satuan beli yang dibulatkan ke atas; pada contoh data total tampil Rp612.080 vs biaya beli sebenarnya Rp943.920 (kurang ~54%). Bahan terdampak: MADU, Arabika, Cleo, Diabetasol, Krimer, Es Batu, AIR GALON | `backend/internal/usecase/production_target_usecase.go` (finalizeRequirements), `backend/internal/domain/entity/production_target.go` | `64cd8d8` | TestBUG034_EstimatedCostUsesRoundedPurchaseUnit, TestBUG034_ZeroDeficitZeroCost | Estimasi biaya WAJIB = RoundedPurchaseUnit x PurchaseUnitSize x CostPerUnit, dibulatkan ke rupiah; defisit 0 -> 0 | Fixed |
| BUG-035 | Sedang | Import target produksi (CSV) memakai ReplaceAll yang menghapus semua target produk yang tidak ada di CSV; route import/confirm/template juga terbuka untuk manajer padahal niatnya view-only. Manager bisa menimpa target via API | `backend/internal/usecase/production_target_usecase.go` (ConfirmImport/PreviewImport), `backend/internal/repository/postgres/production_target_repo.go` (UpsertAll), `backend/internal/routes/routes.go` | `8c96f09` | - | Import WAJIB mode merge/upsert; validasi target 0..100000, tolak duplikat, maks 2000 baris; route edit target owner & manager | Fixed |
| BUG-036 | Rendah | Metrik "Total Target Cup" menjumlahkan produk non-minuman (POP MIE, Kacang, Cleo, CUP+ES BATU) sehingga angka dan "Rata-rata Cup/Hari" menyesatkan; label "cup" untuk satuan non-minuman | `backend/internal/domain/entity/production_target.go`, `backend/internal/usecase/production_target_usecase.go`, `web-dashboard/src/pages/KebutuhanStok.tsx`, `web-dashboard/src/types/index.ts` | `224f2dd` | - | Tambah field total_target_item (alias) dan relabel UI ke "item"; total_target_cup tetap untuk Sales.tsx | Fixed |

---

## Aturan Penamaan ID Baru
- Gunakan `BUG-xxx` (nomor urut) untuk bug baru yang tidak masuk audit/backlog.
- Sertakan ID di commit message: `fix(BUG-001): ...`.
- Update tabel di atas pada commit yang sama dengan fix.
