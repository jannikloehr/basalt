package veo

import "testing"

func FuzzRead(f *testing.F) {
	f.Add([]byte(`{"unit":{"name":"U"},"domains":[],"elements":[{"type":"scope","subType":"SCP_InformationDomain","id":"1","name":"V"},{"type":"asset","subType":"AST_Application","id":"2","name":"A","abbreviation":"A1","links":{},"parts":[]}],"risks":[]}`))
	f.Add([]byte("PK\x03\x04"))
	f.Fuzz(func(t *testing.T, data []byte) {
		d, err := Read(data)
		if err != nil {
			return
		}
		_ = BuildPlan(d)
	})
}
