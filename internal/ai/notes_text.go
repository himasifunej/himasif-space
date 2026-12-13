package ai

import (
	"strings"
	"unicode/utf8"

	"github.com/himasifunej/himasif-space/internal/api"
)

// NoteBlocks turns the text an AI sends (a small subset of Markdown) into
// note blocks: "#", "##", "###" headings; "- [ ]" and "- [x]" checklists;
// "-", "*" or "•" bulleted lists; "1." numbered lists; "> " a callout;
// "---" a divider; any other line a paragraph. Lines of one list form one
// block. Text is kept as it came (no bold or links): forwarded chat text
// is data, never markup to run. Long lines are cut into blocks of at most
// api.NoteMaxBlockText characters.
func NoteBlocks(text string) []api.NoteBlock {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	out := []api.NoteBlock{}
	var list *api.NoteBlock
	flush := func() {
		if list != nil {
			out = append(out, *list)
			list = nil
		}
	}
	item := func(kind, s string, checked bool) {
		if list == nil || list.Type != kind {
			flush()
			list = &api.NoteBlock{Type: kind}
		}
		list.Items = append(list.Items, api.NoteListItem{Spans: []api.Span{{Text: noteCut(s, api.NoteMaxBlockText)}}, Checked: checked})
	}
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		switch {
		case line == "":
			flush()
		case line == "---" || line == "***":
			flush()
			out = append(out, api.NoteBlock{Type: api.BlockDivider})
		case strings.HasPrefix(line, "### "), strings.HasPrefix(line, "## "), strings.HasPrefix(line, "# "):
			flush()
			level := strings.Index(line, " ")
			h := strings.TrimSpace(line[level:])
			if h == "" {
				continue
			}
			out = append(out, api.NoteBlock{Type: api.BlockHeading, Level: level, Text: noteCut(h, api.NoteMaxHeadingText)})
		case noteHasPrefix(line, "- [ ] ", "* [ ] ", "- [] "):
			item(api.BlockChecklist, noteAfter(line, "] "), false)
		case noteHasPrefix(line, "- [x] ", "- [X] ", "* [x] ", "* [X] "):
			item(api.BlockChecklist, noteAfter(line, "] "), true)
		case noteHasPrefix(line, "- ", "* ", "• "):
			_, rest, _ := strings.Cut(line, " ")
			item(api.BlockBulletedList, strings.TrimSpace(rest), false)
		case noteNumbered(line) != "":
			item(api.BlockNumberedList, noteNumbered(line), false)
		case strings.HasPrefix(line, ">"):
			flush()
			s := strings.TrimSpace(strings.TrimPrefix(line, ">"))
			if s != "" {
				out = append(out, api.NoteBlock{Type: api.BlockCallout, Variant: api.CalloutInfo, Spans: []api.Span{{Text: noteCut(s, api.NoteMaxBlockText)}}})
			}
		default:
			flush()
			for _, part := range noteChunks(line, api.NoteMaxBlockText) {
				out = append(out, api.NoteBlock{Type: api.BlockParagraph, Spans: []api.Span{{Text: part}}})
			}
		}
	}
	flush()
	return out
}

// BlockText is a block as one line of text, for reading a note back to an
// AI: the same subset NoteBlocks reads.
func BlockText(b api.NoteBlock) string {
	spans := func(ss []api.Span) string {
		var sb strings.Builder
		for _, s := range ss {
			sb.WriteString(s.Text)
		}
		return sb.String()
	}
	switch b.Type {
	case api.BlockHeading:
		return strings.Repeat("#", max(1, b.Level)) + " " + b.Text
	case api.BlockParagraph:
		return spans(b.Spans)
	case api.BlockCallout:
		return "> " + spans(b.Spans)
	case api.BlockDivider:
		return "---"
	case api.BlockBulletedList, api.BlockNumberedList, api.BlockChecklist:
		lines := []string{}
		for i, it := range b.Items {
			prefix := "- "
			switch b.Type {
			case api.BlockNumberedList:
				prefix = noteItoa(i+1) + ". "
			case api.BlockChecklist:
				prefix = "- [ ] "
				if it.Checked {
					prefix = "- [x] "
				}
			}
			lines = append(lines, prefix+spans(it.Spans))
		}
		return strings.Join(lines, "\n")
	case api.BlockTable:
		return "(tabel " + strings.Join(b.Columns, " | ") + ")"
	case api.BlockToggle:
		lines := []string{"▸ " + b.Text}
		for _, c := range b.Children {
			lines = append(lines, "  "+BlockText(c))
		}
		return strings.Join(lines, "\n")
	}
	return "(" + b.Type + ")"
}

func noteItoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return noteItoa(n/10) + string(rune('0'+n%10))
}

func noteHasPrefix(s string, prefixes ...string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func noteAfter(s, sep string) string {
	_, rest, _ := strings.Cut(s, sep)
	return strings.TrimSpace(rest)
}

// numbered returns the text of "12. teks" or "12) teks", or "".
func noteNumbered(s string) string {
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i > 3 || i+1 >= len(s) || (s[i] != '.' && s[i] != ')') || s[i+1] != ' ' {
		return ""
	}
	return strings.TrimSpace(s[i+2:])
}

func noteCut(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}

func noteChunks(s string, n int) []string {
	r := []rune(s)
	if len(r) <= n {
		return []string{s}
	}
	out := []string{}
	for len(r) > n {
		out = append(out, string(r[:n]))
		r = r[n:]
	}
	if len(r) > 0 {
		out = append(out, string(r))
	}
	return out
}
