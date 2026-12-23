package http

import (
	"bytes"
	"math"
	"reflect"
	"strings"
	"testing"

	admin_apiv1 "github.com/abyssparanoia/rapid-go/internal/infrastructure/grpc/pb/rapid/admin_api/v1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/wrapperspb"
)

func TestCustomJSONPb_Int64AsNumber(t *testing.T) {
	t.Parallel()

	newMarshaler := func(int64AsNumber bool) *CustomJSONPb {
		return &CustomJSONPb{
			MarshalOptions: protojson.MarshalOptions{
				UseProtoNames:   true,
				EmitUnpopulated: true,
			},
			Int64AsNumber: int64AsNumber,
		}
	}
	newPagination := func() *admin_apiv1.Pagination {
		return &admin_apiv1.Pagination{
			CurrentPage: 1,
			PrevPage:    0,
			NextPage:    2,
			TotalPage:   412,
			TotalCount:  12345,
			HasNext:     true,
		}
	}
	// newSample builds a message with the field shapes the admin API protos do not have:
	// map<string, int64>, repeated int64, google.protobuf.Int64Value, double and a numeric-looking string.
	newSample := func(t *testing.T) *dynamicpb.Message {
		t.Helper()
		const pkg = "rapid.http.jsontest"
		field := func(name string, number int32, typ descriptorpb.FieldDescriptorProto_Type, jsonName string) *descriptorpb.FieldDescriptorProto {
			return &descriptorpb.FieldDescriptorProto{
				Name:     proto.String(name),
				Number:   proto.Int32(number),
				Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
				Type:     typ.Enum(),
				JsonName: proto.String(jsonName),
			}
		}
		counts := field("counts", 1, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, "counts")
		counts.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
		counts.TypeName = proto.String("." + pkg + ".Sample.CountsEntry")
		values := field("values", 2, descriptorpb.FieldDescriptorProto_TYPE_INT64, "values")
		values.Label = descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum()
		wrappedTotal := field("wrapped_total", 3, descriptorpb.FieldDescriptorProto_TYPE_MESSAGE, "wrappedTotal")
		wrappedTotal.TypeName = proto.String(".google.protobuf.Int64Value")

		file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
			Name:       proto.String("rapid_http_json_test.proto"),
			Package:    proto.String(pkg),
			Syntax:     proto.String("proto3"),
			Dependency: []string{"google/protobuf/wrappers.proto"},
			MessageType: []*descriptorpb.DescriptorProto{{
				Name: proto.String("Sample"),
				Field: []*descriptorpb.FieldDescriptorProto{
					counts,
					values,
					wrappedTotal,
					field("label", 4, descriptorpb.FieldDescriptorProto_TYPE_STRING, "label"),
					field("ratio", 5, descriptorpb.FieldDescriptorProto_TYPE_DOUBLE, "ratio"),
				},
				NestedType: []*descriptorpb.DescriptorProto{{
					Name: proto.String("CountsEntry"),
					Field: []*descriptorpb.FieldDescriptorProto{
						field("key", 1, descriptorpb.FieldDescriptorProto_TYPE_STRING, "key"),
						field("value", 2, descriptorpb.FieldDescriptorProto_TYPE_INT64, "value"),
					},
					Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
				}},
			}},
		}, protoregistry.GlobalFiles)
		require.NoError(t, err)

		md := file.Messages().ByName("Sample")
		msg := dynamicpb.NewMessage(md)
		countsMap := msg.Mutable(md.Fields().ByName("counts")).Map()
		countsMap.Set(protoreflect.ValueOfString("a").MapKey(), protoreflect.ValueOfInt64(1))
		countsMap.Set(protoreflect.ValueOfString("b").MapKey(), protoreflect.ValueOfInt64(-9007199254740993)) // |v| > 2^53
		valuesList := msg.Mutable(md.Fields().ByName("values")).List()
		valuesList.Append(protoreflect.ValueOfInt64(3))
		valuesList.Append(protoreflect.ValueOfInt64(9007199254740993)) // > 2^53
		msg.Set(md.Fields().ByName("wrapped_total"), protoreflect.ValueOfMessage(wrapperspb.Int64(42).ProtoReflect()))
		msg.Set(md.Fields().ByName("label"), protoreflect.ValueOfString("123"))
		msg.Set(md.Fields().ByName("ratio"), protoreflect.ValueOfFloat64(0.1))
		return msg
	}

	tests := map[string]func(t *testing.T){
		"Int64AsNumber false - int64 fields are serialized as strings": func(t *testing.T) {
			result, err := newMarshaler(false).Marshal(newPagination())
			require.NoError(t, err)

			assert.Contains(t, string(result), `"current_page":"1"`)
			assert.Contains(t, string(result), `"total_count":"12345"`)
			assert.Contains(t, string(result), `"total_page":"412"`)
		},
		"Int64AsNumber true - int64 fields are serialized as numbers": func(t *testing.T) {
			result, err := newMarshaler(true).Marshal(newPagination())
			require.NoError(t, err)

			assert.Contains(t, string(result), `"current_page":1`)
			assert.Contains(t, string(result), `"total_count":12345`)
			assert.Contains(t, string(result), `"total_page":412`)
		},
		"Int64AsNumber true - nested messages with int64 fields": func(t *testing.T) {
			msg := &admin_apiv1.ListTenantsResponse{
				Tenants: []*admin_apiv1.Tenant{
					{Id: "tenant1", Name: "Test Tenant 1", CreatedAt: nil, UpdatedAt: nil},
				},
				Pagination: &admin_apiv1.Pagination{
					CurrentPage: 2,
					PrevPage:    1,
					NextPage:    3,
					TotalPage:   200,
					TotalCount:  9999,
					HasNext:     true,
				},
			}

			result, err := newMarshaler(true).Marshal(msg)
			require.NoError(t, err)

			assert.Contains(t, string(result), `"current_page":2`)
			assert.Contains(t, string(result), `"total_count":9999`)
			assert.Contains(t, string(result), `"total_page":200`)
		},
		"Int64AsNumber true - camelCase field names when UseProtoNames is false": func(t *testing.T) {
			marshaler := newMarshaler(true)
			marshaler.UseProtoNames = false

			result, err := marshaler.Marshal(newPagination())
			require.NoError(t, err)

			assert.Contains(t, string(result), `"currentPage":1`)
			assert.Contains(t, string(result), `"totalCount":12345`)
		},
		"Int64AsNumber true - map values, repeated values and Int64Value are numbers, other fields untouched": func(t *testing.T) {
			result, err := newMarshaler(true).Marshal(newSample(t))
			require.NoError(t, err)

			assert.Contains(t, string(result), `"counts":{"a":1,"b":-9007199254740993}`)
			assert.Contains(t, string(result), `"values":[3,9007199254740993]`)
			assert.Contains(t, string(result), `"wrapped_total":42`)
			assert.Contains(t, string(result), `"label":"123"`)
			assert.Contains(t, string(result), `"ratio":0.1`)
		},
		"Int64AsNumber true - top-level Int64Value is a bare number": func(t *testing.T) {
			result, err := newMarshaler(true).Marshal(wrapperspb.Int64(7))
			require.NoError(t, err)

			assert.Equal(t, `7`, string(result))
		},
		"Int64AsNumber true - Indent is preserved": func(t *testing.T) {
			marshaler := newMarshaler(true)
			marshaler.Indent = "  "

			result, err := marshaler.Marshal(newPagination())
			require.NoError(t, err)

			assert.Contains(t, string(result), "\n  \"total_count\": 12345")
		},
		"Int64AsNumber true - NewEncoder applies the conversion": func(t *testing.T) {
			var buf bytes.Buffer
			require.NoError(t, newMarshaler(true).NewEncoder(&buf).Encode(newPagination()))

			assert.Contains(t, buf.String(), `"total_count":12345`)
			assert.True(t, bytes.HasSuffix(buf.Bytes(), []byte("\n")))
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tc(t)
		})
	}
}

func TestCustomJSONPb_Marshal(t *testing.T) {
	t.Parallel()

	tests := map[string]func(t *testing.T){
		"proto message - Int64AsNumber off returns the protojson output": func(t *testing.T) {
			opts := protojson.MarshalOptions{UseProtoNames: true, EmitUnpopulated: true}
			msg := &admin_apiv1.ListTenantsResponse{
				Tenants: []*admin_apiv1.Tenant{
					{Id: "tenant1", Name: "Test Tenant 1", CreatedAt: nil, UpdatedAt: nil},
				},
				Pagination: &admin_apiv1.Pagination{
					CurrentPage: 2,
					PrevPage:    1,
					NextPage:    3,
					TotalPage:   200,
					TotalCount:  9999,
					HasNext:     true,
				},
			}
			want, err := opts.Marshal(msg)
			require.NoError(t, err)

			got, err := (&CustomJSONPb{MarshalOptions: opts}).Marshal(msg)
			require.NoError(t, err)

			assert.Equal(t, string(want), string(got))
		},
		"non-proto float - NaN and infinities are written as protojson strings": func(t *testing.T) {
			inf := math.Inf(1)
			for _, spec := range []struct {
				data interface{}
				want string
			}{
				{data: math.NaN(), want: `"NaN"`},
				{data: math.Inf(1), want: `"Infinity"`},
				{data: math.Inf(-1), want: `"-Infinity"`},
				{data: float32(math.Inf(1)), want: `"Infinity"`},
				{data: &inf, want: `"Infinity"`},
				{data: 1.5, want: `1.5`},
				{data: []float64{1.5, math.NaN(), math.Inf(-1)}, want: `[1.5,"NaN","-Infinity"]`},
				{data: []float32{float32(math.Inf(1))}, want: `["Infinity"]`},
				{data: map[string]float64{"a": math.NaN()}, want: `{"a":"NaN"}`},
			} {
				got, err := (&CustomJSONPb{}).Marshal(spec.data)
				require.NoError(t, err, spec.want)

				assert.Equal(t, spec.want, string(got))
			}
		},
		"non-proto bytes - nil writes nothing, also with EmitUnpopulated and Indent": func(t *testing.T) {
			for _, opts := range []protojson.MarshalOptions{
				{}, {EmitUnpopulated: true}, {Indent: "  "}, {EmitUnpopulated: true, Indent: "  "},
			} {
				marshaler := &CustomJSONPb{MarshalOptions: opts}
				wantList := `null`
				if opts.EmitUnpopulated {
					wantList = `[]`
				}

				gotBytes, err := marshaler.Marshal(([]byte)(nil))
				require.NoError(t, err)
				gotList, err := marshaler.Marshal(([]string)(nil))
				require.NoError(t, err)

				assert.Empty(t, gotBytes, "EmitUnpopulated=%v Indent=%q", opts.EmitUnpopulated, opts.Indent)
				assert.Equal(t, wantList, string(gotList), "EmitUnpopulated=%v Indent=%q", opts.EmitUnpopulated, opts.Indent)
			}
		},
		"non-proto enum - a number without a name is written as a number": func(t *testing.T) {
			for _, spec := range []struct {
				data interface{}
				want string
			}{
				{data: admin_apiv1.StaffRole_STAFF_ROLE_ADMIN, want: `"STAFF_ROLE_ADMIN"`},
				{data: admin_apiv1.StaffRole(5), want: `5`},
				{data: []admin_apiv1.StaffRole{admin_apiv1.StaffRole_STAFF_ROLE_ADMIN, 5}, want: `["STAFF_ROLE_ADMIN",5]`},
				{data: map[string]admin_apiv1.StaffRole{"foo": 5}, want: `{"foo":5}`},
			} {
				got, err := (&CustomJSONPb{}).Marshal(spec.data)
				require.NoError(t, err, spec.want)

				assert.Equal(t, spec.want, string(got))
			}
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tc(t)
		})
	}
}

func TestCustomJSONPb_Unmarshal(t *testing.T) {
	t.Parallel()

	marshaler := &CustomJSONPb{
		UnmarshalOptions: protojson.UnmarshalOptions{DiscardUnknown: true},
	}
	strict := &CustomJSONPb{}

	tests := map[string]func(t *testing.T){
		"map - decodes string keys and values": func(t *testing.T) {
			var got map[string]string
			require.NoError(t, marshaler.Unmarshal([]byte(`{"a":"1","b":"2"}`), &got))

			assert.Equal(t, map[string]string{"a": "1", "b": "2"}, got)
		},
		"map - rejects a duplicate key": func(t *testing.T) {
			var got map[string]string
			err := marshaler.Unmarshal([]byte(`{"a":"1","a":"2"}`), &got)

			assert.ErrorContains(t, err, `duplicate map key "a"`)
		},
		"map - rejects two spellings of the same int32 key": func(t *testing.T) {
			var got map[int32]string
			err := marshaler.Unmarshal([]byte(`{"1":"x","1.0":"y"}`), &got)

			assert.ErrorContains(t, err, "duplicate map key")
		},
		"map - rejects an int32 key with a leading zero": func(t *testing.T) {
			var got map[int32]string
			err := marshaler.Unmarshal([]byte(`{"1":"x","01":"y"}`), &got)

			assert.ErrorContains(t, err, "invalid syntax")
		},
		"enum - decodes an in-range number": func(t *testing.T) {
			var got admin_apiv1.StaffRole
			require.NoError(t, marshaler.Unmarshal([]byte(`1`), &got))

			assert.Equal(t, admin_apiv1.StaffRole(1), got)
		},
		"enum - rejects a fractional number": func(t *testing.T) {
			var got admin_apiv1.StaffRole
			err := marshaler.Unmarshal([]byte(`1.5`), &got)

			assert.ErrorContains(t, err, "is not a valid value for enum")
		},
		"enum - rejects a number outside int32": func(t *testing.T) {
			var got admin_apiv1.StaffRole
			err := marshaler.Unmarshal([]byte(`4294967297`), &got)

			assert.ErrorContains(t, err, "is not a valid value for enum")
		},
		"enum - decodes a symbolic name": func(t *testing.T) {
			var got admin_apiv1.StaffRole
			require.NoError(t, marshaler.Unmarshal([]byte(`"STAFF_ROLE_ADMIN"`), &got))

			assert.Equal(t, admin_apiv1.StaffRole_STAFF_ROLE_ADMIN, got)
		},
		"enum - rejects an unknown name without DiscardUnknown": func(t *testing.T) {
			got := admin_apiv1.StaffRole_STAFF_ROLE_ADMIN
			err := strict.NewDecoder(strings.NewReader(`"NOT_A_VALUE"`)).Decode(&got)

			assert.ErrorContains(t, err, `invalid value "NOT_A_VALUE" for enum rapid.admin_api.v1.StaffRole`)
		},
		"enum - ignores an unknown name with DiscardUnknown": func(t *testing.T) {
			got := admin_apiv1.StaffRole_STAFF_ROLE_ADMIN
			require.NoError(t, marshaler.NewDecoder(strings.NewReader(`"NOT_A_VALUE"`)).Decode(&got))

			assert.Equal(t, admin_apiv1.StaffRole_STAFF_ROLE_ADMIN, got)
		},
		"enum - leaves a null value unset": func(t *testing.T) {
			got := admin_apiv1.StaffRole_STAFF_ROLE_ADMIN
			require.NoError(t, strict.NewDecoder(strings.NewReader(`null`)).Decode(&got))

			assert.Equal(t, admin_apiv1.StaffRole_STAFF_ROLE_ADMIN, got)
		},
		"enum - decodes names and numbers in a list and a map": func(t *testing.T) {
			var list []admin_apiv1.StaffRole
			require.NoError(t, strict.NewDecoder(strings.NewReader(`["STAFF_ROLE_ADMIN","STAFF_ROLE_UNSPECIFIED",1]`)).Decode(&list))
			var m map[string]admin_apiv1.StaffRole
			require.NoError(t, strict.NewDecoder(strings.NewReader(`{"a":"STAFF_ROLE_ADMIN","b":0}`)).Decode(&m))

			assert.Equal(t, []admin_apiv1.StaffRole{
				admin_apiv1.StaffRole_STAFF_ROLE_ADMIN,
				admin_apiv1.StaffRole_STAFF_ROLE_UNSPECIFIED,
				admin_apiv1.StaffRole_STAFF_ROLE_NORMAL,
			}, list)
			assert.Equal(t, map[string]admin_apiv1.StaffRole{
				"a": admin_apiv1.StaffRole_STAFF_ROLE_ADMIN,
				"b": admin_apiv1.StaffRole_STAFF_ROLE_UNSPECIFIED,
			}, m)
		},
		"enum - rejects a null list item or map value": func(t *testing.T) {
			for _, in := range []string{`[null]`, `[ "STAFF_ROLE_ADMIN", null ]`} {
				var list []admin_apiv1.StaffRole
				err := strict.NewDecoder(strings.NewReader(in)).Decode(&list)

				require.ErrorContains(t, err, "invalid value null for enum rapid.admin_api.v1.StaffRole", in)
			}
			var m map[string]admin_apiv1.StaffRole
			err := strict.NewDecoder(strings.NewReader(`{"a":null}`)).Decode(&m)

			assert.ErrorContains(t, err, "invalid value null for enum rapid.admin_api.v1.StaffRole")
		},
		"enum - accepts a null list item of google.protobuf.NullValue": func(t *testing.T) {
			var got []structpb.NullValue
			require.NoError(t, strict.NewDecoder(strings.NewReader(`[null]`)).Decode(&got))

			assert.Equal(t, []structpb.NullValue{structpb.NullValue_NULL_VALUE}, got)
		},
		"scalar - decodes the forms protojson accepts": func(t *testing.T) {
			for _, spec := range []struct {
				json string
				dest interface{}
				want interface{}
			}{
				{json: `"123"`, dest: new(int64), want: int64(123)},
				{json: `"-5"`, dest: new(int32), want: int32(-5)},
				{json: `"18446744073709551615"`, dest: new(uint64), want: uint64(18446744073709551615)},
				{json: `"7"`, dest: new(uint32), want: uint32(7)},
				{json: `"1.5"`, dest: new(float32), want: float32(1.5)},
				{json: `"Infinity"`, dest: new(float64), want: math.Inf(1)},
				{json: `"_-8"`, dest: new([]byte), want: []byte{0xff, 0xef}},
				{json: `["1","2"]`, dest: new([]int64), want: []int64{1, 2}},
				{json: `{"a":"5"}`, dest: new(map[string]int64), want: map[string]int64{"a": 5}},
				{json: `"123"`, dest: new(*int64), want: proto.Int64(123)},
			} {
				require.NoError(t, marshaler.Unmarshal([]byte(spec.json), spec.dest), spec.json)

				assert.Equal(t, spec.want, reflect.ValueOf(spec.dest).Elem().Interface(), spec.json)
			}
		},
		"scalar - decodes NaN": func(t *testing.T) {
			var got float64
			require.NoError(t, marshaler.Unmarshal([]byte(`"NaN"`), &got))

			assert.True(t, math.IsNaN(got))
		},
		"scalar - rejects values protojson rejects": func(t *testing.T) {
			for _, spec := range []struct {
				json string
				dest interface{}
			}{
				{json: `"2147483648"`, dest: new(int32)},
				{json: `"-1"`, dest: new(uint64)},
				{json: `"abc"`, dest: new(int64)},
				{json: `1.5`, dest: new(int64)},
			} {
				assert.Error(t, marshaler.Unmarshal([]byte(spec.json), spec.dest), spec.json)
			}
		},
		"scalar - null clears an optional field": func(t *testing.T) {
			got := proto.Int64(1)
			require.NoError(t, marshaler.Unmarshal([]byte(`null`), &got))

			assert.Nil(t, got)
		},
		"string - rejects invalid UTF-8 and unpaired surrogates": func(t *testing.T) {
			for _, spec := range []struct {
				json string
				dest interface{}
			}{
				{json: "\"a\xffb\"", dest: new(string)},
				{json: `"a\ud800b"`, dest: new(string)},
				{json: `"a\udc00b"`, dest: new(*string)},
				{json: "[\"ok\",\"a\xffb\"]", dest: new([]string)},
				{json: `{"k":"a\ud800b"}`, dest: new(map[string]string)},
			} {
				assert.Error(t, marshaler.Unmarshal([]byte(spec.json), spec.dest), spec.json)
			}
		},
		"map - rejects a key with invalid UTF-8 or an unpaired surrogate": func(t *testing.T) {
			for _, in := range []string{"{\"a\xffb\":\"v\"}", `{"a\ud800b":"v"}`} {
				var got map[string]string
				err := marshaler.Unmarshal([]byte(in), &got)

				assert.ErrorContains(t, err, "invalid map key", in)
			}
		},
		"scalar - null clears a bytes value and leaves a non-pointer scalar unchanged": func(t *testing.T) {
			for _, in := range []string{`null`, ` null `, "\tnull\n"} {
				gotBytes := []byte("x")
				require.NoError(t, marshaler.Unmarshal([]byte(in), &gotBytes), in)
				gotDecoded := []byte("x")
				require.NoError(t, marshaler.NewDecoder(strings.NewReader(in)).Decode(&gotDecoded), in)
				gotInt := int64(5)
				require.NoError(t, marshaler.Unmarshal([]byte(in), &gotInt), in)
				gotString := "s"
				require.NoError(t, marshaler.Unmarshal([]byte(in), &gotString), in)

				assert.Nil(t, gotBytes, in)
				assert.Nil(t, gotDecoded, in)
				assert.Equal(t, int64(5), gotInt, in)
				assert.Equal(t, "s", gotString, in)
			}
		},
		"string - decodes valid strings and map keys": func(t *testing.T) {
			for _, spec := range []struct {
				json string
				dest interface{}
				want interface{}
			}{
				{json: `"aé😀�"`, dest: new(string), want: "aé\U0001f600�"},
				{json: `"x"`, dest: new(*string), want: proto.String("x")},
				{json: `["a","b"]`, dest: new([]string), want: []string{"a", "b"}},
				{json: ` { "k" : "v", "é" : "w" } `, dest: new(map[string]string), want: map[string]string{"k": "v", "é": "w"}},
			} {
				require.NoError(t, marshaler.Unmarshal([]byte(spec.json), spec.dest), spec.json)

				assert.Equal(t, spec.want, reflect.ValueOf(spec.dest).Elem().Interface(), spec.json)
			}
		},
		"proto message - decodes via protojson": func(t *testing.T) {
			var got admin_apiv1.Pagination
			require.NoError(t, marshaler.Unmarshal([]byte(`{"current_page":"3","total_count":12,"unknown":true}`), &got))

			assert.Equal(t, uint64(3), got.GetCurrentPage())
			assert.Equal(t, uint64(12), got.GetTotalCount())
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			tc(t)
		})
	}
}
