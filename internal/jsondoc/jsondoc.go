package jsondoc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
)

type member struct {
	key   string
	value any
}

type Object struct {
	members []member
}

func NewObject() *Object {
	return &Object{}
}

func (o *Object) Len() int {
	return len(o.members)
}

func (o *Object) Keys() []string {
	keys := make([]string, len(o.members))
	for index, entry := range o.members {
		keys[index] = entry.key
	}
	return keys
}

func (o *Object) Get(key string) (any, bool) {
	for _, entry := range o.members {
		if entry.key == key {
			return entry.value, true
		}
	}
	return nil, false
}

func (o *Object) Set(key string, value any) {
	for index := range o.members {
		if o.members[index].key == key {
			o.members[index].value = value
			return
		}
	}
	o.members = append(o.members, member{key: key, value: value})
}

func (o *Object) Delete(key string) bool {
	for index, entry := range o.members {
		if entry.key == key {
			o.members = append(o.members[:index], o.members[index+1:]...)
			return true
		}
	}
	return false
}

func Parse(data []byte) (any, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	value, err := decodeValue(decoder)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected data after the JSON value")
	}
	return value, nil
}

func ParseObject(data []byte) (*Object, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return NewObject(), nil
	}
	value, err := Parse(data)
	if err != nil {
		return nil, err
	}
	object, isObject := value.(*Object)
	if !isObject {
		return nil, errors.New("the document is not a JSON object")
	}
	return object, nil
}

func decodeValue(decoder *json.Decoder) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, errors.New("unexpected end of JSON")
		}
		return nil, err
	}
	delimiter, isDelimiter := token.(json.Delim)
	if !isDelimiter {
		return token, nil
	}
	switch delimiter {
	case '{':
		object := NewObject()
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			value, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			object.Set(keyToken.(string), value)
		}
		if _, err := decoder.Token(); err != nil {
			return nil, err
		}
		return object, nil
	case '[':
		list := []any{}
		for decoder.More() {
			value, err := decodeValue(decoder)
			if err != nil {
				return nil, err
			}
			list = append(list, value)
		}
		if _, err := decoder.Token(); err != nil {
			return nil, err
		}
		return list, nil
	}
	return nil, fmt.Errorf("unexpected %q", delimiter.String())
}

func Lookup(root *Object, path []string) (any, bool) {
	var current any = root
	for _, key := range path {
		object, isObject := current.(*Object)
		if !isObject || object == nil {
			return nil, false
		}
		next, found := object.Get(key)
		if !found {
			return nil, false
		}
		current = next
	}
	return current, true
}

func Assign(root *Object, path []string, value any) error {
	if len(path) == 0 {
		return errors.New("empty path")
	}
	current := root
	for depth, key := range path[:len(path)-1] {
		next, found := current.Get(key)
		if !found {
			created := NewObject()
			current.Set(key, created)
			current = created
			continue
		}
		object, isObject := next.(*Object)
		if !isObject {
			return fmt.Errorf("%s is not an object", strings.Join(path[:depth+1], "."))
		}
		current = object
	}
	current.Set(path[len(path)-1], value)
	return nil
}

func Remove(root *Object, path []string) bool {
	if len(path) == 0 {
		return false
	}
	if len(path) == 1 {
		return root.Delete(path[0])
	}
	next, found := root.Get(path[0])
	child, isObject := next.(*Object)
	if !found || !isObject {
		return false
	}
	if !Remove(child, path[1:]) {
		return false
	}
	if child.Len() == 0 {
		root.Delete(path[0])
	}
	return true
}

func Clone(value any) any {
	switch typed := value.(type) {
	case *Object:
		copied := &Object{members: make([]member, len(typed.members))}
		for index, entry := range typed.members {
			copied.members[index] = member{key: entry.key, value: Clone(entry.value)}
		}
		return copied
	case []any:
		copied := make([]any, len(typed))
		for index, item := range typed {
			copied[index] = Clone(item)
		}
		return copied
	}
	return value
}

func Equal(left, right any) bool {
	switch typedLeft := left.(type) {
	case *Object:
		typedRight, isObject := right.(*Object)
		if !isObject || typedLeft.Len() != typedRight.Len() {
			return false
		}
		for _, entry := range typedLeft.members {
			other, found := typedRight.Get(entry.key)
			if !found || !Equal(entry.value, other) {
				return false
			}
		}
		return true
	case []any:
		typedRight, isList := right.([]any)
		if !isList || len(typedLeft) != len(typedRight) {
			return false
		}
		for index := range typedLeft {
			if !Equal(typedLeft[index], typedRight[index]) {
				return false
			}
		}
		return true
	case json.Number:
		typedRight, isNumber := right.(json.Number)
		return isNumber && typedLeft.String() == typedRight.String()
	}
	return left == right
}

func Compact(value any) string {
	var buffer bytes.Buffer
	writeValue(&buffer, value, "", false)
	return buffer.String()
}

func Format(value any) []byte {
	var buffer bytes.Buffer
	writeValue(&buffer, value, "", true)
	buffer.WriteByte('\n')
	return buffer.Bytes()
}

func writeValue(buffer *bytes.Buffer, value any, indent string, pretty bool) {
	switch typed := value.(type) {
	case *Object:
		if typed == nil || typed.Len() == 0 {
			buffer.WriteString("{}")
			return
		}
		buffer.WriteByte('{')
		for index, entry := range typed.members {
			writeSeparator(buffer, index, indent, pretty)
			writeString(buffer, entry.key)
			buffer.WriteByte(':')
			if pretty {
				buffer.WriteByte(' ')
			}
			writeValue(buffer, entry.value, indent+"  ", pretty)
		}
		writeClosing(buffer, '}', indent, pretty)
	case []any:
		if len(typed) == 0 {
			buffer.WriteString("[]")
			return
		}
		buffer.WriteByte('[')
		for index, item := range typed {
			writeSeparator(buffer, index, indent, pretty)
			writeValue(buffer, item, indent+"  ", pretty)
		}
		writeClosing(buffer, ']', indent, pretty)
	case string:
		writeString(buffer, typed)
	case json.Number:
		buffer.WriteString(typed.String())
	case bool:
		if typed {
			buffer.WriteString("true")
		} else {
			buffer.WriteString("false")
		}
	case nil:
		buffer.WriteString("null")
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			buffer.WriteString("null")
			return
		}
		buffer.Write(encoded)
	}
}

func writeSeparator(buffer *bytes.Buffer, index int, indent string, pretty bool) {
	if index > 0 {
		buffer.WriteByte(',')
	}
	if pretty {
		buffer.WriteByte('\n')
		buffer.WriteString(indent)
		buffer.WriteString("  ")
	}
}

func writeClosing(buffer *bytes.Buffer, closing byte, indent string, pretty bool) {
	if pretty {
		buffer.WriteByte('\n')
		buffer.WriteString(indent)
	}
	buffer.WriteByte(closing)
}

func writeString(buffer *bytes.Buffer, text string) {
	encoder := json.NewEncoder(buffer)
	encoder.SetEscapeHTML(false)
	encoder.Encode(text)
	buffer.Truncate(buffer.Len() - 1)
}
