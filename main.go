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
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/ncruces/zenity"

	"github.com/Adine07/ImageCompressor/internal/compressor"
)

// version is injected at build time via -ldflags "-X main.version=v1.0.0".
var version = "dev"

type langStrings struct {
	windowTitle      string
	subtitle         string
	themeLabel       string
	themeLight       string
	themeDark        string
	langLabel        string
	dropHint         string
	sourcesSelected  string
	pickFiles        string
	pickFolder       string
	reset            string
	scanSubfolders   string
	targetMaxMB      string
	minQuality       string
	modeOutputDir    string
	modeInPlace      string
	outputFolder     string
	browse           string
	startCompress    string
	cancel           string
	cancelling       string
	ready            string
	processing       string
	doneSummary      string
	emptyTitle       string
	emptyMsg         string
	invalidMaxMB     string
	invalidMinQ      string
	emptyOutDir      string
	confirmTitle     string
	confirmMsg       string
	headers          []string
	gpsPreserved     string
	gpsExifNoGPS     string
	gpsEmpty         string
	statusSkipped    string
	statusOK         string
}

var translations = map[string]langStrings{
	"en": {
		windowTitle:     "ImageCompressor — Keep EXIF & GPS Metadata",
		subtitle:        "Compress images above the size limit (default < 2 MB) while preserving EXIF & GPS metadata.",
		themeLabel:      "Theme:",
		themeLight:      "Light",
		themeDark:       "Dark",
		langLabel:       "Language:",
		dropHint:        "Drag & drop image files or folders here, or choose below:",
		sourcesSelected: "%d source(s) selected (%d image file(s) detected)",
		pickFiles:       "Select Files...",
		pickFolder:      "Select Folder...",
		reset:           "Reset",
		scanSubfolders:  "Scan Subfolders",
		targetMaxMB:     "Max Size (MB):",
		minQuality:      "Min JPEG Quality:",
		modeOutputDir:   "Save to Output Folder",
		modeInPlace:     "Overwrite Originals (In-Place)",
		outputFolder:    "Output Folder:",
		browse:          "Browse...",
		startCompress:   "Start Compression",
		cancel:          "Cancel",
		cancelling:      "Cancelling...",
		ready:           "Ready.",
		processing:      "Processing %d/%d...",
		doneSummary:     "Done: %d compressed, %d skipped (already <= limit), %d error(s).",
		emptyTitle:      "No Images",
		emptyMsg:        "Please select at least 1 image file or folder.",
		invalidMaxMB:    "Invalid Max Size (MB) value.",
		invalidMinQ:     "Min Quality must be between 20 and 95.",
		emptyOutDir:     "Output folder cannot be empty.",
		confirmTitle:    "Confirm In-Place Overwrite",
		confirmMsg:      "%d file(s) will be checked and files above %.2f MB will be overwritten directly. Continue?",
		headers:         []string{"File", "Before", "After", "Saved", "EXIF GPS", "Status"},
		gpsPreserved:    "Preserved",
		gpsExifNoGPS:    "EXIF (No GPS)",
		gpsEmpty:        "None",
		statusSkipped:   "Skipped (<= limit)",
		statusOK:        "OK (Q=%d, %d%%)",
	},
	"id": {
		windowTitle:     "ImageCompressor — Jaga Metadata EXIF & GPS",
		subtitle:        "Kompres foto di atas batas ukuran (default < 2 MB) tanpa menghapus metadata EXIF & GPS.",
		themeLabel:      "Tema:",
		themeLight:      "Terang",
		themeDark:       "Gelap",
		langLabel:       "Bahasa:",
		dropHint:        "Tarik & lepas file/folder ke jendela ini, atau pilih lewat tombol di bawah:",
		sourcesSelected: "%d sumber dipilih (%d file gambar terdeteksi)",
		pickFiles:       "Pilih File...",
		pickFolder:      "Pilih Folder...",
		reset:           "Reset",
		scanSubfolders:  "Scan Subfolder",
		targetMaxMB:     "Target Max (MB):",
		minQuality:      "Min Quality JPEG:",
		modeOutputDir:   "Simpan ke Folder Output",
		modeInPlace:     "Timpa File Asli (In-Place)",
		outputFolder:    "Folder Output:",
		browse:          "Browse...",
		startCompress:   "Mulai Kompres",
		cancel:          "Batal",
		cancelling:      "Membatalkan...",
		ready:           "Siap.",
		processing:      "Memproses %d/%d...",
		doneSummary:     "Selesai: %d dikompres, %d di-skip (sudah <= batas), %d error.",
		emptyTitle:      "Kosong",
		emptyMsg:        "Pilih minimal 1 file atau folder berisi gambar.",
		invalidMaxMB:    "Target Maksimal (MB) tidak valid.",
		invalidMinQ:     "Min Quality harus antara 20 dan 95.",
		emptyOutDir:     "Folder output tidak boleh kosong.",
		confirmTitle:    "Konfirmasi Timpa Asli",
		confirmMsg:      "%d file akan diperiksa dan file di atas %.2f MB akan ditimpa langsung. Lanjutkan?",
		headers:         []string{"File", "Awal", "Akhir", "Hemat", "EXIF GPS", "Status"},
		gpsPreserved:    "Terjaga",
		gpsExifNoGPS:    "EXIF (No GPS)",
		gpsEmpty:        "Kosong",
		statusSkipped:   "Skip (sudah <= batas)",
		statusOK:        "OK (Q=%d, %d%%)",
	},
}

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
	a.Settings().SetTheme(theme.LightTheme())

	currentLang := "en"
	tr := func() langStrings {
		return translations[currentLang]
	}

	w := a.NewWindow(fmt.Sprintf("%s (%s)", tr().windowTitle, version))
	w.Resize(fyne.NewSize(940, 660))

	var (
		mu            sync.Mutex
		selectedPaths []string
		rows          []tableRow
		cancelFlag    atomic.Bool
		running       atomic.Bool
	)

	homeDir, _ := os.UserHomeDir()
	defaultOut := filepath.Join(homeDir, "Pictures", "Compressed")

	titleLabel := widget.NewLabelWithStyle(
		fmt.Sprintf("ImageCompressor %s", version),
		fyne.TextAlignLeading,
		fyne.TextStyle{Bold: true},
	)
	subLabel := widget.NewLabel(tr().subtitle)
	themeTextLabel := widget.NewLabel(tr().themeLabel)
	langTextLabel := widget.NewLabel(tr().langLabel)

	inputInfo := widget.NewLabel(tr().dropHint)
	recursiveChk := widget.NewCheck(tr().scanSubfolders, nil)
	recursiveChk.SetChecked(true)

	maxMBLabel := widget.NewLabel(tr().targetMaxMB)
	maxMBEntry := widget.NewEntry()
	maxMBEntry.SetText("2.00")

	minQualLabel := widget.NewLabel(tr().minQuality)
	minQualEntry := widget.NewEntry()
	minQualEntry.SetText("60")

	outFolderLabel := widget.NewLabel(tr().outputFolder)
	outDirEntry := widget.NewEntry()
	outDirEntry.SetText(defaultOut)

	browseOutBtn := widget.NewButton(tr().browse, func() {
		go func() {
			dir, err := zenity.SelectFile(zenity.Title(tr().outputFolder), zenity.Directory())
			if err == nil && dir != "" {
				fyne.Do(func() {
					outDirEntry.SetText(dir)
				})
			}
		}()
	})

	isInPlaceMode := false
	modeRadio := widget.NewRadioGroup([]string{tr().modeOutputDir, tr().modeInPlace}, func(val string) {
		isInPlaceMode = (val == translations["en"].modeInPlace || val == translations["id"].modeInPlace)
		if isInPlaceMode {
			outDirEntry.Disable()
			browseOutBtn.Disable()
		} else {
			outDirEntry.Enable()
			browseOutBtn.Enable()
		}
	})
	modeRadio.SetSelected(tr().modeOutputDir)
	modeRadio.Horizontal = true

	progressBar := widget.NewProgressBar()
	statusFooter := widget.NewLabel(tr().ready)

	resultsTable := widget.NewTable(
		func() (int, int) {
			mu.Lock()
			defer mu.Unlock()
			return len(rows) + 1, 6
		},
		func() fyne.CanvasObject {
			return widget.NewLabel("Template")
		},
		func(id widget.TableCellID, obj fyne.CanvasObject) {
			lbl := obj.(*widget.Label)
			if id.Row == 0 {
				lbl.TextStyle = fyne.TextStyle{Bold: true}
				lbl.SetText(tr().headers[id.Col])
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
	resultsTable.SetColumnWidth(0, 290)
	resultsTable.SetColumnWidth(1, 90)
	resultsTable.SetColumnWidth(2, 90)
	resultsTable.SetColumnWidth(3, 80)
	resultsTable.SetColumnWidth(4, 120)
	resultsTable.SetColumnWidth(5, 200)

	refreshInputLabel := func() {
		mu.Lock()
		pathsCopy := append([]string(nil), selectedPaths...)
		mu.Unlock()
		if len(pathsCopy) == 0 {
			inputInfo.SetText(tr().dropHint)
			return
		}
		imgs, _ := compressor.CollectImages(pathsCopy, recursiveChk.Checked)
		inputInfo.SetText(fmt.Sprintf(tr().sourcesSelected, len(pathsCopy), len(imgs)))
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

	pickFileBtn := widget.NewButton(tr().pickFiles, func() {
		go func() {
			paths, err := zenity.SelectFileMultiple(
				zenity.Title(tr().pickFiles),
				zenity.FileFilter{
					Name:     "Images",
					Patterns: []string{"*.jpg", "*.jpeg", "*.png", "*.webp"},
					CaseFold: true,
				},
			)
			if err == nil && len(paths) > 0 {
				fyne.Do(func() {
					mu.Lock()
					selectedPaths = append(selectedPaths, paths...)
					mu.Unlock()
					refreshInputLabel()
				})
			}
		}()
	})

	pickFolderBtn := widget.NewButton(tr().pickFolder, func() {
		go func() {
			dir, err := zenity.SelectFile(zenity.Title(tr().pickFolder), zenity.Directory())
			if err == nil && dir != "" {
				fyne.Do(func() {
					mu.Lock()
					selectedPaths = append(selectedPaths, dir)
					mu.Unlock()
					refreshInputLabel()
				})
			}
		}()
	})

	clearBtn := widget.NewButton(tr().reset, func() {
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
		statusFooter.SetText(tr().ready)
	})

	var startBtn, cancelBtn *widget.Button
	var themeSelect *widget.Select

	applyLanguage := func(lang string) {
		currentLang = lang
		s := tr()
		w.SetTitle(fmt.Sprintf("%s (%s)", s.windowTitle, version))
		subLabel.SetText(s.subtitle)
		themeTextLabel.SetText(s.themeLabel)
		langTextLabel.SetText(s.langLabel)
		pickFileBtn.SetText(s.pickFiles)
		pickFolderBtn.SetText(s.pickFolder)
		clearBtn.SetText(s.reset)
		recursiveChk.SetText(s.scanSubfolders)
		maxMBLabel.SetText(s.targetMaxMB)
		minQualLabel.SetText(s.minQuality)
		outFolderLabel.SetText(s.outputFolder)
		browseOutBtn.SetText(s.browse)
		if startBtn != nil {
			startBtn.SetText(s.startCompress)
		}
		if cancelBtn != nil {
			cancelBtn.SetText(s.cancel)
		}

		isDark := themeSelect != nil && (themeSelect.Selected == translations["en"].themeDark || themeSelect.Selected == translations["id"].themeDark)
		if themeSelect != nil {
			themeSelect.Options = []string{s.themeLight, s.themeDark}
			if isDark {
				themeSelect.Selected = s.themeDark
			} else {
				themeSelect.Selected = s.themeLight
			}
			themeSelect.Refresh()
		}

		modeRadio.Options = []string{s.modeOutputDir, s.modeInPlace}
		if isInPlaceMode {
			modeRadio.SetSelected(s.modeInPlace)
		} else {
			modeRadio.SetSelected(s.modeOutputDir)
		}
		modeRadio.Refresh()

		refreshInputLabel()
		resultsTable.Refresh()
		if !running.Load() {
			statusFooter.SetText(s.ready)
		}
	}

	themeSelect = widget.NewSelect([]string{tr().themeLight, tr().themeDark}, func(selected string) {
		if selected == translations["en"].themeDark || selected == translations["id"].themeDark {
			a.Settings().SetTheme(theme.DarkTheme())
		} else {
			a.Settings().SetTheme(theme.LightTheme())
		}
	})
	themeSelect.Selected = tr().themeLight

	langSelect := widget.NewSelect([]string{"English", "Bahasa Indonesia"}, func(selected string) {
		if selected == "Bahasa Indonesia" {
			applyLanguage("id")
		} else {
			applyLanguage("en")
		}
	})
	langSelect.Selected = "English"

	runCompression := func(imgs []string, maxBytes int64, minQ int, inPlace bool, outDir string) {
		running.Store(true)
		cancelFlag.Store(false)
		startBtn.Hide()
		cancelBtn.Show()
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

				s := tr()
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

				gpsLabel := s.gpsEmpty
				if res.HasGPS {
					gpsLabel = s.gpsPreserved
				} else if res.HasExif {
					gpsLabel = s.gpsExifNoGPS
				}

				statusText := res.Message
				if res.Status == compressor.StatusCompressed {
					statusText = fmt.Sprintf(s.statusOK, res.QualityUsed, int(res.ScaleUsed*100))
				} else if res.Status == compressor.StatusSkipped {
					statusText = s.statusSkipped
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
					statusFooter.SetText(fmt.Sprintf(tr().processing, i+1, total))
				})
			}

			fyne.Do(func() {
				running.Store(false)
				cancelBtn.Hide()
				startBtn.Show()
				pickFileBtn.Enable()
				pickFolderBtn.Enable()
				clearBtn.Enable()
				statusFooter.SetText(fmt.Sprintf(tr().doneSummary, compressed, skipped, errCount))
			})
		}()
	}

	startBtn = widget.NewButtonWithIcon(tr().startCompress, theme.MediaPlayIcon(), func() {
		s := tr()
		mu.Lock()
		pathsCopy := append([]string(nil), selectedPaths...)
		mu.Unlock()

		imgs, _ := compressor.CollectImages(pathsCopy, recursiveChk.Checked)
		if len(imgs) == 0 {
			dialog.ShowInformation(s.emptyTitle, s.emptyMsg, w)
			return
		}

		maxMB, err := strconv.ParseFloat(strings.TrimSpace(maxMBEntry.Text), 64)
		if err != nil || maxMB <= 0 {
			dialog.ShowError(fmt.Errorf("%s", s.invalidMaxMB), w)
			return
		}
		minQ, err := strconv.Atoi(strings.TrimSpace(minQualEntry.Text))
		if err != nil || minQ < 20 || minQ > 95 {
			dialog.ShowError(fmt.Errorf("%s", s.invalidMinQ), w)
			return
		}

		maxBytes := int64(maxMB * 1024 * 1024)
		outDir := strings.TrimSpace(outDirEntry.Text)
		if !isInPlaceMode && outDir == "" {
			dialog.ShowError(fmt.Errorf("%s", s.emptyOutDir), w)
			return
		}

		if isInPlaceMode {
			dialog.ShowConfirm(
				s.confirmTitle,
				fmt.Sprintf(s.confirmMsg, len(imgs), maxMB),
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

	cancelBtn = widget.NewButtonWithIcon(tr().cancel, theme.CancelIcon(), func() {
		cancelFlag.Store(true)
		statusFooter.SetText(tr().cancelling)
	})
	cancelBtn.Importance = widget.DangerImportance
	cancelBtn.Hide()

	controlsBox := container.NewCenter(
		container.NewHBox(
			themeTextLabel,
			themeSelect,
			layout.NewSpacer(),
			langTextLabel,
			langSelect,
		),
	)
	topBar := container.NewBorder(nil, nil, container.NewVBox(titleLabel, subLabel), controlsBox)

	inputCard := widget.NewCard("", "", container.NewVBox(
		inputInfo,
		container.NewHBox(layout.NewSpacer(), pickFileBtn, pickFolderBtn, clearBtn, recursiveChk, layout.NewSpacer()),
	))

	limitRow := container.NewGridWithColumns(4,
		maxMBLabel,
		maxMBEntry,
		minQualLabel,
		minQualEntry,
	)
	outRow := container.NewBorder(nil, nil, outFolderLabel, browseOutBtn, outDirEntry)
	settingsCard := widget.NewCard("", "", container.NewVBox(limitRow, modeRadio, outRow))

	actionRow := container.NewBorder(nil, nil, nil, container.NewHBox(startBtn, cancelBtn), progressBar)

	content := container.NewBorder(
		container.NewVBox(topBar, inputCard, settingsCard, actionRow),
		statusFooter,
		nil,
		nil,
		resultsTable,
	)

	w.SetContent(container.NewPadded(content))
	w.ShowAndRun()
}
