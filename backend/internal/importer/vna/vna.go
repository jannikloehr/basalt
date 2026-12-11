// Package vna reads verinice archives (.vna).
//
// A VNA is a ZIP file containing verinice.xml (a "syncRequest" document,
// schema version vna-1.x), the XSDs, an optional verinice-risk-analysis.xml
// and a files/ directory with attachments named <EXT_ID>_<FILE_NAME>.
//
// This package only parses the container format into a neutral tree. The
// semantic mapping of verinice types and attribute values (bp_application,
// bp_requirement_implementation_status_yes, ...) onto grc-tool's domain model
// lives in a separate mapping layer.
package vna

import (
	"archive/zip"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"
)

// Limits protect against zip bombs and oversized uploads.
type Limits struct {
	MaxXMLBytes    int64 // uncompressed size of verinice.xml
	MaxFileBytes   int64 // uncompressed size of a single attachment
	MaxTotalBytes  int64 // uncompressed size of all entries
	MaxEntries     int
	MaxObjectDepth int
}

var DefaultLimits = Limits{
	MaxXMLBytes:    512 << 20,
	MaxFileBytes:   256 << 20,
	MaxTotalBytes:  4 << 30,
	MaxEntries:     100_000,
	MaxObjectDepth: 64,
}

type Archive struct {
	SchemaVersion      string
	CompatibleVersions []string
	SourceID           string
	Roots              []*Object
	Links              []Link
	// TypeMapping maps external object type ids to internal ones (syncMapping).
	TypeMapping map[string]string
	// Files maps the attachment path inside files/ to its zip entry.
	Files map[string]*zip.File
	// HasRiskAnalysis reports whether verinice-risk-analysis.xml is present
	// (legacy BSI-100-3 risk analyses; parsed in a later milestone).
	HasRiskAnalysis bool
}

type Object struct {
	ExtID    string
	Type     string
	Icon     string
	Attrs    map[string][]string
	Children []*Object
	Files    []File
}

// Attr returns the first value of an attribute, or "".
func (o *Object) Attr(name string) string {
	if v := o.Attrs[name]; len(v) > 0 {
		return v[0]
	}
	return ""
}

type File struct {
	ExtID string
	Path  string // relative to files/
	Attrs map[string][]string
}

type Link struct {
	Dependant  string // ext id of the source object
	Dependency string // ext id of the target object
	RelationID string // e.g. rel_bp_requirement_bp_application
	Comment    string
}

// Walk visits every object depth-first. Returning false skips the children.
func (a *Archive) Walk(fn func(o, parent *Object, depth int) bool) {
	var walk func(o, parent *Object, depth int)
	walk = func(o, parent *Object, depth int) {
		if !fn(o, parent, depth) {
			return
		}
		for _, c := range o.Children {
			walk(c, o, depth+1)
		}
	}
	for _, r := range a.Roots {
		walk(r, nil, 0)
	}
}

// --- XML model (matches sync.xsd / data.xsd / mapping.xsd; namespaces ignored) ---

type xmlRequest struct {
	SourceID string        `xml:"sourceId,attr"`
	Data     xmlData       `xml:"syncData"`
	Mapping  xmlMapping    `xml:"syncMapping"`
	Version  xmlVnaVersion `xml:"syncVnaSchemaVersion"`
}

type xmlVnaVersion struct {
	Version    string   `xml:"vnaSchemaVersion,attr"`
	Compatible []string `xml:"compatibleVersions"`
}

type xmlData struct {
	Objects []xmlObject `xml:"syncObject"`
	Links   []xmlLink   `xml:"syncLink"`
}

type xmlObject struct {
	Attrs    []xmlAttr   `xml:"syncAttribute"`
	ExtID    string      `xml:"extId"`
	Type     string      `xml:"extObjectType"`
	Icon     string      `xml:"icon"`
	Children []xmlObject `xml:"children"`
	Files    []xmlFile   `xml:"file"`
}

type xmlAttr struct {
	Name   string   `xml:"name"`
	Values []string `xml:"value"`
}

type xmlFile struct {
	Attrs []xmlAttr `xml:"syncAttribute"`
	ExtID string    `xml:"extId"`
	File  string    `xml:"file"`
}

type xmlLink struct {
	Dependant  string `xml:"dependant"`
	Dependency string `xml:"dependency"`
	RelationID string `xml:"relationId"`
	Comment    string `xml:"comment"`
}

type xmlMapping struct {
	ObjectTypes []struct {
		ExtID string `xml:"extId,attr"`
		IntID string `xml:"intId,attr"`
	} `xml:"mapObjectType"`
}

var ErrNoVeriniceXML = errors.New("vna: verinice.xml not found in archive")

// Open reads a .vna file from disk. Attachments stay in the zip and are read
// on demand via Archive.Files; the caller must keep the returned closer open
// while accessing them.
func Open(name string, lim Limits) (*Archive, io.Closer, error) {
	zr, err := zip.OpenReader(name)
	if err != nil {
		return nil, nil, fmt.Errorf("vna: open zip: %w", err)
	}
	a, err := Read(&zr.Reader, lim)
	if err != nil {
		zr.Close()
		return nil, nil, err
	}
	return a, zr, nil
}

// Read parses an archive from an opened zip reader.
func Read(zr *zip.Reader, lim Limits) (*Archive, error) {
	if len(zr.File) > lim.MaxEntries {
		return nil, fmt.Errorf("vna: too many entries (%d > %d)", len(zr.File), lim.MaxEntries)
	}
	a := &Archive{TypeMapping: map[string]string{}, Files: map[string]*zip.File{}}
	var xmlEntry *zip.File
	var total uint64
	for _, f := range zr.File {
		total += f.UncompressedSize64
		if total > uint64(lim.MaxTotalBytes) {
			return nil, errors.New("vna: archive exceeds total size limit")
		}
		name := path.Clean(strings.ReplaceAll(f.Name, `\`, "/"))
		if strings.HasPrefix(name, "../") || strings.HasPrefix(name, "/") || name == ".." {
			return nil, fmt.Errorf("vna: unsafe path %q", f.Name)
		}
		switch {
		case name == "verinice.xml":
			xmlEntry = f
		case name == "verinice-risk-analysis.xml":
			a.HasRiskAnalysis = true
		case strings.HasPrefix(name, "files/") && !f.FileInfo().IsDir():
			if f.UncompressedSize64 > uint64(lim.MaxFileBytes) {
				return nil, fmt.Errorf("vna: attachment %q exceeds size limit", name)
			}
			a.Files[strings.TrimPrefix(name, "files/")] = f
		}
	}
	if xmlEntry == nil {
		return nil, ErrNoVeriniceXML
	}

	rc, err := xmlEntry.Open()
	if err != nil {
		return nil, fmt.Errorf("vna: open verinice.xml: %w", err)
	}
	defer rc.Close()
	// Enforce the limit on actual bytes read; the zip header size can lie.
	limited := &io.LimitedReader{R: rc, N: lim.MaxXMLBytes + 1}
	var req xmlRequest
	// encoding/xml never resolves external entities, so XXE is not possible.
	if err := xml.NewDecoder(limited).Decode(&req); err != nil {
		if limited.N <= 0 {
			return nil, errors.New("vna: verinice.xml exceeds size limit")
		}
		return nil, fmt.Errorf("vna: parse verinice.xml: %w", err)
	}

	a.SourceID = req.SourceID
	a.SchemaVersion = req.Version.Version
	a.CompatibleVersions = req.Version.Compatible
	for _, m := range req.Mapping.ObjectTypes {
		a.TypeMapping[m.ExtID] = m.IntID
	}
	for i := range req.Data.Objects {
		o, err := convert(&req.Data.Objects[i], 0, lim.MaxObjectDepth)
		if err != nil {
			return nil, err
		}
		a.Roots = append(a.Roots, o)
	}
	for _, l := range req.Data.Links {
		a.Links = append(a.Links, Link(l))
	}
	return a, nil
}

func convert(x *xmlObject, depth, maxDepth int) (*Object, error) {
	if depth > maxDepth {
		return nil, fmt.Errorf("vna: object nesting deeper than %d", maxDepth)
	}
	if x.ExtID == "" || x.Type == "" {
		return nil, fmt.Errorf("vna: object without extId or extObjectType (extId=%q)", x.ExtID)
	}
	o := &Object{ExtID: x.ExtID, Type: x.Type, Icon: x.Icon, Attrs: attrs(x.Attrs)}
	for i := range x.Children {
		c, err := convert(&x.Children[i], depth+1, maxDepth)
		if err != nil {
			return nil, err
		}
		o.Children = append(o.Children, c)
	}
	for _, f := range x.Files {
		o.Files = append(o.Files, File{ExtID: f.ExtID, Path: f.File, Attrs: attrs(f.Attrs)})
	}
	return o, nil
}

func attrs(in []xmlAttr) map[string][]string {
	m := make(map[string][]string, len(in))
	for _, a := range in {
		m[a.Name] = append(m[a.Name], a.Values...)
	}
	return m
}
