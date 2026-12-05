package filemerge

import "fmt"

// JSONCTopLevelValueHasComments reports whether the top-level member key
// occurs exactly once in raw and its value holds a comment: one inside an
// object or array value, or one between the colon and the value. A comment
// after the value does not count.
func JSONCTopLevelValueHasComments(raw []byte, key string) bool {
	found := scanJSONCObject(raw, 0, len(raw)).find(raw, canonicalKey(key))
	return len(found) == 1 && hasComment(raw[found[0].valStart:found[0].valEnd])
}

// RemoveJSONCMembers deletes the members names of the object reached by
// following path from the root, editing only those members' own text. A
// member whose removal would detach or orphan a comment is left in place and
// reported in kept. With dropEmpty, an object emptied this way is removed
// from its parent too. When nothing changes the result is raw itself.
func RemoveJSONCMembers(raw []byte, path []string, names []string, dropEmpty bool) ([]byte, []string, error) {
	if len(path) == 0 || len(names) == 0 {
		return raw, nil, nil
	}
	if err := RejectDuplicateJSONKeys(raw); err != nil {
		return raw, nil, fmt.Errorf("refuse settings with duplicate or malformed keys: %w", err)
	}
	root, err := UnmarshalJSONObject(raw)
	if err != nil {
		return raw, nil, fmt.Errorf("refuse malformed settings: %w", err)
	}
	target := root
	for _, step := range path {
		next, ok := target[step].(map[string]any)
		if !ok {
			return raw, nil, nil
		}
		target = next
	}

	// regions[i] is the text of the object reached after i path steps.
	regions := make([]textRegion, 0, len(path)+1)
	regions = append(regions, textRegion{0, len(raw)})
	for _, step := range path {
		parent := regions[len(regions)-1]
		found := scanJSONCObject(raw, parent.start, parent.end).find(raw, canonicalKey(step))
		if len(found) != 1 {
			return raw, append([]string(nil), names...), nil
		}
		regions = append(regions, textRegion{found[0].valStart, found[0].valEnd})
	}

	doc := raw
	var kept []string
	removed := 0
	cut := func(level int, name string) bool {
		span, ok := memberRemovalSpan(doc, regions[level], canonicalKey(name))
		if !ok {
			return false
		}
		edited := make([]byte, 0, len(doc)-(span.end-span.start))
		edited = append(edited, doc[:span.start]...)
		doc = append(edited, doc[span.end:]...)
		for i := 0; i <= level; i++ {
			regions[i].end -= span.end - span.start
		}
		return true
	}
	for _, name := range names {
		if _, ok := target[name]; !ok {
			continue
		}
		if cut(len(path), name) {
			removed++
		} else {
			kept = append(kept, name)
		}
	}
	if removed == 0 {
		return raw, kept, nil
	}
	if dropEmpty && removed == len(target) {
		cut(len(path)-1, path[len(path)-1])
	}
	return doc, kept, nil
}

// textRegion is a half-open byte range of a document.
type textRegion struct{ start, end int }

// memberRemovalSpan returns the bytes to delete so the member spelled
// canonical leaves the object in region, or false when removing it would
// touch a comment or the member cannot be isolated.
func memberRemovalSpan(doc []byte, region textRegion, canonical []byte) (textRegion, bool) {
	found := scanJSONCObject(doc, region.start, region.end).find(doc, canonical)
	if len(found) != 1 {
		return textRegion{}, false
	}
	member := found[0]
	if hasComment(doc[member.keyStart:member.valEnd]) {
		return textRegion{}, false
	}
	if member.sep < 0 || member.sepComment || (doc[member.sep] != '{' && doc[member.sep] != ',') {
		return textRegion{}, false
	}
	afterComma := doc[member.sep] == ','

	// A comment on the value's own line belongs to the member.
	inline := skipInlineSpace(doc, member.valEnd, region.end)
	if _, _, ok := commentEnd(doc, inline, region.end); ok {
		return textRegion{}, false
	}
	next, laterComments := skipSpaceAndComments(doc, member.valEnd, region.end)
	if next >= region.end {
		return textRegion{}, false
	}

	memberStart := member.keyStart
	ownsLineStart := onlyIndentBefore(doc, member.keyStart)
	if ownsLineStart {
		memberStart = lineStart(doc, member.keyStart)
	}

	switch {
	case doc[next] == ',' && !laterComments:
		end := skipInlineSpace(doc, next+1, region.end)
		if _, _, ok := commentEnd(doc, end, region.end); ok {
			return textRegion{}, false
		}
		if end < region.end && doc[end] == '\n' {
			end++
		}
		return textRegion{memberStart, end}, true

	case doc[next] == ',':
		if !afterComma {
			return textRegion{}, false
		}
		return textRegion{member.sep, member.valEnd}, true

	case doc[next] == '}' && laterComments:
		// The separator before the member stays: a "," keeps the comments
		// attached to the previous member, a "{" opens the object.
		if ownsLineStart && inline < region.end && doc[inline] == '\n' {
			return textRegion{memberStart, inline + 1}, true
		}
		return textRegion{member.keyStart, member.valEnd}, true

	case doc[next] == '}':
		if afterComma {
			return textRegion{member.sep, member.valEnd}, true
		}
		return textRegion{member.sep + 1, member.valEnd}, true
	}
	return textRegion{}, false
}
