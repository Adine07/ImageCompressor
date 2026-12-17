package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/layout"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"

	"github.com/Adine07/ImageCompressor/internal/compressor"
)

type tableRow struct {
	file   string
	before string
	after  string
	saved  string
	gps    string
	status string
}

func main() {
	a := app.NewWithID("com.adine07.imagecompressor")
	a.Settings().SetTheme(theme.DarkTheme())

	w := a.NewWindow("ImageCompressor — Keep EXIF & GPS Metadata")
	w.Resize(fyne.NewSize(900, 640))

	var (
		mu            sync.Mutex
		selectedPaths []string
		rows          []tableRow
		cancelFlag    atomic.Bool
		running       atomic.Bool
	)

	homeDir, _ := os.UserHomeDir()
	defaultOut := filepath.Join(homeDir, "Pictures", "Compressed")

	titleLabel := widget.NewLabelWithStyle("ImageCompressor", fyne.TextAlignLeading, fyne.TextStyle{Bold: true})
	subLabel := widget.NewLabel("Kompres foto di atas batas ukuran (default < 2 MB) tanpa menghapus metadata EXIF & GPS.")

	inputInfo := widget.NewLabel("Tarik & lepas file/folder ke jendela ini, atau pilih lewat tombol di bawah:")
	recursiveChk := widget.NewCheck("Scan Subfolder", nil)
	recursiveChk.SetChecked(true)

	maxMBEntry := widget.NewEntry()
	maxMBEntry.SetText("2.00")
	minQualEntry := widget.NewEntry()
	minQualEntry.SetText("60")

	outDirEntry := widget.NewEntry()
	outDirEntry.SetText(defaultOut)

	browseOutBtn := widget.NewButton("Browse...", func() {
		d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
			if err == nil && uri != nil {
				outDirEntry.SetText(uri.Path())
			}
		}, w)
		d.Show()
	})

	modeRadio := widget.NewRadioGroup([]string{"Simpan ke Folder Output", "Timpa File Asli (In-Place)"}, func(val string) {
		if val == "Timpa File Asli (In-Place)" {
			outDirEntry.Disable()
			browseOutBtn.Disable()
		} else {
			outDirEntry.Enable()
			browseOutBtn.Enable()
		}
	})
	modeRadio.SetSelected("Simpan ke Folder Output")
	modeRadio.Horizontal = true

	progressBar := widget.NewProgressBar()
	statusFooter := widget.NewLabel("Siap.")

	headers := []string{"File", "Awal", "Akhir", "Hemat", "EXIF GPS", "Status"}
	resultsTable := widget.NewTable(
		func() (int, int) {
			mu.Lock()
			defer mu.Unlock()
			return len(rows) + 1, len(headers)
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("Template")
		},
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			lbl := obj.(*widget.Label)
			if id.Row == 0 {
				lbl.TextStyle = fyne.TextStyle{Bold: true}
				lbl.SetText(headers[id.Col])
				return
			}
			lbl.TextStyle = fyne.TextStyle{}
			mu.Lock()
			defer mu.Unlock()
			if id.Row-1 >= len(rows) {
				lbl.SetText("")
				return
			}
			r := rows[id.Row-1]
			switch id.Col {
			case 0:
				lbl.SetText(r.file)
			case 1:
				lbl.SetText(r.before)
			case 2:
				lbl.SetText(r.after)
			case 3:
				lbl.SetText(r.saved)
			case 4:
				lbl.SetText(r.gps)
			case 5:
				lbl.SetText(r.status)
			}
		},
	)
	resultsTable.SetColumnWidth(0, 280)
	resultsTable.SetColumnWidth(1, 90)
	resultsTable.SetColumnWidth(2, 90)
	resultsTable.SetColumnWidth(3, 80)
	resultsTable.SetColumnWidth(4, 120)
	resultsTable.SetColumnWidth(5, 190)

	refreshInputLabel := func() {
		mu.Lock()
		pathsCopy := append([]string(nil), selectedPaths...)
		mu.Unlock()
		if len(pathsCopy) == 0 {
			inputInfo.SetText("Tarik & lepas file/folder ke jendela ini, atau pilih lewat tombol di bawah:")
			return
		}
		imgs, _ := compressor.CollectImages(pathsCopy, recursiveChk.Checked)
		inputInfo.SetText(fmt.Sprintf("%d sumber dipilih (%d file gambar terdeteksi)", len(pathsCopy), len(imgs)))
	}

	recursiveChk.OnChanged = func(_ bool) {
		refreshInputLabel()
	}

	w.SetOnDropped(func(_ fyne.Position, uris []fyne.URI) {
		if running.Load() {
			return
		}
		mu.Lock()
		for _, u := range uris {
			selectedPaths = append(selectedPaths, u.Path())
		}
		mu.Unlock()
		refreshInputLabel()
	})

	pickFileBtn := widget.NewButton("Pilih File...", func() {
		d := dialog.NewFileOpen(func(rc fyne.URIReadCloser, err error) {
			if err != nil || rc == nil {
				return
			}
			p := rc.URI().Path()
			_ = rc.Close()
			mu.Lock()
			selectedPaths = append(selectedPaths, p)
			mu.Unlock()
			refreshInputLabel()
		}, w)
		d.SetFilter(storage.NewExtensionFileFilter([]string{".jpg", ".jpeg", ".png", ".webp"}))
		d.Show()
	})

	pickFolderBtn := widget.NewButton("Pilih Folder...", func() {
		d := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
			if err != nil || uri == nil {
				return
			}
			mu.Lock()
			selectedPaths = append(selectedPaths, uri.Path())
			mu.Unlock()
			refreshInputLabel()
		}, w)
		d.Show()
	})

	clearBtn := widget.NewButton("Reset", func() {
		if running.Load() {
			return
		}
		mu.Lock()
		selectedPaths = nil
		rows = nil
		mu.Unlock()
		progressBar.SetValue(0)
		resultsTable.Refresh()
		refreshInputLabel()
		statusFooter.SetText("Siap.")
	})

	var startBtn, cancelBtn *widget.Button

	runCompression := func(imgs []string, maxBytes int64, minQ int, inPlace bool, outDir string) {
		running.Store(true)
		cancelFlag.Store(false)
		startBtn.Disable()
		cancelBtn.Enable()
		pickFileBtn.Disable()
		pickFolderBtn.Disable()
		clearBtn.Disable()

		mu.Lock()
		rows = nil
		mu.Unlock()
		resultsTable.Refresh()
		progressBar.SetValue(0)

		go func() {
			total := len(imgs)
			var compressed, skipped, errCount int

			for i, src := range imgs {
				if cancelFlag.Load() {
					break
				}
				dst := src
				if !inPlace {
					dst = filepath.Join(outDir, filepath.Base(src))
				}

				res := compressor.CompressFile(src, dst, compressor.Options{
					MaxBytes:   maxBytes,
					MinQuality: minQ,
					MaxQuality: 92,
				})

				saved := "0%"
				switch res.Status {
				case compressor.StatusCompressed:
					compressed++
					if res.OriginalBytes > 0 {
						pct := (1.0 - float64(res.CompressedBytes)/float64(res.OriginalBytes)) * 100
						saved = fmt.Sprintf("-%.1f%%", pct)
					}
				case compressor.StatusSkipped:
					skipped++
				default:
					errCount++
				}

				gpsLabel := "Kosong"
				if res.HasGPS {
					gpsLabel = "Terjaga"
				} else if res.HasExif {
					gpsLabel = "EXIF (No GPS)"
				}

				statusText := res.Message
				if res.Status == compressor.StatusCompressed {
					statusText = fmt.Sprintf("OK (Q=%d, %d%%)", res.QualityUsed, int(res.ScaleUsed*100))
				}

				newRow := tableRow{
					file:   filepath.Base(src),
					before: compressor.FormatSize(res.OriginalBytes),
					after:  compressor.FormatSize(res.CompressedBytes),
					saved:  saved,
					gps:    gpsLabel,
					status: statusText,
				}

				prog := float64(i+1) / float64(total)
				fyne.Do(func() {
					mu.Lock()
					rows = append(rows, newRow)
					mu.Unlock()
					progressBar.SetValue(prog)
					resultsTable.Refresh()
					statusFooter.SetText(fmt.Sprintf("Memproses %d/%d...", i+1, total))
				})
			}

			fyne.Do(func() {
				running.Store(false)
				startBtn.Enable()
				cancelBtn.Enable()
				cancelBtn.Disable()
				pickFileBtn.Enable()
				pickFolderBtn.Enable()
				clearBtn.Enable()
				statusFooter.SetText(fmt.Sprintf(
					"Selesai: %d dikompres, %d di-skip (sudah <= batas), %d error.",
					compressed, skipped, errCount,
				))
			})
		}()
	}

	startBtn = widget.NewButtonWithIcon("Mulai Kompres", theme.MediaPlayIcon(), func() {
		mu.Lock()
		pathsCopy := append([]string(nil), selectedPaths...)
		mu.Unlock()

		imgs, _ := compressor.CollectImages(pathsCopy, recursiveChk.Checked)
		if len(imgs) == 0 {
			dialog.ShowInformation("Kosong", "Pilih minimal 1 file atau folder berisi gambar.", w)
			return
		}

		maxMB, err := strconv.ParseFloat(strings.TrimSpace(maxMBEntry.Text), 64)
		if err != nil || maxMB <= 0 {
			dialog.ShowError(fmt.Errorf("Target Maksimal (MB) tidak valid"), w)
			return
		}
		minQ, err := strconv.Atoi(strings.TrimSpace(minQualEntry.Text))
		if err != nil || minQ < 20 || minQ > 95 {
			dialog.ShowError(fmt.Errorf("Min Quality harus antara 20 dan 95"), w)
			return
		}

		maxBytes := int64(maxMB * 1024 * 1024)
		inPlace := modeRadio.Selected == "Timpa File Asli (In-Place)"
		outDir := strings.TrimSpace(outDirEntry.Text)
		if !inPlace && outDir == "" {
			dialog.ShowError(fmt.Errorf("Folder output tidak boleh kosong"), w)
			return
		}

		if inPlace {
			dialog.ShowConfirm(
				"Konfirmasi Timpa Asli",
				fmt.Sprintf("%d file akan diperiksa dan file di atas %.2f MB akan ditimpa langsung. Lanjutkan?", len(imgs), maxMB),
				func(ok bool) {
					if ok {
						runCompression(imgs, maxBytes, minQ, true, outDir)
					}
				},
				w,
			)
			return
		}

		runCompression(imgs, maxBytes, minQ, false, outDir)
	})
	startBtn.Importance = widget.HighImportance

	cancelBtn = widget.NewButtonWithIcon("Batal", theme.CancelIcon(), func() {
		cancelFlag.Store(true)
		statusFooter.SetText("Membatalkan...")
	})
	cancelBtn.Disable()

	inputCard := widget.NewCard("", "", container.NewVBox(
		inputInfo,
		container.NewHBox(layout.NewSpacer(), pickFileBtn, pickFolderBtn, clearBtn, recursiveChk, layout.NewSpacer()),
	))

	limitRow := container.NewGridWithColumns(4,
		widget.NewLabel("Target Max (MB):"),
		maxMBEntry,
		widget.NewLabel("Min Quality JPEG:"),
		minQualEntry,
	)
	outRow := container.NewBorder(nil, nil, widget.NewLabel("Folder Output:"), browseOutBtn, outDirEntry)
	settingsCard := widget.NewCard("", "", container.NewVBox(limitRow, modeRadio, outRow))

	actionRow := container.NewBorder(nil, nil, nil, container.NewHBox(startBtn, cancelBtn), progressBar)

	content := container.NewBorder(
		container.NewVBox(titleLabel, subLabel, inputCard, settingsCard, actionRow),
		statusFooter,
		nil,
		nil,
		resultsTable,
	)

	w.SetContent(container.NewPadded(content))
	w.ShowAndRun()
}
