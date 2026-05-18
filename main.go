package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

const usageText = `Usage:
  dl <tags> <text...>
  dl -a <text...>
  dl -s <tag...>
  dl -l

Examples:
  dl work fixed login redirect
  dl work,go refactored parser
  dl -a added reproduction steps
  dl -s work
  dl -s work go
  dl -l`

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("dl", flag.ContinueOnError)
	fs.SetOutput(os.Stderr)
	appendMode := fs.Bool("a", false, "append text to the last entry for today")
	searchMode := fs.Bool("s", false, "search entries by tag")
	listMode := fs.Bool("l", false, "list entries from the last 3 days")
	fs.Usage = func() {
		fmt.Fprintln(fs.Output(), usageText)
	}

	if err := fs.Parse(args); err != nil {
		return err
	}

	rest := fs.Args()
	modeCount := 0
	if *appendMode {
		modeCount++
	}
	if *searchMode {
		modeCount++
	}
	if *listMode {
		modeCount++
	}
	if modeCount > 1 {
		fs.Usage()
		return errors.New("-a, -s, and -l cannot be used together")
	}

	if *listMode {
		if len(rest) != 0 {
			fs.Usage()
			return errors.New("list mode does not accept arguments")
		}
		return listRecentEntries(3)
	}

	if *searchMode {
		if len(rest) == 0 {
			fs.Usage()
			return errors.New("search mode requires at least one tag")
		}
		return searchByTags(rest)
	}

	if *appendMode {
		if len(rest) == 0 {
			fs.Usage()
			return errors.New("append mode requires text")
		}
		return appendToLastEntry(strings.Join(rest, " "))
	}

	if len(rest) < 2 {
		fs.Usage()
		return errors.New("expected tags and text")
	}

	tags := rest[0]
	text := strings.Join(rest[1:], " ")
	entry := fmt.Sprintf("- %s [%s] %s", time.Now().Format("15:04"), tags, text)
	return appendLine(entry)
}

func appendLine(line string) error {
	path, err := todayLogPath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}

	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	defer f.Close()

	if _, err := fmt.Fprintln(f, line); err != nil {
		return fmt.Errorf("write log entry: %w", err)
	}

	return nil
}

func appendToLastEntry(extra string) error {
	path, err := todayLogPath()
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return errors.New("no log entries for today")
		}
		return fmt.Errorf("read log file: %w", err)
	}

	content := strings.TrimRight(string(data), "\n")
	if strings.TrimSpace(content) == "" {
		return errors.New("no log entries for today")
	}

	lines := strings.Split(content, "\n")
	idx := lastNonEmptyLine(lines)
	if idx == -1 {
		return errors.New("no log entries for today")
	}

	lines[idx] = extendEntry(lines[idx], extra)
	updated := strings.Join(lines, "\n") + "\n"

	if err := os.WriteFile(path, []byte(updated), 0o644); err != nil {
		return fmt.Errorf("update log file: %w", err)
	}

	return nil
}

func extendEntry(line, extra string) string {
	line = strings.TrimRight(line, " ")
	extra = strings.TrimSpace(extra)
	if extra == "" {
		return line
	}

	if strings.HasSuffix(line, ".") {
		return line + " " + extra
	}

	return line + ". " + extra
}

func lastNonEmptyLine(lines []string) int {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSpace(lines[i]) != "" {
			return i
		}
	}

	return -1
}

func searchByTags(tags []string) error {
	logDir, err := daylogDir()
	if err != nil {
		return err
	}

	paths, err := filepath.Glob(filepath.Join(logDir, "*.md"))
	if err != nil {
		return fmt.Errorf("list log files: %w", err)
	}

	foundAny := false
	for _, path := range paths {
		matches, err := matchingLines(path, tags)
		if err != nil {
			return err
		}
		if len(matches) == 0 {
			continue
		}

		foundAny = true
		fmt.Println(strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)))
		for _, match := range matches {
			fmt.Printf("  %s\n", match)
		}
	}

	if !foundAny {
		return fmt.Errorf("no entries found for tags %q", strings.Join(tags, ", "))
	}

	return nil
}

func listRecentEntries(days int) error {
	foundAny := false
	for i := range days {
		day := time.Now().AddDate(0, 0, -i)
		path, err := logPathForDate(day)
		if err != nil {
			return err
		}

		lines, err := nonEmptyLines(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			return err
		}
		if len(lines) == 0 {
			continue
		}

		foundAny = true
		fmt.Println(day.Format("2006-01-02"))
		for _, line := range lines {
			fmt.Printf("  %s\n", line)
		}
	}

	if !foundAny {
		return errors.New("no entries found in the last 3 days")
	}

	return nil
}

func matchingLines(path string, tags []string) ([]string, error) {
	lines, err := nonEmptyLines(path)
	if err != nil {
		return nil, err
	}

	var matches []string
	for _, line := range lines {
		if hasAnyTag(line, tags) {
			matches = append(matches, line)
		}
	}

	return matches, nil
}

func hasAnyTag(line string, tags []string) bool {
	start := strings.Index(line, "[")
	end := strings.Index(line, "]")
	if start == -1 || end == -1 || end <= start+1 {
		return false
	}

	entryTags := strings.SplitSeq(line[start+1:end], ",")
	for candidate := range entryTags {
		candidate = strings.TrimSpace(candidate)
		if slices.Contains(tags, candidate) {
			return true
		}
	}

	return false
}

func nonEmptyLines(path string) ([]string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read log file: %w", err)
	}

	var lines []string
	for line := range strings.SplitSeq(string(data), "\n") {
		if strings.TrimSpace(line) != "" {
			lines = append(lines, line)
		}
	}

	return lines, nil
}

func daylogDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}

	return filepath.Join(home, "daylog"), nil
}

func todayLogPath() (string, error) {
	return logPathForDate(time.Now())
}

func logPathForDate(day time.Time) (string, error) {
	logDir, err := daylogDir()
	if err != nil {
		return "", err
	}

	fileName := day.Format("2006-01-02") + ".md"
	return filepath.Join(logDir, fileName), nil
}
