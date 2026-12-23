package tickerall

import (
	"encoding/json"
	"maps"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// marshal writes a request body. The field names and what is left out are those of encoding/json, but secrets
// are written, nothing is escaped for HTML, and a value JSON cannot carry is refused by name.
func marshal(value any) ([]byte, error) {
	return appendValue(nil, "body", reflect.ValueOf(value))
}

// A field of a request with more than one state ([Patch]).
type patched interface{ content() any }

func appendValue(b []byte, name string, v reflect.Value) ([]byte, error) {
	if !v.IsValid() {
		return append(b, "null"...), nil
	}
	switch value := v.Interface().(type) {
	case Secret:
		if value.IsZero() {
			return append(b, "null"...), nil
		}
		return appendText(b, name, value.Expose())
	case patched:
		return appendValue(b, name, reflect.ValueOf(value.content()))
	case Time:
		text, err := value.timeText()
		if err != nil {
			return nil, err
		}
		return appendText(b, name, text)
	}
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return append(b, "null"...), nil
		}
		return appendValue(b, name, v.Elem())
	case reflect.String:
		return appendText(b, name, v.String())
	case reflect.Bool:
		return strconv.AppendBool(b, v.Bool()), nil
	case reflect.Int, reflect.Int64:
		return strconv.AppendInt(b, v.Int(), 10), nil
	case reflect.Float64:
		return appendNumber(b, name, v.Float())
	case reflect.Slice, reflect.Array:
		b = append(b, '[')
		for i := range v.Len() {
			if i > 0 {
				b = append(b, ',')
			}
			var err error
			if b, err = appendValue(b, name+"["+strconv.Itoa(i)+"]", v.Index(i)); err != nil {
				return nil, err
			}
		}
		return append(b, ']'), nil
	case reflect.Map:
		entries := make(map[string]reflect.Value, v.Len())
		for key, value := range v.Seq2() {
			entries[key.String()] = value
		}
		b = append(b, '{')
		for i, key := range slices.Sorted(maps.Keys(entries)) {
			if i > 0 {
				b = append(b, ',')
			}
			var err error
			if b, err = appendText(b, name, key); err != nil {
				return nil, err
			}
			if b, err = appendValue(append(b, ':'), name+"."+key, entries[key]); err != nil {
				return nil, err
			}
		}
		return append(b, '}'), nil
	case reflect.Struct:
		b = append(b, '{')
		b, err := appendFields(b, v)
		if err != nil {
			return nil, err
		}
		return append(b, '}'), nil
	default:
		return nil, argumentErrorf("%s has a type that cannot be sent: %s", name, v.Type())
	}
}

func appendFields(b []byte, v reflect.Value) ([]byte, error) {
	for field, value := range v.Fields() {
		name, omitZero := fieldName(field)
		if field.Anonymous {
			var err error
			if b, err = appendFields(b, value); err != nil {
				return nil, err
			}
			continue
		}
		if name == "" || omitZero && isZero(value) {
			continue
		}
		if value.Kind() == reflect.Interface && !value.IsNil() && isNil(value.Interface()) {
			return nil, argumentErrorf("%s is a nil pointer", name)
		}
		if b[len(b)-1] != '{' {
			b = append(b, ',')
		}
		b = append(append(append(b, '"'), name...), `":`...)
		var err error
		if b, err = appendValue(b, name, value); err != nil {
			return nil, err
		}
	}
	return b, nil
}

// fieldName reads the json tag of a field.
func fieldName(field reflect.StructField) (name string, omitZero bool) {
	name, options, _ := strings.Cut(field.Tag.Get("json"), ",")
	return name, options == "omitzero"
}

func isZero(v reflect.Value) bool {
	if z, ok := v.Interface().(interface{ IsZero() bool }); ok {
		return z.IsZero()
	}
	return v.IsZero()
}

func appendText(b []byte, name, text string) ([]byte, error) {
	if !utf8.ValidString(text) {
		return nil, argumentErrorf("%s is not valid UTF-8", name)
	}
	b = append(b, '"')
	for i := range len(text) {
		switch c := text[i]; {
		case c == '"' || c == '\\':
			b = append(b, '\\', c)
		case c < 0x20:
			const hex = "0123456789abcdef"
			b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&15])
		default:
			b = append(b, c)
		}
	}
	return append(b, '"'), nil
}

func appendNumber(b []byte, name string, number float64) ([]byte, error) {
	if math.IsNaN(number) || math.IsInf(number, 0) {
		return nil, argumentErrorf("%s is %v, which JSON cannot carry", name, number)
	}
	text, err := json.Marshal(number)
	return append(b, text...), err
}
