package extract

import (
	"archive/tar"
	"compress/gzip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// mockHatchzipScript is a self-contained stand-in for the HatchZip CLI. It:
//   - records its argv to $MOCK_LOG (one argument per line), when set
//   - creates a marker file in the "-o" output dir when $MOCK_WRITE=1
//   - leaves a stale `$src.hatchzip` resume file when $MOCK_LEAVE_STATE=1
//   - exits with $MOCK_EXIT (default 0)
const mockHatchzipScript = `#!/bin/sh
if [ -n "$MOCK_LOG" ]; then
  : > "$MOCK_LOG"
  for a in "$@"; do printf '%s\n' "$a" >> "$MOCK_LOG"; done
fi
src=""; out=""; prev=""
for a in "$@"; do
  case "$a" in
    -o|--yes|-y|extract|x) ;;
    *)
      if [ "$prev" = "-o" ]; then out="$a"; elif [ -z "$src" ]; then src="$a"; fi
      ;;
  esac
  prev="$a"
done
if [ -n "$out" ] && [ "$MOCK_WRITE" = "1" ]; then
  mkdir -p "$out"
  : > "$out/mock.txt"
fi
if [ "$MOCK_LEAVE_STATE" = "1" ] && [ -n "$src" ]; then
  : > "$src.hatchzip"
fi
exit "${MOCK_EXIT:-0}"
`

func writeMockHatchzip(t *testing.T) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "hatchzip-mock")
	if err := os.WriteFile(p, []byte(mockHatchzipScript), 0o755); err != nil {
		t.Fatal(err)
	}
	return p
}

func mockEnv(t *testing.T, logPath string) {
	t.Helper()
	t.Setenv("MOCK_LOG", logPath)
	t.Setenv("MOCK_WRITE", "1")
	t.Setenv("MOCK_EXIT", "0")
	t.Setenv("MOCK_LEAVE_STATE", "0")
}

func createTestTarGz(t *testing.T, name, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	hdr := &tar.Header{Name: name, Mode: 0o644, Size: int64(len(content))}
	if err := tw.WriteHeader(hdr); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write([]byte(content)); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return path
}

func safeLine(lines []string, i int) string {
	if i < len(lines) {
		return lines[i]
	}
	return "<missing>"
}

// Default/disabled config must keep using the built-in Go extractor; the
// HatchZip backend must never be invoked.
func TestExtractDefaultDisabledUsesNativeZip(t *testing.T) {
	src := createTestZip(t, map[string]string{"dir/a.txt": "aaa", "b.txt": "bbb"})
	logPath := filepath.Join(t.TempDir(), "mock.log")
	bin := writeMockHatchzip(t)
	mockEnv(t, logPath)

	dest := t.TempDir()
	e := &Extractor{HatchzipBin: bin} // SmartUnzip defaults to false
	var lastDone, lastTotal int
	if err := e.Extract(src, dest, func(i Info) { lastDone, lastTotal = i.Done, i.Total }); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "dir", "a.txt")); err != nil || string(data) != "aaa" {
		t.Errorf("a.txt missing/wrong: %v %q", err, data)
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Errorf("HatchZip mock was invoked despite disabled smart unzip")
	}
	if lastDone != 2 || lastTotal != 2 {
		t.Errorf("progress = %d/%d, want 2/2", lastDone, lastTotal)
	}
}

// Enabled config must dispatch ZIP archives to HatchZip with the expected
// arguments and report a terminal 100% once the run succeeds.
func TestExtractSmartUnzipDispatchesZipToHatchzip(t *testing.T) {
	src := createTestZip(t, map[string]string{"a.txt": "aaa"})
	dest := t.TempDir()
	logPath := filepath.Join(t.TempDir(), "mock.log")
	bin := writeMockHatchzip(t)
	mockEnv(t, logPath)

	e := &Extractor{SmartUnzip: true, HatchzipBin: bin}
	var last Info
	if err := e.Extract(src, dest, func(i Info) { last = i }); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("mock log: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(got)), "\n")
	want := []string{"extract", src, "-o", dest, "--yes"}
	for i, w := range want {
		if safeLine(lines, i) != w {
			t.Fatalf("mock arg %d = %q, want %q (all: %q)", i, safeLine(lines, i), w, lines)
		}
	}
	if _, err := os.Stat(filepath.Join(dest, "mock.txt")); err != nil {
		t.Errorf("mock did not write into -o dir: %v", err)
	}
	if last.Percent != 100 || last.BytesTotal != last.BytesDone {
		t.Errorf("final progress = %+v, want 100%% done", last)
	}
}

// Non-ZIP formats must keep using the existing built-in backend even when
// smart unzip is enabled.
func TestExtractSmartUnzipNonZipUsesExistingBackend(t *testing.T) {
	src := createTestTarGz(t, "one.txt", "one")
	logPath := filepath.Join(t.TempDir(), "mock.log")
	bin := writeMockHatchzip(t)
	t.Setenv("MOCK_LOG", logPath)
	t.Setenv("MOCK_EXIT", "0")

	dest := t.TempDir()
	e := &Extractor{SmartUnzip: true, HatchzipBin: bin}
	if err := e.Extract(src, dest, nil); err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(filepath.Join(dest, "one.txt")); err != nil || string(data) != "one" {
		t.Errorf("one.txt missing/wrong: %v %q", err, data)
	}
	if _, err := os.Stat(logPath); !os.IsNotExist(err) {
		t.Errorf("HatchZip mock invoked for a non-ZIP archive")
	}
}

// A missing executable must fail and must NOT fall back to the built-in
// extractor.
func TestExtractSmartUnzipMissingBinaryFailsNoFallback(t *testing.T) {
	src := createTestZip(t, map[string]string{"a.txt": "aaa"})
	dest := t.TempDir()
	e := &Extractor{SmartUnzip: true, HatchzipBin: filepath.Join(t.TempDir(), "does-not-exist")}

	err := e.Extract(src, dest, nil)
	if err == nil {
		t.Fatal("expected error for missing HatchZip binary")
	}
	if !strings.Contains(err.Error(), "hatchzip unavailable") {
		t.Errorf("error = %q, want 'hatchzip unavailable'", err)
	}
	if entries, _ := os.ReadDir(dest); len(entries) != 0 {
		t.Errorf("silent fallback happened: destination has %d entries", len(entries))
	}
}

// A non-zero exit must surface as an extraction failure.
func TestExtractSmartUnzipNonZeroExitFails(t *testing.T) {
	src := createTestZip(t, map[string]string{"a.txt": "aaa"})
	dest := t.TempDir()
	bin := writeMockHatchzip(t)
	t.Setenv("MOCK_LOG", filepath.Join(t.TempDir(), "mock.log"))
	t.Setenv("MOCK_EXIT", "3")
	t.Setenv("MOCK_LEAVE_STATE", "0")

	e := &Extractor{SmartUnzip: true, HatchzipBin: bin}
	if err := e.Extract(src, dest, nil); err == nil {
		t.Fatal("expected error for non-zero exit")
	} else if !strings.Contains(err.Error(), "hatchzip extract failed") {
		t.Errorf("error = %q, want 'hatchzip extract failed'", err)
	}
}

// An interrupted/killed run must be reported as an error and any stale
// HatchZip resume state must be cleaned up.
func TestExtractSmartUnzipInterruptedCleansState(t *testing.T) {
	src := createTestZip(t, map[string]string{"a.txt": "aaa"})
	dest := t.TempDir()
	bin := writeMockHatchzip(t)
	t.Setenv("MOCK_LOG", filepath.Join(t.TempDir(), "mock.log"))
	t.Setenv("MOCK_EXIT", "9") // simulate killed/interrupted
	t.Setenv("MOCK_LEAVE_STATE", "1")

	e := &Extractor{SmartUnzip: true, HatchzipBin: bin}
	if err := e.Extract(src, dest, nil); err == nil {
		t.Fatal("expected error for interrupted extraction")
	}
	if _, err := os.Stat(src + ".hatchzip"); !os.IsNotExist(err) {
		t.Errorf("stale .hatchzip state was not cleaned up")
	}
}

func TestIsZipPath(t *testing.T) {
	cases := map[string]bool{
		"a.zip": true, "B.ZIP": true, "archive.tar": false,
		"x.zip.backup": false, "noext": false,
	}
	for n, want := range cases {
		if got := IsZipPath(n); got != want {
			t.Errorf("IsZipPath(%q) = %v, want %v", n, got, want)
		}
	}
}
