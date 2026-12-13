package extract

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"time"
)

// defaultHatchzipBin is used when no custom HatchZip binary path is configured.
const defaultHatchzipBin = "hatchzip"

func (e *Extractor) hatchzipBin() string {
	if e.HatchzipBin != "" {
		return e.HatchzipBin
	}
	return defaultHatchzipBin
}

// extractHatchzip extracts a ZIP archive with the HatchZip CLI. HatchZip
// unpacks in place — shrinking and consuming the source archive as files are
// written — so peak disk usage is close to the size of the extracted output
// rather than output plus archive.
//
// This is a fully isolated backend: it never falls back to the built-in
// extractor. Any failure (missing binary, non-zero exit, cancelled/interrupted
// run) is returned to the caller's error-handling workflow.
func (e *Extractor) extractHatchzip(src, destDir string, progress Progress) error {
	bin := e.hatchzipBin()
	if _, err := exec.LookPath(bin); err != nil {
		return fmt.Errorf("hatchzip unavailable (%s): %w", bin, err)
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return err
	}

	totalBytes := zipTotalUncompressed(src)

	// -y skips the interactive confirmation, which HatchZip requires when it
	// is not attached to a terminal (we run via pipes).
	cmd := exec.Command(bin, "extract", src, "-o", destDir, "--yes")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("hatchzip extract failed: %w", err)
	}

	// Drain both pipes so the child can never block on a full buffer.
	go drain(stdout)
	go drain(stderr)

	// Live progress is derived from the output directory as it grows; we
	// never fabricate percentages. The outer progress closure throttles the
	// resulting updates.
	stop := make(chan struct{})
	doneTracker := make(chan struct{})
	go func() {
		defer close(doneTracker)
		ticker := time.NewTicker(300 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				reportDirFromOutput(destDir, totalBytes, progress)
			}
		}
	}()

	err = cmd.Wait()
	close(stop)
	<-doneTracker

	if err != nil {
		e.log("hatchzip extract failed, cleaning up state (%v)", err)
		cleanupHatchzipState(src, destDir)
		return fmt.Errorf("hatchzip extract failed: %w", err)
	}
	if progress != nil {
		progress(Info{Total: 100, Done: 100, Percent: 100,
			BytesTotal: totalBytes, BytesDone: totalBytes})
	}
	return nil
}

// drain reads an io.Reader to EOF, discarding data.
func drain(r io.Reader) {
	buf := make([]byte, 16*1024)
	for {
		if _, err := r.Read(buf); err != nil {
			return
		}
	}
}

// zipTotalUncompressed sums the uncompressed sizes of all entries in a ZIP
// archive. Returns 0 when the archive cannot be read (progress then degrades
// to an indeterminate form).
func zipTotalUncompressed(src string) int64 {
	r, err := zip.OpenReader(src)
	if err != nil {
		return 0
	}
	defer r.Close()
	var total int64
	for _, f := range r.File {
		total += int64(f.UncompressedSize64)
	}
	return total
}

// dirBytes sums the sizes of all regular files under dir.
func dirBytes(dir string) int64 {
	var size int64
	_ = filepath.Walk(dir, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			size += info.Size()
		}
		return nil
	})
	return size
}

// reportDirFromOutput reports progress based on how many bytes have been
// materialized in the output directory versus the archive's expected
// uncompressed size.
func reportDirFromOutput(destDir string, totalBytes int64, progress Progress) {
	if progress == nil {
		return
	}
	done := dirBytes(destDir)
	if totalBytes <= 0 {
		progress(Info{Done: 0, Total: 100})
		return
	}
	pct := bytePercent(done, totalBytes)
	if pct > 100 {
		pct = 100
	}
	progress(Info{Total: 100, Done: int(pct), Percent: pct,
		BytesTotal: totalBytes, BytesDone: done})
}

// cleanupHatchzipState removes the resume/state artifacts HatchZip writes next
// to the archive and in the output folder after a failed run, so no stale
// progress can be picked up later. Best-effort.
func cleanupHatchzipState(src, destDir string) {
	for _, c := range []string{
		src + ".hatchzip",
		src + ".hatchzip.json",
		filepath.Join(destDir, "hatchzip-damaged-entries.txt"),
	} {
		_ = os.Remove(c)
	}
}
