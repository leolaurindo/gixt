package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"golang.org/x/term"

	"github.com/spf13/cobra"

	"github.com/leolaurindo/gixt/internal/gist"
	"github.com/leolaurindo/gixt/internal/known"
)

func newListCmd() *cobra.Command {
	c := &cobra.Command{
		Use:   "list [owner]",
		Short: "list remembered gists or an owner's gists",
		Args:  cobra.MaximumNArgs(1),
		RunE:  listGists,
	}
	c.Flags().Int("limit", 30, "maximum number of remote gists to list")
	c.Flags().Bool("all", false, "list all remote gists")
	c.Flags().Bool("verbose", false, "show gist descriptions")
	return c
}

func listGists(cmd *cobra.Command, args []string) error {
	all := mustBool(cmd, "all")
	verbose := mustBool(cmd, "verbose")
	limit, _ := cmd.Flags().GetInt("limit")
	if len(args) == 0 {
		if cmd.Flags().Changed("limit") || all {
			return fmt.Errorf("--limit and --all require an owner")
		}
		paths, err := ensurePaths()
		if err != nil {
			return err
		}
		st, err := known.Load(paths.KnownFile)
		if err != nil {
			return err
		}
		return writeList(listItems(st.Entries, false), verbose)
	}
	if cmd.Flags().Changed("limit") && all {
		return fmt.Errorf("--limit and --all are mutually exclusive")
	}
	if !all && limit <= 0 {
		return fmt.Errorf("--limit must be positive")
	}

	paths, err := ensurePaths()
	if err != nil {
		return err
	}
	client := gist.New(loadToken(paths.AuthFile))
	items, err := listOwner(cmd, client, args[0], limit, all)
	if err != nil {
		return err
	}
	entries := make([]known.Entry, 0, len(items))
	for _, item := range items {
		entries = append(entries, toKnownEntryFromList(item))
	}
	return writeList(listItems(entries, true), verbose)
}

func listOwner(cmd *cobra.Command, client *gist.Client, owner string, limit int, all bool) ([]gist.ListItem, error) {
	if all {
		return client.ListForOwner(cmd.Context(), owner, 100, 0)
	}
	perPage, maxPages := limit, 1
	if perPage > 100 {
		perPage = 100
		maxPages = (limit + perPage - 1) / perPage
	}
	items, err := client.ListForOwner(cmd.Context(), owner, perPage, maxPages)
	if err != nil {
		return nil, err
	}
	if len(items) > limit {
		items = items[:limit]
	}
	return items, nil
}

// listItem is one gist in the list: the name to run it by, that name as
// displayed and, beneath it, the indented lines for the gist's other files.
type listItem struct {
	entry known.Entry
	name  string
	label string
	files []string
}

// listItems names each gist and sorts by that name, then owner, then ID.
// Remote gists may not be remembered, so their names always carry the owner.
func listItems(entries []known.Entry, remote bool) []listItem {
	items := make([]listItem, len(entries))
	for i, e := range entries {
		// Only a gist without files has no default file.
		defaultFile, _ := SelectEntry(e.Filenames, "")
		headline := listHeadline(e.Filenames, defaultFile)
		item := listItem{entry: e, name: listName(entries, e, headline, remote)}
		item.label = item.name
		if e.Alias != "" {
			headline = "" // the alias hides it, so list every file
			item.label += aliasFileLabel(e)
		}
		files := append([]string(nil), e.Filenames...)
		sort.Strings(files)
		for _, file := range files {
			if file == headline {
				continue
			}
			line := "  " + file
			if file == defaultFile {
				line += " (default)"
			}
			item.files = append(item.files, line)
		}
		items[i] = item
	}
	sort.Slice(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if x, y := strings.ToLower(a.name), strings.ToLower(b.name); x != y {
			return x < y
		}
		if x, y := strings.ToLower(a.entry.Owner), strings.ToLower(b.entry.Owner); x != y {
			return x < y
		}
		return a.entry.ID < b.entry.ID
	})
	return items
}

// aliasFileLabel shows the file an alias stands for, as opposed to the gist's
// default file. A single-file gist needs no such distinction.
func aliasFileLabel(e known.Entry) string {
	name := aliasFile(e)
	if name == "" {
		return ""
	}
	file, err := selectFile(e.Filenames, "", name)
	if err != nil {
		return " (" + name + ", missing)"
	}
	if len(e.Filenames) == 1 {
		return ""
	}
	return " (" + file + ")"
}

// listHeadline picks the file that names a gist without an alias: the one `run`
// selects by default, unless that is a document or data file beside a script.
// It affects only the list; running the printed filename selects that file.
func listHeadline(files []string, entrypoint string) string {
	if filepath.Ext(entrypoint) == "" || chooseRunnable([]string{entrypoint}, runtime.GOOS) != "" {
		return entrypoint
	}
	sorted := append([]string(nil), files...)
	sort.Strings(sorted)
	if chosen := chooseRunnable(sorted, runtime.GOOS); chosen != "" {
		return chosen
	}
	return entrypoint
}

// chooseRunnable picks the most likely script by extension. Native shell scripts come
// first, other platforms' shell scripts last; ties keep the order of files.
func chooseRunnable(files []string, goos string) string {
	unixShell := []string{".sh", ".bash", ".zsh"}
	windowsShell := []string{".ps1", ".bat", ".cmd"}
	native, foreign := unixShell, windowsShell
	if goos == "windows" {
		native, foreign = windowsShell, unixShell
	}
	groups := [][]string{native, {".py"}, {".js"}, {".ts"}, {".go"}, {".rb"}, {".pl"}, {".php"}, foreign}
	for _, exts := range groups {
		for _, filename := range files {
			if slices.Contains(exts, strings.ToLower(filepath.Ext(filename))) {
				return filename
			}
		}
	}
	return ""
}

// listName returns the alias, or the filename qualified as far as needed to
// resolve to this gist: filename, owner/filename, then filename with gist ID.
func listName(entries []known.Entry, e known.Entry, filename string, remote bool) string {
	if e.Alias != "" {
		return e.Alias
	}
	if filename == "" {
		return "(unnamed)"
	}
	var candidates []string
	if !remote {
		candidates = append(candidates, filename)
	}
	if e.Owner != "" {
		candidates = append(candidates, e.Owner+"/"+filename)
	}
	for _, candidate := range candidates {
		if matches, _ := matchKnown(entries, candidate); len(matches) == 1 && matches[0].ID == e.ID {
			return candidate
		}
	}
	return filename + " [" + e.ID + "]"
}

func writeList(items []listItem, verbose bool) error {
	isTTY := term.IsTerminal(int(os.Stdout.Fd()))
	color := isTTY && os.Getenv("NO_COLOR") == ""
	tableWidth := 100
	if isTTY {
		if width, _, err := term.GetSize(int(os.Stdout.Fd())); err == nil && width > 0 {
			tableWidth = width
		}
	}
	return renderList(os.Stdout, items, color, verbose, tableWidth)
}

func renderList(w io.Writer, items []listItem, color, verbose bool, tableWidth int) error {
	headers := []string{"NAME", "OWNER"}
	if verbose {
		headers = append(headers, "ID", "UPDATED", "DESCRIPTION")
	}
	rows := make([][]string, len(items))
	widths := make([]int, len(headers))
	for i, header := range headers {
		widths[i] = utf8.RuneCountInString(header)
	}
	descriptions := make([][]string, len(items))
	for i, item := range items {
		e := item.entry
		for _, file := range item.files {
			if width := utf8.RuneCountInString(file); width > widths[0] {
				widths[0] = width
			}
		}
		owner := e.Owner
		if owner != "" {
			owner = "@" + owner
		}
		rows[i] = []string{item.label, owner}
		if verbose {
			updated := "-"
			if !e.UpdatedAt.IsZero() {
				updated = e.UpdatedAt.Format("2006-01-02")
			}
			rows[i] = append(rows[i], e.ID, updated)
		}
		for col, value := range rows[i] {
			if width := utf8.RuneCountInString(value); width > widths[col] {
				widths[col] = width
			}
		}
	}
	if verbose {
		baseWidth := 0
		for _, width := range widths[:len(widths)-1] {
			baseWidth += width
		}
		descriptionWidth := tableWidth - baseWidth - 2*(len(widths)-1)
		if descriptionWidth < widths[len(widths)-1] {
			descriptionWidth = widths[len(widths)-1]
		}
		for i, item := range items {
			description := strings.Join(strings.Fields(item.entry.Description), " ")
			descriptions[i] = wrapDescription(description, descriptionWidth)
			for _, line := range descriptions[i] {
				if width := utf8.RuneCountInString(line); width > widths[len(widths)-1] {
					widths[len(widths)-1] = width
				}
			}
		}
	}

	drawRow := func(values []string, colorName bool) error {
		for i, value := range values {
			if i > 0 {
				if _, err := fmt.Fprint(w, "  "); err != nil {
					return err
				}
			}
			if color && colorName && i == 0 {
				value = "\033[36m" + value + "\033[0m"
			}
			padding := 0
			if i < len(values)-1 {
				padding = widths[i] - utf8.RuneCountInString(values[i])
			}
			if _, err := fmt.Fprint(w, value, strings.Repeat(" ", padding)); err != nil {
				return err
			}
		}
		_, err := fmt.Fprintln(w)
		return err
	}

	if err := drawRow(headers, false); err != nil {
		return err
	}
	for i, row := range rows {
		lines := []string{""}
		if verbose {
			lines = descriptions[i]
		}
		for lineIndex, description := range lines {
			values := make([]string, len(headers))
			if lineIndex == 0 {
				copy(values, row)
			}
			if verbose {
				values[len(values)-1] = description
			}
			if err := drawRow(values, lineIndex == 0); err != nil {
				return err
			}
		}
		for _, file := range items[i].files {
			if _, err := fmt.Fprintln(w, file); err != nil {
				return err
			}
		}
	}
	return nil
}

func wrapDescription(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}
	var lines []string
	var line strings.Builder
	lineWidth := 0
	flush := func() {
		lines = append(lines, line.String())
		line.Reset()
		lineWidth = 0
	}
	for _, word := range words {
		runes := []rune(word)
		if lineWidth > 0 && lineWidth+1+len(runes) <= width {
			line.WriteByte(' ')
			line.WriteString(word)
			lineWidth += 1 + len(runes)
			continue
		}
		if lineWidth > 0 {
			flush()
		}
		for len(runes) > width {
			line.WriteString(string(runes[:width]))
			flush()
			runes = runes[width:]
		}
		line.WriteString(string(runes))
		lineWidth = len(runes)
	}
	if lineWidth > 0 || len(lines) == 0 {
		flush()
	}
	return lines
}
