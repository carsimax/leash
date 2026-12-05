package filemerge

import "bytes"

// One scanner serves every JSONC text edit. It walks a region of a document
// that holds one object, tracking strings, comments and bracket depth, and
// records the span of each member of that object.

// jsoncMember is one "key": value pair at depth 1 of the scanned region.
// All offsets index the scanned document.
type jsoncMember struct {
	keyStart, keyEnd int // the key token, quotes included
	valStart, valEnd int // the value extent
	// sep is the offset of the last significant byte before the key (-1
	// when there is none); sepComment tells whether a comment lies between
	// that byte and the key.
	sep        int
	sepComment bool
}

// jsoncObject is the result of scanning one object's text.
type jsoncObject struct {
	members []jsoncMember
	// closeBrace is the offset of the "}" that returns the depth to zero,
	// or -1 when the region has no such brace.
	closeBrace int
	// lastSig is the offset of the last significant byte before closeBrace
	// (-1 when there is none); endsInLineComment tells whether the last
	// thing before closeBrace, whitespace aside, is a "//" comment.
	lastSig           int
	endsInLineComment bool
}

func isJSONSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r' || c == '\n'
}

func isInlineSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\r'
}

// stringEnd returns the offset just past the string token that starts at
// text[start] (a quote), honoring backslash escapes.
func stringEnd(text []byte, start, limit int) int {
	for i := start + 1; i < limit; i++ {
		switch text[i] {
		case '\\':
			i++
		case '"':
			return i + 1
		}
	}
	return limit
}

// commentEnd reports whether a comment starts at text[start] and where it
// ends: a "//" comment ends before its LF, a "/* */" comment after its
// terminator (or at limit when unterminated).
func commentEnd(text []byte, start, limit int) (end int, line, ok bool) {
	if start+1 >= limit || text[start] != '/' {
		return start, false, false
	}
	switch text[start+1] {
	case '/':
		if lf := bytes.IndexByte(text[start:limit], '\n'); lf >= 0 {
			return start + lf, true, true
		}
		return limit, true, true
	case '*':
		if term := bytes.Index(text[start+2:limit], []byte("*/")); term >= 0 {
			return start + 2 + term + 2, false, true
		}
		return limit, false, true
	}
	return start, false, false
}

// skipSpace returns the first offset at or after start that is not
// whitespace.
func skipSpace(text []byte, start, limit int) int {
	for start < limit && isJSONSpace(text[start]) {
		start++
	}
	return start
}

// skipInlineSpace is skipSpace that stops at a line break.
func skipInlineSpace(text []byte, start, limit int) int {
	for start < limit && isInlineSpace(text[start]) {
		start++
	}
	return start
}

// skipSpaceAndComments returns the first offset at or after start that is
// neither whitespace nor inside a comment, and whether it passed a comment.
func skipSpaceAndComments(text []byte, start, limit int) (int, bool) {
	sawComment := false
	for start < limit {
		if isJSONSpace(text[start]) {
			start++
			continue
		}
		end, _, ok := commentEnd(text, start, limit)
		if !ok {
			break
		}
		sawComment = true
		start = end
	}
	return start, sawComment
}

// hasComment reports whether text holds a comment outside its strings.
func hasComment(text []byte) bool {
	for i := 0; i < len(text); {
		switch text[i] {
		case '"':
			i = stringEnd(text, i, len(text))
		case '/':
			if _, _, ok := commentEnd(text, i, len(text)); ok {
				return true
			}
			i++
		default:
			i++
		}
	}
	return false
}

// bracketEnd returns the offset just past the bracket that matches the one
// at text[start], skipping strings and comments.
func bracketEnd(text []byte, start, limit int) int {
	depth := 0
	for i := start; i < limit; {
		switch text[i] {
		case '"':
			i = stringEnd(text, i, limit)
			continue
		case '/':
			if end, _, ok := commentEnd(text, i, limit); ok {
				i = end
				continue
			}
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return limit
}

// memberBoundary returns the offset of the next "," at the current depth or
// of the bracket that closes the enclosing object, whichever comes first.
func memberBoundary(text []byte, start, limit int) int {
	depth := 0
	for i := start; i < limit; {
		switch text[i] {
		case '"':
			i = stringEnd(text, i, limit)
			continue
		case '/':
			if end, _, ok := commentEnd(text, i, limit); ok {
				i = end
				continue
			}
		case '{', '[':
			depth++
		case '}', ']':
			if depth == 0 {
				return i
			}
			depth--
		case ',':
			if depth == 0 {
				return i
			}
		}
		i++
	}
	return limit
}

// valueExtent returns the end of the value that starts at text[start]: its
// syntactic end, or, when a comment or the member boundary comes first, the
// boundary with trailing whitespace excluded.
func valueExtent(text []byte, start, limit int) int {
	if start >= limit {
		return start
	}
	switch c := text[start]; c {
	case '"':
		return stringEnd(text, start, limit)
	case '{', '[':
		return bracketEnd(text, start, limit)
	case ',', '}', ']':
		return start
	default:
		if _, _, ok := commentEnd(text, start, limit); ok {
			end := memberBoundary(text, start, limit)
			for end > start && isJSONSpace(text[end-1]) {
				end--
			}
			return end
		}
		end := start
		for end < limit && !isJSONSpace(text[end]) && text[end] != ',' && text[end] != '}' && text[end] != ']' && text[end] != '/' {
			end++
		}
		if end == start {
			end++ // a lone "/" is not a comment; keep the scan moving
		}
		return end
	}
}

// scanJSONCObject scans text[start:limit] and records the members of the
// first object it holds.
func scanJSONCObject(text []byte, start, limit int) jsoncObject {
	object := jsoncObject{closeBrace: -1, lastSig: -1}
	depth := 0
	lastSig := -1
	commentSinceSig := false
	lineCommentLast := false

	for i := start; i < limit; {
		c := text[i]
		if isJSONSpace(c) {
			i++
			continue
		}
		if end, line, ok := commentEnd(text, i, limit); ok {
			commentSinceSig = true
			lineCommentLast = line
			i = end
			continue
		}
		sig, next := i, i+1
		switch c {
		case '"':
			next = stringEnd(text, i, limit)
			sig = next - 1
			if depth != 1 {
				break
			}
			colon, _ := skipSpaceAndComments(text, next, limit)
			if colon >= limit || text[colon] != ':' {
				break
			}
			member := jsoncMember{keyStart: i, keyEnd: next, sep: lastSig, sepComment: commentSinceSig}
			member.valStart = skipSpace(text, colon+1, limit)
			member.valEnd = valueExtent(text, member.valStart, limit)
			object.members = append(object.members, member)
			sig, next = colon, colon+1
			if member.valEnd > member.valStart {
				sig, next = member.valEnd-1, member.valEnd
			}
		case '{', '[':
			depth++
		case '}', ']':
			depth--
			if depth == 0 && c == '}' && object.closeBrace < 0 {
				object.closeBrace = i
				object.lastSig = lastSig
				object.endsInLineComment = commentSinceSig && lineCommentLast
			}
		}
		lastSig = sig
		commentSinceSig = false
		lineCommentLast = false
		i = next
	}
	return object
}

// find returns the members whose key token is spelled exactly as canonical.
func (o jsoncObject) find(text, canonical []byte) []jsoncMember {
	var found []jsoncMember
	for _, member := range o.members {
		if bytes.Equal(text[member.keyStart:member.keyEnd], canonical) {
			found = append(found, member)
		}
	}
	return found
}

// lineStart returns the offset of the first byte of the line holding offset.
func lineStart(text []byte, offset int) int {
	return bytes.LastIndexByte(text[:offset], '\n') + 1
}

// lineIndent returns the leading spaces and tabs of the line holding offset.
func lineIndent(text []byte, offset int) []byte {
	start := lineStart(text, offset)
	end := start
	for end < len(text) && (text[end] == ' ' || text[end] == '\t') {
		end++
	}
	return text[start:end]
}

// onlyIndentBefore reports whether nothing but spaces and tabs lies between
// the start of the line and offset.
func onlyIndentBefore(text []byte, offset int) bool {
	for i := lineStart(text, offset); i < offset; i++ {
		if text[i] != ' ' && text[i] != '\t' {
			return false
		}
	}
	return true
}
