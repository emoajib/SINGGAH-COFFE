package handler

import (
	"errors"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

// Batas ukuran upload berkas gambar (F-03). Nilai ini juga menjadi acuan
// pesan error yang ditampilkan ke pengguna.
const (
	maxProductImageBytes = 5 << 20 // 5 MB — foto produk
	maxLogoImageBytes    = 2 << 20 // 2 MB — logo outlet
)

// allowedImageMimeTypes adalah allowlist tipe konten yang dideteksi dari isi
// berkas (bukan dari header Content-Type kiriman klien).
var allowedImageMimeTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/webp": true,
}

// allowedImageExtensions adalah allowlist ekstensi; ekstensi di luar daftar
// akan diganti ke ekstensi aman oleh pemanggil.
var allowedImageExtensions = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".webp": true,
}

// validateImageUpload memvalidasi ukuran dan tipe konten sebuah gambar.
// Tipe ditentukan dari 512 byte pertama (http.DetectContentType), sehingga
// berkas skrip yang menyamar dengan header Content-Type image/* tetap ditolak.
func validateImageUpload(size, maxBytes int64, header []byte) error {
	if size <= 0 {
		return errors.New("Berkas kosong")
	}
	if size > maxBytes {
		return fmt.Errorf("File too large (max %dMB)", maxBytes>>20)
	}
	if len(header) == 0 {
		return errors.New("Gagal membaca berkas")
	}
	mimeType := http.DetectContentType(header)
	if !allowedImageMimeTypes[mimeType] {
		return errors.New("Invalid file type. Only JPEG, PNG, WebP allowed")
	}
	return nil
}

// safeImageExtension mengembalikan ekstensi berkas bila diizinkan, atau
// fallback yang aman bila tidak (mencegah nama berkas berbahaya seperti .php).
func safeImageExtension(filename, fallback string) string {
	ext := strings.ToLower(filepath.Ext(filename))
	if allowedImageExtensions[ext] {
		return ext
	}
	return fallback
}
