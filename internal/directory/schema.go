package directory

import (
	"slices"
	"sort"
	"strings"
	"unicode"
)

var friendlyAttributes = map[string]string{
	"cn": "Name", "sn": "Last name", "givenname": "First name", "displayname": "Display name", "uid": "Username",
	"mail": "Email address", "telephonenumber": "Phone number", "mobile": "Mobile number", "departmentnumber": "Department",
	"title": "Job title", "description": "Description", "uidnumber": "Linux user ID", "gidnumber": "Primary group ID",
	"homedirectory": "Home folder", "loginshell": "Login shell", "iphostnumber": "Network address", "macaddress": "Hardware address",
	"serialnumber": "Serial number", "owner": "Owner", "manager": "Manager", "l": "Location", "ou": "Team or unit", "o": "Organization",
	"userpassword": "Password", "objectclass": "Entry types", "member": "Members", "uniquemember": "Members", "memberuid": "Members",
	"dc": "Domain component", "associateddomain": "Domain name", "street": "Street address", "postalcode": "Postal code",
}

var friendlySchemaNames = map[string]string{
	"dcobject":           "Domain component object",
	"ditcontentrules":    "DIT content rules",
	"ditstructurerules":  "DIT structure rules",
	"inetorgperson":      "Internet organization person",
	"ldapsyntaxes":       "LDAP syntaxes",
	"nisdomainobject":    "NIS domain object",
	"organizationalunit": "Organizational unit",
}

var knownAbbreviations = map[string]string{
	"ca": "CA", "crl": "CRL", "dc": "DC", "dit": "DIT", "dn": "DN", "dns": "DNS", "dse": "DSE",
	"gid": "GID", "http": "HTTP", "https": "HTTPS", "ip": "IP", "ldap": "LDAP", "ldaps": "LDAPS",
	"ldif": "LDIF", "nis": "NIS", "oid": "OID", "pki": "PKI", "rfc": "RFC", "sasl": "SASL",
	"posix": "POSIX", "ssl": "SSL", "tls": "TLS", "uid": "UID", "uri": "URI", "url": "URL", "uuid": "UUID",
}

func FriendlyName(name string) string {
	key := strings.ToLower(name)
	if label, ok := friendlyAttributes[key]; ok {
		return label
	}
	words := splitIdentifier(name)
	if label, ok := friendlySchemaNames[strings.ToLower(strings.Join(words, ""))]; ok {
		return label
	}
	for index := 0; index < len(words); index++ {
		for width := min(3, len(words)-index); width > 1; width-- {
			joined := strings.ToLower(strings.Join(words[index:index+width], ""))
			if abbreviation, ok := knownAbbreviations[joined]; ok {
				words[index] = abbreviation
				words = append(words[:index+1], words[index+width:]...)
				break
			}
		}
		if abbreviation, ok := knownAbbreviations[strings.ToLower(words[index])]; ok {
			words[index] = abbreviation
		} else {
			words[index] = strings.ToLower(words[index])
		}
	}
	label := strings.TrimSpace(strings.Join(words, " "))
	if label == "" {
		return "Unnamed field"
	}
	runes := []rune(label)
	runes[0] = unicode.ToUpper(runes[0])
	return string(runes)
}

func splitIdentifier(name string) []string {
	runes := []rune(strings.TrimSpace(name))
	if len(runes) == 0 {
		return nil
	}
	start := 0
	var words []string
	for index := 1; index < len(runes); index++ {
		currentUpper := unicode.IsUpper(runes[index])
		previousLower := unicode.IsLower(runes[index-1]) || unicode.IsDigit(runes[index-1])
		nextLower := index+1 < len(runes) && unicode.IsLower(runes[index+1])
		if unicode.IsSpace(runes[index]) || runes[index] == '-' || runes[index] == '_' || (currentUpper && (previousLower || nextLower)) {
			if word := strings.TrimSpace(string(runes[start:index])); word != "" {
				words = append(words, word)
			}
			if unicode.IsSpace(runes[index]) || runes[index] == '-' || runes[index] == '_' {
				start = index + 1
			} else {
				start = index
			}
		}
	}
	if word := strings.TrimSpace(string(runes[start:])); word != "" {
		words = append(words, word)
	}
	return words
}

func HasObjectClass(schema SchemaInfo, name, kind string) bool {
	for _, class := range schema.ObjectClasses {
		if !class.Obsolete && strings.EqualFold(class.Name, name) && (kind == "" || strings.EqualFold(class.Kind, kind)) {
			return true
		}
	}
	return false
}

func DiscoverGroupClasses(schema SchemaInfo) []GroupClass {
	memberAttributes := []string{"member", "uniqueMember", "memberUid"}
	groups := []GroupClass{}
	for _, class := range schema.ObjectClasses {
		if class.Obsolete || strings.EqualFold(class.Kind, "ABSTRACT") {
			continue
		}
		group := GroupClass{Name: class.Name}
		for _, field := range schema.FieldsFor([]string{class.Name}, nil) {
			for _, memberAttribute := range memberAttributes {
				if strings.EqualFold(field.Name, memberAttribute) {
					group.MemberAttributes = append(group.MemberAttributes, field.Name)
				}
			}
		}
		if len(group.MemberAttributes) > 0 {
			groups = append(groups, group)
		}
	}
	slices.SortFunc(groups, func(a, b GroupClass) int { return strings.Compare(a.Name, b.Name) })
	return groups
}

func parseObjectClass(definition string) ObjectClass {
	tokens := schemaTokens(definition)
	item := ObjectClass{OID: firstToken(tokens), Kind: "STRUCTURAL"}
	for index := 1; index < len(tokens); index++ {
		switch strings.ToUpper(tokens[index]) {
		case "NAME":
			names := nextList(tokens, &index)
			if len(names) > 0 {
				item.Name = names[0]
				item.Aliases = names[1:]
			}
		case "DESC":
			item.Description = nextValue(tokens, &index)
		case "SUP":
			item.Superiors = nextList(tokens, &index)
			if len(item.Superiors) > 0 {
				item.Superior = item.Superiors[0]
			}
		case "ABSTRACT", "STRUCTURAL", "AUXILIARY":
			item.Kind = strings.ToUpper(tokens[index])
		case "MUST":
			item.Required = nextList(tokens, &index)
		case "MAY":
			item.Allowed = nextList(tokens, &index)
		case "OBSOLETE":
			item.Obsolete = true
		}
	}
	if item.Name == "" {
		item.Name = item.OID
	}
	return item
}

func parseAttributeType(definition string) AttributeType {
	tokens := schemaTokens(definition)
	item := AttributeType{OID: firstToken(tokens)}
	for index := 1; index < len(tokens); index++ {
		switch strings.ToUpper(tokens[index]) {
		case "NAME":
			names := nextList(tokens, &index)
			if len(names) > 0 {
				item.Name = names[0]
				item.Aliases = names[1:]
			}
		case "DESC":
			item.Description = nextValue(tokens, &index)
		case "SUP":
			item.Superior = nextValue(tokens, &index)
		case "SYNTAX":
			item.Syntax = strings.Split(nextValue(tokens, &index), "{")[0]
		case "SINGLE-VALUE":
			item.SingleValue = true
		case "NO-USER-MODIFICATION":
			item.ReadOnly = true
		case "OBSOLETE":
			item.Obsolete = true
		case "USAGE":
			if strings.ToLower(nextValue(tokens, &index)) != "userapplications" {
				item.ReadOnly = true
			}
		}
	}
	if item.Name == "" {
		item.Name = item.OID
	}
	return item
}

func parseNameForm(definition string) NameForm {
	tokens := schemaTokens(definition)
	item := NameForm{OID: firstToken(tokens)}
	for index := 1; index < len(tokens); index++ {
		switch strings.ToUpper(tokens[index]) {
		case "NAME":
			names := nextList(tokens, &index)
			if len(names) > 0 {
				item.Name, item.Aliases = names[0], names[1:]
			}
		case "DESC":
			item.Description = nextValue(tokens, &index)
		case "OC":
			item.ObjectClass = nextValue(tokens, &index)
		case "MUST":
			item.Required = nextList(tokens, &index)
		case "MAY":
			item.Allowed = nextList(tokens, &index)
		case "OBSOLETE":
			item.Obsolete = true
		}
	}
	if item.Name == "" {
		item.Name = item.OID
	}
	return item
}

func parseContentRule(definition string) ContentRule {
	tokens := schemaTokens(definition)
	item := ContentRule{OID: firstToken(tokens)}
	for index := 1; index < len(tokens); index++ {
		switch strings.ToUpper(tokens[index]) {
		case "NAME":
			names := nextList(tokens, &index)
			if len(names) > 0 {
				item.Name, item.Aliases = names[0], names[1:]
			}
		case "DESC":
			item.Description = nextValue(tokens, &index)
		case "AUX":
			item.Auxiliary = nextList(tokens, &index)
		case "MUST":
			item.Required = nextList(tokens, &index)
		case "MAY":
			item.Allowed = nextList(tokens, &index)
		case "NOT":
			item.Not = nextList(tokens, &index)
		case "OBSOLETE":
			item.Obsolete = true
		}
	}
	if item.Name == "" {
		item.Name = item.OID
	}
	return item
}

func parseStructureRule(definition string) StructureRule {
	tokens := schemaTokens(definition)
	item := StructureRule{ID: firstToken(tokens)}
	for index := 1; index < len(tokens); index++ {
		switch strings.ToUpper(tokens[index]) {
		case "NAME":
			names := nextList(tokens, &index)
			if len(names) > 0 {
				item.Name, item.Aliases = names[0], names[1:]
			}
		case "DESC":
			item.Description = nextValue(tokens, &index)
		case "FORM":
			item.NameForm = nextValue(tokens, &index)
		case "SUP":
			item.SuperiorRules = nextList(tokens, &index)
		case "OBSOLETE":
			item.Obsolete = true
		}
	}
	if item.Name == "" {
		item.Name = item.ID
	}
	return item
}

func schemaTokens(value string) []string {
	var tokens []string
	var current strings.Builder
	quoted := false
	flush := func() {
		if current.Len() > 0 {
			tokens = append(tokens, current.String())
			current.Reset()
		}
	}
	for _, character := range value {
		if character == '\'' {
			if quoted {
				flush()
			}
			quoted = !quoted
			continue
		}
		if quoted {
			current.WriteRune(character)
			continue
		}
		if unicode.IsSpace(character) || character == '(' || character == ')' || character == '$' {
			flush()
			continue
		}
		current.WriteRune(character)
	}
	flush()
	return tokens
}
func firstToken(values []string) string {
	if len(values) > 0 {
		return values[0]
	}
	return ""
}
func nextValue(tokens []string, index *int) string {
	if *index+1 < len(tokens) {
		*index++
		return tokens[*index]
	}
	return ""
}
func nextList(tokens []string, index *int) []string {
	var output []string
	for *index+1 < len(tokens) {
		next := tokens[*index+1]
		upper := strings.ToUpper(next)
		if schemaKeyword(upper) {
			break
		}
		*index++
		output = append(output, next)
	}
	return output
}

func schemaKeyword(value string) bool {
	switch value {
	case "NAME", "DESC", "OBSOLETE", "SUP", "ABSTRACT", "STRUCTURAL", "AUXILIARY", "MUST", "MAY", "NOT", "OC", "AUX", "FORM", "EQUALITY", "ORDERING", "SUBSTR", "SYNTAX", "SINGLE-VALUE", "COLLECTIVE", "NO-USER-MODIFICATION", "USAGE":
		return true
	}
	return false
}

func (schema SchemaInfo) FieldsFor(classes []string, values map[string][]string) []EntryField {
	classesByName := map[string]ObjectClass{}
	for _, item := range schema.ObjectClasses {
		classesByName[strings.ToLower(item.Name)] = item
		classesByName[item.OID] = item
		for _, alias := range item.Aliases {
			classesByName[strings.ToLower(alias)] = item
		}
	}
	attributesByName := map[string]AttributeType{}
	for _, item := range schema.AttributeTypes {
		attributesByName[strings.ToLower(item.Name)] = item
		attributesByName[item.OID] = item
		for _, alias := range item.Aliases {
			attributesByName[strings.ToLower(alias)] = item
		}
	}
	required, allowed, seen := map[string]bool{}, map[string]bool{}, map[string]bool{}
	var addClass func(string)
	addClass = func(name string) {
		key := strings.ToLower(name)
		if seen[key] {
			return
		}
		seen[key] = true
		item, ok := classesByName[key]
		if !ok {
			return
		}
		if len(item.Superiors) > 0 {
			for _, superior := range item.Superiors {
				addClass(superior)
			}
		} else if item.Superior != "" {
			addClass(item.Superior)
		}
		for _, value := range item.Required {
			required[strings.ToLower(value)] = true
		}
		for _, value := range item.Allowed {
			allowed[strings.ToLower(value)] = true
		}
	}
	for _, name := range classes {
		addClass(name)
	}
	if form, ok := schema.ApplicableNameForm(classes); ok {
		for _, name := range form.Required {
			required[strings.ToLower(name)] = true
		}
	}
	for name := range values {
		allowed[strings.ToLower(name)] = true
	}
	for _, rule := range schema.ContentRules {
		if rule.Obsolete || !schema.classMatches(rule.OID, classes) {
			continue
		}
		for _, name := range rule.Required {
			required[strings.ToLower(name)] = true
		}
		for _, name := range rule.Allowed {
			allowed[strings.ToLower(name)] = true
		}
		for _, name := range rule.Not {
			delete(required, strings.ToLower(name))
			delete(allowed, strings.ToLower(name))
		}
	}
	keys := make([]string, 0, len(required)+len(allowed))
	for key := range required {
		keys = append(keys, key)
	}
	for key := range allowed {
		if !required[key] {
			keys = append(keys, key)
		}
	}
	sort.Slice(keys, func(i, j int) bool {
		if required[keys[i]] != required[keys[j]] {
			return required[keys[i]]
		}
		return FriendlyName(keys[i]) < FriendlyName(keys[j])
	})
	fields := make([]EntryField, 0, len(keys))
	for _, key := range keys {
		attribute := attributesByName[key]
		for attribute.Syntax == "" && attribute.Superior != "" {
			superior, ok := attributesByName[strings.ToLower(attribute.Superior)]
			if !ok {
				break
			}
			attribute.Syntax = superior.Syntax
			attribute.SingleValue = attribute.SingleValue || superior.SingleValue
			attribute.ReadOnly = attribute.ReadOnly || superior.ReadOnly
			attribute.Superior = superior.Superior
		}
		name := attribute.Name
		if name == "" {
			name = key
		}
		sensitive := strings.EqualFold(name, "userPassword")
		fields = append(fields, EntryField{Name: name, Label: FriendlyName(name), Description: attribute.Description, Syntax: attribute.Syntax, Values: valuesFor(values, name), Required: required[key], SingleValue: attribute.SingleValue, ReadOnly: attribute.ReadOnly || strings.EqualFold(name, "objectClass") || (!sensitive && !editableSyntax(attribute.Syntax)), Sensitive: sensitive})
	}
	return fields
}

func editableSyntax(syntax string) bool {
	if syntax == "" {
		return true
	}
	switch syntax {
	case "1.3.6.1.4.1.1466.115.121.1.7", "1.3.6.1.4.1.1466.115.121.1.12", "1.3.6.1.4.1.1466.115.121.1.15", "1.3.6.1.4.1.1466.115.121.1.24", "1.3.6.1.4.1.1466.115.121.1.26", "1.3.6.1.4.1.1466.115.121.1.27", "1.3.6.1.4.1.1466.115.121.1.36", "1.3.6.1.4.1.1466.115.121.1.38", "1.3.6.1.4.1.1466.115.121.1.41", "1.3.6.1.4.1.1466.115.121.1.44", "1.3.6.1.4.1.1466.115.121.1.50", "1.3.6.1.1.16.1":
		return true
	}
	return false
}
func valuesFor(values map[string][]string, name string) []string {
	for key, value := range values {
		if strings.EqualFold(key, name) {
			return value
		}
	}
	return nil
}

func (schema SchemaInfo) NamingAttributes(classes []string) []string {
	if form, ok := schema.ApplicableNameForm(classes); ok {
		return append(append([]string{}, form.Required...), form.Allowed...)
	}
	var names []string
	for _, field := range schema.FieldsFor(classes, nil) {
		if field.Required && !field.ReadOnly {
			names = append(names, field.Name)
		}
	}
	return names
}

func (schema SchemaInfo) ApplicableNameForm(classes []string) (NameForm, bool) {
	for _, form := range schema.NameForms {
		if !form.Obsolete && schema.classMatches(form.ObjectClass, classes) {
			return form, true
		}
	}
	return NameForm{}, false
}

func (schema SchemaInfo) StructureRulesFor(classes []string) []StructureRule {
	form, ok := schema.ApplicableNameForm(classes)
	if !ok {
		return nil
	}
	var rules []StructureRule
	for _, rule := range schema.StructureRules {
		if rule.Obsolete {
			continue
		}
		if rule.NameForm == form.OID || strings.EqualFold(rule.NameForm, form.Name) {
			rules = append(rules, rule)
			continue
		}
		for _, alias := range form.Aliases {
			if strings.EqualFold(rule.NameForm, alias) {
				rules = append(rules, rule)
			}
		}
	}
	return rules
}

func (schema SchemaInfo) AllowsAuxiliary(className string, selectedClasses []string) bool {
	for _, rule := range schema.ContentRules {
		if rule.Obsolete || !schema.classMatches(rule.OID, selectedClasses) {
			continue
		}
		for _, allowed := range rule.Auxiliary {
			if strings.EqualFold(allowed, className) || schema.classReferenceMatches(allowed, className) {
				return true
			}
		}
		return false
	}
	return true
}

func (schema SchemaInfo) classMatches(reference string, classes []string) bool {
	for _, className := range classes {
		if schema.classReferenceMatches(reference, className) {
			return true
		}
	}
	return false
}

func (schema SchemaInfo) classReferenceMatches(reference, className string) bool {
	for _, class := range schema.ObjectClasses {
		matchedClass := strings.EqualFold(class.Name, className) || class.OID == className
		for _, alias := range class.Aliases {
			matchedClass = matchedClass || strings.EqualFold(alias, className)
		}
		if !matchedClass {
			continue
		}
		if strings.EqualFold(reference, class.Name) || reference == class.OID {
			return true
		}
		for _, alias := range class.Aliases {
			if strings.EqualFold(reference, alias) {
				return true
			}
		}
	}
	return false
}
