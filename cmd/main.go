package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"

	"github.com/garovu/gitdiffgohtml/internal/diff"
	htmlrender "github.com/garovu/gitdiffgohtml/internal/html"
)

const version = "0.1.0"

func main() {
	// Flags
	style := flag.String("s", "line", "Output style: line, side")
	flag.StringVar(style, "style", "line", "Output style: line, side")
	
	colorScheme := flag.String("cs", "auto", "Color scheme: auto, dark, light")
	flag.StringVar(colorScheme, "colorScheme", "auto", "Color scheme: auto, dark, light")
	
	showSummary := flag.Bool("summary", true, "Show file summary")
	
	title := flag.String("t", "Diff to HTML", "Page title for html output")
	flag.StringVar(title, "title", "Diff to HTML", "Page title for html output")
	
	format := flag.String("f", "html", "Output format: html, json")
	flag.StringVar(format, "format", "html", "Output format: html, json")
	
	input := flag.String("i", "command", "Diff input source: file, command, stdin")
	flag.StringVar(input, "input", "command", "Diff input source: file, command, stdin")
	
	output := flag.String("o", "preview", "Output destination: preview, stdout")
	flag.StringVar(output, "output", "preview", "Output destination: preview, stdout")
	
	file := flag.String("F", "", "Send output to file (overrides -o)")
	flag.StringVar(file, "file", "", "Send output to file (overrides -o)")
	
	showVersion := flag.Bool("v", false, "Show version")
	flag.BoolVar(showVersion, "version", false, "Show version")
	
	help := flag.Bool("h", false, "Show help")
	flag.BoolVar(help, "help", false, "Show help")

	flag.Usage = printUsage
	flag.Parse()

	if *showVersion {
		fmt.Printf("gdgh v%s\n", version)
		os.Exit(0)
	}

	if *help {
		printUsage()
		os.Exit(0)
	}

	// Read diff input
	var diffInput string

	switch *input {
	case "stdin":
		data, err := io.ReadAll(os.Stdin)
		if err != nil {
			fatalf("Error reading stdin: %v\n", err)
		}
		diffInput = string(data)

	case "file":
		args := flag.Args()
		if len(args) == 0 {
			fatalf("No file specified. Use: diff2html -i file <filename>\n")
		}
		data, err := os.ReadFile(args[0])
		if err != nil {
			fatalf("Error reading file %s: %v\n", args[0], err)
		}
		diffInput = string(data)

	case "command":
		gitArgs := flag.Args()
		if len(gitArgs) == 0 {
			gitArgs = []string{"HEAD~1"}
		}
		cmdArgs := append([]string{"diff"}, gitArgs...)
		cmd := exec.Command("git", cmdArgs...)
		out, err := cmd.Output()
		if err != nil {
			// git diff may return exit code 1 when there are differences
			if exitErr, ok := err.(*exec.ExitError); ok && exitErr.ExitCode() == 1 {
				diffInput = string(out)
			} else {
				fatalf("Error running git diff: %v\n", err)
			}
		} else {
			diffInput = string(out)
		}

	default:
		fatalf("Unknown input source: %s. Use: file, command, stdin\n", *input)
	}

	diffInput = strings.TrimSpace(diffInput)
	if diffInput == "" {
		fmt.Fprintln(os.Stderr, "Input diff is empty")
		os.Exit(3)
	}

	// Parse diff
	result, err := diff.Parse(diffInput)
	if err != nil {
		fatalf("Error parsing diff: %v\n", err)
	}

	// Handle JSON output
	if *format == "json" {
		jsonOutput := renderJSON(result)
		if *file != "" {
			writeToFile(*file, jsonOutput)
		} else {
			fmt.Print(jsonOutput)
		}
		return
	}

	// Render HTML
	opts := htmlrender.Options{
		Style:       htmlrender.Style(*style),
		ColorScheme: htmlrender.ColorScheme(*colorScheme),
		Title:       *title,
		ShowSummary: *showSummary,
	}

	htmlOutput := htmlrender.Render(result, opts)

	// Output
	if *file != "" {
		writeToFile(*file, htmlOutput)
		fmt.Fprintf(os.Stderr, "Written to %s\n", *file)
		return
	}

	switch *output {
	case "stdout":
		fmt.Print(htmlOutput)
	case "preview":
		tmpFile, err := os.CreateTemp("", "diff2html-*.html")
		if err != nil {
			fatalf("Error creating temp file: %v\n", err)
		}
		_, err = tmpFile.WriteString(htmlOutput)
		tmpFile.Close()
		if err != nil {
			fatalf("Error writing temp file: %v\n", err)
		}
		openBrowser(tmpFile.Name())
		fmt.Fprintf(os.Stderr, "Preview opened in browser: %s\n", tmpFile.Name())
	default:
		fatalf("Unknown output destination: %s\n", *output)
	}
}

func writeToFile(path, content string) {
	err := os.WriteFile(path, []byte(content), 0644)
	if err != nil {
		fatalf("Error writing to file %s: %v\n", path, err)
	}
}

func openBrowser(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", url)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	default: // Linux, BSDs
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}

func renderJSON(result *diff.DiffResult) string {
	var buf strings.Builder
	buf.WriteString("[\n")
	for i, f := range result.Files {
		if i > 0 {
			buf.WriteString(",\n")
		}
		buf.WriteString(fmt.Sprintf(`  {"oldName":"%s","newName":"%s","isNew":%t,"isDeleted":%t,"isRenamed":%t,"isBinary":%t,"language":"%s","addedLines":%d,"deletedLines":%d,"hunks":%d}`,
			jsonEscape(f.OldName), jsonEscape(f.NewName),
			f.IsNew, f.IsDeleted, f.IsRenamed, f.IsBinary,
			f.Language, f.AddCount, f.DeleteCount, len(f.Hunks)))
	}
	buf.WriteString("\n]")
	return buf.String()
}

func jsonEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	return s
}

func fatalf(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, format, args...)
	os.Exit(1)
}

func printUsage() {
	fmt.Fprintf(os.Stderr, `gdgh v%s — Pretty diff to HTML

Usage: gdgh [flags] [-- git diff args]

Flags:
  -s, --style         Output style: line, side             (default: line)
  -cs, --colorScheme  Color scheme: auto, dark, light      (default: auto)
  --summary           Show file summary                    (default: true)
  -t, --title         Page title for HTML output           (default: "Diff to HTML")
  -f, --format        Output format: html, json            (default: html)
  -i, --input         Input source: file, command, stdin   (default: command)
  -o, --output        Output destination: preview, stdout  (default: preview)
  -F, --file          Write output to file
  -v, --version       Show version
  -h, --help          Show help

Examples:
  gdgh                                   # diff HEAD~1, preview in browser
  gdgh -- -M HEAD~3                      # diff last 3 commits with renames
  gdgh -s side -o stdout -- HEAD~1       # side-by-side to stdout
  gdgh -i stdin < my.diff                # read from stdin
  gdgh -i file my.diff                   # read from file
  gdgh -F output.html -- HEAD~1          # write to file
  gdgh -f json -o stdout -- HEAD~1       # JSON output
  cat file.diff | gdgh -i stdin -s side  # pipe + side-by-side

`, version)
}
