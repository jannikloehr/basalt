package drawio

import "testing"

// Arbitrary input must not crash the parser.
func FuzzZeilen(f *testing.F) {
	f.Add([]byte(`<mxfile><diagram name="a">` + grafik + `</diagram></mxfile>`))
	f.Add([]byte(grafik))
	f.Add([]byte(`<mxfile><diagram>!!!</diagram></mxfile>`))
	f.Add([]byte(`<mxGraphModel><root><mxCell id="x" edge="1" source="x" target="x"/></root></mxGraphModel>`))
	f.Fuzz(func(t *testing.T, data []byte) {
		_, _, _ = Zeilen(data, 1000)
	})
}
