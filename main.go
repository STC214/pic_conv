package main

import (
	_ "embed"
	"fmt"
	"image"
	"image/jpeg"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	_ "image/gif"
	_ "image/png"

	"fyne.io/fyne/v2"
	"fyne.io/fyne/v2/app"
	"fyne.io/fyne/v2/container"
	"fyne.io/fyne/v2/data/binding"
	"fyne.io/fyne/v2/dialog"
	"fyne.io/fyne/v2/driver/desktop"
	"fyne.io/fyne/v2/storage"
	"fyne.io/fyne/v2/theme"
	"fyne.io/fyne/v2/widget"
	"github.com/gen2brain/avif"
	"golang.org/x/image/bmp"
	"golang.org/x/image/tiff"
	"golang.org/x/image/webp"
)

var supportedExt = map[string]struct{}{
	".jpg":  {},
	".jpeg": {},
	".png":  {},
	".gif":  {},
	".bmp":  {},
	".tif":  {},
	".tiff": {},
	".webp": {},
	".avif": {},
}

//go:embed assets/icon_square.png
var appIconPNG []byte

var appIcon = &fyne.StaticResource{
	StaticName:    "icon_square.png",
	StaticContent: appIconPNG,
}

type convertStats struct {
	Total          int
	Success        int
	Failed         int
	Skipped        int
	Deleted        int
	DeleteFailed   int
	CleanupDeleted int
	CleanupFailed  int
}

type convertResult struct {
	status string
	dst    string
	err    error
}

type uiLogger struct {
	mu        sync.Mutex
	lines     []string
	max       int
	text      binding.String
	dirty     bool
	lastFlush time.Time
	minGap    time.Duration
}

func newUILogger(text binding.String, max int) *uiLogger {
	return &uiLogger{
		lines:  make([]string, 0, max),
		max:    max,
		text:   text,
		minGap: 120 * time.Millisecond,
	}
}

func (l *uiLogger) add(msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	line := fmt.Sprintf("[%s] %s", time.Now().Format("15:04:05"), msg)
	l.lines = append([]string{line}, l.lines...)
	if len(l.lines) > l.max {
		l.lines = l.lines[:l.max]
	}
	l.dirty = true
	if time.Since(l.lastFlush) >= l.minGap {
		l.flushLocked()
	}
}

func (l *uiLogger) clear() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.lines = l.lines[:0]
	l.dirty = false
	l.lastFlush = time.Now()
	_ = l.text.Set("")
}

func (l *uiLogger) flush() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.dirty {
		return
	}
	l.flushLocked()
}

func (l *uiLogger) flushLocked() {
	_ = l.text.Set(strings.Join(l.lines, "\n"))
	l.dirty = false
	l.lastFlush = time.Now()
}

func main() {
	workingDir := ensureWorkingDirAtExe()
	if workingDir == "" {
		if wd, err := os.Getwd(); err == nil {
			workingDir = wd
		} else {
			workingDir = "."
		}
	}

	a := app.NewWithID("pic.conv")
	a.Settings().SetTheme(theme.DarkTheme())
	a.SetIcon(appIcon)
	savedWindowState := loadWindowState()

	w := a.NewWindow("Pic Conv - 图片转 JPG")
	w.SetIcon(appIcon)
	w.Resize(fyne.NewSize(980, 700))
	applyWindowState(w, savedWindowState)

	if desk, ok := a.(desktop.App); ok {
		showItem := fyne.NewMenuItem("显示窗口", func() {
			w.Show()
			w.RequestFocus()
		})
		quitItem := fyne.NewMenuItem("退出", func() {
			saveWindowState(w)
			a.Quit()
		})
		tray := fyne.NewMenu("Pic Conv", showItem, fyne.NewMenuItemSeparator(), quitItem)
		desk.SetSystemTrayMenu(tray)
		desk.SetSystemTrayIcon(appIcon)
	}

	pathBind := binding.NewString()
	_ = pathBind.Set(workingDir)

	statusBind := binding.NewString()
	_ = statusBind.Set("待开始")

	statsBind := binding.NewString()
	_ = statsBind.Set("总计 0 | 成功 0 | 跳过 0 | 失败 0 | 删除 0 | 清理 0")

	logBind := binding.NewString()
	_ = logBind.Set("")
	logger := newUILogger(logBind, 400)
	go func() {
		ticker := time.NewTicker(150 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			logger.flush()
		}
	}()

	progressBind := binding.NewFloat()
	_ = progressBind.Set(0)

	pathLabel := widget.NewLabelWithData(pathBind)
	pathLabel.Wrapping = fyne.TextWrapBreak
	pathLabel.Alignment = fyne.TextAlignCenter

	statusLabel := widget.NewLabelWithData(statusBind)
	statusLabel.Alignment = fyne.TextAlignCenter
	statsLabel := widget.NewLabelWithData(statsBind)
	statsLabel.Alignment = fyne.TextAlignCenter
	progressBar := widget.NewProgressBarWithData(progressBind)
	progressBar.TextFormatter = func() string {
		v, err := progressBind.Get()
		if err != nil {
			return ""
		}
		return fmt.Sprintf("%.1f%%", v*100)
	}

	deleteOriginalCheck := widget.NewCheck("转换成功后删除原图（谨慎）", nil)
	deleteOriginalCheck.SetChecked(true)

	logLabel := widget.NewLabelWithData(logBind)
	logLabel.Wrapping = fyne.TextWrapBreak
	logLabel.Alignment = fyne.TextAlignCenter
	logScroll := container.NewVScroll(logLabel)
	logScroll.SetMinSize(fyne.NewSize(0, 320))

	var running atomic.Bool

	var startButton *widget.Button
	var selectFolderButton *widget.Button

	selectFolderButton = widget.NewButtonWithIcon("选择目录", theme.FolderOpenIcon(), func() {
		folderDialog := dialog.NewFolderOpen(func(uri fyne.ListableURI, err error) {
			if err != nil {
				logger.add("选择目录失败: " + err.Error())
				return
			}
			if uri == nil {
				logger.add("已取消选择目录。")
				return
			}
			root := uri.Path()
			_ = pathBind.Set(root)
			logger.add("已设置目录: " + root)
		}, w)
		setFolderDialogLocation(folderDialog, mustGetString(pathBind))
		folderDialog.Show()
	})

	startButton = widget.NewButtonWithIcon("一键转换", theme.ConfirmIcon(), func() {
		if running.Load() {
			logger.add("任务仍在执行，请等待完成。")
			return
		}
		root := mustGetString(pathBind)
		if root == "" {
			logger.add("目录为空，请先设置目录。")
			return
		}

		info, err := os.Stat(root)
		if err != nil || !info.IsDir() {
			logger.add("目录无效，请先设置有效目录。")
			return
		}

		if !running.CompareAndSwap(false, true) {
			logger.add("已有任务在执行。")
			return
		}
		deleteOriginal := deleteOriginalCheck.Checked

		startButton.Disable()
		selectFolderButton.Disable()
		deleteOriginalCheck.Disable()
		_ = statusBind.Set("扫描目录并开始转换...")
		_ = progressBind.Set(0)
		_ = statsBind.Set("总计 0 | 成功 0 | 跳过 0 | 失败 0 | 删除 0 | 清理 0")
		logger.add("开始转换: " + root)

		go func() {
			defer running.Store(false)
			defer startButton.Enable()
			defer selectFolderButton.Enable()
			defer deleteOriginalCheck.Enable()

			var lastUIUpdate atomic.Int64
			stats, err := convertAll(root, deleteOriginal, logger.add, func(done, total int) {
				if total == 0 {
					_ = progressBind.Set(0)
					return
				}
				now := time.Now().UnixMilli()
				last := lastUIUpdate.Load()
				if done != total && now-last < 100 {
					return
				}
				if done != total && !lastUIUpdate.CompareAndSwap(last, now) {
					return
				}
				_ = progressBind.Set(float64(done) / float64(total))
				_ = statusBind.Set(fmt.Sprintf("处理中... %d/%d", done, total))
			})
			if err != nil {
				_ = statusBind.Set("执行失败")
				logger.add("转换失败: " + err.Error())
				return
			}

			_ = statusBind.Set("执行完成")
			_ = statsBind.Set(fmt.Sprintf(
				"总计 %d | 成功 %d | 跳过 %d | 失败 %d | 删除 %d | 删除失败 %d | 清理 %d | 清理失败 %d",
				stats.Total, stats.Success, stats.Skipped, stats.Failed, stats.Deleted, stats.DeleteFailed, stats.CleanupDeleted, stats.CleanupFailed,
			))
			logger.add(fmt.Sprintf(
				"转换完成: 总计 %d, 成功 %d, 跳过 %d, 失败 %d, 删除 %d, 删除失败 %d, 清理 %d, 清理失败 %d",
				stats.Total, stats.Success, stats.Skipped, stats.Failed, stats.Deleted, stats.DeleteFailed, stats.CleanupDeleted, stats.CleanupFailed,
			))
		}()
	})

	clearLogButton := widget.NewButtonWithIcon("清空日志", theme.ContentClearIcon(), func() {
		logger.clear()
	})

	currentDirLabel := widget.NewLabel("当前目录:")
	currentDirLabel.Alignment = fyne.TextAlignCenter

	controlCard := widget.NewCard("", "", container.NewVBox(
		currentDirLabel,
		pathLabel,
		deleteOriginalCheck,
		container.NewGridWithColumns(3, selectFolderButton, startButton, clearLogButton),
	))

	statusCard := widget.NewCard("运行状态", "", container.NewVBox(
		statusLabel,
		statsLabel,
		progressBar,
	))

	logCard := widget.NewCard("处理日志", "最新消息会显示在最上方", logScroll)

	body := container.NewVBox(controlCard, statusCard, logCard)

	content := container.NewPadded(body)
	w.SetContent(content)
	w.SetCloseIntercept(func() {
		saveWindowState(w)
		a.Quit()
	})
	w.ShowAndRun()
}

func ensureWorkingDirAtExe() string {
	exePath, err := os.Executable()
	if err != nil {
		log.Printf("获取可执行文件路径失败: %v", err)
		return ""
	}
	realPath, err := filepath.EvalSymlinks(exePath)
	if err == nil {
		exePath = realPath
	}
	exeDir := filepath.Dir(exePath)
	if err := os.Chdir(exeDir); err != nil {
		log.Printf("切换工作目录失败: %v", err)
		return ""
	}
	return exeDir
}

func mustGetString(b binding.String) string {
	v, err := b.Get()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(v)
}

func setFolderDialogLocation(d *dialog.FileDialog, dir string) {
	if dir == "" {
		return
	}
	uri := storage.NewFileURI(dir)
	lister, err := storage.ListerForURI(uri)
	if err != nil {
		return
	}
	d.SetLocation(lister)
}

func convertAll(root string, deleteOriginal bool, logger func(string), progress func(done, total int)) (convertStats, error) {
	files, err := collectImages(root)
	if err != nil {
		return convertStats{}, err
	}

	total := len(files)
	stats := convertStats{Total: total}
	if total == 0 {
		progress(0, 0)
		logger("未找到可处理图片。")
		return stats, nil
	}

	progress(0, total)

	workerCount := runtime.NumCPU()
	if workerCount > 4 {
		workerCount = workerCount / 2
	}
	if workerCount > 6 {
		workerCount = 6
	}
	if workerCount < 2 {
		workerCount = 2
	}

	jobs := make(chan string)
	var wg sync.WaitGroup
	var done atomic.Int64
	var statMu sync.Mutex

	for i := 0; i < workerCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for src := range jobs {
				result := convertOne(src, deleteOriginal)
				statMu.Lock()
				switch result.status {
				case "ok":
					stats.Success++
				case "ok_deleted":
					stats.Success++
					stats.Deleted++
				case "ok_delete_failed":
					stats.Success++
					stats.DeleteFailed++
				case "skip":
					stats.Skipped++
				default:
					stats.Failed++
				}
				statMu.Unlock()

				cur := int(done.Add(1))
				switch result.status {
				case "err":
					logger(fmt.Sprintf("失败: %s (%s)", src, result.err))
				case "ok_delete_failed":
					logger(fmt.Sprintf("转换成功但删除原图失败: %s (%s)", src, result.err))
				default:
					if cur%25 == 0 || cur == total {
						logger(fmt.Sprintf("进度: %d/%d", cur, total))
					}
				}

				progress(cur, total)
			}
		}()
	}

	for _, f := range files {
		jobs <- f
	}
	close(jobs)
	wg.Wait()

	progress(total, total)

	logger("开始清理非 JPG 图片")
	cleanupDeleted, cleanupFailed, err := deleteNonJPGImages(root, logger)
	stats.CleanupDeleted = cleanupDeleted
	stats.CleanupFailed = cleanupFailed
	if err != nil {
		return stats, err
	}

	return stats, nil
}

func collectImages(root string) ([]string, error) {
	images := make([]string, 0, 128)
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if _, ok := supportedExt[ext]; ok {
			images = append(images, path)
		}
		return nil
	})
	return images, err
}

func deleteNonJPGImages(root string, logger func(string)) (int, int, error) {
	deleted := 0
	failed := 0
	candidates := 0

	err := filepath.WalkDir(root, func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			return nil
		}

		ext := strings.ToLower(filepath.Ext(path))
		if ext == ".jpg" || ext == ".jpeg" {
			return nil
		}
		if _, ok := supportedExt[ext]; !ok {
			return nil
		}
		candidates++

		if err := os.Remove(path); err != nil {
			failed++
			logger(fmt.Sprintf("删除非 JPG 图片失败: %s (%v)", path, err))
			return nil
		}

		deleted++
		if deleted%25 == 0 {
			logger(fmt.Sprintf("非 JPG 清理进度: %d", deleted))
		}
		return nil
	})

	if candidates == 0 {
		logger("未发现需要清理的非 JPG 图片")
	}

	return deleted, failed, err
}

func convertOne(src string, deleteOriginal bool) convertResult {
	ext := strings.ToLower(filepath.Ext(src))
	if ext == ".jpg" || ext == ".jpeg" {
		return convertResult{status: "skip"}
	}

	img, err := decodeImage(src, ext)
	if err != nil {
		return convertResult{status: "err", err: err}
	}

	dst := strings.TrimSuffix(src, filepath.Ext(src)) + ".jpg"
	if _, err := os.Stat(dst); err == nil {
		dst = strings.TrimSuffix(src, filepath.Ext(src)) + "_converted.jpg"
	}

	out, err := os.Create(dst)
	if err != nil {
		return convertResult{status: "err", err: err}
	}

	if err := jpeg.Encode(out, img, &jpeg.Options{Quality: 95}); err != nil {
		_ = out.Close()
		_ = os.Remove(dst)
		return convertResult{status: "err", err: err}
	}
	if err := out.Close(); err != nil {
		return convertResult{status: "err", err: err}
	}

	if !deleteOriginal {
		return convertResult{status: "ok", dst: dst}
	}

	if err := os.Remove(src); err != nil {
		return convertResult{status: "ok_delete_failed", dst: dst, err: err}
	}

	return convertResult{status: "ok_deleted", dst: dst}
}

func decodeImage(path, ext string) (image.Image, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	switch ext {
	case ".webp":
		return webp.Decode(f)
	case ".avif":
		return avif.Decode(f)
	case ".bmp":
		return bmp.Decode(f)
	case ".tif", ".tiff":
		return tiff.Decode(f)
	default:
		img, _, err := image.Decode(f)
		return img, err
	}
}

func init() {
	log.SetFlags(log.LstdFlags | log.Lshortfile)
}
