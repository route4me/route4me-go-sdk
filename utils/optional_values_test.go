package utils

import (
	"net/url"
	"reflect"
	"testing"
	"time"
)

type namedBool bool
type namedInteger int
type namedString string

func TestStructToURLValuesOptionalScalars(t *testing.T) {
	for _, tc := range []struct {
		name        string
		zero, value interface{}
		zeroText    string
		valueText   string
	}{
		{"bool", false, true, "0", "1"},
		{"string", "", "north & south", "", "north & south"},
		{"int", int(0), int(-12), "0", "-12"},
		{"int8", int8(0), int8(-128), "0", "-128"},
		{"int16", int16(0), int16(-32768), "0", "-32768"},
		{"int32", int32(0), int32(-2147483648), "0", "-2147483648"},
		{"int64", int64(0), int64(-9223372036854775808), "0", "-9223372036854775808"},
		{"uint", uint(0), uint(12), "0", "12"},
		{"uint8", uint8(0), uint8(255), "0", "255"},
		{"uint16", uint16(0), uint16(65535), "0", "65535"},
		{"uint32", uint32(0), uint32(4294967295), "0", "4294967295"},
		{"uint64", uint64(0), uint64(18446744073709551615), "0", "18446744073709551615"},
		{"uintptr", uintptr(0), uintptr(12), "0", "12"},
		{"float32", float32(0), float32(1.25), "0.0000", "1.2500"},
		{"float64", float64(0), float64(-1.25), "0.0000", "-1.2500"},
		{"named bool", namedBool(false), namedBool(true), "0", "1"},
		{"named integer", namedInteger(0), namedInteger(12), "0", "12"},
		{"named string", namedString(""), namedString("north"), "", "north"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			zero := reflect.ValueOf(tc.zero)
			value := reflect.ValueOf(tc.value)
			zeroPointer := reflect.New(zero.Type())
			zeroPointer.Elem().Set(zero)
			valuePointer := reflect.New(value.Type())
			valuePointer.Elem().Set(value)
			for _, test := range []struct {
				name  string
				value reflect.Value
				want  url.Values
			}{
				{"legacy zero", zero, url.Values{}},
				{"legacy nonzero", value, url.Values{"value": {tc.valueText}}},
				{"explicit zero", zeroPointer, url.Values{"value": {tc.zeroText}}},
				{"explicit nonzero", valuePointer, url.Values{"value": {tc.valueText}}},
				{"absent", reflect.Zero(zeroPointer.Type()), url.Values{}},
			} {
				t.Run(test.name, func(t *testing.T) {
					// Build a tagged field of the table's exact scalar or pointer type.
					input := reflect.New(reflect.StructOf([]reflect.StructField{{
						Name: "Value", Type: test.value.Type(), Tag: `http:"value" form:"value"`,
					}}))
					input.Elem().Field(0).Set(test.value)
					for _, tag := range []string{"http", "form"} {
						if got := StructToURLValues(tag, input.Interface()); !reflect.DeepEqual(got, test.want) {
							t.Errorf("%s values = %v, want %v", tag, got, test.want)
						}
					}
				})
			}
		})
	}
}

func TestStructToURLValuesKeepsNonScalarPointerBehavior(t *testing.T) {
	integer := 12
	integerPointer := &integer
	slice := []int{12}
	object := struct{ Value int }{12}
	timestamp := time.Unix(60, 0)
	input := &struct {
		Nested    **int                `http:"nested"`
		Slice     *[]int               `http:"slice"`
		Object    *struct{ Value int } `http:"object"`
		Time      *time.Time           `http:"time_pointer"`
		PlainTime time.Time            `http:"time"`
		NilObject *struct{ Value int } `http:"nil_object"`
	}{Nested: &integerPointer, Slice: &slice, Object: &object, Time: &timestamp, PlainTime: timestamp}
	want := url.Values{"nested": {""}, "slice": {""}, "object": {""}, "time_pointer": {""}, "time": {"60"}}
	if got := StructToURLValues("http", input); !reflect.DeepEqual(got, want) {
		t.Errorf("values = %v, want %v", got, want)
	}
}
