# ImageCompressor

[![Build Executables (Windows & Linux)](https://github.com/Adine07/ImageCompressor/actions/workflows/build-executables.yml/badge.svg)](https://github.com/Adine07/ImageCompressor/actions/workflows/build-executables.yml)
![Go](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go&logoColor=white)
![GUI](https://img.shields.io/badge/GUI-Fyne%20v2-007ACC)
![Platform](https://img.shields.io/badge/Platform-Linux%20%7C%20Windows-lightgrey)

A lightweight, cross-platform desktop utility built with **Go** and **Fyne v2** to batch-compress oversized images below a target file size (default **2.00 MB**) **without stripping EXIF, GPS location, or ICC color metadata**.

Designed for field documentation, GIS, and survey workflows where images must meet strict upload size limits while preserving embedded geotags and camera timestamps.

---

## Key Features

- **Native Single Binary**: Compiles to a standalone native executable with zero Python/runtime overhead.
- **Lossless JPEG Metadata Preservation**: Extracts and re-injects raw JPEG `APP1` (EXIF/XMP), `APP2` (ICC), `APP13` (IPTC), and `COM` segments directly after encoding—ensuring `GPSLatitude`, `GPSLongitude`, timestamps, and camera info remain 100% intact. Automatically normalizes the `Orientation` tag after transposing pixels.
- **Smart Two-Stage Compression**:
  1. **Skip Under Limit**: Files already at or below the target size are copied untouched (or skipped in-place) to avoid unnecessary quality loss.
  2. **Quality Binary Search + Adaptive Downscaling**: Finds the highest JPEG quality (down to the configured minimum) that fits under the target size at native resolution before progressively downscaling dimensions (`0.85x` per step via `CatmullRom`) only if necessary.
- **Cross-Platform GUI (Light & Dark Themes + Bilingual)**: Clean interface powered by `Fyne v2` defaulting to **Light Mode** and **English**, with instant runtime toggles for **Dark Mode** and **Bahasa Indonesia**, drag-and-drop support, real-time progress bar, cancellation support, and a per-file summary table showing before/after sizes and EXIF GPS status.
- **Automated CI Builds**: GitHub Actions compiles standalone binaries for both **Windows (`.exe`)** and **Linux**.

---

## Project Structure

```text
ImageCompressor/
├── .github/
│   └── workflows/
│       └── build-executables.yml   # CI workflow for Windows & Linux binaries
├── internal/
│   └── compressor/
│       ├── compressor.go           # Core compression engine & batch collector
│       ├── compressor_test.go      # Unit tests for compression & EXIF preservation
│       └── exif.go                 # JPEG segment parser/injector & orientation handler
├── main.go                         # Fyne v2 dark-themed GUI
├── go.mod
├── .gitignore
└── README.md
```

---

## Quick Start (Pre-built Executables)

Download the standalone binary built by GitHub Actions:

1. Open the [**Actions**](https://github.com/Adine07/ImageCompressor/actions) tab in this repository.
2. Select the latest successful **Build Executables (Windows & Linux)** workflow run.
3. Scroll down to **Artifacts** and download the package for your OS:
   - **`ImageCompressor-Windows-exe`** → Extract and run `ImageCompressor.exe`.
   - **`ImageCompressor-Linux`** → Built on Ubuntu 24.04 LTS (compatible with Linux Mint 22.x / Ubuntu 24.04+). Extract and grant execution permission:
     ```bash
     chmod +x ImageCompressor
     ./ImageCompressor
     ```

---

## Building & Running from Source

### Prerequisites

- **Go 1.24+**
- **C compiler (`gcc`)** (for Fyne CGO bindings)
- **Linux only**: OpenGL, X11, Wayland, and GTK3 development headers:
  ```bash
  sudo apt update && sudo apt install -y libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev libgtk-3-dev
  ```

### Run Locally

```bash
git clone https://github.com/Adine07/ImageCompressor.git
cd ImageCompressor

go mod download
go run .
```

### Build Optimized Executables

- **Linux:**
  ```bash
  go build -ldflags="-s -w" -o ImageCompressor .
  ```
- **Windows (PowerShell):**
  ```powershell
  go build -ldflags="-s -w -H windowsgui" -o ImageCompressor.exe .
  ```

### Run Unit Tests

```bash
go test -v ./internal/compressor/...
```

---

## Supported Formats

| Format | Compression Strategy | Metadata Preserved |
| --- | --- | --- |
| `.jpg` / `.jpeg` | Quality binary search + adaptive `CatmullRom` downscale | Full `APP1` (EXIF/GPS/XMP), `APP2` (ICC), `APP13`, `COM` |
| `.webp` | Decoded & re-encoded to JPEG for size optimization | — |
| `.png` | `BestCompression` + adaptive downscale | — |

---

## Verifying Metadata Preservation

Verify that GPS coordinates remain intact after compression using [`exiftool`](https://exiftool.org/):

```bash
exiftool -Make -GPSLatitude -GPSLongitude -n "/path/to/compressed/image.jpg"
```
