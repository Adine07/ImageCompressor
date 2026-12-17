# ImageCompressor

[![Build Executables (Windows & Linux)](https://github.com/Adine07/ImageCompressor/actions/workflows/build-executables.yml/badge.svg)](https://github.com/Adine07/ImageCompressor/actions/workflows/build-executables.yml)
![Go](https://img.shields.io/badge/Go-1.26%2B-00ADD8?logo=go&logoColor=white)
![GUI](https://img.shields.io/badge/GUI-Fyne%20v2-007ACC)
![Platform](https://img.shields.io/badge/Platform-Linux%20%7C%20Windows-lightgrey)

A lightweight, cross-platform desktop utility built with **Go** and **Fyne v2** to batch-compress oversized images below a target file size (default **2.00 MB**) **without stripping EXIF, GPS location, or ICC color metadata**.

Designed for field documentation, GIS, and survey workflows where images must meet strict upload size limits while preserving embedded geotags and camera timestamps.

---

## Key Features

- **Native Single Binary**: Compiles to a standalone native executable with zero external runtime overhead.
- **Lossless JPEG Metadata Preservation**: Extracts and re-injects raw JPEG `APP1` (EXIF/XMP), `APP2` (ICC), `APP13` (IPTC), and `COM` segments directly after encoding—ensuring `GPSLatitude`, `GPSLongitude`, timestamps, and camera info remain 100% intact. Automatically normalizes the `Orientation` tag after transposing pixels.
- **Smart Two-Stage Compression**:
  1. **Skip Under Limit**: Files already at or below the target size are copied untouched (or skipped in-place) to avoid unnecessary quality loss.
  2. **Quality Binary Search + Adaptive Downscaling**: Finds the highest JPEG quality (down to the configured minimum) that fits under the target size at native resolution before progressively downscaling dimensions (`0.85x` per step via `CatmullRom`) only if necessary.
- **Cross-Platform GUI**: Built with `Fyne v2`, defaulting to **Light Mode** and **English** with instant runtime toggles for **Dark Mode** and **Bahasa Indonesia**, drag-and-drop support, native OS multi-file/folder dialogs (`zenity` / Windows Explorer), real-time progress tracking, and a per-file summary table with EXIF GPS status.
- **Automated CI & Releases**: GitHub Actions compiles standalone binaries for both **Windows (`.exe`)** and **Linux**, and automatically publishes assets to **GitHub Releases** on `v*` tags.

---

## Project Structure

```text
ImageCompressor/
├── .github/
│   └── workflows/
│       └── build-executables.yml   # CI workflow for Windows & Linux binaries + Releases
├── internal/
│   └── compressor/
│       ├── compressor.go           # Core compression engine & batch collector
│       ├── compressor_test.go      # Unit tests for compression & EXIF preservation
│       └── exif.go                 # JPEG segment parser/injector & orientation handler
├── FyneApp.toml                    # Fyne application metadata
├── main.go                         # Fyne v2 GUI (Light/Dark, EN/ID, native OS dialogs)
├── go.mod
├── go.sum
├── .gitignore
└── README.md
```

---

## Quick Start (Pre-built Executables)

### Option 1: GitHub Releases (Recommended)

1. Open the [**Releases**](https://github.com/Adine07/ImageCompressor/releases) page.
2. Download the binary for your OS:
   - **`ImageCompressor.exe`** (Windows) → Double-click to run.
   - **`ImageCompressor`** (Linux, built on Ubuntu 24.04 LTS / Linux Mint 22.x+) → Grant execution permission and run:
     ```bash
     chmod +x ImageCompressor
     ./ImageCompressor
     ```

### Option 2: Latest Development Build (Actions Artifacts)

1. Open the [**Actions**](https://github.com/Adine07/ImageCompressor/actions) tab and select the latest **Build Executables (Windows & Linux)** run.
2. Scroll to **Artifacts** and download **`ImageCompressor-Windows-exe`** or **`ImageCompressor-Linux`**.

---

## Building & Running from Source

### Prerequisites

- **Go 1.26+**
- **C compiler (`gcc`)** (for Fyne CGO bindings)
- **Linux only**: OpenGL, X11, and Wayland development headers (plus `zenity` at runtime, pre-installed on most desktop distros):
  ```bash
  sudo apt update && sudo apt install -y libgl1-mesa-dev xorg-dev libwayland-dev libxkbcommon-dev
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
  go build -ldflags="-s -w -X main.version=v1.0.0" -o ImageCompressor .
  ```
- **Windows (PowerShell):**
  ```powershell
  go build -ldflags="-s -w -H windowsgui -X main.version=v1.0.0" -o ImageCompressor.exe .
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
