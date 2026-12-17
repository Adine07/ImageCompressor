#!/usr/bin/env python3
"""Core image compressor that reduces files below a target size while preserving EXIF metadata."""

from __future__ import annotations

import io
import shutil
from dataclasses import dataclass
from pathlib import Path
from typing import Callable, Iterable

import piexif
from PIL import Image, ImageOps, PngImagePlugin

IMAGE_EXTENSIONS = {".jpg", ".jpeg", ".png", ".webp"}


@dataclass(frozen=True)
class CompressResult:
    source: Path
    destination: Path
    original_bytes: int
    compressed_bytes: int
    status: str  # "compressed" | "skipped_under_limit" | "error"
    quality_used: int | None
    scale_used: float
    has_exif: bool
    has_gps: bool
    message: str = ""


def _check_exif_flags(exif_bytes: bytes | None) -> tuple[bool, bool]:
    if not exif_bytes:
        return False, False
    try:
        exif_dict = piexif.load(exif_bytes)
        has_gps = bool(exif_dict.get("GPS"))
        return True, has_gps
    except Exception:
        return True, False


def _prepare_exif_for_transposed(exif_bytes: bytes | None) -> bytes | None:
    """Reset EXIF Orientation tag to 1 after pixels have been physically transposed."""
    if not exif_bytes:
        return None
    try:
        exif_dict = piexif.load(exif_bytes)
        if "0th" in exif_dict and piexif.ImageIFD.Orientation in exif_dict["0th"]:
            exif_dict["0th"][piexif.ImageIFD.Orientation] = 1
        return piexif.dump(exif_dict)
    except Exception:
        return exif_bytes


def _encode_jpeg_bytes(
    img: Image.Image,
    quality: int,
    exif_bytes: bytes | None,
    icc_profile: bytes | None,
) -> bytes:
    buf = io.BytesIO()
    save_kwargs: dict = {
        "format": "JPEG",
        "quality": quality,
        "optimize": True,
        "progressive": True,
    }
    if exif_bytes:
        save_kwargs["exif"] = exif_bytes
    if icc_profile:
        save_kwargs["icc_profile"] = icc_profile

    rgb_img = img.convert("RGB") if img.mode not in ("RGB", "L") else img
    rgb_img.save(buf, **save_kwargs)
    return buf.getvalue()


def _encode_webp_bytes(
    img: Image.Image,
    quality: int,
    exif_bytes: bytes | None,
    icc_profile: bytes | None,
) -> bytes:
    buf = io.BytesIO()
    save_kwargs: dict = {
        "format": "WEBP",
        "quality": quality,
        "method": 4,
    }
    if exif_bytes:
        save_kwargs["exif"] = exif_bytes
    if icc_profile:
        save_kwargs["icc_profile"] = icc_profile
    img.save(buf, **save_kwargs)
    return buf.getvalue()


def _encode_png_bytes(
    img: Image.Image,
    exif_bytes: bytes | None,
    icc_profile: bytes | None,
    png_info: PngImagePlugin.PngInfo | None,
) -> bytes:
    buf = io.BytesIO()
    save_kwargs: dict = {
        "format": "PNG",
        "optimize": True,
        "compress_level": 9,
    }
    if exif_bytes:
        save_kwargs["exif"] = exif_bytes
    if icc_profile:
        save_kwargs["icc_profile"] = icc_profile
    if png_info:
        save_kwargs["pnginfo"] = png_info
    img.save(buf, **save_kwargs)
    return buf.getvalue()


def _binary_search_quality(
    encoder: Callable[[int], bytes],
    max_bytes: int,
    min_quality: int,
    max_quality: int,
) -> tuple[bytes | None, int | None]:
    low = min_quality
    high = max_quality
    best_data: bytes | None = None
    best_q: int | None = None

    while low <= high:
        mid = (low + high) // 2
        data = encoder(mid)
        if len(data) <= max_bytes:
            best_data = data
            best_q = mid
            low = mid + 1
        else:
            high = mid - 1

    return best_data, best_q


def compress_image_file(
    src: Path,
    dst: Path,
    max_bytes: int = 2 * 1024 * 1024,
    min_quality: int = 60,
    max_quality: int = 92,
) -> CompressResult:
    """Compress an image below max_bytes while preserving EXIF, GPS, and ICC metadata."""
    original_bytes = src.stat().st_size

    if original_bytes <= max_bytes:
        if src.resolve() != dst.resolve():
            dst.parent.mkdir(parents=True, exist_ok=True)
            shutil.copy2(src, dst)
        with Image.open(src) as img:
            has_exif, has_gps = _check_exif_flags(img.info.get("exif"))
        return CompressResult(
            source=src,
            destination=dst,
            original_bytes=original_bytes,
            compressed_bytes=original_bytes,
            status="skipped_under_limit",
            quality_used=None,
            scale_used=1.0,
            has_exif=has_exif,
            has_gps=has_gps,
            message="Ukuran sudah di bawah batas",
        )

    ext = src.suffix.lower()
    with Image.open(src) as raw_img:
        raw_exif = raw_img.info.get("exif")
        icc_profile = raw_img.info.get("icc_profile")

        png_meta: PngImagePlugin.PngInfo | None = None
        if ext == ".png" and raw_img.text:
            png_meta = PngImagePlugin.PngInfo()
            for k, v in raw_img.text.items():
                if isinstance(v, str):
                    png_meta.add_text(k, v)

        img = ImageOps.exif_transpose(raw_img)
        exif_bytes = _prepare_exif_for_transposed(raw_exif)
        has_exif, has_gps = _check_exif_flags(exif_bytes)

        scale = 1.0
        best_data: bytes | None = None
        best_q: int | None = None
        working_img = img

        for _ in range(10):
            if ext in (".jpg", ".jpeg"):
                best_data, best_q = _binary_search_quality(
                    lambda q: _encode_jpeg_bytes(working_img, q, exif_bytes, icc_profile),
                    max_bytes,
                    min_quality,
                    max_quality,
                )
            elif ext == ".webp":
                best_data, best_q = _binary_search_quality(
                    lambda q: _encode_webp_bytes(working_img, q, exif_bytes, icc_profile),
                    max_bytes,
                    min_quality,
                    max_quality,
                )
            elif ext == ".png":
                candidate = _encode_png_bytes(working_img, exif_bytes, icc_profile, png_meta)
                if len(candidate) <= max_bytes:
                    best_data = candidate
                    best_q = None
            else:
                raise ValueError(f"Format tidak didukung: {ext}")

            if best_data is not None:
                break

            scale *= 0.85
            new_w = max(320, int(img.width * scale))
            new_h = max(320, int(img.height * scale))
            if new_w == working_img.width and new_h == working_img.height:
                break
            working_img = img.resize((new_w, new_h), Image.Resampling.LANCZOS)

        if best_data is None:
            # Fallback: save at minimum quality and last scaled resolution
            if ext in (".jpg", ".jpeg"):
                best_data = _encode_jpeg_bytes(working_img, min_quality, exif_bytes, icc_profile)
                best_q = min_quality
            elif ext == ".webp":
                best_data = _encode_webp_bytes(working_img, min_quality, exif_bytes, icc_profile)
                best_q = min_quality
            else:
                best_data = _encode_png_bytes(working_img, exif_bytes, icc_profile, png_meta)

        dst.parent.mkdir(parents=True, exist_ok=True)
        dst.write_bytes(best_data)

        return CompressResult(
            source=src,
            destination=dst,
            original_bytes=original_bytes,
            compressed_bytes=len(best_data),
            status="compressed",
            quality_used=best_q,
            scale_used=round(scale, 2),
            has_exif=has_exif,
            has_gps=has_gps,
            message="Berhasil dikompres",
        )


def collect_images(paths: Iterable[Path], recursive: bool = True) -> list[Path]:
    found: list[Path] = []
    seen: set[Path] = set()
    for p in paths:
        if p.is_file() and p.suffix.lower() in IMAGE_EXTENSIONS:
            rp = p.resolve()
            if rp not in seen:
                seen.add(rp)
                found.append(p)
        elif p.is_dir():
            iterator = p.rglob("*") if recursive else p.iterdir()
            for child in sorted(iterator):
                if child.is_file() and child.suffix.lower() in IMAGE_EXTENSIONS:
                    rp = child.resolve()
                    if rp not in seen:
                        seen.add(rp)
                        found.append(child)
    return found


def format_size(num_bytes: int) -> str:
    if num_bytes >= 1024 * 1024:
        return f"{num_bytes / (1024 * 1024):.2f} MB"
    if num_bytes >= 1024:
        return f"{num_bytes / 1024:.1f} KB"
    return f"{num_bytes} B"
