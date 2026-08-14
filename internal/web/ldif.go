package web

import (
	"encoding/base64"
	"net/http"
	"strings"
	"unicode/utf8"

	"dappy/internal/directory"
)

const ldifLineLimit = 76

func (s *Server) directoryLDIF(w http.ResponseWriter, r *http.Request) {
	entry, err := s.store.Entry(r.PathValue("id"))
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Content-Disposition", `inline; filename="entry.ldif"`)
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write([]byte(entryLDIF(entry)))
}

func entryLDIF(entry directory.DirectoryEntry) string {
	var output strings.Builder
	output.WriteString("# Sensitive and server-managed fields are not included.\n")
	output.WriteString(ldifAttribute("dn", entry.DN))
	for _, class := range entry.ObjectClasses {
		output.WriteString(ldifAttribute("objectClass", class))
	}
	for _, field := range entry.Fields {
		if field.ReadOnly || field.Sensitive || serverManagedLDAPAttribute(field.Name) || strings.EqualFold(field.Name, "objectClass") || !validLDIFAttribute(field.Name) {
			continue
		}
		for _, value := range field.Values {
			output.WriteString(ldifAttribute(field.Name, value))
		}
	}
	output.WriteByte('\n')
	return output.String()
}

func serverManagedLDAPAttribute(name string) bool {
	switch strings.ToLower(name) {
	case "createtimestamp", "creatorsname", "entrycsn", "entrydn", "entryuuid", "hassubordinates",
		"modifiersname", "modifytimestamp", "structuralobjectclass", "subschemasubentry":
		return true
	default:
		return false
	}
}

func ldifAttribute(name, value string) string {
	separator := ": "
	encodedValue := value
	if ldifNeedsBase64(value) {
		separator = ":: "
		encodedValue = base64.StdEncoding.EncodeToString([]byte(value))
	}
	return foldLDIFLine(name + separator + encodedValue)
}

func ldifNeedsBase64(value string) bool {
	if value == "" {
		return false
	}
	if value[0] == ' ' || value[0] == ':' || value[0] == '<' || value[len(value)-1] == ' ' || !utf8.ValidString(value) {
		return true
	}
	for index := 0; index < len(value); index++ {
		if value[index] < 0x20 || value[index] >= 0x7f {
			return true
		}
	}
	return false
}

func foldLDIFLine(line string) string {
	if len(line) <= ldifLineLimit {
		return line + "\n"
	}
	var folded strings.Builder
	folded.WriteString(line[:ldifLineLimit])
	folded.WriteByte('\n')
	line = line[ldifLineLimit:]
	for len(line) > 0 {
		chunkSize := min(ldifLineLimit-1, len(line))
		folded.WriteByte(' ')
		folded.WriteString(line[:chunkSize])
		folded.WriteByte('\n')
		line = line[chunkSize:]
	}
	return folded.String()
}

func validLDIFAttribute(name string) bool {
	if name == "" {
		return false
	}
	for index := 0; index < len(name); index++ {
		character := name[index]
		isAlphaNumeric := character >= 'a' && character <= 'z' || character >= 'A' && character <= 'Z' || character >= '0' && character <= '9'
		if !isAlphaNumeric && character != '-' && character != '.' && character != ';' {
			return false
		}
	}
	return true
}
