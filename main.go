package main

import (
	"crypto/md5"
	"encoding/csv"
	"fmt"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/filemax/filemax/pkg/termui"
)

// FileInfo holds information about a file
type FileInfo struct {
	Path string
	Size int64
	Hash string
}

// Config holds all configuration options
type Config struct {
	Dir1          string
	Dir2          string
	Destination   string
	CleanMode     bool
	DryRun        bool
	Mode          string // "standard" or "cross-only"
	LogFile       string
	ActionLogFile string
}

// DuplicateFinder is the main struct for finding duplicates
type DuplicateFinder struct {
	config    Config
	fileMap   map[string][]FileInfo // hash -> list of files
	mu        sync.RWMutex
	stats     Stats
	csvWriter *csv.Writer
	csvFile   *os.File
	runID     string
}

// Stats holds processing statistics
type Stats struct {
	TotalFiles     int64
	DuplicateFiles int64
	ProcessedFiles int64
	TotalSize      int64
	DeletedSize    int64
}

func main() {
	config := parseArgs()

	if _, err := os.Stat(config.Dir1); os.IsNotExist(err) {
		log.Fatalf("Error: Directory '%s' does not exist", config.Dir1)
	}

	if config.Dir2 != "" {
		if _, err := os.Stat(config.Dir2); os.IsNotExist(err) {
			log.Fatalf("Error: Directory '%s' does not exist", config.Dir2)
		}
	} else {
		config.Dir2 = config.Dir1
	}

	logsDir := filepath.Dir(config.LogFile)
	if logsDir != "" && logsDir != "." {
		os.MkdirAll(logsDir, 0755)
	}

	runID := time.Now().Format("2006-01-02 15:04:05")

	csvFilePath := filepath.Join(logsDir, "duplicate_files.csv")
	csvFile, err := os.OpenFile(csvFilePath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatalf("Error opening CSV file: %v", err)
	}
	defer csvFile.Close()

	csvWriter := csv.NewWriter(csvFile)
	defer csvWriter.Flush()

	stat, _ := csvFile.Stat()
	if stat.Size() == 0 {
		if config.CleanMode {
			csvWriter.Write([]string{"Run Timestamp", "Deleted File", "Kept File", "Action", "Size (Bytes)", "Size (Human)"})
		} else {
			csvWriter.Write([]string{"Run Timestamp", "File Name", "Original Location", "Duplicate Location", "Size (Bytes)", "Size (Human)"})
		}
		csvWriter.Flush()
	}

	actionLogFile, err := os.OpenFile(config.ActionLogFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		log.Fatalf("Error opening action log file: %v", err)
	}
	defer actionLogFile.Close()

	actionLogger := log.New(actionLogFile, "", log.LstdFlags)
	actionLogger.Printf("Duplicate finder started at %s", runID)
	actionLogger.Printf("Run ID: %s", runID)

	if config.Dir1 != config.Dir2 {
		actionLogger.Println("Multi-directory mode - optimized behavior")
		actionLogger.Printf("  Directory 1 (priority): %s", config.Dir1)
		actionLogger.Printf("  Directory 2: %s", config.Dir2)
		actionLogger.Println("  Files from Directory 1 kept (higher priority)")
		if config.Mode == "cross-only" {
			actionLogger.Println("  Mode: Cross-only (only between directories - optimized)")
		}
	} else {
		actionLogger.Println("Single directory mode - standard cleaning")
		actionLogger.Printf("  Directory: %s", config.Dir1)
	}

	actionLogger.Printf("  Destination: %s", config.Destination)
	actionLogger.Printf("  Dry run: %v", config.DryRun)
	actionLogger.Printf("  Mode: %s", config.Mode)
	actionLogger.Printf("  Clean mode: %v", config.CleanMode)

	finder := &DuplicateFinder{
		config:    config,
		fileMap:   make(map[string][]FileInfo),
		csvWriter: csvWriter,
		csvFile:   csvFile,
		runID:     runID,
	}

	fmt.Println("\nCalculating directory sizes...")
	totalSize := getDirectorySize(config.Dir1)
	if config.Dir1 != config.Dir2 {
		totalSize += getDirectorySize(config.Dir2)
	}

	scanBox := termui.NewMatrixBox("DEDUPER v1.0")
	scanBox.Start("SCANNING FILES")

	startTime := time.Now()

	var totalFiles int64
	filepath.Walk(config.Dir1, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			totalFiles++
		}
		return nil
	})
	if config.Dir1 != config.Dir2 {
		filepath.Walk(config.Dir2, func(_ string, info os.FileInfo, err error) error {
			if err == nil && info != nil && !info.IsDir() {
				totalFiles++
			}
			return nil
		})
	}

	scanBox.UpdateTotal(totalFiles)
	scanBox.UpdateBytes(0, totalSize)

	finder.scanDirectoryWithUI(config.Dir1, config.Dir1 == config.Dir2, scanBox)

	if config.Dir1 != config.Dir2 {
		finder.scanDirectoryWithUI(config.Dir2, false, scanBox)
	}

	scanBox.Stop(true, fmt.Sprintf("SCANNED %d FILES", atomic.LoadInt64(&finder.stats.ProcessedFiles)))

	duplicates := finder.findDuplicates()

	scanDuration := time.Since(startTime)
	actionLogger.Printf("Scan completed in %.2f seconds", scanDuration.Seconds())

	finder.printDuplicates(duplicates)

	if !config.DryRun && len(duplicates) > 0 {
		operation := "MOVING DUPLICATES"
		if config.CleanMode {
			operation = "DELETING DUPLICATES"
		}

		processBox := termui.NewMatrixBox("DEDUPER v1.0")
		processBox.Start(operation)
		processBox.UpdateTotal(int64(len(duplicates)))

		if !config.CleanMode {
			os.MkdirAll(config.Destination, 0755)
		}

		processedCount, totalDupSize := finder.processDuplicatesWithUI(duplicates, config.CleanMode, processBox)

		var action string
		if config.CleanMode {
			action = fmt.Sprintf("DELETED %d FILES", processedCount)
			actionLogger.Printf("Process completed. Deleted %d duplicate files (%s)", processedCount, formatSize(totalDupSize))
		} else {
			action = fmt.Sprintf("MOVED %d FILES", processedCount)
			actionLogger.Printf("Process completed. Moved %d files (%s) to %s", processedCount, formatSize(totalDupSize), config.Destination)
		}
		processBox.Stop(true, action)
	} else if config.DryRun {
		fmt.Println("\nDry run mode - no files moved or deleted")
		actionLogger.Println("Dry run mode - no files moved or deleted")
	}

	fmt.Printf("\nCSV log saved to: %s\n", csvFilePath)
	fmt.Printf("Action logs saved to: %s\n", config.ActionLogFile)
	actionLogger.Printf("Duplicate finder completed at %s", time.Now().Format("2006-01-02 15:04:05"))
	fmt.Println("\nProcess completed.")
}

func parseArgs() Config {
	config := Config{
		Destination:   "dupes",
		LogFile:       "logs/app.log",
		ActionLogFile: "logs/actions.log",
		Mode:          "standard",
	}

	// Parse arguments manually (flag pkg doesn't support positional args well)
	args := os.Args[1:]

	for i := 0; i < len(args); i++ {
		arg := args[i]

		switch arg {
		case "--clean-mode":
			config.CleanMode = true
		case "--dry-run":
			config.DryRun = true
		case "--destination":
			if i+1 < len(args) {
				config.Destination = args[i+1]
				i++
			}
		case "--mode":
			if i+1 < len(args) {
				config.Mode = args[i+1]
				i++
			}
		case "--log":
			if i+1 < len(args) {
				config.LogFile = args[i+1]
				i++
			}
		case "--action-log":
			if i+1 < len(args) {
				config.ActionLogFile = args[i+1]
				i++
			}
		case "-h", "--help":
			printHelp()
			os.Exit(0)
		default:
			if !strings.HasPrefix(arg, "--") {
				if config.Dir1 == "" {
					config.Dir1 = arg
				} else if config.Dir2 == "" {
					config.Dir2 = arg
				}
			}
		}
	}

	if config.Dir1 == "" {
		fmt.Println("Error: Directory argument required")
		printHelp()
		os.Exit(1)
	}

	return config
}

func printHelp() {
	fmt.Println(`Usage: deduper [options] <dir1> [dir2]

Find duplicate files with proper single/multi mode behavior

Arguments:
  dir1                  Main directory to scan (required)
  dir2                  Second directory to scan (optional)

Options:
  --clean-mode          Delete duplicate files instead of moving them
  --dry-run             Show what would be done without actually moving/deleting files
  --destination PATH    Destination directory to move duplicates (default: dupes)
  --mode MODE           Mode: 'standard' or 'cross-only' (default: standard)
  --log PATH            Main log file path
  --action-log PATH     Action log file path
  -h, --help            Show this help message

Examples:
  deduper /path/to/dir                              # Single dir scan, move dupes
  deduper /path/to/dir --clean-mode                 # Single dir scan, delete dupes
  deduper /path/to/dir --dry-run                    # Preview what would happen
  deduper /path/to/dir /path/to/other              # Multi-dir scan (optimized)
  deduper /path/to/dir --clean-mode --dry-run       # Preview deletions`)
}

func getDirectorySize(path string) int64 {
	var total int64
	filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

func formatSize(bytes int64) string {
	if bytes == 0 {
		return "0 B"
	}
	sizes := []string{"B", "KB", "MB", "GB", "TB"}
	i := int(math.Floor(math.Log(float64(bytes)) / math.Log(1024)))
	if i >= len(sizes) {
		i = len(sizes) - 1
	}
	v := float64(bytes) / math.Pow(1024, float64(i))
	return fmt.Sprintf("%.1f %s", v, sizes[i])
}

func (f *DuplicateFinder) scanDirectoryWithUI(dir string, isDir1 bool, box *termui.MatrixBox) {
	var processed int64
	var bytesProcessed int64

	filepath.Walk(dir, func(path string, info os.FileInfo, err error) error {
		if err != nil || info == nil || info.IsDir() {
			return nil
		}

		hash := getFileHash(path)
		if hash != "" {
			f.mu.Lock()
			f.fileMap[hash] = append(f.fileMap[hash], FileInfo{
				Path: path,
				Size: info.Size(),
				Hash: hash,
			})
			f.mu.Unlock()
		}

		processed++
		bytesProcessed += info.Size()

		box.UpdateProcessed(processed)
		box.UpdateBytes(bytesProcessed, 0)
		box.UpdateCurrentItem(filepath.Base(path))

		return nil
	})

	atomic.AddInt64(&f.stats.ProcessedFiles, processed)
}

func getFileHash(filepath string) string {
	file, err := os.Open(filepath)
	if err != nil {
		return ""
	}
	defer file.Close()

	hash := md5.New()
	if _, err := io.Copy(hash, file); err != nil {
		return ""
	}

	return fmt.Sprintf("%x", hash.Sum(nil))
}

func (f *DuplicateFinder) findDuplicates() [][]string {
	var duplicates [][]string

	f.mu.RLock()
	defer f.mu.RUnlock()

	if f.config.Mode == "cross-only" && f.config.Dir1 != f.config.Dir2 {
		for _, files := range f.fileMap {
			var dir1Files, dir2Files []string
			for _, file := range files {
				if strings.HasPrefix(file.Path, f.config.Dir1) {
					dir1Files = append(dir1Files, file.Path)
				} else if strings.HasPrefix(file.Path, f.config.Dir2) {
					dir2Files = append(dir2Files, file.Path)
				}
			}
			if len(dir1Files) > 0 && len(dir2Files) > 0 {
				group := append(dir1Files, dir2Files...)
				duplicates = append(duplicates, group)
			}
		}
	} else {
		for _, files := range f.fileMap {
			if len(files) > 1 {
				var paths []string
				for _, file := range files {
					paths = append(paths, file.Path)
				}
				duplicates = append(duplicates, paths)
			}
		}
	}

	return duplicates
}

func (f *DuplicateFinder) printDuplicates(duplicates [][]string) {
	if len(duplicates) == 0 {
		fmt.Println("\nNo duplicates found.")
		return
	}

	fmt.Printf("\nFound %d duplicate groups:\n", len(duplicates))
	fmt.Println(strings.Repeat("=", 50))

	for i, group := range duplicates {
		fmt.Printf("\nGroup %d:\n", i+1)
		for _, path := range group {
			fmt.Printf("  %s\n", path)
		}
		fmt.Println(strings.Repeat("-", 30))
	}
}

func (f *DuplicateFinder) processDuplicatesWithUI(duplicates [][]string, deleteMode bool, box *termui.MatrixBox) (int, int64) {
	processedCount := 0
	totalSize := int64(0)
	var current int64

	for _, group := range duplicates {
		if len(group) < 2 {
			continue
		}

		var dir1Files, dir2Files []string
		for _, path := range group {
			if strings.HasPrefix(path, f.config.Dir1) {
				dir1Files = append(dir1Files, path)
			} else {
				dir2Files = append(dir2Files, path)
			}
		}

		var keptFile string
		var filesToProcess []string

		if len(dir1Files) > 0 && len(dir2Files) > 0 {
			// keep dir1 file in multi-dir mode
			keptFile = dir1Files[0]
			filesToProcess = dir2Files
		} else {
			keptFile = group[0]
			filesToProcess = group[1:]
		}

		for _, fileToProcess := range filesToProcess {
			info, err := os.Stat(fileToProcess)
			if err != nil {
				continue
			}
			fileSize := info.Size()

			current++
			box.UpdateProcessed(current)
			box.UpdateCurrentItem(filepath.Base(fileToProcess))

			if deleteMode {
				f.csvWriter.Write([]string{
					f.runID,
					fileToProcess,
					keptFile,
					"DELETED",
					fmt.Sprintf("%d", fileSize),
					formatSize(fileSize),
				})

				if err := os.Remove(fileToProcess); err != nil {
					log.Printf("Failed to delete %s: %v", fileToProcess, err)
				} else {
					processedCount++
					totalSize += fileSize
					log.Printf("DELETED: %s (%s) - kept: %s", fileToProcess, formatSize(fileSize), keptFile)
				}
			} else {
				fileName := filepath.Base(fileToProcess)
				destPath := filepath.Join(f.config.Destination, fileName)

				counter := 1
				for {
					if _, err := os.Stat(destPath); os.IsNotExist(err) {
						break
					}
					ext := filepath.Ext(fileName)
					name := strings.TrimSuffix(fileName, ext)
					destPath = filepath.Join(f.config.Destination, fmt.Sprintf("%s_%d%s", name, counter, ext))
					counter++
				}

				f.csvWriter.Write([]string{
					f.runID,
					fileName,
					filepath.Dir(keptFile),
					filepath.Dir(fileToProcess),
					fmt.Sprintf("%d", fileSize),
					formatSize(fileSize),
				})

				if err := os.Rename(fileToProcess, destPath); err != nil {
					log.Printf("Failed to move %s: %v", fileToProcess, err)
				} else {
					processedCount++
					totalSize += fileSize
					log.Printf("Moving %s (%s): %s -> %s", fileName, formatSize(fileSize), fileToProcess, destPath)
				}
			}
		}
	}

	f.csvWriter.Flush()
	return processedCount, totalSize
}
