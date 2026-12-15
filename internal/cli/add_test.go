package cli

import (
	"testing"

	"github.com/leolaurindo/gixt/internal/known"
)

func TestEnsureAliasAvailable(t *testing.T) {
	paths := writeKnown(t, known.Store{Entries: []known.Entry{
		{ID: "existing", Alias: "review"},
	}})
	if err := ensureAliasAvailable(paths, "other", "review"); err == nil {
		t.Fatal("expected duplicate alias error")
	}
	if err := ensureAliasAvailable(paths, "existing", "review"); err != nil {
		t.Fatalf("expected same gist alias update to be allowed: %v", err)
	}
}

func TestReplaceOwnerPreservesPinsAndAliases(t *testing.T) {
	entries := []known.Entry{
		{ID: "kept", Owner: "me", Pin: "aaa", Alias: "review", AliasFile: "b.sh"},
		{ID: "missing", Owner: "me", Pin: "bbb"},
		{ID: "stale", Owner: "me"},
		{ID: "other", Owner: "you"},
	}
	fresh := []known.Entry{{ID: "kept", Owner: "me"}, {ID: "new", Owner: "me"}}

	got := replaceOwner(entries, "me", fresh)
	if len(got) != 4 || got[0].ID != "missing" || got[1].ID != "other" || got[2].Pin != "aaa" || got[2].Alias != "review" || got[2].AliasFile != "b.sh" || got[3].ID != "new" {
		t.Fatalf("unexpected entries: %+v", got)
	}
}

func TestFileForAlias(t *testing.T) {
	files := []string{"build.py", "clean.sh"}
	for _, tc := range []struct {
		files              []string
		alias, entry, name string
		want               string
		wantErr            bool
	}{
		{files, "tidy", "clean.sh", "", "clean.sh", false},
		{files, "tidy", "", "clean", "clean.sh", false},
		{files, "tidy", "build.py", "clean", "build.py", false},
		{files, "tidy", "", "", "", false},
		{files, "", "", "clean", "", false},
		{files, "tidy", "clean", "", "", true},
		{[]string{"main.sh"}, "tidy", "", "main", "", false},
	} {
		got, err := fileForAlias(tc.files, tc.alias, tc.entry, tc.name)
		if got != tc.want || (err != nil) != tc.wantErr {
			t.Errorf("%+v: got %q, %v", tc, got, err)
		}
	}
}

func TestAddEntryRequiresAlias(t *testing.T) {
	paths := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_CACHE_HOME", "APPDATA", "LOCALAPPDATA"} {
		t.Setenv(key, paths)
	}
	cmd := newAddCmd()
	if err := cmd.Flags().Set("entry", "clean.sh"); err != nil {
		t.Fatal(err)
	}
	if err := addGist(cmd, []string{"aaa111aaa111"}); err == nil || err.Error() != "--entry requires --as" {
		t.Fatalf("expected --entry to require --as, got %v", err)
	}
}
