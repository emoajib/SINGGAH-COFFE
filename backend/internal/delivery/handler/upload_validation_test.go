package handler

import (
	"strings"
	"testing"
)

// Magic bytes minimal untuk tiap format gambar yang diizinkan.
var (
	jpegHeader = []byte{0xFF, 0xD8, 0xFF, 0xE0, 0x00, 0x10, 'J', 'F', 'I', 'F', 0x00, 0x01}
	pngHeader  = []byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A, 0x00, 0x00, 0x00, 0x0D}
	webpHeader = []byte("RIFF\x24\x00\x00\x00WEBPVP8 ")
)

// TestValidateImageUpload_RejectsNonImage melindungi F-03: berkas skrip/HTML
// yang dikirim dengan Content-Type image/* tetap harus ditolak karena tipe
// ditentukan dari isi berkas.
func TestValidateImageUpload_RejectsNonImage(t *testing.T) {
	payloads := map[string][]byte{
		"php shell":                      []byte("<?php system($_GET['c']); ?>"),
		"html":                           []byte("<html><script>alert(1)</script></html>"),
		"php polyglot dengan header gif": append([]byte("GIF89a<?php system($_GET[0]); ?>"), make([]byte, 100)...),
	}
	for name, payload := range payloads {
		err := validateImageUpload(int64(len(payload)), maxProductImageBytes, payload)
		if name == "php polyglot dengan header gif" {
			// GIF valid menurut DetectContentType, jadi harus ditolak lewat
			// allowlist MIME (image/gif tidak diizinkan).
			if err == nil {
				t.Errorf("%s: seharusnya ditolak karena GIF tidak ada di allowlist", name)
			}
			continue
		}
		if err == nil {
			t.Errorf("%s: seharusnya ditolak", name)
		}
	}
}

// TestValidateImageUpload_AcceptsAllowedImages memastikan JPEG/PNG/WebP asli lolos.
func TestValidateImageUpload_AcceptsAllowedImages(t *testing.T) {
	cases := map[string][]byte{
		"jpeg": jpegHeader,
		"png":  pngHeader,
		"webp": webpHeader,
	}
	for name, header := range cases {
		if err := validateImageUpload(int64(len(header)), maxProductImageBytes, header); err != nil {
			t.Errorf("%s: seharusnya diterima, dapat error: %v", name, err)
		}
	}
}

// TestValidateImageUpload_SizeLimits memastikan batas ukuran produk 5MB dan
// logo 2MB ditegakkan sebelum berkas disimpan.
func TestValidateImageUpload_SizeLimits(t *testing.T) {
	if maxProductImageBytes != 5<<20 {
		t.Fatalf("batas foto produk harus 5MB, dapat %d", maxProductImageBytes)
	}
	if maxLogoImageBytes != 2<<20 {
		t.Fatalf("batas logo harus 2MB, dapat %d", maxLogoImageBytes)
	}
	if err := validateImageUpload(maxProductImageBytes+1, maxProductImageBytes, jpegHeader); err == nil {
		t.Error("berkas melebihi 5MB seharusnya ditolak")
	}
	if err := validateImageUpload(0, maxProductImageBytes, jpegHeader); err == nil {
		t.Error("berkas kosong seharusnya ditolak")
	}
}

// TestSafeImageExtension menolak ekstensi berbahaya dan memakai fallback aman.
func TestSafeImageExtension(t *testing.T) {
	cases := []struct {
		filename string
		fallback string
		want     string
	}{
		{"foto.JPG", ".jpg", ".jpg"},
		{"foto.png", ".jpg", ".png"},
		{"shell.php", ".jpg", ".jpg"},
		{"shell.phtml", ".png", ".png"},
		{"tanpa-ekstensi", ".jpg", ".jpg"},
	}
	for _, tc := range cases {
		if got := safeImageExtension(tc.filename, tc.fallback); got != tc.want {
			t.Errorf("safeImageExtension(%q) = %q, want %q", tc.filename, got, tc.want)
		}
	}
}

// TestUploadValidation_RejectsScriptExtension memastikan ekstensi skrip tidak
// pernah dipertahankan saat menyimpan berkas.
func TestUploadValidation_RejectsScriptExtension(t *testing.T) {
	for _, name := range []string{"a.php", "a.php5", "a.phtml", "a.cgi", "a.sh", "a.asp"} {
		ext := safeImageExtension(name, ".jpg")
		if strings.Contains(ext, "php") || ext == ".cgi" || ext == ".sh" || ext == ".asp" {
			t.Errorf("%s: ekstensi berbahaya tidak boleh dipakai (dapat %q)", name, ext)
		}
	}
}
