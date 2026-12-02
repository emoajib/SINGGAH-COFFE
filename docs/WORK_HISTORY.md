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
| 2 | Integritas Bagi Hasil & Kasbon (partial settlement, filter beban, PSAK cashbon/mark-paid) | Planned | — | — |
| 3 | Keselarasan Operasional (public menu, tax/service PSAK, shift close, loyalty, stock opname) | Planned | — | — |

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
| 2.1 | Partial settlement kasbon saat Finalize (cap 50%): `RemainingBalance`, status `partial`, pulih saat Recalculate/Delete | BUG-011 | `usecase/profit_sharing_usecase.go`, `repository/postgres/cashbon_repo.go` | test finalize cap + recalc restore | Jangan ubah `Amount` asli (harus cocok dengan CashBook `cashbon:{id}`) |
| 2.2 | Samakan filter `ExpensesBreakdown` Finalize/GetAll dengan `uc.sharingExcluded()`; hapus Expense `profit_sharing_period_%` saat Recalculate/Delete | BUG-012 | `usecase/profit_sharing_usecase.go`, `repository/postgres/expense_repo.go` | test no double-cut lintas periode | Kecualikan hanya baris bertanda `profit_sharing_period_%`, bukan seluruh "Gaji & Upah" |
| 2.3 | Integrasi PSAK outbox untuk Cashbon & MarkAsPaid + fallback akun | BUG-013 | `usecase/profit_sharing_usecase.go`, `usecase/cashbon_usecase.go`, `psak/journal_handler.go` | test event terkirim + idempotent | Fallback akun seperti pola 3103→3101 |

---

## Batch 3 — Keselarasan Operasional (rencana)

| # | Item | Bug ID | Rencana file | Rencana test | Guardrail |
|---|---|---|---|---|---|
| 3.1 | Ketersediaan menu publik mengikuti `kedai_stock` (bukan gudang) | BUG-014 | `usecase/product_usecase.go` | test menu stok gudang saja = habis | Satu fungsi ketersediaan dipakai menu & checkout |
| 3.2 | Kirim `taxAmount`/`serviceAmount` pada `CompletePaymentWithMethod`, `UpdatePaymentMethod`, `WebhookUsecase` | BUG-015 | `usecase/order_usecase.go`, `usecase/webhook_usecase.go` | test jurnal 2102/4102 | Payload order selalu lewat `orderEventPayload` |
| 3.3 | Selaraskan `ShiftInstance.Close()` dengan `ProfitSharingUsecase` (biaya bersama `is_shared`) | BUG-016 | `usecase/shift_close.go`, `usecase/profit_sharing_usecase.go` | test angka owner/pool sama | Gunakan satu fungsi alokasi biaya |
| 3.4 | Relasi barista berbasis nama → `barista_id` (data baru) | BUG-017 | model + repo + usecase | test rename tidak memutus kasbon | Migrasi bertahap, fallback nama untuk data lama |
| 3.5 | Loyalty redeem masuk CashBook/PSAK & potong stok; Stock Opname buat mutasi ADJ | BUG-018/019 | `usecase/loyalty_usecase.go`, `usecase/stock_opname_usecase.go` | test cashbook + stok | Idempotency key per redeem/opname |

---

## Pelajaran / Guardrail Umum (jangan diulang)

1. **JOIN + ORDER BY**: selalu kualifikasi kolom (`table.column`) saat query JOIN; `id` sering ambigu.
2. **Filter tanggal**: gunakan `DATE(col) >= DATE(?)` / `<=` terpisah, jangan `BETWEEN` jika batas bisa kosong.
3. **Dashboard vs P&L**: keduanya wajib memakai helper agregasi yang sama (`summarizeExpenses`, `NormalizeCategory`).
4. **Allowlist settings**: key baru yang dibaca modul lain wajib ditambah di `validateSetting` dan `groupForKey`.
5. **Bagi Hasil**: jangan pernah mengubah nominal asli kasbon; pakai `remaining_balance` untuk sisa.
6. **Outbox PSAK**: payload harus membawa waktu transaksi asli, bukan waktu worker.
7. **Gate wajib sebelum commit**: `go vet ./...`, `go test ./...`, `npx tsc --noEmit`, `npm run build`.
