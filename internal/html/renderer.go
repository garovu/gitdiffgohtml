package html

import (
	"bytes"
	_ "embed"
	"fmt"
	"html"
	"strings"

	"github.com/garovu/gitdiffgohtml/internal/diff"
)

//go:embed static/highlight.min.js
var highlightJS []byte

//go:embed static/highlight-github.min.css
var highlightLightCSS []byte

//go:embed static/highlight-github-dark.min.css
var highlightDarkCSS []byte

// Style determines the diff display style.
type Style string

const (
	StyleLine Style = "line" // line-by-line
	StyleSide Style = "side" // side-by-side
)

// ColorScheme determines the color theme.
type ColorScheme string

const (
	ColorAuto  ColorScheme = "auto"
	ColorDark  ColorScheme = "dark"
	ColorLight ColorScheme = "light"
)

// Options configures the HTML output.
type Options struct {
	Style       Style
	ColorScheme ColorScheme
	Title       string
	ShowSummary bool
}

// Render generates a complete HTML page from parsed diff data.
func Render(result *diff.DiffResult, opts Options) string {
	var buf bytes.Buffer

	if opts.Title == "" {
		opts.Title = "Diff to HTML"
	}

	totalAdded, totalDeleted := 0, 0
	for _, f := range result.Files {
		totalAdded += f.AddCount
		totalDeleted += f.DeleteCount
	}

	colorClass := ""
	switch opts.ColorScheme {
	case ColorDark:
		colorClass = "dark"
	case ColorLight:
		colorClass = "light"
	}

	buf.WriteString(fmt.Sprintf(`<!DOCTYPE html>
<html lang="en" class="%s">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>%s</title>
<style>%s</style>
<style>%s</style>
</head>
<body>
<div class="gdgh-wrapper">
`, colorClass, html.EscapeString(opts.Title), getCSS(), hlThemeCSS(opts.ColorScheme)))

	// File summary
	if opts.ShowSummary {
		buf.WriteString(renderSummary(result, totalAdded, totalDeleted))
	}

	// Render each file
	for _, file := range result.Files {
		if opts.Style == StyleSide {
			buf.WriteString(renderFileSideBySide(&file))
		} else {
			buf.WriteString(renderFileLineByLine(&file))
		}
	}

	buf.WriteString(fmt.Sprintf(`</div>
<script>%s</script>
<script>
(function() {
  document.querySelectorAll('.gdgh-file[data-lang]').forEach(function(file) {
    var lang = file.getAttribute('data-lang');
    file.querySelectorAll('td.gdgh-code:not(.gdgh-info-line):not(.gdgh-empty)').forEach(function(td) {
      var prefix = td.querySelector('.gdgh-code-prefix');
      var node = prefix ? prefix.nextSibling : td.firstChild;
      if (!node || node.nodeType !== 3) return;
      var result = hljs.highlight(node.textContent, {language: lang, ignoreIllegals: true});
      var span = document.createElement('span');
      span.innerHTML = result.value;
      node.replaceWith(span);
    });
  });
})();
</script>
</body>
</html>`, highlightJS))

	return buf.String()
}

func renderSummary(result *diff.DiffResult, added, deleted int) string {
	var buf bytes.Buffer
	buf.WriteString(`<div class="gdgh-summary">`)
	buf.WriteString(fmt.Sprintf(`<div class="gdgh-summary-title">Showing <strong>%d changed files</strong> with <strong class="added">%d additions</strong> and <strong class="deleted">%d deletions</strong></div>`,
		len(result.Files), added, deleted))
	buf.WriteString(`<div class="gdgh-file-list">`)
	for _, f := range result.Files {
		icon := "modified"
		if f.IsNew {
			icon = "added"
		} else if f.IsDeleted {
			icon = "deleted"
		} else if f.IsRenamed {
			icon = "renamed"
		}
		name := f.NewName
		if name == "" {
			name = f.OldName
		}
		buf.WriteString(fmt.Sprintf(`<div class="gdgh-file-list-item"><span class="gdgh-icon %s"></span><a href="#%s">%s</a> <span class="gdgh-stat"><span class="added">+%d</span> <span class="deleted">-%d</span></span></div>`,
			icon, html.EscapeString(name), html.EscapeString(name), f.AddCount, f.DeleteCount))
	}
	buf.WriteString(`</div></div>`)
	return buf.String()
}

func fileDisplayName(f *diff.FileDiff) string {
	if f.IsRenamed {
		return fmt.Sprintf("%s → %s", f.OldName, f.NewName)
	}
	if f.NewName != "" {
		return f.NewName
	}
	return f.OldName
}

func fileTag(f *diff.FileDiff) string {
	if f.IsNew {
		return `<span class="gdgh-tag added">ADDED</span>`
	}
	if f.IsDeleted {
		return `<span class="gdgh-tag deleted">DELETED</span>`
	}
	if f.IsRenamed {
		return `<span class="gdgh-tag renamed">RENAMED</span>`
	}
	return `<span class="gdgh-tag modified">MODIFIED</span>`
}

func renderFileLineByLine(f *diff.FileDiff) string {
	var buf bytes.Buffer
	name := fileDisplayName(f)
	anchorID := f.NewName
	if anchorID == "" {
		anchorID = f.OldName
	}

	langAttr := ""
	if f.Language != "" && f.Language != "plaintext" {
		langAttr = fmt.Sprintf(` data-lang="%s"`, html.EscapeString(f.Language))
	}
	buf.WriteString(fmt.Sprintf(`<div class="gdgh-file" id="%s"%s>`, html.EscapeString(anchorID), langAttr))
	buf.WriteString(fmt.Sprintf(`<div class="gdgh-file-header">%s<span class="gdgh-file-name">%s</span><span class="gdgh-file-stats"><span class="added">+%d</span><span class="deleted">-%d</span></span></div>`,
		fileTag(f), html.EscapeString(name), f.AddCount, f.DeleteCount))

	if f.IsBinary {
		buf.WriteString(`<div class="gdgh-file-body"><div class="gdgh-binary">Binary file</div></div></div>`)
		return buf.String()
	}

	buf.WriteString(`<div class="gdgh-file-body"><table class="gdgh-diff-table"><tbody>`)

	for _, hunk := range f.Hunks {
		header := fmt.Sprintf("@@ -%d,%d +%d,%d @@", hunk.OldStart, hunk.OldLines, hunk.NewStart, hunk.NewLines)
		if hunk.Header != "" {
			header += " " + hunk.Header
		}
		buf.WriteString(fmt.Sprintf(`<tr class="gdgh-info"><td class="gdgh-line-num"></td><td class="gdgh-line-num"></td><td class="gdgh-code gdgh-info-line">%s</td></tr>`,
			html.EscapeString(header)))

		for _, line := range hunk.Lines {
			cls := "gdgh-cntx"
			prefix := " "
			oldNum, newNum := "", ""

			switch line.Type {
			case diff.LineAdded:
				cls = "gdgh-ins"
				prefix = "+"
				if line.NewNumber > 0 {
					newNum = fmt.Sprintf("%d", line.NewNumber)
				}
			case diff.LineRemoved:
				cls = "gdgh-del"
				prefix = "-"
				if line.OldNumber > 0 {
					oldNum = fmt.Sprintf("%d", line.OldNumber)
				}
			case diff.LineContext:
				if line.OldNumber > 0 {
					oldNum = fmt.Sprintf("%d", line.OldNumber)
				}
				if line.NewNumber > 0 {
					newNum = fmt.Sprintf("%d", line.NewNumber)
				}
			}

			escapedContent := html.EscapeString(line.Content)
			buf.WriteString(fmt.Sprintf(`<tr class="%s"><td class="gdgh-line-num">%s</td><td class="gdgh-line-num">%s</td><td class="gdgh-code"><span class="gdgh-code-prefix">%s</span>%s</td></tr>`,
				cls, oldNum, newNum, prefix, escapedContent))
		}
	}

	buf.WriteString(`</tbody></table></div></div>`)
	return buf.String()
}

func renderFileSideBySide(f *diff.FileDiff) string {
	var buf bytes.Buffer
	name := fileDisplayName(f)
	anchorID := f.NewName
	if anchorID == "" {
		anchorID = f.OldName
	}

	langAttr := ""
	if f.Language != "" && f.Language != "plaintext" {
		langAttr = fmt.Sprintf(` data-lang="%s"`, html.EscapeString(f.Language))
	}
	buf.WriteString(fmt.Sprintf(`<div class="gdgh-file gdgh-side" id="%s"%s>`, html.EscapeString(anchorID), langAttr))
	buf.WriteString(fmt.Sprintf(`<div class="gdgh-file-header">%s<span class="gdgh-file-name">%s</span><span class="gdgh-file-stats"><span class="added">+%d</span><span class="deleted">-%d</span></span></div>`,
		fileTag(f), html.EscapeString(name), f.AddCount, f.DeleteCount))

	if f.IsBinary {
		buf.WriteString(`<div class="gdgh-file-body"><div class="gdgh-binary">Binary file</div></div></div>`)
		return buf.String()
	}

	buf.WriteString(`<div class="gdgh-file-body"><div class="gdgh-side-wrap"><table class="gdgh-diff-table gdgh-side-table"><colgroup><col class="gdgh-col-num"><col class="gdgh-col-code"><col class="gdgh-col-num"><col class="gdgh-col-code"></colgroup><tbody>`)

	for _, hunk := range f.Hunks {
		header := fmt.Sprintf("@@ -%d,%d +%d,%d @@", hunk.OldStart, hunk.OldLines, hunk.NewStart, hunk.NewLines)
		if hunk.Header != "" {
			header += " " + hunk.Header
		}
		buf.WriteString(fmt.Sprintf(`<tr class="gdgh-info"><td class="gdgh-line-num"></td><td class="gdgh-code gdgh-info-line" colspan="3">%s</td></tr>`,
			html.EscapeString(header)))

		pairs := buildSidePairs(hunk.Lines)

		for _, p := range pairs {
			leftNum, leftCls, leftContent := "", "gdgh-cntx", "&nbsp;"
			rightNum, rightCls, rightContent := "", "gdgh-cntx", "&nbsp;"

			if p.Left != nil {
				leftContent = html.EscapeString(p.Left.Content)
				switch p.Left.Type {
				case diff.LineRemoved:
					leftCls = "gdgh-del"
					if p.Left.OldNumber > 0 {
						leftNum = fmt.Sprintf("%d", p.Left.OldNumber)
					}
				case diff.LineContext:
					if p.Left.OldNumber > 0 {
						leftNum = fmt.Sprintf("%d", p.Left.OldNumber)
					}
				}
			} else {
				leftCls = "gdgh-empty"
			}

			if p.Right != nil {
				rightContent = html.EscapeString(p.Right.Content)
				switch p.Right.Type {
				case diff.LineAdded:
					rightCls = "gdgh-ins"
					if p.Right.NewNumber > 0 {
						rightNum = fmt.Sprintf("%d", p.Right.NewNumber)
					}
				case diff.LineContext:
					if p.Right.NewNumber > 0 {
						rightNum = fmt.Sprintf("%d", p.Right.NewNumber)
					}
				}
			} else {
				rightCls = "gdgh-empty"
			}

			buf.WriteString(fmt.Sprintf(
				`<tr>`+
					`<td class="gdgh-line-num %s">%s</td>`+
					`<td class="gdgh-code %s">%s</td>`+
					`<td class="gdgh-line-num %s">%s</td>`+
					`<td class="gdgh-code %s">%s</td>`+
					`</tr>`,
				leftCls, leftNum, leftCls, leftContent,
				rightCls, rightNum, rightCls, rightContent))
		}
	}

	buf.WriteString(`</tbody></table></div></div></div>`)
	return buf.String()
}

type sidePair struct {
	Left  *diff.Line
	Right *diff.Line
}

// buildSidePairs matches removed/added lines side-by-side.
func buildSidePairs(lines []diff.Line) []sidePair {
	var pairs []sidePair
	var removeBuf, addBuf []diff.Line

	flush := func() {
		i := 0
		for i < len(removeBuf) || i < len(addBuf) {
			p := sidePair{}
			if i < len(removeBuf) {
				l := removeBuf[i]
				p.Left = &l
			}
			if i < len(addBuf) {
				l := addBuf[i]
				p.Right = &l
			}
			pairs = append(pairs, p)
			i++
		}
		removeBuf = removeBuf[:0]
		addBuf = addBuf[:0]
	}

	for idx := range lines {
		l := lines[idx]
		switch l.Type {
		case diff.LineRemoved:
			removeBuf = append(removeBuf, l)
		case diff.LineAdded:
			addBuf = append(addBuf, l)
		case diff.LineContext:
			flush()
			pairs = append(pairs, sidePair{Left: &lines[idx], Right: &lines[idx]})
		}
	}
	flush()
	return pairs
}

func hlThemeCSS(cs ColorScheme) string {
	switch cs {
	case ColorDark:
		return string(highlightDarkCSS)
	case ColorLight:
		return string(highlightLightCSS)
	default: // auto
		return string(highlightLightCSS) +
			"\n@media (prefers-color-scheme: dark) {\n" +
			string(highlightDarkCSS) + "\n}\n"
	}
}

func getCSS() string {
	return strings.TrimSpace(`
:root {
  --bg: #ffffff;
  --fg: #1f2328;
  --border: #d1d9e0;
  --file-header-bg: #f6f8fa;
  --info-bg: #ddf4ff;
  --info-fg: #0969da;
  --ins-bg: #dafbe1;
  --ins-fg: #1a7f37;
  --ins-line-bg: #ccffd8;
  --del-bg: #ffebe9;
  --del-fg: #d1242f;
  --del-line-bg: #ffd7d5;
  --line-num: #656d76;
  --line-num-border: #d1d9e0;
  --empty-bg: #f0f0f0;
  --summary-bg: #f6f8fa;
  --tag-added: #1a7f37;
  --tag-deleted: #d1242f;
  --tag-modified: #9a6700;
  --tag-renamed: #0969da;
  --code-font: "SFMono-Regular", "Cascadia Code", "JetBrains Mono", Consolas, "Liberation Mono", Menlo, monospace;
}

html.dark, .dark {
  --bg: #0d1117;
  --fg: #e6edf3;
  --border: #30363d;
  --file-header-bg: #161b22;
  --info-bg: #12283a;
  --info-fg: #58a6ff;
  --ins-bg: #12261e;
  --ins-fg: #3fb950;
  --ins-line-bg: #1a4028;
  --del-bg: #2d1214;
  --del-fg: #f85149;
  --del-line-bg: #4c1418;
  --line-num: #848d97;
  --line-num-border: #30363d;
  --empty-bg: #161b22;
  --summary-bg: #161b22;
}

@media (prefers-color-scheme: dark) {
  html:not(.light) {
    --bg: #0d1117;
    --fg: #e6edf3;
    --border: #30363d;
    --file-header-bg: #161b22;
    --info-bg: #12283a;
    --info-fg: #58a6ff;
    --ins-bg: #12261e;
    --ins-fg: #3fb950;
    --ins-line-bg: #1a4028;
    --del-bg: #2d1214;
    --del-fg: #f85149;
    --del-line-bg: #4c1418;
    --line-num: #848d97;
    --line-num-border: #30363d;
    --empty-bg: #161b22;
    --summary-bg: #161b22;
  }
}

body {
  font-family: -apple-system, BlinkMacSystemFont, "Segoe UI", Helvetica, Arial, sans-serif;
  font-size: 14px;
  line-height: 1.5;
  color: var(--fg);
  background: var(--bg);
  padding: 24px;
}

.gdgh-wrapper { max-width: 1400px; margin: 0 auto; }

/* Summary */
.gdgh-summary {
  background: var(--summary-bg);
  border: 1px solid var(--border);
  border-radius: 8px;
  padding: 16px;
  margin-bottom: 20px;
}
.gdgh-summary-title { font-size: 14px; margin-bottom: 10px; }
.gdgh-file-list-item {
  display: flex; align-items: center; gap: 8px;
  padding: 4px 0; font-size: 13px;
}
.gdgh-file-list-item a { color: var(--info-fg); text-decoration: none; }
.gdgh-file-list-item a:hover { text-decoration: underline; }
.gdgh-stat { margin-left: auto; font-size: 12px; font-family: var(--code-font); }

/* Icon indicators */
.gdgh-icon { width: 8px; height: 8px; border-radius: 50%; display: inline-block; flex-shrink: 0; }
.gdgh-icon.added { background: var(--tag-added); }
.gdgh-icon.deleted { background: var(--tag-deleted); }
.gdgh-icon.modified { background: var(--tag-modified); }
.gdgh-icon.renamed { background: var(--tag-renamed); }

/* File block */
.gdgh-file {
  border: 1px solid var(--border);
  border-radius: 8px;
  margin-bottom: 20px;
  overflow: hidden;
}
.gdgh-file-header {
  display: flex; align-items: center; gap: 10px;
  background: var(--file-header-bg);
  padding: 10px 16px;
  font-size: 13px;
  font-weight: 600;
  border-bottom: 1px solid var(--border);
  position: sticky; top: 0; z-index: 1;
}
.gdgh-file-name { font-family: var(--code-font); font-size: 13px; }
.gdgh-file-stats { margin-left: auto; font-family: var(--code-font); font-size: 12px; display: flex; gap: 8px; }

/* Tags */
.gdgh-tag {
  font-size: 10px; font-weight: 700; text-transform: uppercase;
  padding: 2px 6px; border-radius: 4px; letter-spacing: 0.5px;
  color: white;
}
.gdgh-tag.added    { background: var(--tag-added); }
.gdgh-tag.deleted  { background: var(--tag-deleted); }
.gdgh-tag.modified { background: var(--tag-modified); }
.gdgh-tag.renamed  { background: var(--tag-renamed); }

/* Diff table */
.gdgh-file-body { overflow-x: auto; }
.gdgh-diff-table { width: 100%; border-collapse: collapse; font-family: var(--code-font); font-size: 12px; }
.gdgh-diff-table tr { border: none; }

/* Line numbers */
.gdgh-line-num {
  width: 48px; min-width: 48px;
  padding: 0 10px;
  text-align: right;
  color: var(--line-num);
  border-right: 1px solid var(--line-num-border);
  user-select: none;
  vertical-align: top;
  font-size: 12px;
  line-height: 22px;
  white-space: nowrap;
}

/* Code */
.gdgh-code {
  padding: 1px 12px;
  white-space: pre;
  line-height: 22px;
  width: 100%;
  overflow: hidden;
}
.gdgh-code-prefix {
  display: inline-block;
  width: 14px;
  color: var(--line-num);
  user-select: none;
}

/* Info / hunk header */
.gdgh-info-line {
  background: var(--info-bg);
  color: var(--info-fg);
  font-style: italic;
  padding: 4px 12px;
  line-height: 22px;
}
tr.gdgh-info td.gdgh-line-num { background: var(--info-bg); border-color: var(--info-fg); }

/* Insertions */
tr.gdgh-ins td.gdgh-code    { background: var(--ins-bg); color: var(--ins-fg); }
tr.gdgh-ins td.gdgh-line-num { background: var(--ins-line-bg); color: var(--ins-fg); border-color: var(--ins-line-bg); }

/* Deletions */
tr.gdgh-del td.gdgh-code    { background: var(--del-bg); color: var(--del-fg); }
tr.gdgh-del td.gdgh-line-num { background: var(--del-line-bg); color: var(--del-fg); border-color: var(--del-line-bg); }

/* Context */
tr.gdgh-cntx td.gdgh-code    { background: var(--bg); }
tr.gdgh-cntx td.gdgh-line-num { background: var(--bg); }

/* Side-by-side */
.gdgh-side .gdgh-file-body { overflow-x: auto; }
.gdgh-side-wrap { display: inline-block; min-width: 100%; }
.gdgh-side-table { table-layout: fixed; width: 100%; }
.gdgh-col-num  { width: 48px; }
.gdgh-col-code { width: calc(50% - 48px); }
/* Center divider between left and right panels */
.gdgh-side-table tr > td:nth-child(3) { border-left: 2px solid var(--border); }

/* Side-by-side cell colours (td-level, not tr-level) */
td.gdgh-ins.gdgh-code    { background: var(--ins-bg); color: var(--ins-fg); }
td.gdgh-ins.gdgh-line-num { background: var(--ins-line-bg); color: var(--ins-fg); border-color: var(--ins-line-bg); }
td.gdgh-del.gdgh-code    { background: var(--del-bg); color: var(--del-fg); }
td.gdgh-del.gdgh-line-num { background: var(--del-line-bg); color: var(--del-fg); border-color: var(--del-line-bg); }
td.gdgh-cntx.gdgh-code    { background: var(--bg); }
td.gdgh-cntx.gdgh-line-num { background: var(--bg); }
td.gdgh-empty { background: var(--empty-bg); border-color: var(--border); }

/* Binary */
.gdgh-binary {
  padding: 20px;
  text-align: center;
  color: var(--line-num);
  font-style: italic;
}

.added   { color: var(--ins-fg); }
.deleted { color: var(--del-fg); }

/* Responsive */
@media (max-width: 768px) {
  body { padding: 8px; }
  .gdgh-code { font-size: 11px; }
  .gdgh-line-num { width: 36px; min-width: 36px; padding: 0 6px; font-size: 11px; }
}
`)
}
