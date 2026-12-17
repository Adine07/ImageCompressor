#!/usr/bin/env python3
"""Cross-platform dark-themed GUI for ImageCompressor (Linux & Windows)."""

from __future__ import annotations

import sys
from pathlib import Path

from PySide6.QtCore import Qt, QThread, Signal
from PySide6.QtGui import QColor, QDragEnterEvent, QDropEvent
from PySide6.QtWidgets import (
    QApplication,
    QButtonGroup,
    QCheckBox,
    QDoubleSpinBox,
    QFileDialog,
    QFrame,
    QHBoxLayout,
    QHeaderView,
    QLabel,
    QLineEdit,
    QMainWindow,
    QMessageBox,
    QProgressBar,
    QPushButton,
    QRadioButton,
    QSpinBox,
    QTableWidget,
    QTableWidgetItem,
    QVBoxLayout,
    QWidget,
)

from compressor import CompressResult, collect_images, compress_image_file, format_size

DARK_STYLESHEET = """
QMainWindow, QWidget {
    background-color: #0f172a;
    color: #e2e8f0;
    font-family: "Segoe UI", "Inter", "Ubuntu", sans-serif;
    font-size: 13px;
}
QFrame#Card {
    background-color: #1e293b;
    border: 1px solid #334155;
    border-radius: 10px;
}
QFrame#DropZone {
    background-color: #162032;
    border: 2px dashed #475569;
    border-radius: 10px;
}
QLabel#Title {
    font-size: 20px;
    font-weight: 700;
    color: #f8fafc;
}
QLabel#Subtitle {
    font-size: 12px;
    color: #94a3b8;
}
QPushButton {
    background-color: #334155;
    color: #f1f5f9;
    border: 1px solid #475569;
    border-radius: 6px;
    padding: 7px 14px;
    font-weight: 600;
}
QPushButton:hover {
    background-color: #475569;
}
QPushButton:disabled {
    background-color: #1e293b;
    color: #64748b;
    border-color: #334155;
}
QPushButton#PrimaryBtn {
    background-color: #2563eb;
    border-color: #3b82f6;
    color: #ffffff;
    padding: 9px 20px;
}
QPushButton#PrimaryBtn:hover {
    background-color: #1d4ed8;
}
QPushButton#DangerBtn {
    background-color: #991b1b;
    border-color: #dc2626;
    color: #ffffff;
}
QPushButton#DangerBtn:hover {
    background-color: #7f1d1d;
}
QLineEdit, QDoubleSpinBox, QSpinBox {
    background-color: #0f172a;
    color: #f1f5f9;
    border: 1px solid #334155;
    border-radius: 6px;
    padding: 6px 10px;
}
QTableWidget {
    background-color: #0f172a;
    alternate-background-color: #162032;
    gridline-color: #1e293b;
    border: 1px solid #334155;
    border-radius: 8px;
}
QHeaderView::section {
    background-color: #1e293b;
    color: #cbd5e1;
    padding: 7px;
    border: none;
    border-bottom: 1px solid #334155;
    font-weight: 600;
}
QProgressBar {
    background-color: #1e293b;
    border: 1px solid #334155;
    border-radius: 6px;
    text-align: center;
    color: #f8fafc;
    height: 20px;
}
QProgressBar::chunk {
    background-color: #2563eb;
    border-radius: 5px;
}
"""


class CompressWorker(QThread):
    progress = Signal(int, int)
    file_done = Signal(object)
    finished_all = Signal(int, int, int)

    def __init__(
        self,
        files: list[Path],
        max_bytes: int,
        min_quality: int,
        in_place: bool,
        output_dir: Path,
    ) -> None:
        super().__init__()
        self.files = files
        self.max_bytes = max_bytes
        self.min_quality = min_quality
        self.in_place = in_place
        self.output_dir = output_dir
        self._cancelled = False

    def cancel(self) -> None:
        self._cancelled = True

    def run(self) -> None:
        total = len(self.files)
        compressed = 0
        skipped = 0
        errors = 0

        for idx, src in enumerate(self.files, start=1):
            if self._cancelled:
                break

            dst = src if self.in_place else (self.output_dir / src.name)
            try:
                res = compress_image_file(
                    src=src,
                    dst=dst,
                    max_bytes=self.max_bytes,
                    min_quality=self.min_quality,
                )
                if res.status == "compressed":
                    compressed += 1
                else:
                    skipped += 1
            except Exception as exc:
                errors += 1
                res = CompressResult(
                    source=src,
                    destination=dst,
                    original_bytes=src.stat().st_size if src.exists() else 0,
                    compressed_bytes=0,
                    status="error",
                    quality_used=None,
                    scale_used=1.0,
                    has_exif=False,
                    has_gps=False,
                    message=str(exc),
                )

            self.file_done.emit(res)
            self.progress.emit(idx, total)

        self.finished_all.emit(compressed, skipped, errors)


class MainWindow(QMainWindow):
    def __init__(self) -> None:
        super().__init__()
        self.setWindowTitle("ImageCompressor — Keep EXIF & GPS Metadata")
        self.resize(920, 680)
        self.setAcceptDrops(True)

        self.selected_paths: list[Path] = []
        self.worker: CompressWorker | None = None

        self._build_ui()

    def _build_ui(self) -> None:
        root = QWidget()
        self.setCentralWidget(root)
        main_layout = QVBoxLayout(root)
        main_layout.setContentsMargins(18, 18, 18, 18)
        main_layout.setSpacing(14)

        # Header
        header = QVBoxLayout()
        title = QLabel("ImageCompressor")
        title.setObjectName("Title")
        subtitle = QLabel(
            "Kompres foto di atas batas ukuran (default < 2 MB) tanpa menghapus metadata EXIF & GPS."
        )
        subtitle.setObjectName("Subtitle")
        header.addWidget(title)
        header.addWidget(subtitle)
        main_layout.addLayout(header)

        # Drop Zone & Input Buttons
        drop_card = QFrame()
        drop_card.setObjectName("DropZone")
        drop_layout = QVBoxLayout(drop_card)
        drop_layout.setContentsMargins(16, 14, 16, 14)
        drop_layout.setSpacing(10)

        self.input_label = QLabel("Tarik & lepas file atau folder foto ke sini, atau pilih manual:")
        self.input_label.setAlignment(Qt.AlignmentFlag.AlignCenter)
        drop_layout.addWidget(self.input_label)

        btn_row = QHBoxLayout()
        btn_row.addStretch()
        self.btn_files = QPushButton("Pilih File...")
        self.btn_files.clicked.connect(self._pick_files)
        self.btn_folder = QPushButton("Pilih Folder...")
        self.btn_folder.clicked.connect(self._pick_folder)
        self.btn_clear = QPushButton("Reset")
        self.btn_clear.clicked.connect(self._clear_inputs)
        self.chk_recursive = QCheckBox("Scan Subfolder")
        self.chk_recursive.setChecked(True)
        btn_row.addWidget(self.btn_files)
        btn_row.addWidget(self.btn_folder)
        btn_row.addWidget(self.btn_clear)
        btn_row.addWidget(self.chk_recursive)
        btn_row.addStretch()
        drop_layout.addLayout(btn_row)
        main_layout.addWidget(drop_card)

        # Settings Card
        settings_card = QFrame()
        settings_card.setObjectName("Card")
        settings_layout = QVBoxLayout(settings_card)
        settings_layout.setContentsMargins(16, 12, 16, 12)
        settings_layout.setSpacing(10)

        row1 = QHBoxLayout()
        row1.addWidget(QLabel("Target Maksimal (MB):"))
        self.spin_mb = QDoubleSpinBox()
        self.spin_mb.setRange(0.1, 50.0)
        self.spin_mb.setSingleStep(0.25)
        self.spin_mb.setDecimals(2)
        self.spin_mb.setValue(2.00)
        row1.addWidget(self.spin_mb)

        row1.addSpacing(20)
        row1.addWidget(QLabel("Min Quality JPEG:"))
        self.spin_min_q = QSpinBox()
        self.spin_min_q.setRange(30, 90)
        self.spin_min_q.setValue(60)
        row1.addWidget(self.spin_min_q)
        row1.addStretch()
        settings_layout.addLayout(row1)

        row2 = QHBoxLayout()
        self.radio_out_dir = QRadioButton("Simpan ke Folder Output:")
        self.radio_out_dir.setChecked(True)
        self.radio_in_place = QRadioButton("Timpa File Asli (In-Place)")

        mode_group = QButtonGroup(self)
        mode_group.addButton(self.radio_out_dir)
        mode_group.addButton(self.radio_in_place)
        self.radio_out_dir.toggled.connect(self._toggle_output_dir)

        self.edit_out_dir = QLineEdit(str(Path.home() / "Pictures" / "Compressed"))
        self.btn_browse_out = QPushButton("Browse...")
        self.btn_browse_out.clicked.connect(self._pick_output_dir)

        row2.addWidget(self.radio_out_dir)
        row2.addWidget(self.edit_out_dir, stretch=1)
        row2.addWidget(self.btn_browse_out)
        row2.addSpacing(12)
        row2.addWidget(self.radio_in_place)
        settings_layout.addLayout(row2)
        main_layout.addWidget(settings_card)

        # Action & Progress
        action_row = QHBoxLayout()
        self.progress_bar = QProgressBar()
        self.progress_bar.setValue(0)
        self.btn_start = QPushButton("Mulai Kompres")
        self.btn_start.setObjectName("PrimaryBtn")
        self.btn_start.clicked.connect(self._start_compression)
        self.btn_cancel = QPushButton("Batal")
        self.btn_cancel.setObjectName("DangerBtn")
        self.btn_cancel.setEnabled(False)
        self.btn_cancel.clicked.connect(self._cancel_compression)

        action_row.addWidget(self.progress_bar, stretch=1)
        action_row.addWidget(self.btn_start)
        action_row.addWidget(self.btn_cancel)
        main_layout.addLayout(action_row)

        # Results Table
        self.table = QTableWidget(0, 6)
        self.table.setAlternatingRowColors(True)
        self.table.setEditTriggers(QTableWidget.EditTrigger.NoEditTriggers)
        self.table.setHorizontalHeaderLabels(
            ["File", "Awal", "Akhir", "Hemat", "EXIF GPS", "Status"]
        )
        header_view = self.table.horizontalHeader()
        header_view.setSectionResizeMode(0, QHeaderView.ResizeMode.Stretch)
        for col in range(1, 6):
            header_view.setSectionResizeMode(col, QHeaderView.ResizeMode.ResizeToContents)
        main_layout.addWidget(self.table, stretch=1)

        self.status_footer = QLabel("Siap.")
        self.status_footer.setObjectName("Subtitle")
        main_layout.addWidget(self.status_footer)

    def dragEnterEvent(self, event: QDragEnterEvent) -> None:
        if event.mimeData().hasUrls():
            event.acceptProposedAction()

    def dropEvent(self, event: QDropEvent) -> None:
        urls = event.mimeData().urls()
        dropped = [Path(u.toLocalFile()) for u in urls if u.isLocalFile()]
        if dropped:
            self.selected_paths.extend(dropped)
            self._refresh_input_label()

    def _pick_files(self) -> None:
        files, _ = QFileDialog.getOpenFileNames(
            self,
            "Pilih Gambar",
            str(Path.home()),
            "Images (*.jpg *.jpeg *.png *.webp)",
        )
        if files:
            self.selected_paths.extend(Path(f) for f in files)
            self._refresh_input_label()

    def _pick_folder(self) -> None:
        folder = QFileDialog.getExistingDirectory(self, "Pilih Folder Gambar", str(Path.home()))
        if folder:
            self.selected_paths.append(Path(folder))
            self._refresh_input_label()

    def _pick_output_dir(self) -> None:
        folder = QFileDialog.getExistingDirectory(
            self, "Pilih Folder Output", self.edit_out_dir.text() or str(Path.home())
        )
        if folder:
            self.edit_out_dir.setText(folder)

    def _clear_inputs(self) -> None:
        self.selected_paths.clear()
        self.table.setRowCount(0)
        self.progress_bar.setValue(0)
        self._refresh_input_label()
        self.status_footer.setText("Siap.")

    def _toggle_output_dir(self, checked: bool) -> None:
        self.edit_out_dir.setEnabled(checked)
        self.btn_browse_out.setEnabled(checked)

    def _refresh_input_label(self) -> None:
        if not self.selected_paths:
            self.input_label.setText("Tarik & lepas file atau folder foto ke sini, atau pilih manual:")
            return
        images = collect_images(self.selected_paths, recursive=self.chk_recursive.isChecked())
        self.input_label.setText(
            f"{len(self.selected_paths)} sumber dipilih ({len(images)} file gambar terdeteksi)"
        )

    def _start_compression(self) -> None:
        images = collect_images(self.selected_paths, recursive=self.chk_recursive.isChecked())
        if not images:
            QMessageBox.warning(self, "Kosong", "Pilih minimal 1 file atau folder berisi gambar.")
            return

        in_place = self.radio_in_place.isChecked()
        if in_place:
            reply = QMessageBox.question(
                self,
                "Konfirmasi Timpa Asli",
                f"{len(images)} file akan diperiksa dan file di atas {self.spin_mb.value():.2f} MB "
                "akan ditimpa langsung. Lanjutkan?",
            )
            if reply != QMessageBox.StandardButton.Yes:
                return

        self.table.setRowCount(0)
        self.progress_bar.setMaximum(len(images))
        self.progress_bar.setValue(0)
        self._set_running(True)

        max_bytes = int(self.spin_mb.value() * 1024 * 1024)
        self.worker = CompressWorker(
            files=images,
            max_bytes=max_bytes,
            min_quality=self.spin_min_q.value(),
            in_place=in_place,
            output_dir=Path(self.edit_out_dir.text()),
        )
        self.worker.progress.connect(self._on_progress)
        self.worker.file_done.connect(self._on_file_done)
        self.worker.finished_all.connect(self._on_finished)
        self.worker.start()

    def _cancel_compression(self) -> None:
        if self.worker:
            self.worker.cancel()
            self.status_footer.setText("Membatalkan...")

    def _set_running(self, running: bool) -> None:
        self.btn_start.setEnabled(not running)
        self.btn_files.setEnabled(not running)
        self.btn_folder.setEnabled(not running)
        self.btn_clear.setEnabled(not running)
        self.btn_cancel.setEnabled(running)

    def _on_progress(self, current: int, total: int) -> None:
        self.progress_bar.setValue(current)
        self.status_footer.setText(f"Memproses {current}/{total}...")

    def _on_file_done(self, res: CompressResult) -> None:
        row = self.table.rowCount()
        self.table.insertRow(row)

        saved_pct = (
            f"-{(1 - res.compressed_bytes / res.original_bytes) * 100:.1f}%"
            if res.original_bytes > 0 and res.status == "compressed"
            else "0%"
        )
        gps_text = "Terjaga" if res.has_gps else ("EXIF Ada (No GPS)" if res.has_exif else "Kosong")

        if res.status == "compressed":
            status_text = f"OK (Q={res.quality_used or '-'}, {int(res.scale_used * 100)}%)"
            color = QColor("#4ade80")
        elif res.status == "skipped_under_limit":
            status_text = "Skip (Sudah <= batas)"
            color = QColor("#94a3b8")
        else:
            status_text = f"Error: {res.message}"
            color = QColor("#f87171")

        values = [
            res.source.name,
            format_size(res.original_bytes),
            format_size(res.compressed_bytes),
            saved_pct,
            gps_text,
            status_text,
        ]
        for col, text in enumerate(values):
            item = QTableWidgetItem(text)
            if col == 5:
                item.setForeground(color)
            self.table.setItem(row, col, item)
        self.table.scrollToBottom()

    def _on_finished(self, compressed: int, skipped: int, errors: int) -> None:
        self._set_running(False)
        self.status_footer.setText(
            f"Selesai: {compressed} dikompres, {skipped} di-skip (sudah kecil), {errors} error."
        )


def main() -> int:
    app = QApplication(sys.argv)
    app.setStyleSheet(DARK_STYLESHEET)
    window = MainWindow()
    window.show()
    return app.exec()


if __name__ == "__main__":
    raise SystemExit(main())
