package diff

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

// LineType represents the type of a diff line.
type LineType int

const (
	LineContext  LineType = iota // Unchanged line
	LineAdded                   // Added line
	LineRemoved                 // Removed line
)

// Line represents a single line in a diff hunk.
type Line struct {
	Type      LineType
	Content   string
	OldNumber int // 0 means not applicable
	NewNumber int // 0 means not applicable
}

// Hunk represents a contiguous block of changes.
type Hunk struct {
	OldStart int
	OldLines int
	NewStart int
	NewLines int
	Header   string
	Lines    []Line
}

// FileDiff represents the diff for a single file.
type FileDiff struct {
	OldName    string
	NewName    string
	IsNew      bool
	IsDeleted  bool
	IsRenamed  bool
	IsBinary   bool
	Language   string
	Hunks      []Hunk
	AddCount   int
	DeleteCount int
}

// DiffResult contains all parsed file diffs.
type DiffResult struct {
	Files []FileDiff
}

var (
	diffHeaderRe = regexp.MustCompile(`^diff --git a/(.+?) b/(.+)$`)
	hunkRe       = regexp.MustCompile(`^@@ -(\d+)(?:,(\d+))? \+(\d+)(?:,(\d+))? @@(.*)$`)
	oldFileRe    = regexp.MustCompile(`^--- (?:a/)?(.+)$`)
	newFileRe    = regexp.MustCompile(`^\+\+\+ (?:b/)?(.+)$`)
)

// Parse parses a unified diff string into structured data.
func Parse(input string) (*DiffResult, error) {
	lines := strings.Split(input, "\n")
	result := &DiffResult{}
	var currentFile *FileDiff
	var currentHunk *Hunk
	oldLine, newLine := 0, 0

	for i := 0; i < len(lines); i++ {
		line := lines[i]

		// Git diff header: diff --git a/file b/file
		if matches := diffHeaderRe.FindStringSubmatch(line); matches != nil {
			if currentFile != nil {
				if currentHunk != nil {
					currentFile.Hunks = append(currentFile.Hunks, *currentHunk)
					currentHunk = nil
				}
				result.Files = append(result.Files, *currentFile)
			}
			currentFile = &FileDiff{
				OldName: matches[1],
				NewName: matches[2],
			}
			if matches[1] != matches[2] {
				currentFile.IsRenamed = true
			}
			currentFile.Language = detectLanguage(matches[2])
			currentHunk = nil
			continue
		}

		// Detect new/deleted file modes
		if currentFile != nil {
			if strings.HasPrefix(line, "new file mode") {
				currentFile.IsNew = true
				continue
			}
			if strings.HasPrefix(line, "deleted file mode") {
				currentFile.IsDeleted = true
				continue
			}
			if strings.HasPrefix(line, "similarity index") ||
				strings.HasPrefix(line, "rename from") ||
				strings.HasPrefix(line, "rename to") ||
				strings.HasPrefix(line, "index ") ||
				strings.HasPrefix(line, "old mode") ||
				strings.HasPrefix(line, "new mode") {
				continue
			}
			if strings.HasPrefix(line, "Binary files") {
				currentFile.IsBinary = true
				continue
			}
		}

		// Old file name: --- a/file
		if matches := oldFileRe.FindStringSubmatch(line); matches != nil {
			if currentFile == nil {
				// Unified diff without git header
				currentFile = &FileDiff{}
			}
			if matches[1] != "/dev/null" {
				currentFile.OldName = matches[1]
			} else {
				currentFile.IsNew = true
			}
			continue
		}

		// New file name: +++ b/file
		if matches := newFileRe.FindStringSubmatch(line); matches != nil {
			if currentFile == nil {
				currentFile = &FileDiff{}
			}
			if matches[1] != "/dev/null" {
				currentFile.NewName = matches[1]
				currentFile.Language = detectLanguage(matches[1])
			} else {
				currentFile.IsDeleted = true
			}
			continue
		}

		// Hunk header: @@ -old,count +new,count @@
		if matches := hunkRe.FindStringSubmatch(line); matches != nil {
			if currentHunk != nil && currentFile != nil {
				currentFile.Hunks = append(currentFile.Hunks, *currentHunk)
			}
			if currentFile == nil {
				currentFile = &FileDiff{
					OldName: "unknown",
					NewName: "unknown",
				}
			}

			oldStart, _ := strconv.Atoi(matches[1])
			oldCount := 1
			if matches[2] != "" {
				oldCount, _ = strconv.Atoi(matches[2])
			}
			newStart, _ := strconv.Atoi(matches[3])
			newCount := 1
			if matches[4] != "" {
				newCount, _ = strconv.Atoi(matches[4])
			}

			currentHunk = &Hunk{
				OldStart: oldStart,
				OldLines: oldCount,
				NewStart: newStart,
				NewLines: newCount,
				Header:   strings.TrimSpace(matches[5]),
			}
			oldLine = oldStart
			newLine = newStart
			continue
		}

		// Diff content lines
		if currentHunk != nil {
			if strings.HasPrefix(line, "+") {
				currentHunk.Lines = append(currentHunk.Lines, Line{
					Type:      LineAdded,
					Content:   line[1:],
					NewNumber: newLine,
				})
				newLine++
				if currentFile != nil {
					currentFile.AddCount++
				}
			} else if strings.HasPrefix(line, "-") {
				currentHunk.Lines = append(currentHunk.Lines, Line{
					Type:      LineRemoved,
					Content:   line[1:],
					OldNumber: oldLine,
				})
				oldLine++
				if currentFile != nil {
					currentFile.DeleteCount++
				}
			} else if strings.HasPrefix(line, " ") {
				currentHunk.Lines = append(currentHunk.Lines, Line{
					Type:      LineContext,
					Content:   line[1:],
					OldNumber: oldLine,
					NewNumber: newLine,
				})
				oldLine++
				newLine++
			} else if line == `\ No newline at end of file` {
				// Skip this marker
				continue
			}
		}
	}

	// Flush remaining
	if currentFile != nil {
		if currentHunk != nil {
			currentFile.Hunks = append(currentFile.Hunks, *currentHunk)
		}
		result.Files = append(result.Files, *currentFile)
	}

	if len(result.Files) == 0 {
		return nil, fmt.Errorf("no diff content found in input")
	}

	return result, nil
}

// detectLanguage returns a language identifier based on file extension.
func detectLanguage(filename string) string {
	ext := ""
	if idx := strings.LastIndex(filename, "."); idx >= 0 {
		ext = strings.ToLower(filename[idx+1:])
	}

	langMap := map[string]string{
		"go":    "go",
		"py":    "python",
		"js":    "javascript",
		"ts":    "typescript",
		"jsx":   "jsx",
		"tsx":   "tsx",
		"rs":    "rust",
		"rb":    "ruby",
		"java":  "java",
		"kt":    "kotlin",
		"c":     "c",
		"h":     "c",
		"cpp":   "cpp",
		"cc":    "cpp",
		"hpp":   "cpp",
		"cs":    "csharp",
		"swift": "swift",
		"php":   "php",
		"sh":    "bash",
		"bash":  "bash",
		"fish":  "fish",
		"zsh":   "bash",
		"yml":   "yaml",
		"yaml":  "yaml",
		"json":  "json",
		"xml":   "xml",
		"html":  "html",
		"htm":   "html",
		"css":   "css",
		"scss":  "scss",
		"sass":  "sass",
		"less":  "less",
		"md":    "markdown",
		"sql":   "sql",
		"tf":    "hcl",
		"hcl":   "hcl",
		"lua":   "lua",
		"vim":   "vim",
		"toml":  "toml",
		"ini":   "ini",
		"conf":  "nginx",
		"dockerfile": "dockerfile",
		"makefile":   "makefile",
		"mk":         "makefile",
		"proto":      "protobuf",
		"graphql":    "graphql",
		"gql":        "graphql",
	}

	if lang, ok := langMap[ext]; ok {
		return lang
	}

	// Check filename itself
	lower := strings.ToLower(filename)
	if strings.HasSuffix(lower, "dockerfile") {
		return "dockerfile"
	}
	if strings.HasSuffix(lower, "makefile") || strings.HasSuffix(lower, "jenkinsfile") {
		return "makefile"
	}

	return "plaintext"
}
