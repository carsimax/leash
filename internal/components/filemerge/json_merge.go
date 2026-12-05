package filemerge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// jsonBOM is the UTF-8 byte order mark. Readers ignore one at offset 0 and
// merge writers re-emit it when the base had one.
var jsonBOM = []byte{0xEF, 0xBB, 0xBF}

const (
	replaceSentinelKey = "__replace__"
	jsoncSuffix        = ".jsonc"
)

// splitBOM returns raw without a leading BOM and whether it had one.
func splitBOM(raw []byte) ([]byte, bool) {
	if bytes.HasPrefix(raw, jsonBOM) {
		return raw[len(jsonBOM):], true
	}
	return raw, false
}

func isBlank(raw []byte) bool {
	return len(bytes.TrimSpace(raw)) == 0
}

// normalizeJSON returns raw without a leading BOM, without comments and
// without trailing commas. Strings are left alone.
func normalizeJSON(raw []byte) []byte {
	text, _ := splitBOM(raw)

	// Comments first: nothing replaces a removed comment.
	stripped := make([]byte, 0, len(text))
	for i := 0; i < len(text); {
		if text[i] == '"' {
			end := stringEnd(text, i, len(text))
			stripped = append(stripped, text[i:end]...)
			i = end
			continue
		}
		if end, _, ok := commentEnd(text, i, len(text)); ok {
			i = end
			continue
		}
		stripped = append(stripped, text[i])
		i++
	}

	// Then commas followed only by whitespace and a closing bracket.
	out := stripped[:0]
	for i := 0; i < len(stripped); {
		c := stripped[i]
		if c == '"' {
			end := stringEnd(stripped, i, len(stripped))
			out = append(out, stripped[i:end]...)
			i = end
			continue
		}
		if c == ',' {
			next := skipSpace(stripped, i+1, len(stripped))
			if next < len(stripped) && (stripped[next] == '}' || stripped[next] == ']') {
				i++
				continue
			}
		}
		out = append(out, c)
		i++
	}
	return out
}

// DecodeStrictJSONObject decodes exactly one strict JSON document into a map,
// keeping every number as a json.Number. The document "null" yields a nil
// map.
func DecodeStrictJSONObject(raw []byte) (map[string]any, error) {
	var whole json.RawMessage
	if err := json.Unmarshal(raw, &whole); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var object map[string]any
	if err := decoder.Decode(&object); err != nil {
		return nil, err
	}
	return object, nil
}

// UnmarshalJSONObject decodes a settings document leniently: a BOM, comments
// and trailing commas are tolerated, and an empty document is an empty
// object.
func UnmarshalJSONObject(raw []byte) (map[string]any, error) {
	text, _ := splitBOM(raw)
	if isBlank(text) {
		return map[string]any{}, nil
	}
	if object, err := DecodeStrictJSONObject(text); err == nil {
		return object, nil
	}
	return DecodeStrictJSONObject(normalizeJSON(text))
}

// RejectDuplicateJSONKeys returns an error for the first object key that
// appears twice within one object, at any depth of the first JSON value.
func RejectDuplicateJSONKeys(raw []byte) error {
	text, _ := splitBOM(raw)
	if isBlank(text) {
		return nil
	}
	decoder := json.NewDecoder(bytes.NewReader(normalizeJSON(text)))
	decoder.UseNumber()

	// One frame per open container; a nil frame is an array.
	type frame struct {
		seen    map[string]struct{}
		wantKey bool
	}
	var stack []*frame
	for {
		token, err := decoder.Token()
		if err != nil {
			return err
		}
		var top *frame
		if len(stack) > 0 {
			top = stack[len(stack)-1]
		}
		if delim, ok := token.(json.Delim); ok {
			switch delim {
			case '{':
				stack = append(stack, &frame{seen: map[string]struct{}{}, wantKey: true})
				continue
			case '[':
				stack = append(stack, nil)
				continue
			}
			stack = stack[:len(stack)-1]
			if len(stack) > 0 {
				top = stack[len(stack)-1]
			} else {
				return nil
			}
		} else if top != nil && top.wantKey {
			key, _ := token.(string)
			if _, dup := top.seen[key]; dup {
				return fmt.Errorf("duplicate JSON key %q", key)
			}
			top.seen[key] = struct{}{}
			top.wantKey = false
			continue
		}
		// A value just ended.
		if len(stack) == 0 {
			return nil
		}
		if top != nil {
			top.wantKey = true
		}
	}
}

// mergeObjects overlays overlay onto base and returns a new map. With protect
// set, restrictive permission rules in base survive a more permissive
// overlay. inPermission tells whether the objects sit below a "permission"
// key.
func mergeObjects(base, overlay map[string]any, protect, inPermission bool) map[string]any {
	merged := make(map[string]any, len(base)+len(overlay))
	for key, value := range base {
		merged[key] = value
	}
	for key, value := range overlay {
		scope := inPermission || key == permissionKey
		current, exists := merged[key]
		currentObject, currentIsObject := current.(map[string]any)
		if protect && scope && exists && keepsRestriction(current, currentIsObject, value) {
			continue
		}
		valueObject, valueIsObject := value.(map[string]any)
		switch {
		case valueIsObject && isReplaceSentinel(valueObject):
			merged[key] = valueObject[replaceSentinelKey]
		case valueIsObject && !exists:
			merged[key] = mergeObjects(nil, valueObject, protect, scope)
		case valueIsObject && currentIsObject:
			merged[key] = mergeObjects(currentObject, valueObject, protect, scope)
		default:
			merged[key] = value
		}
	}
	return merged
}

// keepsRestriction reports whether a permission value already in place wins
// over the overlay value: "deny" always, "ask" unless the overlay denies, and
// a rule object against a bare "allow" or "ask".
func keepsRestriction(current any, currentIsObject bool, overlay any) bool {
	if currentIsObject {
		return overlay == "allow" || overlay == "ask"
	}
	switch current {
	case "deny":
		return true
	case "ask":
		return overlay != "deny"
	}
	return false
}

func isReplaceSentinel(object map[string]any) bool {
	if len(object) != 1 {
		return false
	}
	_, ok := object[replaceSentinelKey]
	return ok
}

// withBOM returns a fresh slice holding text, prefixed with a BOM on demand.
func withBOM(text []byte, bom bool) []byte {
	size := len(text)
	if bom {
		size += len(jsonBOM)
	}
	out := make([]byte, 0, size)
	if bom {
		out = append(out, jsonBOM...)
	}
	return append(out, text...)
}

// MergeJSONObjects overlays overlayJSON onto baseJSON and returns normalized
// JSON: sorted keys (permission order aside), two-space indentation, one
// final newline. A base that cannot be read as an object counts as empty.
func MergeJSONObjects(baseJSON []byte, overlayJSON []byte) ([]byte, error) {
	body, bom := splitBOM(baseJSON)
	base, err := UnmarshalJSONObject(body)
	if err != nil {
		base = nil
	}
	overlay, err := UnmarshalJSONObject(overlayJSON)
	if err != nil {
		return nil, fmt.Errorf("unmarshal overlay json: %w", err)
	}
	encoded, err := MarshalJSONPreservingPermissions(body, mergeObjects(base, overlay, true, false))
	if err != nil {
		return nil, fmt.Errorf("marshal merged json: %w", err)
	}
	return withBOM(append(encoded, '\n'), bom), nil
}

// MergeJSONCObjects overlays overlayJSON onto baseJSON by rewriting only the
// text of the top-level members the overlay names, so comments and layout
// elsewhere survive. A refusal returns baseJSON itself with the error.
func MergeJSONCObjects(baseJSON []byte, overlayJSON []byte) ([]byte, error) {
	body, bom := splitBOM(baseJSON)
	if isBlank(body) {
		return MergeJSONObjects(baseJSON, overlayJSON)
	}
	if err := RejectDuplicateJSONKeys(body); err != nil {
		return baseJSON, fmt.Errorf("refuse to merge JSONC settings; resolve duplicate keys and retry: %w", err)
	}
	base, err := UnmarshalJSONObject(body)
	if err != nil {
		return baseJSON, fmt.Errorf("refuse to merge malformed jsonc: %w", err)
	}
	overlay, err := UnmarshalJSONObject(overlayJSON)
	if err != nil {
		return nil, fmt.Errorf("unmarshal overlay json: %w", err)
	}

	keys := sortedKeys(overlay)
	scan := scanJSONCObject(body, 0, len(body))
	for _, key := range keys {
		found := scan.find(body, canonicalKey(key))
		_, inBase := base[key]
		switch {
		case len(found) == 0 && inBase:
			return baseJSON, fmt.Errorf("refuse to rewrite JSONC %q with an escaped key spelling; use its unescaped spelling and retry", key)
		case len(found) > 1:
			return baseJSON, fmt.Errorf("refuse to merge jsonc with duplicate touched top-level key %q", key)
		case len(found) == 1 && bytes.IndexByte(body[found[0].valStart:found[0].valEnd], '/') >= 0 && JSONCTopLevelValueHasComments(body, key):
			return baseJSON, fmt.Errorf("refuse to rewrite JSONC %q with nested comments; move comments outside this value before retrying", key)
		}
	}

	edited, err := upsertJSONCMembers(body, scan, keys, mergeObjects(base, overlay, true, false))
	if err != nil {
		return nil, fmt.Errorf("marshal merged json: %w", err)
	}
	if !bytes.HasSuffix(edited, []byte("\n")) {
		edited = append(edited, '\n')
	}
	return withBOM(edited, bom), nil
}

// MergeJSONObjectsForPath picks the comment-preserving merge for a path that
// ends in ".jsonc" and the strict merge for any other path.
func MergeJSONObjectsForPath(path string, baseJSON []byte, overlayJSON []byte) ([]byte, error) {
	if strings.HasSuffix(path, jsoncSuffix) {
		return MergeJSONCObjects(baseJSON, overlayJSON)
	}
	return MergeJSONObjects(baseJSON, overlayJSON)
}

// MergeJSONDefaultsForPath fills defaultsJSON under the user's baseJSON:
// every user value wins and defaults only fill gaps. A ".jsonc" path keeps
// the document's text and edits the defaults' top-level members in place.
func MergeJSONDefaultsForPath(path string, baseJSON, defaultsJSON []byte) ([]byte, error) {
	body, bom := splitBOM(baseJSON)
	base, err := UnmarshalJSONObject(body)
	if err != nil {
		return nil, fmt.Errorf("refuse defaults over unreadable settings: %w", err)
	}
	defaults, err := UnmarshalJSONObject(defaultsJSON)
	if err != nil {
		return nil, err
	}
	merged := mergeObjects(defaults, base, false, false)

	if !strings.HasSuffix(path, jsoncSuffix) || isBlank(body) {
		encoded, err := MarshalJSONPreservingPermissions(body, merged)
		if err != nil {
			return nil, err
		}
		return withBOM(append(encoded, '\n'), bom), nil
	}

	keys := sortedKeys(defaults)
	scan := scanJSONCObject(body, 0, len(body))
	for _, key := range keys {
		if len(scan.find(body, canonicalKey(key))) > 1 {
			return nil, fmt.Errorf("duplicate defaults key %q", key)
		}
	}
	edited, err := upsertJSONCMembers(body, scan, keys, merged)
	if err != nil {
		return nil, err
	}
	edited = append(bytes.TrimRight(edited, "\n"), '\n')
	return withBOM(edited, bom), nil
}

// CommentsNotPreservedWarning is the message shown when a JSONC file had to
// be rewritten as strict JSON.
func CommentsNotPreservedWarning(path string, cause error) string {
	return fmt.Sprintf("comments in %s could not be preserved (%v); the file was normalized to strict JSON", path, cause)
}

// canonicalKey spells key the way encoding/json writes a string, the only
// spelling the JSONC text edits look for.
func canonicalKey(key string) []byte {
	encoded, err := json.Marshal(key)
	if err != nil {
		return []byte(`""`)
	}
	return encoded
}

// upsertJSONCMembers writes the members keys of merged into body: a member
// the document already has gets its value text replaced, a missing one is
// inserted before the root object's closing brace. scan must describe body,
// and keys must be sorted so the output is deterministic. The result is a
// new slice.
func upsertJSONCMembers(body []byte, scan jsoncObject, keys []string, merged map[string]any) ([]byte, error) {
	type replacement struct {
		member jsoncMember
		key    string
	}
	var replacements []replacement
	var insertions []string
	needsOrder := false
	for _, key := range keys {
		needsOrder = needsOrder || key == permissionKey || mentionsPermission(merged[key])
		if found := scan.find(body, canonicalKey(key)); len(found) > 0 {
			replacements = append(replacements, replacement{member: found[0], key: key})
		} else {
			insertions = append(insertions, key)
		}
	}
	sort.Slice(replacements, func(i, j int) bool {
		return replacements[i].member.valStart < replacements[j].member.valStart
	})
	var order *keyOrder
	if needsOrder {
		order = readKeyOrder(body)
	}

	var out bytes.Buffer
	out.Grow(len(body) + 64)
	cursor := 0
	for _, r := range replacements {
		value, err := encodeMember(merged, r.key, string(lineIndent(body, r.member.valStart)), order)
		if err != nil {
			return nil, err
		}
		out.Write(body[cursor:r.member.valStart])
		out.Write(value)
		cursor = r.member.valEnd
	}
	if len(insertions) == 0 || scan.closeBrace < 0 {
		out.Write(body[cursor:])
		return out.Bytes(), nil
	}

	headEnd := scan.closeBrace
	for headEnd > cursor && isJSONSpace(body[headEnd-1]) {
		headEnd--
	}
	if scan.lastSig >= 0 && body[scan.lastSig] != '{' && body[scan.lastSig] != ',' {
		// The comma must not land inside a trailing "//" comment.
		comma := headEnd
		if scan.endsInLineComment {
			comma = scan.lastSig + 1
		}
		out.Write(body[cursor:comma])
		out.WriteByte(',')
		cursor = comma
	}
	out.Write(body[cursor:headEnd])
	for i, key := range insertions {
		value, err := encodeMember(merged, key, indentUnit, order)
		if err != nil {
			return nil, err
		}
		if i > 0 {
			out.WriteByte(',')
		}
		out.WriteString("\n" + indentUnit)
		out.Write(canonicalKey(key))
		out.WriteString(": ")
		out.Write(value)
	}
	out.WriteByte('\n')
	out.Write(body[scan.closeBrace:])
	return out.Bytes(), nil
}
