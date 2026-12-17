package compressor

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"math/rand"
	"os"
	"path/filepath"
	"testing"
)

func buildFakeExifAPP1() []byte {
	// Minimal TIFF header (Little Endian) with IFD0 containing Make (0x010F) and GPSInfoIFDPointer (0x8825)
	var tiff bytes.Buffer
	tiff.WriteString("II")
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(42))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(8))

	// IFD0: 2 entries
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(2))
	// Entry 1: Orientation (0x0112) = 1
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x0112))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(3))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(1))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(1))
	// Entry 2: GPSInfoIFDPointer (0x8825)
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(0x8825))
	_ = binary.Write(&tiff, binary.LittleEndian, uint16(4))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(1))
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(38))
	// Next IFD offset = 0
	_ = binary.Write(&tiff, binary.LittleEndian, uint32(0))

	payload := append([]byte("Exif\x00\x00"), tiff.Bytes()...)
	return payload
}

func TestCompressPreservesExifAndGPS(t *testing.T) {
	tmp := t.TempDir()
	src := filepath.Join(tmp, "big.jpg")
	dst := filepath.Join(tmp, "out.jpg")

	w, h := 2200, 1600
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	rng := rand.New(rand.NewSource(42))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.SetRGBA(x, y, color.RGBA{
				R: uint8(rng.Intn(256)),
				G: uint8(rng.Intn(256)),
				B: uint8(rng.Intn(256)),
				A: 255,
			})
		}
	}

	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 96}); err != nil {
		t.Fatalf("encode failed: %v", err)
	}
	withExif := injectMetadataSegments(buf.Bytes(), []jpegSegment{
		{marker: 0xE1, payload: buildFakeExifAPP1()},
	})
	if len(withExif) <= 2*1024*1024 {
		t.Fatalf("expected test image > 2MB, got %d bytes", len(withExif))
	}

	if err := os.WriteFile(src, withExif, 0o644); err != nil {
		t.Fatalf("write failed: %v", err)
	}

	res := CompressFile(src, dst, Options{
		MaxBytes:   2 * 1024 * 1024,
		MinQuality: 60,
		MaxQuality: 92,
	})
	if res.Status != StatusCompressed {
		t.Fatalf("expected compressed, got %s (%s)", res.Status, res.Message)
	}
	if res.CompressedBytes > 2*1024*1024 {
		t.Fatalf("expected <= 2MB, got %d", res.CompressedBytes)
	}
	if !res.HasExif || !res.HasGPS {
		t.Fatalf("expected HasExif=true and HasGPS=true, got exif=%v gps=%v", res.HasExif, res.HasGPS)
	}

	outBytes, err := os.ReadFile(dst)
	if err != nil {
		t.Fatalf("read output failed: %v", err)
	}
	outSegs := extractMetadataSegments(outBytes)
	hasExif, hasGPS, _ := inspectAndNormalizeExif(outSegs, false)
	if !hasExif || !hasGPS {
		t.Fatalf("output missing EXIF/GPS after compression: exif=%v gps=%v", hasExif, hasGPS)
	}
}
