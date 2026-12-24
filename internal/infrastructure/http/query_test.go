package http

import (
	"net/url"
	"testing"

	admin_apiv1 "github.com/abyssparanoia/rapid-go/internal/infrastructure/grpc/pb/rapid/admin_api/v1"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protodesc"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/descriptorpb"
	"google.golang.org/protobuf/types/dynamicpb"
)

func TestEnumCheckingQueryParser_Parse(t *testing.T) {
	t.Parallel()

	// newEnumSample builds a message with the enum field shapes the template's query
	// strings do not have: a repeated enum and a map with enum values. The default
	// parser looks enums up in protoregistry.GlobalTypes, where this enum is not
	// registered, so these cases fill the message beforehand and parse no query values.
	newEnumSample := func(t *testing.T) *dynamicpb.Message {
		t.Helper()
		const pkg = "rapid.http.querytest"
		file, err := protodesc.NewFile(&descriptorpb.FileDescriptorProto{
			Name:    proto.String("rapid_http_query_test.proto"),
			Package: proto.String(pkg),
			Syntax:  proto.String("proto3"),
			EnumType: []*descriptorpb.EnumDescriptorProto{{
				Name: proto.String("SortKey"),
				Value: []*descriptorpb.EnumValueDescriptorProto{
					{Name: proto.String("SORT_KEY_UNSPECIFIED"), Number: proto.Int32(0)},
					{Name: proto.String("SORT_KEY_NAME"), Number: proto.Int32(1)},
				},
			}},
			MessageType: []*descriptorpb.DescriptorProto{{
				Name: proto.String("Sample"),
				Field: []*descriptorpb.FieldDescriptorProto{
					{
						Name:     proto.String("sort_keys"),
						Number:   proto.Int32(1),
						Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
						TypeName: proto.String("." + pkg + ".SortKey"),
						JsonName: proto.String("sortKeys"),
					},
					{
						Name:     proto.String("sort_key_by_name"),
						Number:   proto.Int32(2),
						Label:    descriptorpb.FieldDescriptorProto_LABEL_REPEATED.Enum(),
						Type:     descriptorpb.FieldDescriptorProto_TYPE_MESSAGE.Enum(),
						TypeName: proto.String("." + pkg + ".Sample.SortKeyByNameEntry"),
						JsonName: proto.String("sortKeyByName"),
					},
				},
				NestedType: []*descriptorpb.DescriptorProto{{
					Name: proto.String("SortKeyByNameEntry"),
					Field: []*descriptorpb.FieldDescriptorProto{
						{
							Name:     proto.String("key"),
							Number:   proto.Int32(1),
							Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
							Type:     descriptorpb.FieldDescriptorProto_TYPE_STRING.Enum(),
							JsonName: proto.String("key"),
						},
						{
							Name:     proto.String("value"),
							Number:   proto.Int32(2),
							Label:    descriptorpb.FieldDescriptorProto_LABEL_OPTIONAL.Enum(),
							Type:     descriptorpb.FieldDescriptorProto_TYPE_ENUM.Enum(),
							TypeName: proto.String("." + pkg + ".SortKey"),
							JsonName: proto.String("value"),
						},
					},
					Options: &descriptorpb.MessageOptions{MapEntry: proto.Bool(true)},
				}},
			}},
		}, protoregistry.GlobalFiles)
		require.NoError(t, err)
		return dynamicpb.NewMessage(file.Messages().ByName("Sample"))
	}
	appendSortKeys := func(msg *dynamicpb.Message, numbers ...protoreflect.EnumNumber) *dynamicpb.Message {
		list := msg.Mutable(msg.Descriptor().Fields().ByName("sort_keys")).List()
		for _, n := range numbers {
			list.Append(protoreflect.ValueOfEnum(n))
		}
		return msg
	}
	setSortKeyByName := func(msg *dynamicpb.Message, key string, n protoreflect.EnumNumber) *dynamicpb.Message {
		m := msg.Mutable(msg.Descriptor().Fields().ByName("sort_key_by_name")).Map()
		m.Set(protoreflect.ValueOfString(key).MapKey(), protoreflect.ValueOfEnum(n))
		return msg
	}

	type want struct {
		msg proto.Message
		err string
	}
	type testcase struct {
		msg    proto.Message
		values url.Values
		want   want
	}

	tests := map[string]func(t *testing.T) testcase{
		"defined enum number is accepted": func(*testing.T) testcase {
			return testcase{
				msg:    new(admin_apiv1.ListStaffsRequest),
				values: url.Values{"sort_key": {"3"}},
				want: want{msg: &admin_apiv1.ListStaffsRequest{
					TenantId: "",
					Page:     0,
					Limit:    0,
					SortKey:  admin_apiv1.ListStaffsRequest_LIST_STAFFS_SORT_KEY_DISPLAY_NAME_ASC.Enum(),
				}},
			}
		},
		"defined enum name is accepted": func(*testing.T) testcase {
			return testcase{
				msg:    new(admin_apiv1.ListStaffsRequest),
				values: url.Values{"sort_key": {"LIST_STAFFS_SORT_KEY_CREATED_AT_ASC"}},
				want: want{msg: &admin_apiv1.ListStaffsRequest{
					TenantId: "",
					Page:     0,
					Limit:    0,
					SortKey:  admin_apiv1.ListStaffsRequest_LIST_STAFFS_SORT_KEY_CREATED_AT_ASC.Enum(),
				}},
			}
		},
		"zero enum number is accepted": func(*testing.T) testcase {
			return testcase{
				msg:    new(admin_apiv1.ListStaffsRequest),
				values: url.Values{"sort_key": {"0"}},
				want: want{msg: &admin_apiv1.ListStaffsRequest{
					TenantId: "",
					Page:     0,
					Limit:    0,
					SortKey:  admin_apiv1.ListStaffsRequest_LIST_STAFFS_SORT_KEY_UNSPECIFIED.Enum(),
				}},
			}
		},
		"absent enum field and non-enum fields are left to the default parser": func(*testing.T) testcase {
			return testcase{
				msg:    new(admin_apiv1.ListStaffsRequest),
				values: url.Values{"tenant_id": {"9999"}, "page": {"9999"}, "limit": {"10"}},
				want: want{msg: &admin_apiv1.ListStaffsRequest{
					TenantId: "9999",
					Page:     9999,
					Limit:    10,
					SortKey:  nil,
				}},
			}
		},
		"undefined enum number is rejected": func(*testing.T) testcase {
			return testcase{
				msg:    new(admin_apiv1.ListStaffsRequest),
				values: url.Values{"sort_key": {"9999"}, "page": {"2"}},
				want:   want{err: `parsing field "sort_key": 9999 is not a valid value`},
			}
		},
		"negative undefined enum number is rejected": func(*testing.T) testcase {
			return testcase{
				msg:    new(admin_apiv1.ListTenantsRequest),
				values: url.Values{"sort_key": {"-1"}},
				want:   want{err: `parsing field "sort_key": -1 is not a valid value`},
			}
		},
		"undefined enum name is rejected by the default parser": func(*testing.T) testcase {
			return testcase{
				msg:    new(admin_apiv1.ListStaffsRequest),
				values: url.Values{"sort_key": {"LIST_STAFFS_SORT_KEY_UNKNOWN"}},
				want:   want{err: `parsing field "sort_key": "LIST_STAFFS_SORT_KEY_UNKNOWN" is not a valid value`},
			}
		},
		"repeated enum with defined elements is accepted": func(t *testing.T) testcase {
			msg := appendSortKeys(newEnumSample(t), 0, 1)
			return testcase{
				msg:    msg,
				values: url.Values{},
				want:   want{msg: proto.Clone(msg)},
			}
		},
		"repeated enum with one undefined element is rejected": func(t *testing.T) testcase {
			return testcase{
				msg:    appendSortKeys(newEnumSample(t), 1, 9999),
				values: url.Values{},
				want:   want{err: `parsing field "sort_keys": 9999 is not a valid value`},
			}
		},
		"map with defined enum value is accepted": func(t *testing.T) testcase {
			msg := setSortKeyByName(newEnumSample(t), "a", 1)
			return testcase{
				msg:    msg,
				values: url.Values{},
				want:   want{msg: proto.Clone(msg)},
			}
		},
		"map with undefined enum value is rejected": func(t *testing.T) testcase {
			return testcase{
				msg:    setSortKeyByName(newEnumSample(t), "a", 9999),
				values: url.Values{},
				want:   want{err: `parsing field "sort_key_by_name": 9999 is not a valid value`},
			}
		},
	}

	// runtime.PopulateQueryParameters is what the generated gateway handlers call, so
	// running every case through it as well checks that the parser is installed.
	parsers := map[string]func(msg proto.Message, values url.Values, filter *utilities.DoubleArray) error{
		"EnumCheckingQueryParser.Parse":   (&EnumCheckingQueryParser{DefaultQueryParser: runtime.DefaultQueryParser{}}).Parse,
		"runtime.PopulateQueryParameters": runtime.PopulateQueryParameters,
	}

	for name, setup := range tests {
		for parserName, parse := range parsers {
			t.Run(name+"/"+parserName, func(t *testing.T) {
				t.Parallel()
				tc := setup(t)

				err := parse(tc.msg, tc.values, utilities.NewDoubleArray(nil))

				if tc.want.err != "" {
					require.EqualError(t, err, tc.want.err)
					return
				}
				require.NoError(t, err)
				assert.True(t, proto.Equal(tc.want.msg, tc.msg), "got %v, want %v", tc.msg, tc.want.msg)
			})
		}
	}
}
