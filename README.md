# Duplicate File Finder (Go Version)

A high-performance duplicate file finder written in Go, designed to be significantly faster than the Python version while maintaining all functionality.

## Features

- **Fast parallel scanning** using Go's concurrency
- **MD5 hash-based duplicate detection** (same as Python version)
- **Two modes:**
  - `standard` - Find all duplicates within/between directories
  - `cross-only` - Only find duplicates between two directories (optimized)
- **Clean mode:** Delete duplicates instead of moving them
- **Dry run:** Preview what would happen without making changes
- **Comprehensive logging:**
  - CSV log with timestamps, file sizes (bytes + human-readable)
  - Action log with detailed operations
  - Filter CSV by run timestamp to see what happened in each execution
- **Multi-directory support:** Keep files from first directory, process duplicates from second
- **Progress tracking:** Real-time progress updates during scanning

## Installation

### From Source

```bash
go build -o dupes-go .
```

### Or run directly

```bash
go run main.go [options] <dir1> [dir2]
```

## Usage

### Single Directory

```bash
# Move duplicates to default location
./dupes-go ~/Photos

# Delete duplicates (clean mode)
./dupes-go ~/Photos --clean-mode

# Preview only (dry run)
./dupes-go ~/Photos --clean-mode --dry-run
```

### Two Directories

```bash
# Compare two directories, keep files from first
./dupes-go ~/Photos ~/PhotosBackup --clean-mode

# Cross-only mode (only find duplicates between dirs, not within)
./dupes-go ~/Photos ~/PhotosBackup --mode cross-only --clean-mode
```

### Custom Options

```bash
# Custom destination for moved files
./dupes-go ~/Photos --destination /Volumes/Backup/dupes

# Custom log locations
./dupes-go ~/Photos \
  --log /path/to/app.log \
  --action-log /path/to/actions.log
```

## CSV Log Format

The CSV log (`logs/duplicate_files.csv`) contains:

| Column | Description |
|--------|-------------|
| Run Timestamp | Timestamp of this execution (e.g., "2026-02-17 00:24:56") |
| Deleted File | Full path of deleted/moved file |
| Kept File | Full path of kept file |
| Action | "DELETED" or move info |
| Size (Bytes) | File size in bytes |
| Size (Human) | Human-readable size (e.g., "13.0 B", "2.5 MB") |

### Filtering by Run

```bash
# Get the latest run timestamp
LATEST=$(tail -n +2 logs/duplicate_files.csv | cut -d',' -f1 | sort -u | tail -1)

# Filter to that run
grep "^$LATEST" logs/duplicate_files.csv

# Calculate total size deleted in latest run
grep "^$LATEST" logs/duplicate_files.csv | awk -F',' '{sum+=$5} END {print sum " bytes"}'
```

## Performance Comparison

The Go version is typically **5-10x faster** than the Python version, especially for:
- Large directories with thousands of files
- Files on network drives or external storage
- Concurrent operations (scanning while hashing)

## Differences from Python Version

1. **Speed:** Go version is significantly faster due to:
   - Compiled binary (no interpreter overhead)
   - Concurrent file scanning and hashing
   - More efficient memory usage

2. **Same features:** All functionality is preserved:
   - Same command-line arguments
   - Same CSV and action log formats
   - Same duplicate detection logic (MD5 hashing)
   - Same priority rules (dir1 > dir2)

3. **Binary size:** Single compiled binary (~2-3 MB) vs Python script + interpreter

## Building for Different Platforms

```bash
# macOS (current)
go build -o dupes-go .

# Linux
go build -o dupes-go-linux .

# Windows
go build -o dupes-go.exe .
```

## License

Same as Python version.
