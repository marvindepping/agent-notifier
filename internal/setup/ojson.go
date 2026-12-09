package setup

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// Object is a JSON object that keeps its key order, so editing someone's settings file
// changes only what Agent Notifier owns.
type Object struct {
	Keys []string
	Vals map[string]any
}

func NewObject() *Object { return &Object{Vals: map[string]any{}} }

func (o *Object) Get(key string) (any, bool) {
	v, ok := o.Vals[key]
	return v, ok
}

// Set replaces a value in place or appends a new key at the end.
func (o *Object) Set(key string, v any) {
	if _, ok := o.Vals[key]; !ok {
		o.Keys = append(o.Keys, key)
	}
	o.Vals[key] = v
}

func (o *Object) Delete(key string) {
	if _, ok := o.Vals[key]; !ok {
		return
	}
	delete(o.Vals, key)
	for i, k := range o.Keys {
		if k == key {
			o.Keys = append(o.Keys[:i], o.Keys[i+1:]...)
			break
		}
	}
}

// Decode parses JSON into *Object, []any and scalars (json.Number for numbers).
func Decode(data []byte) (any, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	v, err := decodeValue(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err != io.EOF {
		return nil, errors.New("unexpected data after JSON value")
	}
	return v, nil
}

func decodeValue(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := NewObject()
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, _ := keyTok.(string)
				val, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				obj.Set(key, val)
			}
			_, err := dec.Token()
			return obj, err
		case '[':
			list := []any{}
			for dec.More() {
				val, err := decodeValue(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, val)
			}
			_, err := dec.Token()
			return list, err
		}
		return nil, errors.New("unexpected delimiter")
	default:
		return t, nil
	}
}

// Encode writes the value with two-space indentation and a final newline.
func Encode(v any) []byte { return EncodeIndent(v, "  ") }

// EncodeIndent writes the value with the given indentation unit and a final newline.
func EncodeIndent(v any, unit string) []byte {
	var b bytes.Buffer
	encodeValue(&b, v, 0, unit)
	b.WriteByte('\n')
	return b.Bytes()
}

// detectIndent finds the indentation unit of an existing JSON file from the first key of
// its root object (two spaces if the file is new or compact).
func detectIndent(data []byte) string {
	lines := strings.Split(string(data), "\n")
	for i, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if strings.TrimSpace(line) != "{" || i+1 >= len(lines) {
			return "  "
		}
		next := lines[i+1]
		trimmed := strings.TrimLeft(next, " \t")
		if trimmed != next && strings.HasPrefix(trimmed, `"`) {
			return next[:len(next)-len(trimmed)]
		}
		return "  "
	}
	return "  "
}

func encodeValue(b *bytes.Buffer, v any, depth int, unit string) {
	indent := strings.Repeat(unit, depth)
	switch t := v.(type) {
	case *Object:
		if len(t.Keys) == 0 {
			b.WriteString("{}")
			return
		}
		b.WriteString("{\n")
		for i, k := range t.Keys {
			b.WriteString(indent + unit)
			writeString(b, k)
			b.WriteString(": ")
			encodeValue(b, t.Vals[k], depth+1, unit)
			if i < len(t.Keys)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(indent + "}")
	case []any:
		if len(t) == 0 {
			b.WriteString("[]")
			return
		}
		b.WriteString("[\n")
		for i, item := range t {
			b.WriteString(indent + unit)
			encodeValue(b, item, depth+1, unit)
			if i < len(t)-1 {
				b.WriteByte(',')
			}
			b.WriteByte('\n')
		}
		b.WriteString(indent + "]")
	case string:
		writeString(b, t)
	case json.Number:
		b.WriteString(t.String())
	case int:
		b.WriteString(json.Number(itoa(t)).String())
	case bool:
		if t {
			b.WriteString("true")
		} else {
			b.WriteString("false")
		}
	case nil:
		b.WriteString("null")
	default:
		data, _ := json.Marshal(t)
		b.Write(data)
	}
}

func itoa(i int) string {
	data, _ := json.Marshal(i)
	return string(data)
}

func writeString(b *bytes.Buffer, s string) {
	enc := json.NewEncoder(b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	b.Truncate(b.Len() - 1) // drop the encoder's newline
}
