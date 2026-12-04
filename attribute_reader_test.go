package m3u8

import (
	"reflect"
	"testing"
)

func TestAttributeLists(t *testing.T) {
	valid := map[string][]Attribute{
		`A=1`:               {{Name: "A", Value: "1"}},
		`A="x,y=z",B-2=0xF`: {{Name: "A", Value: "x,y=z", Quoted: true}, {Name: "B-2", Value: "0xF"}},
		`A="",B=C=D`:        {{Name: "A", Quoted: true}, {Name: "B", Value: "C=D"}},
	}
	for s, want := range valid {
		a := new(attributeReader).read(s)
		if a.err != nil {
			t.Errorf("%s: %v", s, a.err)
			continue
		}
		got := make([]Attribute, 0, len(a.list))
		for _, attr := range a.list {
			got = append(got, attr.Attribute)
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: got %+v, want %+v", s, got, want)
		}
	}
	for _, s := range []string{``, `A`, `A=`, `=1`, `a=1`, `A =1`, `A= 1`, `A=1,`, `A="1",`, `A=1, B=2`, `A="1`, `A="1"B=2`, `A=1"2"`, `A=1,,B=2`, `A=1,A=2`} {
		if a := new(attributeReader).read(s); a.err == nil {
			t.Errorf("%s: got no error", s)
		}
	}
}
