package handler

import (
	"fmt"
	"net/http"
	"time"

	"singgah-pos-backend/internal/domain/entity"
	"singgah-pos-backend/internal/usecase"

	"github.com/gin-gonic/gin"
	"github.com/jung-kurt/gofpdf"
)

// CashSourceHandler melayani laporan "Sumber Dana Cash & QRIS": dari mana uang
// tunai/QRIS berasal, ke mana perginya, plus margin & nilai aset persediaan.
//
// Tidak ada tabel/tabel baru — semua diagregasi dari Buku Kas, laporan laba
// rugi, dan valuasi persediaan yang sudah ada (aman untuk shared hosting).
type CashSourceHandler struct {
	reportUsecase *usecase.ReportUsecase
}

func NewCashSourceHandler(reportUsecase *usecase.ReportUsecase) *CashSourceHandler {
	return &CashSourceHandler{reportUsecase: reportUsecase}
}

const cashSourceMaxDays = 366

var wibZone = time.FixedZone("WIB", 7*60*60)

// resolveCashSourcePeriod memvalidasi parameter start/end (YYYY-MM-DD).
// Default: awal bulan berjalan s/d hari ini (WIB). Rentang dibatasi 366 hari
// agar satu request tidak memicu pemindaian tabel besar di shared hosting.
func resolveCashSourcePeriod(c *gin.Context) (string, string, error) {
	start := c.Query("start")
	end := c.Query("end")
	now := time.Now().In(wibZone)
	if start == "" {
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, wibZone).Format("2006-01-02")
	}
	if end == "" {
		end = now.Format("2006-01-02")
	}
	startT, errStart := time.ParseInLocation("2006-01-02", start, wibZone)
	endT, errEnd := time.ParseInLocation("2006-01-02", end, wibZone)
	if errStart != nil || errEnd != nil {
		return "", "", fmt.Errorf("format tanggal harus YYYY-MM-DD")
	}
	if endT.Before(startT) {
		return "", "", fmt.Errorf("tanggal akhir tidak boleh sebelum tanggal mulai")
	}
	if endT.Sub(startT) > cashSourceMaxDays*24*time.Hour {
		return "", "", fmt.Errorf("rentang maksimal %d hari", cashSourceMaxDays)
	}
	return start, end, nil
}

// hideFinancialsForCashier mencegah kasir melihat margin/HPP lewat endpoint
// ini (konsisten dengan proteksi BFLA pada ringkasan dashboard).
func hideFinancialsForCashier(c *gin.Context, out *entity.CashSourceBreakdown) {
	if getUserRole(c) != "cashier" {
		return
	}
	out.Revenue = 0
	out.Cogs = 0
	out.GrossProfit = 0
	out.TotalExpenses = 0
	out.NetProfit = 0
	out.FinancialsHidden = true
}

func (h *CashSourceHandler) GetCashSourceBreakdown(c *gin.Context) {
	start, end, err := resolveCashSourcePeriod(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	out, err := h.reportUsecase.GetCashSourceBreakdown(start, end, getOutletID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menyusun laporan sumber dana"})
		return
	}
	hideFinancialsForCashier(c, out)
	c.JSON(http.StatusOK, out)
}

// ExportCashSourcePDF mencetak laporan sumber dana Cash & QRIS ke PDF.
// Hanya owner/manager (route sudah dibatasi) karena memuat margin & aset.
func (h *CashSourceHandler) ExportCashSourcePDF(c *gin.Context) {
	start, end, err := resolveCashSourcePeriod(c)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	out, err := h.reportUsecase.GetCashSourceBreakdown(start, end, getOutletID(c))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal menyusun laporan sumber dana"})
		return
	}

	pdf := gofpdf.New("P", "mm", "A4", "")
	pdf.SetMargins(15, 15, 15)
	pdf.AddPage()

	pdf.SetFont("Helvetica", "B", 16)
	pdf.SetTextColor(50, 30, 20)
	pdf.CellFormat(0, 7, "SINGGAH COFFEE", "", 1, "C", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(110, 110, 110)
	pdf.CellFormat(0, 4, "Sistem Manajemen Kasir & Akuntansi Terintegrasi", "", 1, "C", false, 0, "")
	pdf.SetDrawColor(50, 30, 20)
	pdf.SetLineWidth(0.6)
	pdf.Line(15, pdf.GetY()+1, 195, pdf.GetY()+1)
	pdf.Ln(6)

	pdf.SetFont("Helvetica", "B", 12)
	pdf.SetTextColor(30, 41, 59)
	pdf.CellFormat(0, 6, "LAPORAN SUMBER DANA CASH & QRIS", "", 1, "C", false, 0, "")
	pdf.SetFont("Helvetica", "", 8)
	pdf.SetTextColor(90, 90, 90)
	pdf.CellFormat(0, 4, fmt.Sprintf("Periode %s s/d %s  •  Dicetak %s",
		start, end, time.Now().In(wibZone).Format("02 Jan 2006 15:04 WIB")), "", 1, "C", false, 0, "")
	pdf.Ln(3)

	// Header tabel: Keterangan | Cash | QRIS | Lainnya | Total
	colW := []float64{70, 28, 28, 26, 28}
	header := []string{"Keterangan", "Cash", "QRIS", "Lainnya", "Total"}
	pdf.SetFillColor(240, 236, 230)
	pdf.SetTextColor(30, 41, 59)
	pdf.SetFont("Helvetica", "B", 8)
	for i, hcell := range header {
		pdf.CellFormat(colW[i], 6, hcell, "1", 0, "C", true, 0, "")
	}
	pdf.Ln(-1)

	drawRow := func(label string, cash, qris, other float64, bold bool, fill bool) {
		style := ""
		if bold {
			style = "B"
		}
		pdf.SetFont("Helvetica", style, 8)
		if fill {
			pdf.SetFillColor(250, 248, 244)
		}
		total := cash + qris + other
		align := "R"
		pdf.CellFormat(colW[0], 5.5, label, "1", 0, "L", fill, 0, "")
		for i, v := range []float64{cash, qris, other, total} {
			pdf.CellFormat(colW[i+1], 5.5, formatRupiah(v), "1", 0, align, fill, 0, "")
		}
		pdf.Ln(-1)
	}

	drawSection := func(title string) {
		pdf.SetFont("Helvetica", "B", 8)
		pdf.SetTextColor(139, 69, 19)
		pdf.CellFormat(0, 5.5, title, "", 1, "L", false, 0, "")
		pdf.SetTextColor(30, 41, 59)
	}

	drawSection("SALDO AWAL")
	drawRow("Saldo awal periode", out.OpeningCash, out.OpeningQRIS, out.OpeningOther, false, false)

	drawSection("PEMASUKAN")
	drawRow("Penjualan", out.SalesCash, out.SalesQRIS, out.SalesOther, false, false)
	drawRow("Pemasukan lain", out.OtherIncomeCash, out.OtherIncomeQRIS, out.OtherIncomeOther, false, false)
	drawRow("Total pemasukan", out.IncomeCash, out.IncomeQRIS, out.IncomeOther, true, true)

	drawSection("PENGELUARAN PER KATEGORI")
	for _, cat := range out.ExpenseCategories {
		drawRow(cat.Category, cat.Cash, cat.QRIS, cat.Other, false, false)
	}
	if len(out.ExpenseCategories) == 0 {
		drawRow("(tidak ada pengeluaran)", 0, 0, 0, false, false)
	}
	drawRow("Total pengeluaran", out.ExpenseCash, out.ExpenseQRIS, out.ExpenseOther, true, true)

	drawSection("SALDO AKHIR")
	drawRow("Saldo akhir periode", out.ClosingCash, out.ClosingQRIS, out.ClosingOther, true, true)

	pdf.Ln(3)
	drawSection("RINGKASAN MARGIN (LAPORAN LABA RUGI)")
	drawValueRow := func(label string, val float64, bold bool) {
		style := ""
		if bold {
			style = "B"
		}
		pdf.SetFont("Helvetica", style, 8)
		pdf.CellFormat(124, 5.5, label, "1", 0, "L", false, 0, "")
		pdf.CellFormat(56, 5.5, formatRupiah(val), "1", 0, "R", false, 0, "")
		pdf.Ln(-1)
	}
	drawValueRow("Penjualan (omzet)", out.Revenue, false)
	drawValueRow("HPP (COGS)", out.Cogs, false)
	drawValueRow("Laba Kotor", out.GrossProfit, true)
	drawValueRow("Total Beban Operasional", out.TotalExpenses, false)
	drawValueRow("Laba Bersih", out.NetProfit, true)

	pdf.Ln(3)
	drawSection("REFERENSI ASET (BUKAN KAS)")
	drawValueRow("Nilai persediaan gudang", out.InventoryWarehouse, false)
	drawValueRow("Nilai persediaan kedai", out.InventoryKedai, false)
	drawValueRow("Total nilai persediaan", out.InventoryTotal, true)
	pdf.SetFont("Helvetica", "I", 7)
	pdf.SetTextColor(110, 110, 110)
	pdf.MultiCell(0, 4, "Catatan: nilai persediaan adalah aset (uang tertanam di bahan baku) dan TIDAK dijumlahkan ke saldo kas.", "", "L", false)

	pdf.Ln(4)
	pdf.SetFont("Helvetica", "", 7)
	pdf.SetTextColor(130, 130, 130)
	pdf.MultiCell(0, 3.6, "Dokumen dihasilkan otomatis oleh Singgah POS. Sumber: Buku Kas, Laporan Laba Rugi, dan valuasi persediaan (harga terakhir input).", "", "L", false)

	c.Header("Content-Type", "application/pdf")
	c.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="Sumber_Dana_Cash_QRIS_%s_sd_%s.pdf"`, start, end))
	if err := pdf.Output(c.Writer); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Gagal membuat PDF"})
		return
	}
}

// formatRupiah memformat angka tanpa desimal dengan pemisah ribuan titik.
func formatRupiah(v float64) string {
	neg := v < 0
	if neg {
		v = -v
	}
	whole := int64(v + 0.5)
	s := fmt.Sprintf("%d", whole)
	out := make([]byte, 0, len(s)+len(s)/3)
	for i, ch := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, '.')
		}
		out = append(out, byte(ch))
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}
