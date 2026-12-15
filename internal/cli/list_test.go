package cli

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/leolaurindo/gixt/internal/known"
)

func TestListHasNoMutatingSubcommands(t *testing.T) {
	cmd := newListCmd()
	for _, sub := range cmd.Commands() {
		if sub.Name() == "clear" || sub.Name() == "refresh" {
			t.Fatalf("list still has mutating subcommand %q", sub.Name())
		}
	}
}

func TestRenderListTable(t *testing.T) {
	entries := []known.Entry{
		{ID: "1234567890abcdef", Alias: "review-prompt", Owner: "leo", Description: "Review PRs for correctness"},
		{ID: "abcdef0123456789", Filenames: []string{"tools.sh"}, Owner: "sam"},
	}
	var out bytes.Buffer
	if err := renderList(&out, listItems(entries, false), false, false, 100); err != nil {
		t.Fatal(err)
	}
	want := "NAME           OWNER\nreview-prompt  @leo\ntools.sh       @sam\n"
	if out.String() != want {
		t.Fatalf("renderList() = %q, want %q", out.String(), want)
	}
	if strings.Contains(out.String(), "\033[") {
		t.Fatalf("plain output contains ANSI escapes: %q", out.String())
	}
}

func TestRenderListColor(t *testing.T) {
	var out bytes.Buffer
	if err := renderList(&out, listItems([]known.Entry{{ID: "12345678", Alias: "prompt"}}, false), true, false, 100); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "\033[36mprompt\033[0m") {
		t.Fatalf("colored output missing styled name: %q", out.String())
	}
}

func TestRenderListVerboseShowsDescription(t *testing.T) {
	entries := []known.Entry{{ID: "12345678", Alias: "prompt", UpdatedAt: time.Date(2026, 9, 24, 0, 0, 0, 0, time.UTC), Description: "Review pull requests\ncarefully"}}
	var out bytes.Buffer
	if err := renderList(&out, listItems(entries, false), false, true, 100); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "DESCRIPTION") || !strings.Contains(out.String(), "12345678") || !strings.Contains(out.String(), "2026-09-24") || !strings.Contains(out.String(), "Review pull requests carefully") {
		t.Fatalf("verbose output missing description: %q", out.String())
	}
}

func TestRenderListWrapsVerboseDescription(t *testing.T) {
	entry := known.Entry{
		ID:          "1234567890abcdef1234567890abcdef",
		Alias:       "review-prompt",
		Owner:       "leolaurindo",
		Description: "A deliberately long description that should wrap cleanly across the wide column",
	}
	var out bytes.Buffer
	if err := renderList(&out, listItems([]known.Entry{entry}, false), false, true, 90); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "A deliberately") || !strings.Contains(out.String(), "long description") {
		t.Fatalf("description was not wrapped at word boundaries: %q", out.String())
	}
	for _, line := range strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n") {
		if width := len([]rune(line)); width > 90 {
			t.Fatalf("table line is %d columns wide, want at most 90: %q", width, line)
		}
	}
}

func TestListHasVerboseFlag(t *testing.T) {
	if newListCmd().Flags().Lookup("verbose") == nil {
		t.Fatal("list command has no --verbose flag")
	}
}

func renderPlain(t *testing.T, entries []known.Entry, remote, verbose bool) string {
	t.Helper()
	var out bytes.Buffer
	if err := renderList(&out, listItems(entries, remote), false, verbose, 100); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestListNestsFilesAndSortsByName(t *testing.T) {
	entries := []known.Entry{
		{ID: "1", Owner: "zed", Filenames: []string{"Backup.py", "NOTES.md"}},
		{ID: "2", Owner: "leo", Alias: "deploy", Filenames: []string{"README.md", "rollback.sh", "deploy.sh"}},
		{ID: "3", Owner: "leo", Filenames: []string{"setup.py"}},
		{ID: "4", Owner: "alice", Filenames: []string{"setup.py"}},
	}
	want := `NAME                   OWNER
alice/setup.py         @alice
Backup.py              @zed
  NOTES.md
deploy (deploy.sh)     @leo
  README.md (default)
  deploy.sh
  rollback.sh
leo/setup.py           @leo
`
	if got := renderPlain(t, entries, false, false); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestListNamesResolveToTheirGist(t *testing.T) {
	entries := []known.Entry{
		{ID: "1", Owner: "leo", Filenames: []string{"main.py"}},
		{ID: "2", Owner: "leo", Filenames: []string{"main.py"}},
		{ID: "3", Owner: "sam", Filenames: []string{"tool.sh"}},
		// This alias takes precedence over gist 3's filename.
		{ID: "4", Owner: "leo", Alias: "tool.sh", Filenames: []string{"other.sh"}},
	}
	want := map[string]string{"1": "main.py [1]", "2": "main.py [2]", "3": "sam/tool.sh", "4": "tool.sh"}
	for _, item := range listItems(entries, false) {
		if item.name != want[item.entry.ID] {
			t.Errorf("gist %s named %q, want %q", item.entry.ID, item.name, want[item.entry.ID])
		}
	}
}

func TestRemoteListNamesIncludeOwner(t *testing.T) {
	got := renderPlain(t, []known.Entry{{ID: "1", Owner: "sam", Filenames: []string{"tool.sh"}}}, true, false)
	if want := "NAME         OWNER\nsam/tool.sh  @sam\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestVerboseListNestsFilesAfterDescription(t *testing.T) {
	got := renderPlain(t, []known.Entry{{ID: "1", Owner: "sam", Description: "Deploys", Filenames: []string{"a.sh", "b.md"}}}, false, true)
	if !strings.HasSuffix(got, "Deploys\n  b.md\n") {
		t.Fatalf("unexpected verbose nesting: %q", got)
	}
}

func TestListHeadlinePrefersScripts(t *testing.T) {
	for _, tc := range []struct {
		files []string
		want  string
	}{
		{[]string{"README.md", "tool.py", "deploy.sh"}, "deploy.sh"},
		{[]string{"build.py", "clean.sh"}, "build.py"},
		{[]string{"deploy", "helper.py"}, "deploy"},
		{[]string{"README.md", "notes.txt"}, "README.md"},
	} {
		entry := known.Entry{ID: "1", Filenames: tc.files}
		if got := listItems([]known.Entry{entry}, false)[0].name; got != tc.want {
			t.Errorf("headline for %v = %q, want %q", tc.files, got, tc.want)
		}
	}
}

func TestListSeparatesAliasFileFromDefault(t *testing.T) {
	files := []string{"z.sh", "a.py", "main.sh"}
	nested := "  a.py\n  main.sh (default)\n  z.sh\n"
	for _, tc := range []struct {
		entry known.Entry
		want  string
	}{
		{known.Entry{Alias: "tidy", Filenames: files}, "tidy\n" + nested},
		{known.Entry{Alias: "tidy", AliasFile: "z.sh", Filenames: files}, "tidy (z.sh)\n" + nested},
		{known.Entry{Alias: "tidy", AliasFile: "gone.sh", Filenames: files}, "tidy (gone.sh, missing)\n" + nested},
		{known.Entry{Alias: "tool", Filenames: []string{"tool.py"}}, "tool\n  tool.py (default)\n"},
		// Without an alias, the default file is marked when it is not on top.
		{known.Entry{Filenames: []string{"README.md", "run.sh"}}, "run.sh\n  README.md (default)\n"},
	} {
		tc.entry.ID = "1"
		item := listItems([]known.Entry{tc.entry}, false)[0]
		got := item.label + "\n" + strings.Join(item.files, "\n") + "\n"
		if got != tc.want {
			t.Errorf("got:\n%s\nwant:\n%s", got, tc.want)
		}
	}
}
