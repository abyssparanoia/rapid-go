package http

import (
	"fmt"
	"net/url"

	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	"github.com/grpc-ecosystem/grpc-gateway/v2/utilities"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protopath"
	"google.golang.org/protobuf/reflect/protorange"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// The query parameter parser is installed here, once, rather than as an option where
// the mux is built in Run. runtime.SetQueryParameterParser does not configure the mux
// it is passed to: it overwrites a package-level variable in the runtime package that
// every ServeMux reads. Passing it to each runtime.NewServeMux call would write that
// variable again every time a mux is built, which races between tests that build
// muxes in parallel.
var _ = runtime.NewServeMux(runtime.SetQueryParameterParser(&EnumCheckingQueryParser{
	DefaultQueryParser: runtime.DefaultQueryParser{},
}))

// EnumCheckingQueryParser is runtime.DefaultQueryParser that also rejects an enum
// number the enum does not define.
//
// Since grpc-gateway v2.35.0 the default parser passes an undefined number of a
// proto3 (open) enum in the query string through to the server, the way protojson
// accepts it in a body. Up to v2.34.0 it rejected the number, and the gateway
// answered HTTP 400. A handler that maps an unknown enum value to "not specified"
// would now answer ?sort_key=9999 with 200 and the default order. This parser
// restores the 400. An undefined enum name is already rejected by the default parser.
//
// The check walks the whole request message after the default parser has filled it,
// so for an RPC whose http rule has `body: "<field>"` the enum numbers decoded from
// that body field are checked as well. Every RPC in this template uses `body: "*"`
// (no query parameters are parsed) or has no body, so this does not apply here.
type EnumCheckingQueryParser struct {
	runtime.DefaultQueryParser
}

// Parse populates "values" into "msg" with the default parser, then returns an error
// if any enum value in "msg" has a number its enum does not define.
func (p *EnumCheckingQueryParser) Parse(msg proto.Message, values url.Values, filter *utilities.DoubleArray) error {
	if err := p.DefaultQueryParser.Parse(msg, values, filter); err != nil {
		return err //nolint:wrapcheck // returned unchanged, like the default parser does
	}
	return protorange.Range(msg.ProtoReflect(), p.checkEnumValue) //nolint:wrapcheck // the error comes from checkEnumValue
}

// checkEnumValue is called by protorange for every populated value in the message.
// The enum descriptor of a singular field is on the field access step itself; for a
// list element or a map value it is on the field access step right before it.
func (*EnumCheckingQueryParser) checkEnumValue(values protopath.Values) error {
	last := values.Index(-1)
	var field protoreflect.FieldDescriptor
	var enum protoreflect.EnumDescriptor
	switch last.Step.Kind() {
	case protopath.FieldAccessStep:
		field = last.Step.FieldDescriptor()
		if field.IsList() || field.IsMap() {
			return nil
		}
		enum = field.Enum()
	case protopath.ListIndexStep:
		field = values.Index(-2).Step.FieldDescriptor()
		enum = field.Enum()
	case protopath.MapIndexStep:
		field = values.Index(-2).Step.FieldDescriptor()
		enum = field.MapValue().Enum()
	case protopath.RootStep, protopath.UnknownAccessStep, protopath.AnyExpandStep:
		return nil
	}
	if enum == nil {
		return nil
	}
	if number := last.Value.Enum(); enum.Values().ByNumber(number) == nil {
		return fmt.Errorf("parsing field %q: %d is not a valid value", field.FullName().Name(), number)
	}
	return nil
}
