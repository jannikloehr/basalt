package httpapi

import (
	"reflect"
	"testing"
)

// Every archive field is either kept in a template on purpose or removed by
// vorlageFiltern: a new field must be decided there (templates may go to
// another client's tenant).
func TestVorlageFilterVollstaendig(t *testing.T) {
	behalten := map[string]bool{
		"Format": true, "Version": true, "Erstellt": true, "ErstelltVon": true, "Anwendung": true, "Verbund": true,
		"Kataloge": true, "Objekte": true, "Beziehungen": true, "Schutzbedarf": true, "Ausnahmen": true,
		"BausteinAusschluesse": true, "Netzplan": true, "Vorlage": true,
	}
	var a Archiv
	v := reflect.ValueOf(&a).Elem()
	for i := 0; i < v.NumField(); i++ {
		f := v.Field(i)
		if !v.Type().Field(i).IsExported() {
			continue
		}
		switch f.Kind() {
		case reflect.Slice:
			f.Set(reflect.MakeSlice(f.Type(), 1, 1))
		case reflect.Map:
			f.Set(reflect.MakeMap(f.Type()))
			f.SetMapIndex(reflect.New(f.Type().Key()).Elem(), reflect.New(f.Type().Elem()).Elem())
		case reflect.Pointer:
			f.Set(reflect.New(f.Type().Elem()))
		}
	}
	vorlageFiltern(&a, VorlageInput{Details: true, Schutzbedarf: true})
	for i := 0; i < v.NumField(); i++ {
		feld := v.Type().Field(i)
		if !feld.IsExported() || behalten[feld.Name] {
			continue
		}
		if f := v.Field(i); (f.Kind() == reflect.Slice || f.Kind() == reflect.Map || f.Kind() == reflect.Pointer) && !f.IsNil() {
			t.Errorf("archive field %s survives vorlageFiltern: remove it there or keep it on purpose here", feld.Name)
		}
	}
}
