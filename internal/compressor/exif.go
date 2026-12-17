package compressor

import (
	"bytes"
	"encoding/binary"
	"image"
)

// jpegSegment holds a raw JPEG marker and its payload (excluding the 2-byte length prefix).
type jpegSegment struct {
	marker  byte
	payload []byte
}

// extractMetadataSegments extracts APP1 (EXIF/XMP), APP2 (ICC), APP13 (IPTC), and COM segments from JPEG bytes.
func extractMetadataSegments(jpegData []byte) []jpegSegment {
	if len(jpegData) < 4 || jpegData[0] != 0xFF || jpegData[1] != 0xD8 {
		return nil
	}

	var segments []jpegSegment
	pos := 2
	for pos+4 <= len(jpegData) {
		if jpegData[pos] != 0xFF {
			break
		}
		// Skip fill bytes 0xFF
		for pos < len(jpegData) && jpegData[pos] == 0xFF {
			pos++
		}
		if pos >= len(jpegData) {
			break
		}
		marker := jpegData[pos]
		pos++

		// SOS (0xDA) or EOI (0xD9): image scan data starts, stop reading metadata headers
		if marker == 0xDA || marker == 0xD9 {
			break
		}
		// Standalone markers without length
		if marker == 0x00 || (marker >= 0xD0 && marker <= 0xD7) {
			continue
		}
		if pos+2 > len(jpegData) {
			break
		}
		segLen := int(binary.BigEndian.Uint16(jpegData[pos : pos+2]))
		if segLen < 2 || pos+segLen > len(jpegData) {
			break
		}
		payload := make([]byte, segLen-2)
		copy(payload, jpegData[pos+2:pos+segLen])
		pos += segLen

		// Preserve APP1 (EXIF/XMP), APP2 (ICC), APP13 (IPTC), COM (comments)
		if marker == 0xE1 || marker == 0xE2 || marker == 0xED || marker == 0xFE {
			segments = append(segments, jpegSegment{marker: marker, payload: payload})
		}
	}
	return segments
}

// injectMetadataSegments inserts saved metadata segments right after the JPEG SOI (0xFF 0xD8) marker.
func injectMetadataSegments(encodedJPEG []byte, segments []jpegSegment) []byte {
	if len(segments) == 0 || len(encodedJPEG) < 2 || encodedJPEG[0] != 0xFF || encodedJPEG[1] != 0xD8 {
		return encodedJPEG
	}

	var out bytes.Buffer
	out.Grow(len(encodedJPEG) + 4096)
	out.Write(encodedJPEG[:2]) // SOI

	for _, seg := range segments {
		if len(seg.payload)+2 > 65535 {
			continue
		}
		out.WriteByte(0xFF)
		out.WriteByte(seg.marker)
		var lenBuf [2]byte
		binary.BigEndian.PutUint16(lenBuf[:], uint16(len(seg.payload)+2))
		out.Write(lenBuf[:])
		out.Write(seg.payload)
	}

	out.Write(encodedJPEG[2:])
	return out.Bytes()
}

// inspectAndNormalizeExif checks whether segments contain EXIF/GPS tags, reads orientation,
// and optionally resets the EXIF Orientation tag to 1 when resetOrientation is true.
func inspectAndNormalizeExif(segments []jpegSegment, resetOrientation bool) (hasExif bool, hasGPS bool, orientation int) {
	orientation = 1
	for i := range segments {
		seg := &segments[i]
		if seg.marker != 0xE1 || len(seg.payload) < 14 {
			continue
		}
		if !bytes.HasPrefix(seg.payload, []byte("Exif\x00\x00")) {
			continue
		}
		hasExif = true
		tiff := seg.payload[6:]
		var order binary.ByteOrder
		switch {
		case bytes.HasPrefix(tiff, []byte("II\x2A\x00")):
			order = binary.LittleEndian
		case bytes.HasPrefix(tiff, []byte("MM\x00\x2A")):
			order = binary.BigEndian
		default:
			continue
		}

		if len(tiff) < 8 {
			continue
		}
		ifd0Offset := int(order.Uint32(tiff[4:8]))
		if ifd0Offset < 8 || ifd0Offset+2 > len(tiff) {
			continue
		}
		numEntries := int(order.Uint16(tiff[ifd0Offset : ifd0Offset+2]))
		for e := 0; e < numEntries; e++ {
			entryPos := ifd0Offset + 2 + e*12
			if entryPos+12 > len(tiff) {
				break
			}
			tag := order.Uint16(tiff[entryPos : entryPos+2])
			if tag == 0x8825 { // GPSInfoIFDPointer
				hasGPS = true
			}
			if tag == 0x0112 { // Orientation
				valType := order.Uint16(tiff[entryPos+2 : entryPos+4])
				count := order.Uint32(tiff[entryPos+4 : entryPos+8])
				if valType == 3 && count == 1 {
					orientation = int(order.Uint16(tiff[entryPos+8 : entryPos+10]))
					if resetOrientation {
						order.PutUint16(tiff[entryPos+8:entryPos+10], 1)
					}
				}
			}
		}
	}
	return hasExif, hasGPS, orientation
}

// applyOrientation transforms an image according to its EXIF orientation tag (1..8).
func applyOrientation(img image.Image, orientation int) image.Image {
	if orientation <= 1 || orientation > 8 {
		return img
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()

	switch orientation {
	case 2: // Flip horizontal
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(w-1-x, y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 3: // Rotate 180
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(w-1-x, h-1-y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 4: // Flip vertical
		dst := image.NewRGBA(image.Rect(0, 0, w, h))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(x, h-1-y, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 5: // Transpose
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(y, x, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 6: // Rotate 90 CW
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(h-1-y, x, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 7: // Transverse
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(h-1-y, w-1-x, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	case 8: // Rotate 270 CW (90 CCW)
		dst := image.NewRGBA(image.Rect(0, 0, h, w))
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				dst.Set(y, w-1-x, img.At(b.Min.X+x, b.Min.Y+y))
			}
		}
		return dst
	default:
		return img
	}
}
