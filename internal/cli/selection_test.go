package cli

import (
	"runtime"
	"strings"
	"testing"
)

func TestSelectEntryExplicitAndDeterministic(t *testing.T) {
	got, err := SelectEntry([]string{"z.txt", "main.py", "a.txt"}, "main.py")
	if err != nil || got != "main.py" {
		t.Fatalf("expected explicit entry, got %q: %v", got, err)
	}

	got, err = SelectEntry([]string{"z.txt", "a.txt"}, "")
	if err != nil || got != "a.txt" {
		t.Fatalf("expected lexical fallback, got %q: %v", got, err)
	}
}

func TestSelectEntryFallbackOrder(t *testing.T) {
	got, err := SelectEntry([]string{"index.py", "main.py", "z.sh"}, "")
	if err != nil || got != "main.py" {
		t.Fatalf("expected main entry, got %q: %v", got, err)
	}

	got, err = SelectEntry([]string{"z.py", "index.py", "a.py"}, "")
	if err != nil || got != "index.py" {
		t.Fatalf("expected index entry, got %q: %v", got, err)
	}
}

func TestSelectEntryPrefersPlatformVariant(t *testing.T) {
	got, err := SelectEntry([]string{"test.sh", "test.bat"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" && got != "test.bat" {
		t.Fatalf("expected windows variant, got %s", got)
	}
	if runtime.GOOS != "windows" && got != "test.sh" {
		t.Fatalf("expected Unix variant, got %s", got)
	}
}

func TestSelectEntryMissingIncludesAvailableFiles(t *testing.T) {
	_, err := SelectEntry([]string{"a.txt", "b.txt"}, "missing.txt")
	if err == nil || !strings.Contains(err.Error(), "a.txt") || !strings.Contains(err.Error(), "b.txt") {
		t.Fatalf("expected available-file diagnostics, got %v", err)
	}
}

func TestSelectFileHonoursTargetName(t *testing.T) {
	variant := "tool.sh"
	if runtime.GOOS == "windows" {
		variant = "tool.bat"
	}
	files := []string{"build.py", "clean.sh", "tool.bat", "tool.sh"}
	for _, tc := range []struct{ entry, name, want string }{
		{"", "clean", "clean.sh"},
		{"", "CLEAN", "clean.sh"},
		{"", "build", "build.py"},
		{"", "clean.sh", "clean.sh"},
		{"", "tool", variant},
		{"", "", variant}, // default rules, unchanged
		{"build.py", "clean", "build.py"},
	} {
		got, err := selectFile(files, tc.entry, tc.name)
		if err != nil || got != tc.want {
			t.Errorf("selectFile(entry %q, name %q) = %q, %v; want %q", tc.entry, tc.name, got, err, tc.want)
		}
	}
	// A remembered file may be gone from the fetched revision, and --entry is exact.
	for _, tc := range []struct{ entry, name string }{{"", "gone"}, {"clean", ""}} {
		if got, err := selectFile(files, tc.entry, tc.name); err == nil {
			t.Errorf("selectFile(entry %q, name %q) = %q, want error", tc.entry, tc.name, got)
		}
	}
}
