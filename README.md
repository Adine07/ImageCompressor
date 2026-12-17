# ImageCompressor

[![Build Executables (Windows & Linux)](https://github.com/Adine07/ImageCompressor/actions/workflows/build-executables.yml/badge.svg)](https://github.com/Adine07/ImageCompressor/actions/workflows/build-executables.yml)
![Python](https://img.shields.io/badge/Python-3.10%2B-blue?logo=python&logoColor=white)
![GUI](https://img.shields.io/badge/GUI-PySide6-41CD52?logo=qt&logoColor=white)
![Platform](https://img.shields.io/badge/Platform-Linux%20%7C%20Windows-lightgrey)

A cross-platform, dark-themed desktop utility built with Python and PySide6 to batch-compress oversized images below a target file size (default **2.00 MB**) **without stripping EXIF, GPS location, or ICC color metadata**.

Designed for field documentation, GIS, and survey workflows where images must meet strict upload size limits while preserving embedded geotags and camera timestamps.

---

## Key Features

- **Lossless Metadata Preservation**: Retains full `EXIF` segments (including `GPSLatitude`, `GPSLongitude`, camera make/model, and timestamps), `ICC` color profiles, and `PNG` text chunks. Automatically normalizes the `Orientation` tag after transposing pixels so images never appear rotated twice.
- **Smart Two-Stage Compression**:
  1. **Skip Under Limit**: Files already at or below the target size are copied untouched (or skipped in-place) to avoid unnecessary quality loss.
  2. **Quality Binary Search + Adaptive Downscaling**: Finds the highest JPEG/WebP quality (down to the configured minimum) that fits under the target size at native resolution before progressively downscaling dimensions (`0.85x` per step) only if necessary.
- **Modern Cross-Platform GUI**: Clean dark-mode interface powered by `PySide6` with drag-and-drop support for files and folders, real-time progress tracking, cancellation support, and a per-file summary table showing before/after sizes and EXIF GPS verification.
- **Flexible Output Modes**: Save compressed copies to a dedicated output directory or overwrite originals in-place with an explicit confirmation prompt.
- **Pre-built Standalone Binaries**: Automated CI builds via GitHub Actions for both **Windows (`.exe`)** and **Linux**.

---

## Project Structure

```text
ImageCompressor/
├── .github/
│   └── workflows/
│       └── build-executables.yml   # CI workflow for Windows & Linux binaries
├── app.py                          # PySide6 dark-themed GUI & background worker
├── compressor.py                   # Core compression engine & EXIF preservation logic
├── requirements.txt                # Python dependencies
├── .gitignore
└── README.md
```

---

## Quick Start (Standalone Executables)

If you do not want to set up Python locally, download the pre-built binary from GitHub Actions:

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

## Installation & Running from Source

### Prerequisites

- **Python 3.10+** (3.12 recommended)
- `python3-venv` (on Debian/Ubuntu/Linux Mint: `sudo apt install python3-venv`)

> Using a **virtual environment (`venv`)** is strongly recommended to keep dependencies isolated from your system Python installation.

### Linux (Ubuntu / Linux Mint)

```bash
git clone https://github.com/Adine07/ImageCompressor.git
cd ImageCompressor

python3 -m venv .venv
source .venv/bin/activate

pip install --upgrade pip
pip install -r requirements.txt

python app.py
```

### Windows (PowerShell / CMD)

```powershell
git clone https://github.com/Adine07/ImageCompressor.git
cd ImageCompressor

python -m venv .venv
.venv\Scripts\activate

pip install --upgrade pip
pip install -r requirements.txt

python app.py
```

---

## Usage

1. **Add Images**: Drag and drop individual image files or folders onto the drop zone, or use **Pilih File...** / **Pilih Folder...** (toggle **Scan Subfolder** if needed).
2. **Configure Limits**:
   - **Target Maksimal (MB)**: Maximum allowed output size (default `2.00 MB`, range `0.10–50.00 MB`).
   - **Min Quality JPEG**: Lowest acceptable JPEG/WebP quality during binary search before falling back to resolution scaling (default `60`).
3. **Choose Output Mode**:
   - **Simpan ke Folder Output**: Writes processed images to a separate folder (default `~/Pictures/Compressed`).
   - **Timpa File Asli (In-Place)**: Overwrites original files directly (prompts for confirmation first).
4. **Start**: Click **Mulai Kompres** and inspect the results table, including the **EXIF GPS** column confirming whether geotags remain intact.

### Supported Formats

| Format | Compression Strategy | Metadata Preserved |
| --- | --- | --- |
| `.jpg` / `.jpeg` | Progressive JPEG, quality binary search + adaptive downscale | EXIF, GPS, ICC Profile |
| `.webp` | Lossy WebP, quality binary search + adaptive downscale | EXIF, GPS, ICC Profile |
| `.png` | Lossless optimize (`compress_level=9`) + adaptive downscale | EXIF, ICC Profile, PNG Text Chunks |

---

## Building Binaries Manually

To package a standalone executable locally on your target OS using **PyInstaller**:

```bash
pip install pyinstaller
pyinstaller --noconsole --onefile --name ImageCompressor app.py
```

The resulting binary will be placed in `dist/ImageCompressor.exe` (Windows) or `dist/ImageCompressor` (Linux).

---

## Verifying Metadata Preservation

You can verify that GPS coordinates remain intact after compression using [`exiftool`](https://exiftool.org/):

```bash
exiftool -Make -GPSLatitude -GPSLongitude -n "/path/to/compressed/image.jpg"
```
