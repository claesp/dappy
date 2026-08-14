package directory

import "testing"

func TestSchemaFieldsIncludeInheritedAttributes(t *testing.T) {
	schema := SchemaInfo{ObjectClasses: []ObjectClass{{Name: "person", Kind: "STRUCTURAL", Required: []string{"sn", "cn"}, Allowed: []string{"telephoneNumber"}}, {Name: "customPerson", Kind: "STRUCTURAL", Superior: "person", Allowed: []string{"customCode"}}}, AttributeTypes: []AttributeType{{Name: "cn", SingleValue: true}, {Name: "sn", SingleValue: true}, {Name: "telephoneNumber"}, {Name: "customCode", Description: "Local code"}}}
	fields := schema.FieldsFor([]string{"customPerson"}, map[string][]string{"customCode": {"ABC"}})
	found := map[string]EntryField{}
	for _, field := range fields {
		found[field.Name] = field
	}
	if !found["cn"].Required || !found["sn"].Required {
		t.Fatal("inherited required fields are missing")
	}
	if got := found["customCode"].Values; len(got) != 1 || got[0] != "ABC" {
		t.Fatalf("custom values = %#v", got)
	}
}

func TestFriendlyName(t *testing.T) {
	tests := []struct{ name, input, want string }{
		{"known attribute", "givenName", "First name"},
		{"unknown camel case", "buildingAccessCode", "Building access code"},
		{"unknown lowercase", "xlocal", "Xlocal"},
		{"LDAP", "ldapSyntaxes", "LDAP syntaxes"},
		{"DSE", "ldapDSE", "LDAP DSE"},
		{"RFC", "rfcReference", "RFC reference"},
		{"CRL", "crlDistributionPoint", "CRL distribution point"},
		{"IP", "ipAddress", "IP address"},
		{"NIS", "nISDomain", "NIS domain"},
		{"PKI", "pKIStatus", "PKI status"},
		{"DIT", "dITStructureRules", "DIT structure rules"},
		{"known schema name", "dcObject", "Domain component object"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := FriendlyName(test.input); got != test.want {
				t.Fatalf("FriendlyName(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestHasObjectClass(t *testing.T) {
	schema := SchemaInfo{ObjectClasses: []ObjectClass{{Name: "organization", Kind: "STRUCTURAL"}, {Name: "dcObject", Kind: "AUXILIARY"}, {Name: "oldUnit", Kind: "STRUCTURAL", Obsolete: true}}}
	if !HasObjectClass(schema, "Organization", "structural") {
		t.Fatal("active organization class was not found")
	}
	if HasObjectClass(schema, "dcObject", "STRUCTURAL") {
		t.Fatal("class with the wrong kind was found")
	}
	if HasObjectClass(schema, "oldUnit", "STRUCTURAL") {
		t.Fatal("obsolete class was found")
	}
}

func TestDiscoverGroupClassesUsesPublishedMemberAttributes(t *testing.T) {
	schema := SchemaInfo{
		ObjectClasses: []ObjectClass{
			{Name: "top", Kind: "ABSTRACT"},
			{Name: "memberContainer", Kind: "ABSTRACT", Allowed: []string{"member"}},
			{Name: "customTeam", Kind: "STRUCTURAL", Superior: "memberContainer", Required: []string{"cn"}},
			{Name: "ordinaryEntry", Kind: "STRUCTURAL", Required: []string{"cn"}},
		},
		AttributeTypes: []AttributeType{{Name: "cn"}, {Name: "member"}},
	}
	groups := DiscoverGroupClasses(schema)
	if len(groups) != 1 || groups[0].Name != "customTeam" || len(groups[0].MemberAttributes) != 1 || groups[0].MemberAttributes[0] != "member" {
		t.Fatalf("DiscoverGroupClasses() = %#v", groups)
	}
}

func TestParseObjectClass(t *testing.T) {
	item := parseObjectClass("( 1.2.3 NAME 'examplePerson' DESC 'Example person' SUP person STRUCTURAL MUST ( cn $ sn ) MAY ( mail $ customCode ) )")
	if item.Name != "examplePerson" || item.Superior != "person" || len(item.Required) != 2 || len(item.Allowed) != 2 {
		t.Fatalf("unexpected object class: %#v", item)
	}
}

func TestSchemaRulesConstrainFieldsNamingAndAuxiliaryClasses(t *testing.T) {
	schema := SchemaInfo{ObjectClasses: []ObjectClass{{OID: "1.2.1", Name: "baseEntry", Kind: "STRUCTURAL", Required: []string{"cn"}, Allowed: []string{"description", "blockedField"}}, {OID: "1.2.2", Name: "allowedFeature", Kind: "AUXILIARY"}, {OID: "1.2.3", Name: "blockedFeature", Kind: "AUXILIARY"}}, AttributeTypes: []AttributeType{{Name: "cn", SingleValue: true}, {Name: "description"}, {Name: "requiredCode"}, {Name: "blockedField"}}, NameForms: []NameForm{{OID: "1.3.1", Name: "baseEntryName", ObjectClass: "1.2.1", Required: []string{"cn"}}}, ContentRules: []ContentRule{{OID: "1.2.1", Name: "baseEntryRule", Auxiliary: []string{"allowedFeature"}, Required: []string{"requiredCode"}, Not: []string{"blockedField"}}}, StructureRules: []StructureRule{{ID: "10", NameForm: "baseEntryName", SuperiorRules: []string{"1"}}}}
	fields := schema.FieldsFor([]string{"baseEntry"}, nil)
	found := map[string]EntryField{}
	for _, field := range fields {
		found[field.Name] = field
	}
	if !found["requiredCode"].Required {
		t.Fatal("content rule required field is missing")
	}
	if _, ok := found["blockedField"]; ok {
		t.Fatal("precluded field was included")
	}
	if got := schema.NamingAttributes([]string{"baseEntry"}); len(got) != 1 || got[0] != "cn" {
		t.Fatalf("naming attributes = %#v", got)
	}
	if !schema.AllowsAuxiliary("allowedFeature", []string{"baseEntry"}) || schema.AllowsAuxiliary("blockedFeature", []string{"baseEntry"}) {
		t.Fatal("content rule auxiliary constraint was not applied")
	}
	if got := schema.StructureRulesFor([]string{"baseEntry"}); len(got) != 1 || got[0].ID != "10" {
		t.Fatalf("structure rules = %#v", got)
	}
}

func TestParseDITRules(t *testing.T) {
	nameForm := parseNameForm("( 1.3.1 NAME 'exampleName' OC examplePerson MUST cn MAY uid )")
	if nameForm.ObjectClass != "examplePerson" || len(nameForm.Required) != 1 {
		t.Fatalf("name form = %#v", nameForm)
	}
	content := parseContentRule("( 1.2.1 NAME 'exampleRule' AUX exampleFeature MUST code MAY description NOT blocked )")
	if len(content.Auxiliary) != 1 || len(content.Not) != 1 {
		t.Fatalf("content rule = %#v", content)
	}
	structure := parseStructureRule("( 10 NAME 'exampleStructure' FORM exampleName SUP ( 1 $ 2 ) )")
	if structure.NameForm != "exampleName" || len(structure.SuperiorRules) != 2 {
		t.Fatalf("structure rule = %#v", structure)
	}
}
