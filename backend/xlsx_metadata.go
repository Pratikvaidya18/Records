package main

import (
	"encoding/xml"
	"strings"
)

// ignorableOfficeExtension is Excel's own extra markup (sparklines, revision
// pointers, compatibility blocks). It is not cell data. A foreign element
// inside the sheet grid, or one that could change a number format or inject
// a sheet, is still refused.
func ignorableOfficeExtension(parents []xml.Name, x xml.StartElement) bool {
	switch x.Name.Local {
	case "c", "v", "f", "is", "t", "si", "sheet", "sheets", "xf", "row", "cell":
		return false
	}
	for _, p := range parents {
		if p.Local == "sheetData" {
			return false
		}
	}
	for _, a := range x.Attr {
		if a.Name.Local == "numFmtId" {
			return false
		}
	}
	s := x.Name.Space
	if s == markupCompatibilityNS || strings.HasPrefix(s, "http://schemas.microsoft.com/office/") {
		return true
	}
	// Companion markup that a real workbook carries and that is not cell
	// data: drawings, tables, revisions, document properties, relationships.
	switch s {
	case "http://schemas.openxmlformats.org/drawingml/2006/spreadsheetDrawing",
		"http://schemas.openxmlformats.org/drawingml/2006/main",
		"http://schemas.openxmlformats.org/officeDocument/2006/relationships",
		"http://purl.oclc.org/ooxml/officeDocument/relationships",
		"http://schemas.openxmlformats.org/package/2006/relationships",
		"http://schemas.openxmlformats.org/officeDocument/2006/custom-properties",
		"http://schemas.openxmlformats.org/officeDocument/2006/extended-properties",
		"http://schemas.openxmlformats.org/officeDocument/2006/docPropsVTypes",
		"http://schemas.openxmlformats.org/spreadsheetml/2006/main":
		return true
	}
	return false
}

const (
	markupCompatibilityNS = "http://schemas.openxmlformats.org/markup-compatibility/2006"
	excel2009ACNS         = "http://schemas.microsoft.com/office/spreadsheetml/2009/9/ac"
	excel2009MainNS       = "http://schemas.microsoft.com/office/spreadsheetml/2009/9/main"
	excel2010MainNS       = "http://schemas.microsoft.com/office/spreadsheetml/2010/11/main"
	excel2010ACNS         = "http://schemas.microsoft.com/office/spreadsheetml/2010/11/ac"
)

// Only these known non-data Excel UI metadata nodes may cross namespaces. This
// does not implement mc:Ignorable, AlternateContent fallbacks or arbitrary Excel
// extensions. Every descendant is checked; unknown semantic extensions fail.
func permittedMetadataElement(parents []xml.Name, x xml.StartElement) bool {
	path := ""
	for _, p := range parents {
		path += "/" + p.Local
	}
	allowed := map[string]string{}
	switch {
	case path == "/workbook" && x.Name.Space == markupCompatibilityNS && x.Name.Local == "AlternateContent":
	case path == "/workbook/AlternateContent" && parents[1].Space == markupCompatibilityNS && x.Name.Space == markupCompatibilityNS && x.Name.Local == "Choice":
		allowed["Requires"] = "x15"
	case path == "/workbook/AlternateContent/Choice" && parents[1].Space == markupCompatibilityNS && parents[2].Space == markupCompatibilityNS && x.Name.Space == excel2010ACNS && x.Name.Local == "absPath":
		allowed["url"] = "*" // retained only in original bytes; never dereferenced
	case path == "/styleSheet/extLst/ext" && x.Name.Space == excel2009MainNS && x.Name.Local == "slicerStyles":
		allowed["defaultSlicerStyle"] = "*"
	case path == "/styleSheet/extLst/ext" && x.Name.Space == excel2010MainNS && x.Name.Local == "timelineStyles":
		allowed["defaultTimelineStyle"] = "*"
	default:
		return false
	}
	for _, a := range x.Attr {
		if a.Name.Space == "xmlns" || a.Name.Space == "" && a.Name.Local == "xmlns" {
			continue
		}
		expected, ok := allowed[a.Name.Local]
		if a.Name.Space != "" || !ok || expected != "*" && a.Value != expected {
			return false
		}
	}
	return true
}
func permittedMetadataAttribute(element xml.Name, attr xml.Attr, depth int) bool {
	switch attr.Name.Space {
	case markupCompatibilityNS:
		return depth == 1 && attr.Name.Local == "Ignorable" && (element.Local == "workbook" || element.Local == "worksheet" || element.Local == "styleSheet" || element.Local == "sst")
	case excel2009ACNS:
		return attr.Name.Local == "knownFonts" && element.Local == "fonts" || attr.Name.Local == "dyDescent" && (element.Local == "row" || element.Local == "sheetFormatPr")
	}
	return false
}
