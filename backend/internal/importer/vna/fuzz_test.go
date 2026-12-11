package vna

import (
	"archive/zip"
	"bytes"
	"testing"
)

func FuzzRead(f *testing.F) {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	w, _ := zw.Create("verinice.xml")
	_, _ = w.Write([]byte(`<?xml version="1.0"?><syncRequest><syncData><syncObject><extId>1</extId><extObjectType>itverbund</extObjectType><syncAttribute><name>itverbund_name</name><value>V</value></syncAttribute></syncObject></syncData></syncRequest>`))
	_ = zw.Close()
	f.Add(b.Bytes())
	f.Fuzz(func(t *testing.T, data []byte) {
		zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return
		}
		a, err := Read(zr, DefaultLimits)
		if err != nil {
			return
		}
		_ = BuildPlan(a)
	})
}
