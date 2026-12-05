package filemerge

import "strings"

// Managed markdown block markers: "<!-- lsh:ID -->" and "<!-- /lsh:ID -->".
// Asset section markers: "<!-- section:NAME -->" and "<!-- /section:NAME -->".
const (
	markerOpenPrefix   = "<!-- lsh:"
	markerClosePrefix  = "<!-- /lsh:"
	sectionOpenPrefix  = "<!-- section:"
	sectionClosePrefix = "<!-- /section:"
	markerSuffix       = " -->"
)

// ExtractHTMLCommentSection returns the text between the first
// "<!-- section:NAME -->" and the first "<!-- /section:NAME -->" with leading
// whitespace removed, or content unchanged when there is no such pair.
func ExtractHTMLCommentSection(content, name string) string {
	open := sectionOpenPrefix + name + markerSuffix
	closer := sectionClosePrefix + name + markerSuffix
	start := strings.Index(content, open)
	end := strings.Index(content, closer)
	if start < 0 || end < 0 || end < start+len(open) {
		return content
	}
	return strings.TrimLeft(content[start+len(open):end], " \t\r\n")
}

// InjectMarkdownSection writes content as the managed block sectionID inside
// existing: it replaces the block when present, appends it when absent, and
// removes it when content is empty. Text outside the markers is not
// rewritten; lone markers are dropped first.
func InjectMarkdownSection(existing, sectionID, content string) string {
	open := markerOpenPrefix + sectionID + markerSuffix
	closer := markerClosePrefix + sectionID + markerSuffix

	text, start, end := repairLoneMarkers(existing, open, closer)
	if start < 0 {
		return appendSection(text, open, closer, content)
	}

	before := text[:start]
	after := dropFurtherBlocks(text[end+len(closer):], open, closer)
	if content == "" {
		return joinAfterRemoval(before, after)
	}
	var b strings.Builder
	b.Grow(len(before) + len(open) + len(content) + len(closer) + len(after) + 2)
	b.WriteString(before)
	writeBlock(&b, open, closer, content)
	b.WriteString(after)
	return b.String()
}

// repairLoneMarkers deletes closing markers that precede the first opening
// marker and opening markers with no closing marker at all. It returns the
// repaired text and the offsets of the first opener and first closer, or -1
// for both when no complete block is left.
func repairLoneMarkers(text, open, closer string) (string, int, int) {
	for {
		start := strings.Index(text, open)
		end := strings.Index(text, closer)
		switch {
		case end >= 0 && (start < 0 || end < start):
			text = text[:end] + text[end+len(closer):]
		case start >= 0 && end < 0:
			text = text[:start] + text[start+len(open):]
		case start < 0:
			return text, -1, -1
		default:
			return text, start, end
		}
	}
}

// dropFurtherBlocks removes every complete open..close block from text,
// keeping what lies between them. Unpaired markers stay.
func dropFurtherBlocks(text, open, closer string) string {
	start := strings.Index(text, open)
	if start < 0 {
		return text
	}
	var b strings.Builder
	for start >= 0 {
		length := strings.Index(text[start+len(open):], closer)
		if length < 0 {
			break
		}
		b.WriteString(text[:start])
		text = text[start+len(open)+length+len(closer):]
		start = strings.Index(text, open)
	}
	b.WriteString(text)
	return b.String()
}

func joinAfterRemoval(before, after string) string {
	after = strings.TrimPrefix(after, "\n")
	before = strings.TrimRight(before, "\n")
	switch {
	case after == "" && before == "":
		return ""
	case after == "":
		return before + "\n"
	case before == "":
		return after
	}
	return before + "\n" + after
}

func appendSection(text, open, closer, content string) string {
	if content == "" {
		return text
	}
	var b strings.Builder
	b.Grow(len(text) + len(open) + len(content) + len(closer) + 5)
	b.WriteString(text)
	if text != "" {
		if !strings.HasSuffix(text, "\n") {
			b.WriteByte('\n')
		}
		b.WriteByte('\n')
	}
	writeBlock(&b, open, closer, content)
	b.WriteByte('\n')
	return b.String()
}

func writeBlock(b *strings.Builder, open, closer, content string) {
	b.WriteString(open)
	b.WriteByte('\n')
	b.WriteString(content)
	if !strings.HasSuffix(content, "\n") {
		b.WriteByte('\n')
	}
	b.WriteString(closer)
}
