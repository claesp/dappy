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
	tests := []struct{ name, input, want string }{{"known", "givenName", "First name"}, {"unknown camel case", "buildingAccessCode", "Building access code"}, {"unknown lowercase", "xlocal", "Xlocal"}}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := FriendlyName(test.input); got != test.want {
				t.Fatalf("FriendlyName(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}
}

func TestParseObjectClass(t *testing.T) {
	item := parseObjectClass("( 1.2.3 NAME 'examplePerson' DESC 'Example person' SUP person STRUCTURAL MUST ( cn $ sn ) MAY ( mail $ customCode ) )")
	if item.Name != "examplePerson" || item.Superior != "person" || len(item.Required) != 2 || len(item.Allowed) != 2 {
		t.Fatalf("unexpected object class: %#v", item)
	}
}
