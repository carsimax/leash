package filemerge

import (
	"bytes"
	"encoding/json"
	"io"
	"sort"
)

const (
	permissionKey = "permission"
	catchAllKey   = "*"
	indentUnit    = "  "
)

// MarshalJSONPreservingPermissions encodes value. A map[string]any becomes an
// indented object (two spaces, LF, no trailing newline) with keys sorted,
// except inside a "permission" object, where keys that base already has keep
// base's order and new keys go first (after a leading "*": "allow"
// catch-all). Any other value gets the compact encoding/json form.
func MarshalJSONPreservingPermissions(base []byte, value any) ([]byte, error) {
	object, ok := value.(map[string]any)
	if !ok {
		return json.Marshal(value)
	}
	var order *keyOrder
	if mentionsPermission(object) {
		order = readKeyOrder(base)
	}
	enc := encoder{}
	if err := enc.object(object, 0, false, order); err != nil {
		return nil, err
	}
	return enc.out.Bytes(), nil
}

// encodeMember renders the value of one top-level member of object. Lines
// after the first start with linePrefix. order is the key order of the
// document the member belongs to (nil when unknown).
func encodeMember(object map[string]any, key, linePrefix string, order *keyOrder) ([]byte, error) {
	enc := encoder{linePrefix: linePrefix}
	if err := enc.value(object[key], 0, key == permissionKey, order.member(key)); err != nil {
		return nil, err
	}
	return enc.out.Bytes(), nil
}

// keyOrder records, for one object of the base document, the order of its
// keys and the nested objects, which is all the permission ordering needs.
type keyOrder struct {
	keys      []string
	objects   map[string]*keyOrder
	allowsAll bool // the first key is "*" and its value is the string "allow"
}

func (o *keyOrder) member(key string) *keyOrder {
	if o == nil {
		return nil
	}
	return o.objects[key]
}

// readKeyOrder reads the key order of base (comments, trailing commas and a
// BOM tolerated). It returns nil when base is not one JSON object.
func readKeyOrder(base []byte) *keyOrder {
	text := normalizeJSON(base)
	if !json.Valid(text) {
		return nil
	}
	order, _ := readKeyOrderValue(json.NewDecoder(bytes.NewReader(text)))
	return order
}

// readKeyOrderValue consumes one value from a decoder positioned on valid
// JSON. It returns the key order when the value is an object, and the text
// when it is a string.
func readKeyOrderValue(dec *json.Decoder) (*keyOrder, *string) {
	token, err := dec.Token()
	if err != nil {
		return nil, nil
	}
	switch typed := token.(type) {
	case string:
		return nil, &typed
	case json.Delim:
		if typed == '[' {
			for dec.More() {
				readKeyOrderValue(dec)
			}
			_, _ = dec.Token()
			return nil, nil
		}
		order := &keyOrder{objects: map[string]*keyOrder{}}
		for dec.More() {
			keyToken, err := dec.Token()
			key, isString := keyToken.(string)
			if err != nil || !isString {
				return nil, nil
			}
			object, text := readKeyOrderValue(dec)
			if len(order.keys) == 0 && key == catchAllKey && text != nil && *text == "allow" {
				order.allowsAll = true
			}
			order.keys = append(order.keys, key)
			if object != nil {
				order.objects[key] = object
			} else {
				delete(order.objects, key)
			}
		}
		_, _ = dec.Token()
		return order, nil
	}
	return nil, nil
}

// mentionsPermission reports whether any object in value has a "permission"
// key, the only case in which the base's key order matters.
func mentionsPermission(value any) bool {
	switch typed := value.(type) {
	case map[string]any:
		if _, ok := typed[permissionKey]; ok {
			return true
		}
		for _, member := range typed {
			if mentionsPermission(member) {
				return true
			}
		}
	case []any:
		for _, item := range typed {
			if mentionsPermission(item) {
				return true
			}
		}
	}
	return false
}

// encoder writes indented JSON in one pass, carrying the nesting depth
// instead of re-indenting nested output.
type encoder struct {
	out        bytes.Buffer
	linePrefix string
}

func (e *encoder) newline(depth int) {
	e.out.WriteByte('\n')
	e.out.WriteString(e.linePrefix)
	for i := 0; i < depth; i++ {
		e.out.WriteString(indentUnit)
	}
}

func (e *encoder) value(value any, depth int, inPermission bool, order *keyOrder) error {
	switch typed := value.(type) {
	case map[string]any:
		return e.object(typed, depth, inPermission, order)
	case []any:
		return e.array(typed, depth, inPermission)
	case json.Number:
		if typed != "" {
			_, _ = io.WriteString(&e.out, string(typed))
			return nil
		}
	}
	return e.scalar(value, depth)
}

// scalar writes anything that is not a generic object or array with
// encoding/json, indented to the current position.
func (e *encoder) scalar(value any, depth int) error {
	prefix := e.linePrefix
	for i := 0; i < depth; i++ {
		prefix += indentUnit
	}
	encoded, err := json.MarshalIndent(value, prefix, indentUnit)
	if err != nil {
		return err
	}
	e.out.Write(encoded)
	return nil
}

func (e *encoder) array(items []any, depth int, inPermission bool) error {
	if len(items) == 0 {
		e.out.WriteString("[]")
		return nil
	}
	e.out.WriteByte('[')
	for i, item := range items {
		if i > 0 {
			e.out.WriteByte(',')
		}
		e.newline(depth + 1)
		if err := e.value(item, depth+1, inPermission, nil); err != nil {
			return err
		}
	}
	e.newline(depth)
	e.out.WriteByte(']')
	return nil
}

func (e *encoder) object(object map[string]any, depth int, inPermission bool, order *keyOrder) error {
	if len(object) == 0 {
		e.out.WriteString("{}")
		return nil
	}
	var keys []string
	if inPermission {
		keys = permissionKeyOrder(object, order)
	} else {
		keys = sortedKeys(object)
	}
	e.out.WriteByte('{')
	for i, key := range keys {
		if i > 0 {
			e.out.WriteByte(',')
		}
		e.newline(depth + 1)
		if err := e.scalar(key, 0); err != nil {
			return err
		}
		e.out.WriteString(": ")
		if err := e.value(object[key], depth+1, inPermission || key == permissionKey, order.member(key)); err != nil {
			return err
		}
	}
	e.newline(depth)
	e.out.WriteByte('}')
	return nil
}

// permissionKeyOrder orders the keys of an object in permission scope: new
// keys sorted, then the keys base already has in base's order; a leading
// "*": "allow" in base stays first.
func permissionKeyOrder(object map[string]any, order *keyOrder) []string {
	if order == nil || len(order.keys) == 0 {
		return sortedKeys(object)
	}
	existing := make(map[string]struct{}, len(order.keys))
	for _, key := range order.keys {
		existing[key] = struct{}{}
	}
	fresh := make([]string, 0, len(object))
	for key := range object {
		if _, ok := existing[key]; !ok {
			fresh = append(fresh, key)
		}
	}
	sort.Strings(fresh)

	keys := make([]string, 0, len(object))
	_, hasCatchAll := object[catchAllKey]
	catchAllFirst := order.allowsAll && hasCatchAll
	if catchAllFirst {
		keys = append(keys, catchAllKey)
	}
	keys = append(keys, fresh...)
	for _, key := range order.keys {
		if _, ok := object[key]; !ok || (catchAllFirst && key == catchAllKey) {
			continue
		}
		keys = append(keys, key)
	}
	return keys
}

func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}
