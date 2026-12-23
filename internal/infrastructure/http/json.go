//nolint:wrapcheck,errcheck
package http

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"reflect"
	"strconv"

	"github.com/goccy/go-json"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

// CustomJSONPb is a Marshaler which marshals/unmarshals into/from JSON
// with the "google.golang.org/protobuf/encoding/protojson" marshaler.
// It supports the full functionality of protobuf unlike JSONBuiltin.
//
// It is a copy of grpc-gateway's runtime.JSONPb that uses goccy/go-json for
// non-proto values and adds the Int64AsNumber option. Keep the shared parts in
// sync with runtime/marshal_jsonpb.go when upgrading grpc-gateway.
//
// The NewDecoder method returns a DecoderWrapper, so the underlying
// *json.Decoder methods can be used.
type CustomJSONPb struct {
	protojson.MarshalOptions
	protojson.UnmarshalOptions
	// Int64AsNumber controls whether 64-bit integer fields (int64, uint64, sint64,
	// fixed64, sfixed64, google.protobuf.Int64Value, google.protobuf.UInt64Value)
	// are serialized as JSON numbers, including inside repeated and map fields.
	// Default (false): they are serialized as strings (protobuf default for JavaScript compatibility)
	// true: they are serialized as numbers (may lose precision for values > 2^53)
	Int64AsNumber bool
}

// ContentType always returns "application/json".
func (*CustomJSONPb) ContentType(_ interface{}) string {
	return "application/json"
}

// Marshal marshals "v" into JSON.
func (j *CustomJSONPb) Marshal(v interface{}) ([]byte, error) {
	if p, ok := v.(proto.Message); ok {
		// protojson already returns a freshly allocated slice that the caller owns, so
		// routing it through a bytes.Buffer only added an allocation and a copy of the
		// whole message per call. Every unary response goes through here.
		//
		// The error is returned with a nil slice rather than whatever protojson produced
		// alongside it, matching what the bytes.Buffer path did: marshalTo returned before
		// writing anything, so a failed Marshal never handed back partial output.
		b, err := j.MarshalOptions.Marshal(p)
		if err != nil {
			return nil, err
		}
		if j.Int64AsNumber {
			return j.convertInt64StringsToNumbers(b, p)
		}
		return b, nil
	}

	var buf bytes.Buffer
	if err := j.marshalTo(&buf, v); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func (j *CustomJSONPb) marshalTo(w io.Writer, v interface{}) error {
	p, ok := v.(proto.Message)
	if !ok {
		buf, err := j.marshalNonProtoField(v)
		if err != nil {
			return err
		}
		if j.Indent != "" && len(buf) > 0 {
			b := &bytes.Buffer{}
			if err = json.Indent(b, buf, "", j.Indent); err != nil {
				return err
			}
			buf = b.Bytes()
		}
		_, err = w.Write(buf)
		return err
	}
	b, err := j.MarshalOptions.Marshal(p)
	if err != nil {
		return err
	}
	if j.Int64AsNumber {
		b, err = j.convertInt64StringsToNumbers(b, p)
		if err != nil {
			return err
		}
	}

	_, err = w.Write(b)
	return err
}

// protoMessageType is stored to prevent constant lookup of the same type at runtime.
var protoMessageType = reflect.TypeFor[proto.Message]()

// marshalNonProto marshals a non-message field of a protobuf message.
// This function does not correctly marshal arbitrary data structures into JSON,
// it is only capable of marshaling non-message field values of protobuf,
// i.e. primitive types, enums; pointers to primitives or enums; maps from
// integer/string types to primitives/enums/pointers to messages.
func (j *CustomJSONPb) marshalNonProtoField(v interface{}) ([]byte, error) { //nolint:gocognit //
	if v == nil {
		return []byte("null"), nil
	}
	rv := reflect.ValueOf(v)
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return []byte("null"), nil
		}
		rv = rv.Elem()
	}

	if rv.Kind() == reflect.Slice { //nolint:nestif // This is a false positive.
		if rv.IsNil() {
			// A bytes field is not a list, so neither "[]" nor "null" fits:
			// write nothing for an unpopulated one.
			if rv.Type().Elem().Kind() == reflect.Uint8 {
				return nil, nil
			}
			if j.EmitUnpopulated {
				return []byte("[]"), nil
			}
			return []byte("null"), nil
		}

		if rv.Type().Elem().Implements(protoMessageType) {
			var buf bytes.Buffer
			if err := buf.WriteByte('['); err != nil {
				return nil, err
			}
			for i := range rv.Len() {
				if i != 0 {
					if err := buf.WriteByte(','); err != nil {
						return nil, err
					}
				}
				if err := j.marshalTo(&buf, rv.Index(i).Interface().(proto.Message)); err != nil {
					return nil, err
				}
			}
			if err := buf.WriteByte(']'); err != nil {
				return nil, err
			}

			return buf.Bytes(), nil
		}

		if rv.Type().Elem().Implements(typeProtoEnum) {
			var buf bytes.Buffer
			if err := buf.WriteByte('['); err != nil {
				return nil, err
			}
			for i := range rv.Len() {
				if i != 0 {
					if err := buf.WriteByte(','); err != nil {
						return nil, err
					}
				}
				var err error
				if name, ok := enumName(rv.Index(i)); ok && !j.UseEnumNumbers {
					_, err = buf.WriteString("\"" + name + "\"")
				} else {
					_, err = buf.WriteString(strconv.FormatInt(rv.Index(i).Int(), 10))
				}
				if err != nil {
					return nil, err
				}
			}
			if err := buf.WriteByte(']'); err != nil {
				return nil, err
			}

			return buf.Bytes(), nil
		}

		if k := rv.Type().Elem().Kind(); k == reflect.Float32 || k == reflect.Float64 {
			var buf bytes.Buffer
			if err := buf.WriteByte('['); err != nil {
				return nil, err
			}
			for i := range rv.Len() {
				if i != 0 {
					if err := buf.WriteByte(','); err != nil {
						return nil, err
					}
				}
				b, err := j.marshalNonProtoField(rv.Index(i).Interface())
				if err != nil {
					return nil, err
				}
				if _, err := buf.Write(b); err != nil {
					return nil, err
				}
			}
			if err := buf.WriteByte(']'); err != nil {
				return nil, err
			}

			return buf.Bytes(), nil
		}
	}

	if rv.Kind() == reflect.Map {
		m := make(map[string]*json.RawMessage)
		for _, k := range rv.MapKeys() {
			buf, err := j.Marshal(rv.MapIndex(k).Interface())
			if err != nil {
				return nil, err
			}
			m[fmt.Sprintf("%v", k.Interface())] = (*json.RawMessage)(&buf)
		}
		return json.Marshal(m)
	}
	if _, ok := rv.Interface().(protoEnum); ok && !j.UseEnumNumbers {
		if name, ok := enumName(rv); ok {
			return json.Marshal(name)
		}
	}
	if k := rv.Kind(); k == reflect.Float32 || k == reflect.Float64 {
		// json refuses NaN and infinities, which protojson writes
		// as these strings.
		switch f := rv.Float(); {
		case math.IsNaN(f):
			return []byte(`"NaN"`), nil
		case math.IsInf(f, 1):
			return []byte(`"Infinity"`), nil
		case math.IsInf(f, -1):
			return []byte(`"-Infinity"`), nil
		}
	}
	return json.Marshal(rv.Interface())
}

// Unmarshal unmarshals JSON "data" into "v".
func (j *CustomJSONPb) Unmarshal(data []byte, v interface{}) error {
	return unmarshalCustomJSONPb(data, j.UnmarshalOptions, v)
}

// NewDecoder returns a Decoder which reads JSON stream from "r".
func (j *CustomJSONPb) NewDecoder(r io.Reader) runtime.Decoder {
	d := json.NewDecoder(r)
	return DecoderWrapper{
		Decoder:          d,
		UnmarshalOptions: j.UnmarshalOptions,
	}
}

// DecoderWrapper is a wrapper around a *json.Decoder that adds
// support for protos to the Decode method.
type DecoderWrapper struct {
	*json.Decoder
	protojson.UnmarshalOptions
}

// Decode wraps the embedded decoder's Decode method to support
// protos using a jsonpb.Unmarshaler.
func (d DecoderWrapper) Decode(v interface{}) error {
	return decodeCustomJSONPb(d.Decoder, d.UnmarshalOptions, v)
}

// NewEncoder returns an Encoder which writes JSON stream into "w".
func (j *CustomJSONPb) NewEncoder(w io.Writer) runtime.Encoder {
	return runtime.EncoderFunc(func(v interface{}) error {
		if err := j.marshalTo(w, v); err != nil {
			return err
		}
		// mimic json.Encoder by adding a newline (makes output
		// easier to read when it contains multiple encoded items)
		_, err := w.Write(j.Delimiter())
		return err
	})
}

func unmarshalCustomJSONPb(data []byte, unmarshaler protojson.UnmarshalOptions, v interface{}) error {
	d := json.NewDecoder(bytes.NewReader(data))
	return decodeCustomJSONPb(d, unmarshaler, v)
}

func decodeCustomJSONPb(d *json.Decoder, unmarshaler protojson.UnmarshalOptions, v interface{}) error {
	p, ok := v.(proto.Message)
	if !ok {
		return decodeNonProtoField(d, unmarshaler, v)
	}

	// Decode into bytes for marshalling
	var b json.RawMessage
	if err := d.Decode(&b); err != nil {
		return err
	}

	return unmarshaler.Unmarshal([]byte(b), p)
}

func decodeNonProtoField(d *json.Decoder, unmarshaler protojson.UnmarshalOptions, v interface{}) error { //nolint:gocognit,gocyclo,cyclop,funlen // mirrors grpc-gateway runtime.decodeNonProtoField
	rv := reflect.ValueOf(v)
	if rv.Kind() != reflect.Pointer {
		return fmt.Errorf("%T is not a pointer", v)
	}
	for rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			rv.Set(reflect.New(rv.Type().Elem()))
		}
		if rv.Type().ConvertibleTo(typeProtoMessage) {
			// Decode into bytes for marshalling
			var b json.RawMessage
			if err := d.Decode(&b); err != nil {
				return err
			}

			return unmarshaler.Unmarshal([]byte(b), rv.Interface().(proto.Message))
		}
		rv = rv.Elem()
	}
	if rv.Kind() == reflect.Map { //nolint:nestif // This is a false positive.
		if rv.IsNil() {
			rv.Set(reflect.MakeMap(rv.Type()))
		}
		conv, ok := convFromType[rv.Type().Key().Kind()]
		if !ok {
			return fmt.Errorf("unsupported type of map field key: %v", rv.Type().Key())
		}

		var raw json.RawMessage
		if err := d.Decode(&raw); err != nil {
			return err
		}
		m := make(map[string]*json.RawMessage)
		if err := json.Unmarshal(raw, &m); err != nil {
			return err
		}
		// json keeps the last value of a repeated key, while protojson
		// rejects a duplicate map key, also when two spellings convert to the
		// same key (e.g. "1" and "01"). Reject both here too.
		if err := checkObjectKeys(raw, unmarshaler); err != nil {
			return err
		}
		seen := make(map[any]struct{}, len(m))
		for k, v := range m {
			result := conv.Call([]reflect.Value{reflect.ValueOf(k)})
			if err := result[1].Interface(); err != nil {
				return err.(error)
			}
			bk := result[0]
			if _, ok := seen[bk.Interface()]; ok {
				return fmt.Errorf("duplicate map key %q", k)
			}
			seen[bk.Interface()] = struct{}{}
			bv := reflect.New(rv.Type().Elem())
			if v == nil {
				if err := rejectNullEnumItem(rv.Type().Elem()); err != nil {
					return err
				}
				null := json.RawMessage("null")
				v = &null
			}
			if err := unmarshalCustomJSONPb([]byte(*v), unmarshaler, bv.Interface()); err != nil {
				return err
			}
			rv.SetMapIndex(bk, bv.Elem())
		}
		return nil
	}
	if rv.Kind() == reflect.Slice { //nolint:nestif // This is a false positive.
		if rv.Type().Elem().Kind() == reflect.Uint8 {
			return decodeScalarField(d, unmarshaler, &wrapperspb.BytesValue{}, v, rv)
		}

		var sl []json.RawMessage
		if err := d.Decode(&sl); err != nil {
			return err
		}
		if sl != nil {
			rv.Set(reflect.MakeSlice(rv.Type(), 0, 0))
		}
		for _, item := range sl {
			if string(item) == "null" {
				if err := rejectNullEnumItem(rv.Type().Elem()); err != nil {
					return err
				}
			}
			bv := reflect.New(rv.Type().Elem())
			if err := unmarshalCustomJSONPb([]byte(item), unmarshaler, bv.Interface()); err != nil {
				return err
			}
			rv.Set(reflect.Append(rv, bv.Elem()))
		}
		return nil
	}
	if _, ok := rv.Interface().(protoEnum); ok {
		var repr interface{}
		if err := d.Decode(&repr); err != nil {
			return err
		}
		switch v := repr.(type) {
		case string:
			// protojson writes enums by name, so accept the name here too.
			if e, ok := rv.Interface().(protoreflect.Enum); ok {
				if ev := e.Descriptor().Values().ByName(protoreflect.Name(v)); ev != nil {
					rv.SetInt(int64(ev.Number()))
					return nil
				}
				if unmarshaler.DiscardUnknown {
					return nil
				}
				return fmt.Errorf("invalid value %q for enum %s", v, e.Descriptor().FullName())
			}
			return fmt.Errorf("unmarshaling of symbolic enum %q not supported: %T", repr, rv.Interface())
		case float64:
			// Enum values are int32 on the wire. A fractional or out-of-range
			// number would otherwise be silently truncated/wrapped into a bogus
			// enum here, unlike protojson which rejects it, so reject it too.
			if v != math.Trunc(v) || v < math.MinInt32 || v > math.MaxInt32 {
				return fmt.Errorf("%v is not a valid value for enum %T", repr, rv.Interface())
			}
			rv.Set(reflect.ValueOf(int32(v)).Convert(rv.Type()))
			return nil
		case nil:
			// protojson leaves a null enum field unset.
			return nil
		default:
			return fmt.Errorf("cannot assign %#v into Go type %T", repr, rv.Interface())
		}
	}
	if w := scalarWrapper(rv.Kind()); w != nil {
		return decodeScalarField(d, unmarshaler, w, v, rv)
	}
	return d.Decode(v)
}

// scalarWrapper returns an empty wrapper message whose JSON form is the bare
// value of a numeric or string field of kind k, or nil if k is neither.
func scalarWrapper(k reflect.Kind) proto.Message {
	switch k { //nolint:exhaustive // every other kind has no wrapper and is decoded by the json package
	case reflect.String:
		return &wrapperspb.StringValue{}
	case reflect.Int32:
		return &wrapperspb.Int32Value{}
	case reflect.Int64:
		return &wrapperspb.Int64Value{}
	case reflect.Uint32:
		return &wrapperspb.UInt32Value{}
	case reflect.Uint64:
		return &wrapperspb.UInt64Value{}
	case reflect.Float32:
		return &wrapperspb.FloatValue{}
	case reflect.Float64:
		return &wrapperspb.DoubleValue{}
	}
	return nil
}

// decodeScalarField decodes a numeric, string or bytes value into rv, the value
// v points to, the way protojson decodes the same field in a message.
// json rejects some of what protojson accepts and writes: 64-bit
// integers as quoted strings, numbers in quotes, "NaN" and "Infinity", and
// URL-safe base64. It also accepts strings protojson rejects, replacing
// invalid UTF-8 and unpaired surrogate escapes with U+FFFD.
func decodeScalarField(d *json.Decoder, unmarshaler protojson.UnmarshalOptions, w proto.Message, v interface{}, rv reflect.Value) error {
	var b json.RawMessage
	if err := d.Decode(&b); err != nil {
		return err
	}
	if string(b) == "null" {
		// Leave null to json, which clears an optional field. goccy/go-json
		// leaves a bytes value in place on null, where encoding/json sets it
		// to nil, so a bytes value is cleared here.
		if reflect.TypeOf(v).Elem().Kind() == reflect.Slice {
			rv.SetZero()
			return nil
		}
		return json.Unmarshal(b, v)
	}
	if err := unmarshaler.Unmarshal(b, w); err != nil {
		return err
	}
	m := w.ProtoReflect()
	val := m.Get(m.Descriptor().Fields().ByName("value")).Interface()
	if bs, ok := val.([]byte); ok {
		rv.SetBytes(append([]byte{}, bs...))
		return nil
	}
	rv.Set(reflect.ValueOf(val).Convert(rv.Type()))
	return nil
}

// rejectNullEnumItem returns an error when t is an enum other than
// google.protobuf.NullValue. protojson leaves a null enum field unset, but
// rejects null as a list item or map value of such an enum.
func rejectNullEnumItem(t reflect.Type) error {
	e, ok := reflect.Zero(t).Interface().(protoreflect.Enum)
	if !ok || e.Descriptor().FullName() == "google.protobuf.NullValue" {
		return nil
	}
	return fmt.Errorf("invalid value null for enum %s", e.Descriptor().FullName())
}

// checkObjectKeys returns an error for the first key of the JSON object in
// data that appears more than once, or that protojson rejects as a string.
// json replaces invalid UTF-8 and unpaired surrogate escapes in a key
// with U+FFFD, so each key is checked in its raw form.
func checkObjectKeys(data []byte, unmarshaler protojson.UnmarshalOptions) error {
	d := json.NewDecoder(bytes.NewReader(data))
	if t, err := d.Token(); err != nil || t != json.Delim('{') {
		return nil //nolint:nilerr // the caller has already decoded data as an object, which reports malformed JSON
	}
	seen := make(map[string]struct{})
	for d.More() {
		start := d.InputOffset()
		t, err := d.Token()
		if err != nil {
			return nil //nolint:nilerr // the caller has already decoded data as an object, which reports malformed JSON
		}
		rawKey := bytes.TrimLeft(data[start:d.InputOffset()], ", \t\r\n")
		if err := unmarshaler.Unmarshal(rawKey, &wrapperspb.StringValue{}); err != nil {
			return fmt.Errorf("invalid map key: %w", err)
		}
		k, _ := t.(string)
		if _, ok := seen[k]; ok {
			return fmt.Errorf("duplicate map key %q", k)
		}
		seen[k] = struct{}{}
		var v json.RawMessage
		if err := d.Decode(&v); err != nil {
			return nil //nolint:nilerr // the caller has already decoded data as an object, which reports malformed JSON
		}
	}
	return nil
}

type protoEnum interface {
	fmt.Stringer
	EnumDescriptor() ([]byte, []int)
}

var typeProtoEnum = reflect.TypeFor[protoEnum]()

// enumName returns the name of the enum value rv. Like protojson, it reports
// false for a value of an open enum that has no name, which is written as its
// number instead: its String method would return the number as a name.
func enumName(rv reflect.Value) (string, bool) {
	if e, ok := rv.Interface().(protoreflect.Enum); ok {
		ev := e.Descriptor().Values().ByNumber(e.Number())
		if ev == nil {
			return "", false
		}
		return string(ev.Name()), true
	}
	return rv.Interface().(protoEnum).String(), true
}

var typeProtoMessage = reflect.TypeFor[proto.Message]()

// Delimiter for newline encoded JSON streams.
func (j *CustomJSONPb) Delimiter() []byte {
	return []byte("\n")
}

var convFromType = map[reflect.Kind]reflect.Value{ //nolint:exhaustive // This is a false positive.
	reflect.String:  reflect.ValueOf(runtime.String),
	reflect.Bool:    reflect.ValueOf(runtime.Bool),
	reflect.Float64: reflect.ValueOf(runtime.Float64),
	reflect.Float32: reflect.ValueOf(runtime.Float32),
	reflect.Int64:   reflect.ValueOf(runtime.Int64),
	reflect.Int32:   reflect.ValueOf(runtime.Int32),
	reflect.Uint64:  reflect.ValueOf(runtime.Uint64),
	reflect.Uint32:  reflect.ValueOf(runtime.Uint32),
	reflect.Slice:   reflect.ValueOf(runtime.Bytes),
}

// convertInt64StringsToNumbers uses proto reflection to convert 64-bit integer
// fields from strings to numbers in the protojson output.
// Numbers already present in the output are preserved verbatim (json.Number),
// so no float64 round-trip can alter them.
func (j *CustomJSONPb) convertInt64StringsToNumbers(jsonBytes []byte, msg proto.Message) ([]byte, error) {
	d := json.NewDecoder(bytes.NewReader(jsonBytes))
	d.UseNumber()
	var data interface{}
	if err := d.Decode(&data); err != nil {
		return nil, fmt.Errorf("failed to unmarshal JSON for int64 conversion: %w", err)
	}

	converted := convertInt64Message(data, msg.ProtoReflect().Descriptor(), j.UseProtoNames)

	var (
		result []byte
		err    error
	)
	if j.Indent != "" {
		result, err = json.MarshalIndent(converted, "", j.Indent)
	} else {
		result, err = json.Marshal(converted)
	}
	if err != nil {
		return nil, fmt.Errorf("failed to marshal converted JSON: %w", err)
	}

	return result, nil
}

const (
	wellKnownTypesPackage protoreflect.FullName = "google.protobuf"
	int64ValueFullName    protoreflect.FullName = "google.protobuf.Int64Value"
	uint64ValueFullName   protoreflect.FullName = "google.protobuf.UInt64Value"
)

// convertInt64Message converts the 64-bit integer fields of a message encoded by protojson.
func convertInt64Message(data interface{}, md protoreflect.MessageDescriptor, useProtoNames bool) interface{} {
	if md.FullName().Parent() == wellKnownTypesPackage {
		// protojson gives well-known types a custom representation (a bare value
		// for wrappers / Timestamp / Duration, free-form objects for Struct / Any)
		// that the field descriptors do not describe, so only the 64-bit wrappers
		// are converted and the rest is left untouched.
		switch md.FullName() {
		case int64ValueFullName, uint64ValueFullName:
			return convertStringToNumber(data)
		default:
			return data
		}
	}

	object, ok := data.(map[string]interface{})
	if !ok {
		return data
	}
	fields := md.Fields()
	result := make(map[string]interface{}, len(object))
	for key, value := range object {
		var fd protoreflect.FieldDescriptor
		if useProtoNames {
			fd = fields.ByName(protoreflect.Name(key))
		} else {
			fd = fields.ByJSONName(key)
		}
		if fd == nil {
			result[key] = value
			continue
		}
		result[key] = convertInt64Field(value, fd, useProtoNames)
	}
	return result
}

// convertInt64Field converts one field value, descending into repeated and map fields.
func convertInt64Field(value interface{}, fd protoreflect.FieldDescriptor, useProtoNames bool) interface{} {
	switch {
	case fd.IsMap():
		object, ok := value.(map[string]interface{})
		if !ok {
			return value
		}
		valueFd := fd.MapValue()
		result := make(map[string]interface{}, len(object))
		for key, item := range object {
			result[key] = convertInt64Scalar(item, valueFd, useProtoNames)
		}
		return result
	case fd.IsList():
		list, ok := value.([]interface{})
		if !ok {
			return value
		}
		result := make([]interface{}, len(list))
		for i, item := range list {
			result[i] = convertInt64Scalar(item, fd, useProtoNames)
		}
		return result
	default:
		return convertInt64Scalar(value, fd, useProtoNames)
	}
}

// convertInt64Scalar converts a single (non-repeated, non-map) value of the given field.
func convertInt64Scalar(value interface{}, fd protoreflect.FieldDescriptor, useProtoNames bool) interface{} {
	switch fd.Kind() { //nolint:exhaustive // every other kind is left as protojson emitted it
	case protoreflect.MessageKind, protoreflect.GroupKind:
		return convertInt64Message(value, fd.Message(), useProtoNames)
	case protoreflect.Int64Kind, protoreflect.Uint64Kind, protoreflect.Sint64Kind,
		protoreflect.Sfixed64Kind, protoreflect.Fixed64Kind:
		return convertStringToNumber(value)
	default:
		return value
	}
}

// convertStringToNumber turns a decimal integer string into a JSON number,
// leaving anything else as-is.
func convertStringToNumber(value interface{}) interface{} {
	str, ok := value.(string)
	if !ok {
		return value
	}
	if _, err := strconv.ParseInt(str, 10, 64); err != nil {
		if _, err := strconv.ParseUint(str, 10, 64); err != nil {
			return value
		}
	}
	return json.Number(str)
}
