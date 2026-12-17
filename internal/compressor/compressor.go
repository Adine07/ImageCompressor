package compressor

import (
	"bytes"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type Status string

const (
	StatusCompressed Status = "compressed"
	StatusSkipped    Status = "skipped_under_limit"
	StatusError      Status = "error"
)

type Options struct {
	MaxBytes   int64
	MinQuality int
	MaxQuality int
}

type Result struct {
	Source          string
	Destination     string
	OriginalBytes   int64
	CompressedBytes int64
	Status          Status
	QualityUsed     int
	ScaleUsed       float64
	HasExif         bool
	HasGPS          bool
	Message         string
}

var supportedExts = map[string]bool{
	".jpg":  true,
	".jpeg": true,
	".png":  true,
	".webp": true,
}

func IsSupportedImage(path string) bool {
	return supportedExts[strings.ToLower(filepath.Ext(path))]
}

func CollectImages(inputs []string, recursive bool) ([]string, error) {
	seen := make(map[string]bool)
	var files []string

	addIfValid := func(p string) {
		if !IsSupportedImage(p) {
			return
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		if !seen[abs] {
			seen[abs] = true
			files = append(files, p)
		}
	}

	for _, in := range inputs {
		info, err := os.Stat(in)
		if err != nil {
			continue
		}
		if !info.IsDir() {
			addIfValid(in)
			continue
		}
		if recursive {
			_ = filepath.WalkDir(in, func(path string, d fs.DirEntry, err error) error {
				if err == nil && !d.IsDir() {
					addIfValid(path)
				}
				return nil
			})
		} else {
			entries, err := os.ReadDir(in)
			if err == nil {
				for _, e := range entries {
					if !e.IsDir() {
						addIfValid(filepath.Join(in, e.Name()))
					}
				}
			}
		}
	}
	return files, nil
}

func CompressFile(src, dst string, opts Options) Result {
	if opts.MaxBytes <= 0 {
		opts.MaxBytes = 2 * 1024 * 1024
	}
	if opts.MinQuality <= 0 {
		opts.MinQuality = 60
	}
	if opts.MaxQuality <= 0 {
		opts.MaxQuality = 92
	}

	rawBytes, err := os.ReadFile(src)
	if err != nil {
		return Result{Source: src, Destination: dst, Status: StatusError, Message: err.Error()}
	}
	origSize := int64(len(rawBytes))

	ext := strings.ToLower(filepath.Ext(src))
	var segments []jpegSegment
	var hasExif, hasGPS bool
	var orientation int = 1
	if ext == ".jpg" || ext == ".jpeg" {
		segments = extractMetadataSegments(rawBytes)
		hasExif, hasGPS, orientation = inspectAndNormalizeExif(segments, false)
	}

	if origSize <= opts.MaxBytes {
		if err := copyIfDifferent(src, dst, rawBytes); err != nil {
			return Result{Source: src, Destination: dst, OriginalBytes: origSize, Status: StatusError, Message: err.Error()}
		}
		return Result{
			Source:          src,
			Destination:     dst,
			OriginalBytes:   origSize,
			CompressedBytes: origSize,
			Status:          StatusSkipped,
			ScaleUsed:       1.0,
			HasExif:         hasExif,
			HasGPS:          hasGPS,
			Message:         "Sudah di bawah batas",
		}
	}

	img, _, err := image.Decode(bytes.NewReader(rawBytes))
	if err != nil {
		return Result{Source: src, Destination: dst, OriginalBytes: origSize, Status: StatusError, Message: err.Error()}
	}

	if ext == ".jpg" || ext == ".jpeg" {
		if orientation > 1 {
			img = applyOrientation(img, orientation)
			inspectAndNormalizeExif(segments, true)
		}
	}

	scale := 1.0
	working := img
	var bestData []byte
	bestQuality := 0

	for step := 0; step < 10; step++ {
		if ext == ".png" {
			data, encErr := encodePNG(working)
			if encErr == nil && int64(len(data)) <= opts.MaxBytes {
				bestData = data
				break
			}
		} else {
			// JPEG & WebP sources are encoded to JPEG to guarantee EXIF/GPS preservation
			data, q, ok := binarySearchJPEG(working, segments, opts.MaxBytes, opts.MinQuality, opts.MaxQuality)
			if ok {
				bestData = data
				bestQuality = q
				break
			}
		}

		scale *= 0.85
		newW := max(320, int(float64(img.Bounds().Dx())*scale))
		newH := max(320, int(float64(img.Bounds().Dy())*scale))
		if newW == working.Bounds().Dx() && newH == working.Bounds().Dy() {
			break
		}
		working = resizeImage(img, newW, newH)
	}

	if bestData == nil {
		if ext == ".png" {
			data, encErr := encodePNG(working)
			if encErr != nil {
				return Result{Source: src, Destination: dst, OriginalBytes: origSize, Status: StatusError, Message: encErr.Error()}
			}
			bestData = data
		} else {
			data, encErr := encodeJPEGWithMeta(working, opts.MinQuality, segments)
			if encErr != nil {
				return Result{Source: src, Destination: dst, OriginalBytes: origSize, Status: StatusError, Message: encErr.Error()}
			}
			bestData = data
			bestQuality = opts.MinQuality
		}
	}

	finalDst := dst
	if ext == ".webp" {
		finalDst = strings.TrimSuffix(dst, filepath.Ext(dst)) + ".jpg"
	}

	if err := os.MkdirAll(filepath.Dir(finalDst), 0o755); err != nil {
		return Result{Source: src, Destination: finalDst, OriginalBytes: origSize, Status: StatusError, Message: err.Error()}
	}
	if err := os.WriteFile(finalDst, bestData, 0o644); err != nil {
		return Result{Source: src, Destination: finalDst, OriginalBytes: origSize, Status: StatusError, Message: err.Error()}
	}

	return Result{
		Source:          src,
		Destination:     finalDst,
		OriginalBytes:   origSize,
		CompressedBytes: int64(len(bestData)),
		Status:          StatusCompressed,
		QualityUsed:     bestQuality,
		ScaleUsed:       scale,
		HasExif:         hasExif,
		HasGPS:          hasGPS,
		Message:         "Berhasil dikompres",
	}
}

func binarySearchJPEG(img image.Image, segments []jpegSegment, maxBytes int64, minQ, maxQ int) ([]byte, int, bool) {
	low, high := minQ, maxQ
	var bestData []byte
	bestQ := 0

	for low <= high {
		mid := (low + high) / 2
		data, err := encodeJPEGWithMeta(img, mid, segments)
		if err != nil {
			return nil, 0, false
		}
		if int64(len(data)) <= maxBytes {
			bestData = data
			bestQ = mid
			low = mid + 1
		} else {
			high = mid - 1
		}
	}
	return bestData, bestQ, bestData != nil
}

func encodeJPEGWithMeta(img image.Image, quality int, segments []jpegSegment) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: quality}); err != nil {
		return nil, err
	}
	return injectMetadataSegments(buf.Bytes(), segments), nil
}

func encodePNG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	enc := png.Encoder{CompressionLevel: png.BestCompression}
	if err := enc.Encode(&buf, img); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func resizeImage(src image.Image, width, height int) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	return dst
}

func copyIfDifferent(src, dst string, data []byte) error {
	absSrc, err1 := filepath.Abs(src)
	absDst, err2 := filepath.Abs(dst)
	if err1 == nil && err2 == nil && absSrc == absDst {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = io.Copy(f, bytes.NewReader(data))
	return err
}

func FormatSize(numBytes int64) string {
	const (
		kb = 1024
		mb = 1024 * 1024
	)
	if numBytes >= mb {
		return fmt.Sprintf("%.2f MB", float64(numBytes)/float64(mb))
	}
	if numBytes >= kb {
		return fmt.Sprintf("%.1f KB", float64(numBytes)/float64(kb))
	}
	return fmt.Sprintf("%d B", numBytes)
}
