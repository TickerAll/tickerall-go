package tickerall

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"
	"strings"
)

// Answers are read leniently: an unknown field, a missing one, a null or a value of another type never fails
// the whole answer. Names match by exact case. What cannot be read is nil where the field can say so, and
// the zero value where it cannot.

// parseJSON reads one JSON value: map[string]any, []any, string, json.Number, bool or nil.
func parseJSON(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(bytes.TrimPrefix(data, []byte("\ufeff"))))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("there is more than one JSON value")
	}
	return value, nil
}

// A type that reads itself.
type lenient interface{ read(value any) bool }

// read fills dst, and tells whether the value was of use. An unusable one leaves dst alone.
func read(dst reflect.Value, value any) bool {
	if own, ok := dst.Addr().Interface().(lenient); ok {
		return own.read(value)
	}
	if value == nil {
		return false
	}
	switch dst.Kind() {
	case reflect.Pointer:
		to := reflect.New(dst.Type().Elem())
		if !read(to.Elem(), value) {
			return false
		}
		dst.Set(to)
	case reflect.String:
		text, ok := asText(value)
		if !ok {
			return false
		}
		dst.SetString(text)
	case reflect.Bool:
		flag, ok := value.(bool)
		if !ok {
			return false
		}
		dst.SetBool(flag)
	case reflect.Int64:
		number, ok := asInt(value)
		if !ok {
			return false
		}
		dst.SetInt(number)
	case reflect.Float64:
		number, ok := asFloat(value)
		if !ok {
			return false
		}
		dst.SetFloat(number)
	case reflect.Interface:
		dst.Set(reflect.ValueOf(plain(value)))
	case reflect.Slice:
		return readSlice(dst, value)
	case reflect.Map:
		object, ok := value.(map[string]any)
		if !ok {
			return false
		}
		dst.Set(reflect.MakeMapWithSize(dst.Type(), len(object)))
		for key, entry := range object {
			element := reflect.New(dst.Type().Elem()).Elem()
			if read(element, entry) || entry == nil && element.Kind() == reflect.Interface {
				dst.SetMapIndex(reflect.ValueOf(key), element)
			}
		}
	case reflect.Struct:
		object, ok := value.(map[string]any)
		if !ok {
			return false
		}
		readFields(dst, object)
	default:
		return false
	}
	return true
}

func readFields(dst reflect.Value, object map[string]any) {
	for field, value := range dst.Fields() {
		if field.Anonymous {
			readFields(value, object)
			continue
		}
		name, omitZero := fieldName(field)
		if name == "" || read(value, object[name]) || omitZero {
			continue
		}
		// A list that is always there reads as an empty one, not as nil.
		switch value.Kind() {
		case reflect.Slice:
			value.Set(reflect.MakeSlice(value.Type(), 0, 0))
		case reflect.Map:
			value.Set(reflect.MakeMap(value.Type()))
		}
	}
}

func readSlice(dst reflect.Value, value any) bool {
	if dst.Type() == reflect.TypeFor[json.RawMessage]() {
		raw, err := rawJSON(value)
		if err != nil {
			return false
		}
		dst.SetBytes(raw)
		return true
	}
	list, ok := value.([]any)
	if !ok {
		return false
	}
	items := reflect.MakeSlice(dst.Type(), len(list), len(list))
	for i, item := range list {
		read(items.Index(i), item)
	}
	dst.Set(items)
	return true
}

func (s *Secret) read(value any) bool {
	text, ok := asText(value)
	if ok {
		*s = NewSecret(text)
	}
	return ok
}

func asText(value any) (string, bool) {
	switch value := value.(type) {
	case string:
		return value, true
	case json.Number:
		number, err := value.Float64()
		if err != nil || !strings.ContainsAny(value.String(), ".eE") {
			return value.String(), true
		}
		if number == math.Trunc(number) && math.Abs(number) < 1<<63 {
			return strconv.FormatInt(int64(number), 10), true
		}
		return strconv.FormatFloat(number, 'g', -1, 64), true
	default:
		return "", false
	}
}

func asFloat(value any) (float64, bool) {
	var text string
	switch value := value.(type) {
	case json.Number:
		text = value.String()
	case string:
		// ParseFloat also takes names, hexadecimals and underscores.
		if text = strings.TrimSpace(value); strings.Trim(text, "0123456789+-.eE") != "" {
			return 0, false
		}
	}
	number, err := strconv.ParseFloat(text, 64)
	return number, err == nil
}

func asInt(value any) (int64, bool) {
	var text string
	switch value := value.(type) {
	case json.Number:
		text = value.String()
	case string:
		text = strings.TrimSpace(value)
	}
	if number, err := strconv.ParseInt(text, 10, 64); err == nil {
		return number, true
	}
	number, ok := asFloat(value)
	if !ok || math.Abs(number) >= 1<<63 {
		return 0, false
	}
	return int64(number), true
}

// plain turns the numbers of a free-form value into float64, as encoding/json does. One too large for that stays a
// json.Number: as an infinity it could not be written as JSON again.
func plain(value any) any {
	switch value := value.(type) {
	case json.Number:
		if number, err := value.Float64(); err == nil {
			return number
		}
	case []any:
		for i, item := range value {
			value[i] = plain(item)
		}
	case map[string]any:
		for key, item := range value {
			value[key] = plain(item)
		}
	}
	return value
}

func rawJSON(value any) (json.RawMessage, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(value)
	return bytes.TrimSpace(buffer.Bytes()), err
}

// textField returns a member of an object when it is a string.
func textField(object any, name string) string {
	fields, _ := object.(map[string]any)
	text, _ := fields[name].(string)
	return text
}

// unmarshal reads a value a caller has as text, as leniently as an answer.
func unmarshal[T any](data []byte, into *T) error {
	value, err := parseJSON(data)
	if err != nil {
		return err
	}
	if !read(reflect.ValueOf(into).Elem(), value) {
		return fmt.Errorf("tickerall: the JSON does not describe a %T", *into)
	}
	return nil
}
