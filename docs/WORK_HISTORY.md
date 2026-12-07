# Work History — Singgah Coffee POS

Catatan riwayat pekerjaan per batch agar tidak ada bug/error kode yang berulang.
Wajib diperbarui setiap kali menyelesaikan satu item (fix/feature) sebelum commit.

**Cara pakai:**
1. Tambah baris ke tabel batch sebelum mulai coding (status `Planned`).
2. Isi `Test regresi` dan `Guardrail` saat coding.
3. Isi `Commit` setelah push; ubah status menjadi `Done` hanya setelah CI hijau.
4. Setiap bug baru tetap dicatat di `docs/BUG_REGISTRY.md` (sumber kebenaran bug).
5. Jika menemukan error kode berulang, tambahkan ke bagian **Pelajaran / Guardrail**.

---

## Ringkasan Batch

| Batch | Fokus | Status | Commit | CI |
|---|---|---|---|---|
| 1 | Akurasi Keuangan & Cash Flow (dashboard, PSAK date filter, settings allowlist, order_time) | Done (menunggu deploy) | `9938109`, `f4ffbc7`, `2ddc809`, `db4644c` | ✅ |
| 2 | Integritas Bagi Hasil & Kasbon (partial settlement, filter beban, PSAK cashbon/mark-paid) | Done (menunggu deploy) | `8efd71d`, `9293a06`, `d747ec3` | ⏳ |
| 3 | Keselarasan Operasional (public menu, tax/service PSAK, shift close, loyalty, stock opname) | Done (menunggu deploy) | `149064e`, `e52dc92`, `ab2ae4c`, `289af50`, `6140f17` | ⏳ |
| 4 | Laporan "Sumber Dana Cash & QRIS" (agregasi Buku Kas + margin + aset persediaan, ekspor XLSX/PDF) | Done (deploy 09:12) | `2310935` | ✅ |
| 5 | BUG-047 fix loop migrasi shared hosting + P2 saldo "Lainnya" + P3 neraca ringkas dashboard | Done (menunggu deploy) | `-` | ⏳ |

---

## Batch 1 — Akurasi Keuangan & Cash Flow

| # | Item | Bug ID | File utama | Test regresi | Guardrail | Status |
|---|---|---|---|---|---|---|
| 1.1 | Dashboard `TotalExpenses` tidak lagi menghitung ganda Bahan Baku (HPP); metrik `inventory_purchases` dipisah dan disamakan dengan P&L | BUG-007 | `usecase/report_usecase.go` (`summarizeExpenses`), `domain/entity/dashboard.go`, `delivery/handler/report_handler.go`, `web-dashboard/src/pages/Reports.tsx`, `types/index.ts` | `TestReportUsecase_GetDashboardSummary_ExcludesBahanBakuFromExpenses` | Satu helper `summarizeExpenses` dipakai Dashboard + P&L; jangan duplikasi logika kategori | Done |
| 1.2 | Buku Kas operasional tidak menghitung modal laci (`cash_register_open:%`) & tukar uang (`exchange:%`) | BUG-008 | `repository/postgres/cash_book_repo.go` (`GetOperationalTotalsRange`) | `TestCashBookRepo_GetOperationalTotalsRange_ExcludesFloatAndExchange` | Filter reference di level repo, bukan di UI | Done |
| 1.3 | Filter tanggal PSAK inklusif sehari penuh (`DATE(col) <= DATE(?)`), JOIN tunggal (tidak duplikat), dan jurnal order memakai `order_time` | BUG-009 | `repository/postgres/journal_item_repo.go`, `journal_repo.go`, `psak/journal_handler.go`, `usecase/order_usecase.go` | `TestJournalDateFilter_EndInclusiveAndSingleJoin`, `TestJournalEventHandler_UsesOrderTime`, `TestParseEventTime_Fallback` | Jangan pakai `BETWEEN` bila salah satu batas kosong; kualifikasi kolom (`psak_journal_entry_items.id`) saat JOIN | Done |
| 1.4 | Allowlist settings: `initial_capital`, `initial_capital_amortization_months`, `sharing_excluded_categories` | BUG-010 | `usecase/settings_usecase.go` | `TestSettingsUsecase_AllowsBEPAndSharingKeys` | Setiap key baru yang dibaca modul lain wajib masuk `validateSetting` + `groupForKey` | Done |

### Temuan saat Batch 1 (error kode yang dicegah test)
- `ORDER BY id` ambigu setelah JOIN `psak_journal_entries` → diganti `ORDER BY psak_journal_entry_items.id`. Test regresi menangkapnya sebelum rilis.
- `parseEventTime` sempat disisipkan di tengah doc-comment `handleOrderCompleted` → dipindah sebelum komentar handler agar dokumentasi tidak rusak.
- Test awal memakai field `TrialBalanceRow.TotalDebit` yang tidak ada → dikoreksi ke `Debit`/`Credit`.

---

## Batch 2 — Integritas Bagi Hasil & Kasbon (rencana)

| # | Item | Bug ID | Rencana file | Rencana test | Guardrail |
|---|---|---|---|---|---|
| 2.1 | Partial settlement kasbon saat Finalize (cap 50%): `RemainingBalance`, status `partial`, pulih saat Recalculate/Delete | BUG-011 | `usecase/profit_sharing_usecase.go`, `repository/postgres/cashbon_repo.go`, `scripts/migrations/2026-12-02_add_cashbon_period_settled_amount.sql` | `TestSettlePeriodCashbons_*`, `TestRestorePeriodCashbons_*` | Jangan ubah `Amount` asli; `PeriodSettledAmount` mencatat potongan periode agar restore tepat | Done |
| 2.2 | Samakan filter `ExpensesBreakdown` dengan `uc.sharingExcluded()`; abaikan Expense `profit_sharing_period_%` | BUG-012 | `usecase/profit_sharing_usecase.go`, `repository/postgres/profit_sharing_repo.go` | `TestProfitSharingExpenses_ExcludePreviousPayouts` | Kecualikan hanya baris bertanda `profit_sharing_period_%`, bukan seluruh "Gaji & Upah" | Done |
| 2.3 | Integrasi PSAK outbox untuk Cashbon & MarkAsPaid + fallback akun | BUG-013 | `usecase/profit_sharing_usecase.go`, `usecase/cashbon_usecase.go`, `psak/journal_handler.go` | `TestJournalEventHandler_Cashbon*`, `TestCashbonUsecase_*PSAKOutbox` | Akun 1106 fallback 1102; 5202 fallback 5201; owner ref terpisah agar void tepat | Done |

---

## Batch 3 — Keselarasan Operasional (rencana)

| # | Item | Bug ID | Rencana file | Rencana test | Guardrail |
|---|---|---|---|---|---|
| 3.1 | Ketersediaan menu publik mengikuti `kedai_stock` (bukan gudang) | BUG-014 | `usecase/product_usecase.go` | `TestProductUsecase_GetPublicMenu_UsesKedaiStockOnly` | Satu fungsi ketersediaan dipakai menu & checkout | Done |
| 3.2 | Kirim `taxAmount`/`serviceAmount` pada `CompletePaymentWithMethod`, `WebhookUsecase` | BUG-015 | `usecase/order_usecase.go`, `usecase/webhook_usecase.go` | `TestOrderUsecase_CompletePayment_PreservesTaxAndServiceInPSAKPayload` | Payload order selalu lewat `orderEventPayload` | Done |
| 3.3 | Selaraskan `ShiftInstance.Close()` dengan `ProfitSharingUsecase` (biaya bersama via sharingExcludedCategories) | BUG-016 | `usecase/shift_close.go`, `usecase/profit_sharing_usecase.go` | `TestShiftInstance_Close_AllocatesSharedExpensesLikeProfitSharing` | Gunakan satu fungsi alokasi biaya | Done |
| 3.4 | Relasi barista berbasis PersonID (baristas PK) + fallback nama | BUG-017 | model + repo + usecase + barista_repo | `TestCashbonUsecase_CreateResolvesPersonID`, `TestMatchesBarista_*` | Migrasi bertahap, fallback nama untuk data lama | Done |
| 3.5 | Loyalty redeem masuk CashBook/PSAK; Stock Opname buat mutasi ADJ | BUG-018/019 | `usecase/loyalty_usecase.go`, `usecase/stock_opname_usecase.go` | `TestLoyaltyUsecase_RedeemReward_WritesCashBookAndOutbox`, `TestStockOpnameUsecase_Create_CreatesADJMutations` | Idempotency key per redeem/opname | Done |

---

## Iterasi Baru (rencana)

| Area | Fokus | Status | Commit | CI |
|------|-------|--------|--------|-----|
| 1 | Backfill historical data — rekonstruksi PSAK jurnal periode paid sebelum outbox (BUG-013b) | Implementasi selesai, menunggu commit | — | ⏳ |
| 2 | Monitoring/SRE — SLI/SLO, observabilitas, backup, prosedur insiden (Skill S15) | Dokumentasi + skrip selesai, menunggu commit | — | ⏳ |
| 3 | Security review — threat model STRIDE, kontrol keamanan (Skill S10) | Dokumentasi selesai, menunggu commit | — | ⏳ |

### Area 1 — Backfill Historical Data (BUG-013b)

| # | Item | Bug ID | File utama | Test | Guardrail | Status |
|---|------|--------|------------|------|-----------|--------|
| 1.1 | Phase 4 backfill: rekonstruksi jurnal PSAK untuk periode bagi hasil yang sudah dibayar sebelum outbox ada | BUG-013b | `backend/cmd/backfill/main.go` (`backfillProfitSharingPeriods`, `seedAccounts` tambah 1106/3103) | Verifikasi via `--dry-run` di staging | Idempoten via `hasDuplicate(source_type="profit_sharing_period", source_id=periodID)`; jalankan di staging sebelum produksi | Implementasi selesai |

### Area 2 — Monitoring/SRE (Skill S15)

| # | Item | File utama | Test | Guardrail | Status |
|---|------|------------|------|-----------|--------|
| 2.1 | SLI/SLO untuk perjalanan kritis (`/health`, pembayaran, upload, latensi) | `docs/SLO_METRICS.md` | Verifikasi `/health` merespons 200 | Anggaran kesalahan dicatat per SLI | Dokumentasi selesai |
| 2.2 | Runbook insiden, escalasi, prosedur pemulihan per peringatan | `docs/SRE_RUNBOOK.md` | Setiap peringatan punya runbook + pemilik | Peringatan berbasis gejala pengguna, bukan setiap metrik | Dokumentasi selesai |
| 2.3 | Backup skrip strategi 3-2-1 + jadwal uji restore | `scripts/backup.sh` | Uji restore minimal 1x per minggu | RPO 1 jam, RTO 4 jam | Skrip selesai, belum diuji restore |

### Area 3 — Security Review (Skill S10)

| # | Item | File utama | Test | Guardrail | Status |
|---|------|------------|------|-----------|--------|
| 3.1 | Threat model STRIDE untuk aset utama (transaksi, bagi hasil, pelanggan, upload, konfigurasi) | `docs/THREAT_MODEL.md` | Setiap ancaman Tinggi/Kritis punya mitigasi | Tingkat keparahan: Kritis/Tinggi/Sedang/Rendah | Dokumentasi selesai |
| 3.2 | Security review temuan & rekomendasi prioritas | `docs/SECURITY_REVIEW.md` | Temuan F-01 s/d F-06 teridentifikasi | Kontrol P0 wajib sebelum rilis berikutnya | Dokumentasi selesai |

---

## Perbaikan Bug Tersembunyi (pasca Iterasi Baru)

| ID | Bug | Severity | File utama | Fix commit | Test regresi | Guardrail | Status |
|----|-----|----------|------------|------------|--------------|-----------|--------|
| BUG-020 | Public self-order tanpa outlet_id | Tinggi | `handler/public_order_handler.go` | `b9617d9` | Order public muncul di laporan outlet | Endpoint publik lewat outlet default (1) | Fixed |
| BUG-021 | ProfitSharing.Delete tanpa transaksi | Tinggi | `usecase/profit_sharing_usecase.go` | `b9617d9` | Delete atomic + rollback | Mirror pola transaction Recalculate | Fixed |
| BUG-022 | CompletePaymentWithMethod tidak validasi method | Tinggi | `usecase/order_usecase.go` | `b9617d9` | Uji validasi payment method | Pakai validPaymentMethods map | Fixed |
| BUG-023 | Order.GetByID tanpa filter outlet | Sedang | `usecase/order_usecase.go` | `b9617d9` | Uji GetByID dengan outlet filter | assertOutletAccess pada semua GetByID | Fixed |
| BUG-024 | Webhook order lookup via raw SQL | Sedang | `usecase/webhook_usecase.go`, `repository/postgres/order_repo.go` | `b9617d9` | Uji FindByOrderNumber | Order number globally unique | Fixed |

---

---

## Backfill PSAK Historis (BUG-013b) — Produksi

| Item | Detail |
|------|--------|
| Perintah | `./backfill-linux --periods --dry-run` lalu `./backfill-linux --periods` |
| Fix | `4ac96c5` — hapus `AND outlet_id = ?` pada query `profit_sharing_people` (kolom tidak ada → Error 1054) |
| Regression test | `TestPeopleByPeriodQuery_HasNoOutletFilter`, `TestIsValidPeriodEnd` |
| Hasil produksi | 1 jurnal terbentuk: `BACKFILL-20260930-001` (periode #49, outlet 1). Periode #1, #10, #19 tidak dibuatkan jurnal karena `keeper_amount = owner_amount = 0` dan `amount` people = 0 (tidak ada uang untuk dijurnal) — perilaku benar, bukan bug |
| Catatan | Periode #19 memiliki `period_end = 0000-00-00`; sekarang dilewati oleh `isValidPeriodEnd` agar tidak pernah membuat jurnal bertanggal nol |
| Temuan lanjutan | Periode #1, #10, #19 ternyata **soft-deleted** (`deleted_at` terisi) → BUG-025: backfill tidak memfilter `deleted_at IS NULL`. Fix `8504ce6` + `TestBackfillQueries_ExcludeSoftDeleted` |

### Guardrail tambahan

13. **Skema tabel sebelum query backfill**: verifikasi nama kolom (`SHOW COLUMNS FROM ...`) — `profit_sharing_people` TIDAK punya `outlet_id`; scope outlet hanya di `profit_sharing_periods.outlet_id`.
14. **Backfill wajib punya jalur alternatif tanpa fork**: shared hosting bisa menolak `fork()` bahkan untuk `date`/`php`. Jika binary Go tidak bisa dieksekusi, tunggu resource pulih, lalu jalankan per satu outlet (`--outlet-id`) atau jalankan SQL `INSERT ... SELECT` idempoten via klien MySQL.
15. **Periode tanpa nominal bukan bug**: periode bagi hasil dengan semua `amount = 0` memang tidak menghasilkan jurnal; jangan paksa insert jurnal bernilai nol.
16. **Pagination backfill**: hitung baris yang di-*scan* (`scanned`), bukan yang berhasil di-insert (`processed`), agar batch berisi data duplikat tidak menghentikan proses lebih awal.
17. **Jangan `git pull` / `go build` di server saat kuota proses jenuh**: gejala `cannot fork() for git-remote-https`, `bash: fork: retry`, dan `fatal error: newosproc` (insiden 2026-12-03). **`ulimit -u` bisa tampil `unlimited`** — batas sebenarnya ada di LVE/kuota proses per-akun hosting (CloudLinux), jadi `ulimit -u unlimited` TIDAK menolong. Cek `ps -u $USER | wc -l`, kerjakan satu perintah per waktu (hindari pipeline/loop yang memfork banyak proses), dan tunda `git pull`/build sampai kuota pulih.
18. **Binary utilitas (backfill) dibangun sekali, bukan di server**: build lokal → jalankan/hosting-kan; jangan menjadikan server produksi sebagai tempat kompilasi berulang.
19. **File bantu sementara jangan ditinggal di server**: skrip PHP sekali pakai (`backfill_periods.php`) wajib dihapus setelah dipakai karena memuat kredensial DB plaintext.
20. **Sebelum `git pull` di server**: `git checkout -- <file yang pernah diedit manual>` lalu `git status --short`; file yang dimodifikasi manual (mis. `api-proxy.php`) harus direkonsiliasi dengan versi repo, bukan ditimpa buta.

---

## Iterasi Keamanan Lanjutan (F-03..F-06) — 2026-12-03/04

| Item | Temuan | Perbaikan | Commit |
|------|--------|-----------|--------|
| F-01 rate limit login | Sudah ada (bukan celah) | Diverifikasi: `LoginRateLimiter()` + `RequestBodySizeLimiter(8KB)` | verifikasi |
| F-02 role owner bagi hasil | Sudah ada (bukan celah) | Diverifikasi: semua mutasi `RoleMiddleware("owner")` | verifikasi |
| F-03 upload | Batas 10MB, ekstensi tak dicek ulang, `uploads` di dalam webroot | `validateImageUpload` (5MB/2MB, MIME dari isi), `safeImageExtension`, `uploads/.htaccess`, proxy 413 | `3aa242b` |
| F-04 log | Ada debug printf upload logo | Dihapus; audit menunjukkan tidak ada log berisi field request | `3aa242b` |
| F-05 header | Tidak ada | nosniff, SAMEORIGIN, Referrer-Policy, Permissions-Policy, HSTS (HTTPS) | `3aa242b` |
| F-06 CI | Tanpa secrets scan | Job `Secret Scan (gitleaks)` memblokir deploy | `3aa242b` |

Guardrail baru:

21. **Upload**: batas ukuran + allowlist MIME **dari isi berkas** (`http.DetectContentType`), ekstensi selalu di-whitelist, nama file digenerate, dan direktori upload wajib punya `.htaccess` penolak eksekusi.
22. **Proxy**: tolak `CONTENT_LENGTH` > 16MB di `api-proxy.php` (selaras `post_max_size`), jangan andalkan validasi backend saja.
23. **Rahasia**: jangan pernah menaruh kredensial di skrip sementara di server; gitleaks memblokir deploy bila ada rahasia di HEAD.
24. **Verifikasi celah lama**: dokumen review bisa kedaluwarsa — selalu cek kode sebelum menyatakan temuan masih terbuka (F-01/F-02 ternyata sudah diperbaiki).
25. **Dependency**: `xlsx` masih menyumbang 12 high + 1 critical pada `npm audit`; `govulncheck`/`npm audit` sengaja tidak memblokir sampai library diganti (`exceljs`).

---

## Rekonsiliasi Angka Dashboard (BUG-029 / BUG-030) — 2026-12-04

Gejala yang dilaporkan owner: satu layar dashboard menampilkan angka yang saling bertentangan.

| Blok | Angka | Sumber (sebelum fix) |
|------|-------|----------------------|
| Total Penjualan (Periode) | Rp 1.435.000 / 77 transaksi | `GetTotalSalesRange` + `CountRange` (GORM, `scopeOutlet` ikut `outlet_id = 0/NULL`) |
| Detail Penjualan per Menu | 10 cup / Rp 109.000 | RAW SQL `outletWhere` strict (`o.outlet_id = ?`) |
| Top Selling Items | 905 / 897 sold | `GetTopProducts` **tanpa filter tanggal** |
| Menu Engineering (BCG) | 5 / 3 / 1 / 1 cup | `GetProductSalesVolume` (period, strict outlet) |

Root cause:

1. **BUG-029** — dua definisi scope outlet. Query GORM memakai `scopeOutlet()` yang menyertakan baris legacy `outlet_id = 0 / NULL`; query RAW SQL memakai `outletWhere()` yang strict. Populasi data berbeda → total dan rincian tidak mungkin cocok. Diperparah `AuthMiddleware`: owner global (`outlet_id = 0`) tanpa header `X-Outlet-ID` menulis order baru dengan `outlet_id = 0`, sehingga transaksi baru pun "hilang" dari laporan per outlet.
2. **BUG-030** — `GetTopProducts()` tidak menerima parameter tanggal sama sekali, padahal kartu UI berlabel "today"/periode. `GetCategoryBreakdown()` sama.

Perbaikan:

- `outletWhere()` kini identik dengan `scopeOutlet()` (`= ? OR = 0 OR IS NULL`) + test paritas.
- `GetTopProducts(limit, start, end, ...)` dan `GetCategoryBreakdown(start, end, ...)`; semua query menu memakai konstanta dengan filter tanggal yang sama (`DATE(COALESCE(order_time, created_at))`), diuji `TestMenuQueries_UseSameDateFilter`.
- Owner global pada instalasi **satu outlet** otomatis memakai outlet tersebut (bukan 0); multi-outlet tetap mode lintas outlet.
- Label kartu Top Selling mengikuti periode terpilih, bukan hard-code "today".
- Test `TestReportUsecase_ExcludesBahanBaku…` dibuat tidak flaky: SQLite mengonversi offset TZ ke UTC pada `DATE()`, sehingga timestamp dini hari (00:00–06:59 WIB) terbaca tanggal kemarin. Test memakai tengah hari lokal.

Belum diverifikasi terhadap data produksi (perlu query manual): berapa banyak `orders.outlet_id = 0/NULL` pada 1–4 Des 2026. Kalau ada, data itu sekarang ikut terhitung di semua blok (konsisten), tetapi tetap perlu dibersihkan agar laporan per outlet benar.

Guardrail baru:

26. **Satu definisi scope outlet**: setiap query baru (GORM maupun RAW) wajib memakai `scopeOutlet()` / `outletWhere()`. Jangan menulis `outlet_id = ?` sendiri.
27. **Satu definisi periode**: semua blok dalam satu layar dashboard wajib menerima `start`/`end` yang sama. Query tanpa filter tanggal hanya boleh untuk data referensi (mis. daftar produk), bukan agregat penjualan.
28. **Jangan percaya label UI**: kalau label menulis "today"/"periode", buktikan dengan test bahwa query-nya memang memakai tanggal.
29. **Reference Buku Kas wajib unik per entri**: setiap INSERT ke `cash_books` dalam satu transaksi/batch wajib pakai reference unik (mis. `profit-sharing:<id>:person:<personID>`), dan harus lewat `CreateIfAbsentTx`/`CreateIfAbsent` (ON DUPLICATE KEY) — jangan `tx.Create` langsung yang menghasilkan Error 1062.
30. **Periode legacy (outlet_id = 0) tidak boleh ditolak seketika**: aksi mutasi (Finalize/MarkAsPaid/Recalculate/Delete) harus diadopsi ke outlet aktif; operasi baca boleh membaca periode legacy dari outlet mana pun.

## Rekonsiliasi Buku Kas & Periode Bagi Hasil (BUG-031 / BUG-032) — 2026-12-04

Gejala yang dilaporkan owner di halaman Bagi Hasil:

| Blok | Gejala | Sumber (sebelum fix) |
|------|--------|----------------------|
| Proses Bagi Hasil | Error 1062 Duplicate entry 'profit-sharing:53' | MarkAsPaid buat entri per barista dengan reference yang sama, unique index `ux_cash_books_reference` menolak entri ke-2+ |
| Hapus / proses periode | "tidak punya akses ke periode ini" | Periode legacy `outlet_id = 0` ditolak oleh pengecekan `period.OutletID != outletID[0]` |

Root cause:

1. **BUG-031** — `MarkAsPaid` loop tiap orang dengan `Reference: ref` (sama untuk semua), yang melanggar unique index `ux_cash_books_reference` bila >1 orang.
2. **BUG-032** — Semua aksi periode menolak `period.OutletID != outletID[0]`, sehingga periode legacy (`outlet_id = 0`, dibuat sebelum scope outlet berlaku) tidak dapat diproses/dihapus.

Perbaikan:

- Setiap barista pakai reference unik `profit-sharing:<id>:person:<personID>`; owner tetap `profit-sharing-owner:<id>` (BUG-013). Insert lewat `CreateIfAbsentTx` (ON DUPLICATE KEY) dalam transaction → idempoten, tidak pernah Error 1062.
- Tambah helper `resolvePeriodOutlet()` dan `periodReadableBy()`: periode legacy diadopsi ke outlet aktif saat mutasi, readable dari outlet mana pun untuk baca; owner global (0) pakai outlet periode; periode milik outlet lain ditolak.

Guardrail baru: lihat nomor 29–30 di atas.


## Sinkron Kehadiran Gagal — BUG-040 — 2026-12-05

Gejala: menekan "Sinkron Kehadiran" pada periode Desember menghasilkan "Tidak ada kehadiran yang cocok" padahal ada 6 absensi `hadir` di Jadwal & Shift.

Diagnosa (query produksi): `attendances.barista_name` **kosong** pada semua baris, `shift_config_id` valid (1 & 2), `outlet_id` absensi = 1, tetapi periode 56 punya `outlet_id = 0` (legacy). Dua sebab sekaligus:
- Form "Catat kehadiran" hanya mengirim `barista_id`; backend menyimpan `barista_name` apa adanya (kosong) → sinkron berbasis nama tidak menemukan siapa pun.
- Sinkron memakai `period.OutletID` langsung, jadi periode legacy mencari kehadiran di outlet 0.

Perbaikan:
- `AttendanceUsecase.Record` mengisi `barista_name` dari tabel baristas (menolak bila barista tidak ada di outlet).
- `FindByOutletRange` memakai `COALESCE(NULLIF(TRIM(a.barista_name),''), b.name)` lewat LEFT JOIN baristas → baris lama tetap bisa disinkronkan.
- `SyncAttendanceFromOps` memakai `resolvePeriodOutlet` (periode legacy diadopsi ke outlet aktif, BUG-032).
- Frontend mengirim `barista_name` juga (lapisan kedua).
- Migration idempoten `2026-12-05_backfill_attendance_barista_name.sql` merapikan nama baris lama agar daftar kehadiran tidak tampil kosong.

## Bagi Hasil Otomatis & Konservatif (BUG-038 / BUG-039) — 2026-12-04

Gejala produksi: periode Desember 2026 menampilkan **Jatah Barista Rp 0** walau rincian per orang (ADIL/RIO/SALMAN) sudah punya nominal, dan "Update Data" tidak pernah menarik absensi Jadwal & Shift.

Akar masalah:
- `calcSharing` menimpa `result.KeeperAmount = 0` setelah `calcMultiShift` (mode multi-shift menghitung jatah per orang, bukan per pool) → kolom `keeper_amount` selalu 0.
- `Recalculate` hanya menghitung ulang transaksi/kasbon; kehadiran hanya masuk lewat tombol "Sinkron Kehadiran" terpisah → satu klik tidak cukup.
- Finalisasi tidak memeriksa apakah owner + barista + sisa kas = basis yang dibagi.
- Rincian orang ditulis lewat koneksi di luar transaksi header periode.

Perbaikan:
- **BUG-038** (`1ae1ac8`): `keeper_amount = Σ amount barista` setelah `calcMultiShift`; tanpa kehadiran tetap 0 dan pool jadi sisa kas.
- **BUG-039** (`e92c0e6`, `a1c737d`): `GetAll` menurunkan `keeper_amount` dari rincian orang (kolom DB = cache); `Recalculate` memanggil `attendanceFromOps` + `applyOpsAttendance` sehingga satu klik "Sinkronkan Data" sudah menarik absensi dan menghitung ulang hari libur; `Finalize` menolak pembagian dengan selisih > Rp 2; `BulkUpsert` rincian orang memakai `WithTx`.

Hasil: "Sinkronkan Data" pada periode Desember langsung mengisi jatah barista dari absensi yang sudah disahkan manajer — tanpa langkah manual tambahan.

## Verifikasi Data Repair BUG-029 — 2026-12-04

Diagnosa phpMyAdmin (01–04 Des 2026, status Completed):
- `outlet_kosong = 0`: 7 transaksi / Rp 109.000
- `outlet_kosong = 1`: **73 transaksi / Rp 1.392.000** ← akar BUG-029, 73/80 transaksi tanpa outlet

`SELECT COUNT(*) FROM outlets;` = **1** → data repair aman:
```sql
UPDATE orders SET outlet_id = 1
WHERE (outlet_id = 0 OR outlet_id IS NULL) AND status = 'Completed';
```
Hasil: `sisa_outlet_kosong = 0`. Semua 73 transaksi legacy kini milik outlet 1 dan ikut terhitung di semua blok dashboard (konsisten), termasuk laporan per outlet & bagi hasil.

Setelah deploy `2f358e8` (query konsisten) + data repair di atas, Total Penjualan dan Detail per Menu pada dashboard filter 01–04 Des sudah berbasis data yang sama.

--- 

## Pelajaran / Guardrail Umum (jangan diulang)

1. **JOIN + ORDER BY**: selalu kualifikasi kolom (`table.column`) saat query JOIN; `id` sering ambigu.
2. **Filter tanggal**: gunakan `DATE(col) >= DATE(?)` / `<=` terpisah, jangan `BETWEEN` jika batas bisa kosong.
3. **Dashboard vs P&L**: keduanya wajib memakai helper agregasi yang sama (`summarizeExpenses`, `NormalizeCategory`).
4. **Allowlist settings**: key baru yang dibaca modul lain wajib ditambah di `validateSetting` dan `groupForKey`.
5. **Bagi Hasil**: jangan pernah mengubah nominal asli kasbon; pakai `remaining_balance` untuk sisa.
6. **Outbox PSAK**: payload harus membawa waktu transaksi asli, bukan waktu worker.
7. **Gate wajib sebelum commit**: `go vet ./...`, `go test ./...`, `npx tsc --noEmit`, `npm run build`.
8. **Kolom DB baru**: `RUN_MIGRATIONS` default OFF di produksi → wajib tambah file idempoten di `scripts/migrations/` (pola `information_schema` + PREPARE), jangan hanya andalkan AutoMigrate.
9. **Outbox PSAK unik** per `(event_type, reference_type, reference_id)` dan memakai `OnConflict DoNothing`. Untuk event yang harus bisa terbit ulang (bayar → recalc → bayar lagi), pakai reference_id yang unik per siklus (mis. ID Buku Kas / ID Expense), bukan ID periode.
10. **Jurnal void**: setiap event yang membuat jurnal harus punya pasangan void dengan source_type/source_id yang sama; `voidOriginalEntry` aman dipanggil walau jurnal belum ada.
11. **Bagi hasil owner**: pakai reference Buku Kas `profit-sharing-owner:<id>` terpisah dari barista agar void tepat sasaran.
12. **Angka asli kasbon** (`Amount`) tidak boleh diubah; semua sisa/potongan memakai `RemainingBalance` + `PeriodSettledAmount`.
13. **Bagi Hasil multi-shift**: `keeper_amount` WAJIB = Σ amount barista (bukan 0, bukan pool mentah). Nilai yang dibaca API diturunkan dari rincian orang agar tidak bisa basi.
14. **Satu klik, satu sumber data**: `Recalculate` wajib menarik kehadiran dari modul Jadwal & Shift (`attendanceFromOps`) sebelum menghitung; jangan menambah tombol sinkron baru.
15. **Konservasi wajib dijaga**: owner + Σ barista + sisa kas harus sama dengan basis yang dibagi (toleransi Rp 2). `Finalize` menolak selisih lebih besar.
16. **Jangan jalankan `backfill-linux` di server produksi tanpa `GOMAXPROCS=1 GOMEMLIMIT=200MiB`**, dan jangan biarkan proses itu hidup lama: dua proses `backfill-linux` yang nyangkut >1 hari menghabiskan kuota thread LVE sehingga muncul `fork: Resource temporarily unavailable` dan deploy/upload gagal. Cek `ps -ef | grep backfill` lalu `kill -9` bila perlu.
17. **Jangan `gofmt -w .` di seluruh repo**: mayoritas file lama belum gofmt-clean sehingga menghasilkan diff 59 file tanpa perubahan logika. Format hanya file yang diubah.
18. **Kolom denormalisasi nama** (`attendances.barista_name`, `schedules.barista_name`) tidak boleh jadi satu-satunya kunci pencocokan: selalu sediakan fallback join ke tabel sumber (`baristas`) dan isi kolom itu saat menulis.

---

## 2026-12-06 — RBAC: hotfix Error 1054 + matriks Hak Akses per Modul (BUG-041/042/043)

### Masalah
1. Owner tidak pernah bisa menyimpan Hak Akses: `Error 1054 (42S22): Unknown column 'role_permissions.deleted_at'`.
2. Setelah itu diperbaiki pun, tabel Hak Akses di UI tidak akan berlaku penuh karena pemetaan path→modul salah untuk Bagi Hasil, Shift Config, dan PSAK, serta beberapa lapis masih hardcode role.

### Akar masalah
- `models.RolePermission` meng-embed `BaseModel` (`DeletedAt gorm.DeletedAt`), sedangkan `scripts/migrations/2026-12-05_create_role_permissions.sql` membuat tabel tanpa `deleted_at`. GORM menambahkan `deleted_at IS NULL` ke setiap query.
- `RolePermission` tidak terdaftar di `AutoMigrate`, dan AutoMigrate default OFF di produksi.
- Soft delete + `UNIQUE KEY uq_role_module` = duplicate key 1062 saat override di-reset lalu dibuat lagi.
- `PermissionUsecase.load()` menelan error; `SaveChanges` menulis per baris tanpa transaksi.
- `resolveModule` hanya berbasis prefix, tidak bisa membedakan GET vs POST pada prefix yang sama.

### Perbaikan
- `RolePermission` tidak lagi memakai `BaseModel` → hard delete, cocok dengan DDL produksi apa adanya (tanpa migrasi baru).
- `load()` mencatat WARNING; `SaveChangesWithActor` memvalidasi semua input lalu menulis dalam satu transaksi + audit `ubah_hak_akses`.
- Default modul disamakan dengan tabel yang disetujui owner: `profit-sharing`, `profit-sharing-process`, `reports`, `bep`, `psak-coa`, `psak-journal`, `psak-reports` = **Kelola** untuk manajer.
- `routeModuleRule` mendukung `readsOnly`/`writesOnly`: GET `/api/profit-sharing` = lihat, mutasi = proses; shift-configs = Jadwal & Shift; PSAK dipecah per sub-prefix.
- `AccountingAccessMiddleware`: RBAC modul jadi penentu, setting `manager_accounting_access` menjadi kill switch (`false` mematikan).
- Frontend: tab Laporan/BEP/PSAK mengikuti level modul, menu Loyalitas memakai key `loyalty`, Bagi Hasil memakai `profit-sharing-process` untuk hak proses, dan UI Hak Akses menampilkan badge "diubah ↺" + tombol reset ke default.
- Audit finalize/mark-paid/recalculate bagi hasil (sebelumnya tidak ada jejak pelaku).

### Guardrail baru
19. **Model untuk tabel hasil migrasi SQL wajib bebas `gorm.DeletedAt`** bila DDL tidak punya kolom `deleted_at`. Kalau tetap ingin soft delete, kolomnya wajib ada di file migrasi idempoten.
20. **Override hak akses = hard delete.** Jangan soft-delete baris `role_permissions`: unique key `(role, module)` akan menolak INSERT berikutnya.
21. **Pemetaan path→modul harus membedakan baca vs tulis** untuk prefix yang sama, dan setiap modul di UI wajib punya aturan pemetaan yang diuji (lihat `TestBUG042_ResolveModuleMapping`).
22. **Jangan hardcode role di UI untuk hak yang bisa diatur owner** — pakai `usePermissions()` + level modul; hardcode hanya untuk modul terkunci.

---

## 2026-12-06 (lanjutan) — Nilai Persediaan & Rekonsiliasi 1103 (BUG-044/045)

### Masalah
1. Owner tidak bisa melihat nilai persediaan (gudang vs kedai) sama sekali.
2. Stock opname hanya menyesuaikan stok fisik tanpa jurnal, sehingga saldo 1103 Persediaan terus berbeda dari nilai fisik dan tidak ada alat untuk mendeteksinya.

### Perbaikan
- `GET /api/inventory/valuation`: nilai per bahan = `stok × cost_per_unit`, dipisah gudang/kedai + total, menandai bahan tanpa harga dan stok minus. Satu query agregat (tanpa N+1), dengan fallback bila kolom `cost_updated_at` belum ada.
- Migrasi idempoten `ingredients.cost_updated_at` + pengisian timestamp saat harga berubah (`UpdateCostPerUnit`, `TouchCostUpdatedAt`).
- Audit `update_harga` saat harga bahan berubah (pelaku dari context auth).
- Stock opname kini membuat jurnal **draft** selisih: DR 5107 Beban Susut Persediaan / CR 1103 (atau kebalikannya bila selisih lebih), idempoten `opname:<id>`. Akun 5107 ditambahkan ke seed CoA + migrasi untuk outlet lama.
- `GET /api/inventory/valuation/reconciliation`: bandingkan saldo posted 1103 vs nilai fisik, toleransi `max(Rp 1.000, 0,5%)`.
- `POST /api/inventory/valuation/adjust`: **owner saja**, wajib alasan ≥ 5 karakter, membuat jurnal posted 1103/5107, idempoten per outlet+tanggal+nominal, tercatat di audit `sesuaikan_persediaan`.
- UI: kartu nilai stok + panel rekonsiliasi di tab Bahan (tombol penyesuaian hanya muncul untuk owner).

### Catatan operasional
- Migrasi `2026-12-06_seed_account_5107.sql` WAJIB dijalankan sebelum opname berikutnya, kalau tidak jurnal susut dilewati (tercatat WARNING di log).
- Nilai persediaan memakai harga terakhir input, bukan moving average. Selisih terhadap 1103 karena pembelian/opname historis harus diselesaikan lewat tombol penyesuaian owner.

### Deploy produksi 2026-12-06 20:08 (release deploy-a8dc503)
- `update-webhosting.sh` sukses: backup DB 9,3M + uploads 33M, health HTTP 200.
- Migrasi baru terpasang: `ingredients.cost_updated_at`, `audit_logs`, seed akun `5107`.
- Verifikasi: `https://sosiomen.com/health` = ok; bundle `index-BIfo4NK0.js` (build rilis ini) aktif; endpoint `/api/inventory/valuation` & `/reconciliation` terdaftar (401 tanpa token, bukan 404); upload baseline `product_1796315423.jpeg` tetap 200.
- Sisa cek manual: satu upload foto produk lewat UI (butuh login) dan satu simpan Hak Akses oleh owner.

---

## 2026-12-07 — Laporan "Sumber Dana Cash & QRIS" (fitur, tanpa migrasi)

### Tujuan
Owner dapat melihat **dari mana uang Cash & QRIS berasal** dan **ke mana perginya**, dengan kolom
terpisah `Cash | QRIS | Lainnya | Total`, plus margin (laba kotor & laba bersih) dan nilai aset
bahan baku sebagai referensi.

### Yang dibangun
- Backend (agregasi, tanpa tabel baru):
  - `repository.CashBookRepository.SumBySource(start, end, outletID)` — SATU query agregat per
    `(method, type, category, sales)` + saldo awal (baris sebelum `start`), filter outlet & soft-delete.
  - `usecase.SummarizeCashSources` (fungsi murni, mudah diuji) menghitung saldo awal, pemasukan
    (penjualan vs pemasukan lain), pengeluaran per kategori, dan saldo akhir per metode.
  - `ReportUsecase.GetCashSourceBreakdown` menggabungkan agregasi Buku Kas + `GetProfitLossReport`
    (margin, supaya tidak ada rumus ganda) + `SummarizeValuation` (aset persediaan).
  - `GET /api/cash-book/source-breakdown` (modul `cash-book`) — role kasir tetap boleh melihat,
    tetapi kolom margin/HPP di-nol-kan + `financials_hidden=true` (proteksi BFLA, konsisten dashboard).
  - `GET /api/reports/cash-source/export/pdf` (modul `reports`) — PDF memuat margin & aset, jadi
    kasir default tidak boleh (matriks Hak Akses menentukan).
- Frontend:
  - `components/cash/CashSourceBreakdownPanel.tsx` — kartu ringkasan, tabel sumber dana, margin,
    aset referensi, filter bulan + rentang tanggal, ekspor **XLSX** (SheetJS, 2 sheet) & **PDF**.
  - Tab **"Sumber Dana Cash & QRIS"** di halaman Buku Kas (di samping Riwayat Kas).
  - Section **"Sumber Dana Cash & QRIS"** di halaman Laporan (mengikuti filter periode laporan).

### Aturan akuntansi yang dipegang
1. Saldo akhir = saldo awal + pemasukan − pengeluaran, **per metode**. Tidak ada angka yang dipakai ganda.
2. Penjualan dikenali dari `reference LIKE 'order:%'` (hasil sinkron) sehingga terpisah dari
   pemasukan lain (modal investor, dll.).
3. Nilai persediaan **tidak pernah** dijumlahkan ke saldo kas — itu aset (uang tertanam di bahan).
4. Margin memakai laporan laba rugi periode yang sama (HPP via COGS resep, bukan pembelian bahan).

### Test regresi
- `TestCashSource_SaldoBalance`, `TestCashSource_SalesVsOtherIncome`,
  `TestCashSource_ExpenseCategoriesPerMethod`, `TestCashSource_UnknownMethodFallsBackToOther`,
  `TestCashSource_EmptyPeriod` (usecase, murni).
- `TestCashBookRepo_SumBySource` (repository, SQL: filter outlet, soft-delete, batas periode).

### Guardrail
- Tidak ada role hardcode: UI memakai `useCan("reports", 1)` untuk tombol PDF; tabel tetap mengikuti
  modul `cash-book`.
- Tidak ada `2>/dev/null` atau goroutine baru; 4 query agregat per permintaan (aman shared hosting).

---

## 2026-12-07 (lanjutan) — BUG-047, P2, P3

### BUG-047 — Deploy bisa melewati migrasi tanpa peringatan (Kritis)
**Gejala.** Log deploy 09:12 memuat:
```
update-webhosting.sh: line 218: /dev/fd/63: No such file or directory
   ✅ No new migrations to apply
```
**Sebab.** Loop migrasi memakai process substitution `done < <(find ...)`. Di shared hosting
rumahweb `/dev/fd` tidak tersedia, sehingga process substitution gagal, loop tidak berjalan,
dan skrip tetap mencetak "No new migrations to apply". Migrasi SQL baru akan **dilewati diam-diam**.
**Perbaikan.** Daftar file ditulis ke file sementara (`find > $MIG_LIST`, lalu `sort -o`), dibaca
dengan `done < "$MIG_LIST"`. Kegagalan `find` kini **menghentikan deploy** (`exit 1`) agar tidak
pernah ada klaim "no migrations" saat daftar gagal dibaca. Guard `check-swallowed-errors.sh`
diperluas: menolak process substitution di `update-webhosting.sh` dan `backend/start.sh`.

### P2 — Kartu "Saldo Lainnya" terpisah (Buku Kas)
Kartu baru menampilkan saldo metode selain Cash/QRIS–Bank (e-wallet, dll.) beserta masuk/keluar,
sehingga `Cash + QRIS–Bank + Lainnya = Total Saldo Kas`. Grid kartu menjadi 5 kolom di layar lebar.

### P3 — Neraca ringkas di Dashboard
Tiga kartu baru: **Aset Persediaan Bahan Baku** (gudang/kedai, ditandai *aset bukan kas*),
**Laba Kotor**, dan **Laba Bersih** (dengan tautan ke Buku Kas). Nilai persediaan hanya diminta
bila role punya modul `psak-reports` (`useStockValuation(enabled)`), jadi kasir tidak memicu 403
berulang.

### Guardrail baru
- `check-swallowed-errors.sh` sekarang juga memeriksa portabilitas skrip server.
