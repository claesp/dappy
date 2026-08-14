package web

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"dappy/internal/database"
	"dappy/internal/directory"
	"dappy/internal/management"
	"dappy/internal/pki"
)

type offlineStore struct{ *directory.MemoryStore }

type identifiedStore struct {
	*directory.MemoryStore
	openLDAP bool
}

type dashboardStore struct{ *directory.MemoryStore }

type mixedStructureStore struct{ *directory.MemoryStore }

type policyStore struct {
	*directory.MemoryStore
	device directory.Computer
}

func (s policyStore) Computer(id string) (directory.Computer, bool) {
	return s.device, id == s.device.ID
}

func (s policyStore) Schema() directory.SchemaInfo {
	info := s.MemoryStore.Schema()
	info.BaseDN = "dc=example,dc=test"
	return info
}

func (s dashboardStore) Computers(query, status string) []directory.Computer {
	devices := s.MemoryStore.Computers(query, status)
	return append(devices,
		directory.Computer{ID: "c-205", Name: "device-05"},
		directory.Computer{ID: "c-206", Name: "device-06"},
	)
}

func (s dashboardStore) GroupPage(query string, request directory.PageRequest) (directory.Page[directory.Group], error) {
	page, err := s.MemoryStore.GroupPage(query, request)
	page.Items = append(page.Items,
		directory.Group{ID: "g-303", Name: "Group 03", Type: "Group of names", MemberCount: 3},
		directory.Group{ID: "g-304", Name: "Group 04", Type: "Group of names", MemberCount: 4},
		directory.Group{ID: "g-305", Name: "Group 05", Type: "Group of names", MemberCount: 5},
		directory.Group{ID: "g-306", Name: "Group 06", Type: "Group of names", MemberCount: 6},
	)
	page.Total = len(page.Items)
	return page, err
}

func (s mixedStructureStore) Schema() directory.SchemaInfo {
	schema := s.MemoryStore.Schema()
	schema.ObjectClasses = []directory.ObjectClass{
		{Name: "organizationalUnit", Kind: "STRUCTURAL"},
		{Name: "applicationProcess", Kind: "STRUCTURAL"},
	}
	return schema
}

func (s mixedStructureStore) ChildEntryPage(_ string, _ string, classes []string, _ directory.PageRequest) (directory.Page[directory.DirectoryEntry], error) {
	if len(classes) != 0 {
		return directory.Page[directory.DirectoryEntry]{}, errors.New("Structure must not filter entry classes")
	}
	entries := []directory.DirectoryEntry{
		{ID: "ou-1", DN: "ou=team,fake", Name: "Team", ObjectClasses: []string{"organizationalUnit"}},
		{ID: "u-1", DN: "uid=person,fake", Name: "Person One", ObjectClasses: []string{"fake person"}},
		{ID: "g-1", DN: "cn=group,fake", Name: "Group One", ObjectClasses: []string{"fake group"}},
		{ID: "c-1", DN: "cn=device,fake", Name: "Device One", ObjectClasses: []string{"fake computer"}},
		{ID: "a-1", DN: "cn=service,fake", Name: "Service One", ObjectClasses: []string{"applicationProcess"}},
	}
	return directory.Page[directory.DirectoryEntry]{Items: entries, Total: len(entries)}, nil
}

func (offlineStore) ServerInfo() (directory.ServerInfo, error) {
	return directory.ServerInfo{}, errors.New("directory unavailable")
}

func (s identifiedStore) ServerInfo() (directory.ServerInfo, error) {
	info, err := s.MemoryStore.ServerInfo()
	info.Software = "OpenLDAP 2.6"
	info.IsOpenLDAP = s.openLDAP
	return info, err
}

func testServer(t *testing.T) *Server {
	t.Helper()
	s, err := New(directory.NewMemoryStore(), WithAuthenticationDisabled())
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestPagesRender(t *testing.T) {
	s := testServer(t)
	for _, path := range []string{"/", "/users", "/users/u-101", "/users/new", "/groups", "/groups/g-301", "/computers", "/computers/c-201", "/computers/c-201/policy", "/computers/new", "/structure", "/directory/admin", "/server-status", "/healthz"} {
		t.Run(path, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, req)
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d; body = %s", rec.Code, rec.Body.String())
			}
		})
	}
}

func TestManagementPagesRender(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := management.ManagedRoot{ID: "example", Name: "Example", BaseDN: "dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := db.PutPolicyRevision(t.Context(), management.PolicyRevision{Policy: management.Policy{
		ID: "baseline", Name: "Baseline", RootDN: root.BaseDN, Scope: management.ScopeRoot,
		ScopeDN: root.BaseDN, Settings: []management.Setting{{Key: management.SettingPasscode, Value: "required"}},
	}, Revision: 1, RootID: root.ID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	certificates, err := pki.NewFileRepository(filepath.Join(t.TempDir(), "certificates"))
	if err != nil {
		t.Fatal(err)
	}
	s, err := New(directory.NewMemoryStore(), WithAuthenticationDisabled(), WithOperationalStore(db), WithCertificateRepository(certificates))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"/policies", "/policies/new", "/policies/baseline", "/policies/baseline/edit", "/policy-catalog", "/managed-roots", "/certificates", "/audit"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("status = %d; body = %s", rec.Code, rec.Body.String())
			}
			if strings.Contains(rec.Body.String(), "The page could not be rendered.") {
				t.Fatalf("page contains a template error: %s", rec.Body.String())
			}
		})
	}
}

func TestEntryFormOrganizesAdditionalCapabilitiesInTable(t *testing.T) {
	s := testServer(t)
	var page bytes.Buffer
	data := pageData{
		Title:   "Add directory entry",
		Section: "directory",
		Classes: []directory.ObjectClass{{Name: "person", Description: "A person"}},
		AuxClasses: []directory.ObjectClass{
			{Name: "posixAccount", Description: "Adds Linux account fields"},
			{Name: "pkiUser"},
		},
		Schema: s.store.Schema(),
	}
	if err := s.templates.ExecuteTemplate(&page, "entry-form.html", data); err != nil {
		t.Fatal(err)
	}
	body := page.String()
	for _, expected := range []string{
		`class="capability-table"`,
		"2 optional capabilities",
		"Capability",
		"Purpose",
		`id="aux-posixAccount"`,
		`for="aux-posixAccount"`,
		"POSIX account",
		"Adds Linux account fields",
		"No description is available.",
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("entry form does not contain %q; body = %s", expected, body)
		}
	}
}

func TestPolicyDetailShowsCatalogSettingNamesAndValues(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := management.ManagedRoot{ID: "example", Name: "Example", BaseDN: "dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := db.PutPolicyRevision(t.Context(), management.PolicyRevision{Policy: management.Policy{
		ID: "baseline", Name: "Baseline", RootDN: root.BaseDN, Scope: management.ScopeRoot,
		ScopeDN: root.BaseDN, Settings: []management.Setting{{Key: management.SettingPasscode, Value: "required"}},
	}, Revision: 1, RootID: root.ID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	s, err := New(directory.NewMemoryStore(), WithAuthenticationDisabled(), WithOperationalStore(db))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/policies/baseline", nil))
	body := rec.Body.String()
	for _, expected := range []string{"Require a device passcode", "require_passcode", "required", "Apple mapping", `href="/policies/baseline?platform=android">Android</a>`, `href="/policies/baseline?platform=windows">Microsoft</a>`, `href="/policies/baseline?platform=linux">Linux</a>`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("policy detail does not contain %q; body = %s", expected, body)
		}
	}
	if strings.Contains(body, "The page could not be rendered.") {
		t.Fatalf("policy detail contains a template error: %s", body)
	}
}

func TestPolicyCreateStoresRevisionAndAuditEvent(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := management.ManagedRoot{ID: "example", Name: "Example", BaseDN: "dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	s, err := New(directory.NewMemoryStore(), WithAuthenticationDisabled(), WithOperationalStore(db))
	if err != nil {
		t.Fatal(err)
	}
	form := url.Values{
		"name":                         {"Secure Devices"},
		"root_id":                      {root.ID},
		"scope":                        {"root"},
		"enabled":                      {"true"},
		"setting.require_passcode":     {"required"},
		"setting.require_encryption":   {"required"},
		"setting.minimum_os_version":   {"18.0"},
		"setting.block_screenshots":    {"true"},
		"setting.required_application": {""},
	}
	req := httptest.NewRequest(http.MethodPost, "/policies", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d; body = %s", rec.Code, rec.Body.String())
	}
	policies, err := db.Policies(t.Context(), root.ID)
	if err != nil || len(policies) != 1 || policies[0].Policy.Name != "Secure Devices" {
		t.Fatalf("Policies() = %#v, %v", policies, err)
	}
	events, total, err := db.Events(t.Context(), 25, 0)
	if err != nil || total != 1 || events[0].TargetType != "policy" {
		t.Fatalf("Events() = %#v, %d, %v", events, total, err)
	}
}

func TestPolicyCatalogPlatformAndSettingCRUD(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	s, err := New(directory.NewMemoryStore(), WithAuthenticationDisabled(), WithOperationalStore(db))
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{"/policy-catalog/platforms/new", "/policy-catalog/settings/new"} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d; body = %s", path, rec.Code, rec.Body.String())
		}
	}

	postForm(t, s, "/policy-catalog/platforms", url.Values{"key": {"example"}, "display_name": {"Example Platform"}})
	postForm(t, s, "/policy-catalog/settings", url.Values{
		"key":                        {"required_packages"},
		"display_name":               {"Required packages"},
		"value_type":                 {"application-id"},
		"value_mode":                 {"platform-overridable"},
		"multiple":                   {"true"},
		"mapping.example.target":     {"packages[].identifier"},
		"mapping.example.minimum_os": {"5.0"},
		"mapping.example.value_map":  {"old.package=new.package"},
	})

	catalog, err := db.Catalog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	platform, platformExists := catalog.Platform("example")
	setting, settingExists := catalog.Definition("required_packages")
	if !platformExists || platform.DisplayName != "Example Platform" || !settingExists || !setting.Multiple || len(setting.Mappings) != 1 {
		t.Fatalf("catalog after create = %#v", catalog)
	}

	postForm(t, s, "/policy-catalog/settings/required_packages", url.Values{
		"display_name":               {"Required software packages"},
		"value_type":                 {"application-id"},
		"value_mode":                 {"platform-overridable"},
		"multiple":                   {"true"},
		"mapping.example.target":     {"packages[].identifier"},
		"mapping.example.minimum_os": {"5.0"},
	})
	catalog, err = db.Catalog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	setting, _ = catalog.Definition("required_packages")
	if setting.Label != "Required software packages" {
		t.Fatalf("updated setting = %#v", setting)
	}

	postForm(t, s, "/policy-catalog/settings/required_packages/delete", nil)
	postForm(t, s, "/policy-catalog/platforms/example/delete", nil)
	catalog, err = db.Catalog(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := catalog.Definition("required_packages"); exists {
		t.Fatal("deleted setting remains in catalog")
	}
	if _, exists := catalog.Platform("example"); exists {
		t.Fatal("deleted platform remains in catalog")
	}
}

func TestPolicyCreateStoresMultipleSettingValues(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := management.ManagedRoot{ID: "example", Name: "Example", BaseDN: "dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	s, err := New(directory.NewMemoryStore(), WithAuthenticationDisabled(), WithOperationalStore(db))
	if err != nil {
		t.Fatal(err)
	}
	postForm(t, s, "/policies", url.Values{
		"name":    {"Required applications"},
		"root_id": {root.ID},
		"scope":   {"root"},
		"enabled": {"true"},
	})
	policies, err := db.Policies(t.Context(), root.ID)
	if err != nil {
		t.Fatal(err)
	}
	postForm(t, s, "/policies/"+policies[0].Policy.ID+"/settings", url.Values{
		"setting_key":  {"required_app"},
		"value.shared": {"org.example.auth\norg.example.vpn"},
	})
	policies, err = db.Policies(t.Context(), root.ID)
	if err != nil {
		t.Fatal(err)
	}
	values := policies[0].Policy.Settings[0].ValuesList()
	if len(values) != 2 || values[0] != "org.example.auth" || values[1] != "org.example.vpn" {
		t.Fatalf("stored values = %q", values)
	}
}

func TestPolicySettingCRUDCreatesInheritedRevisions(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := management.ManagedRoot{ID: "example", Name: "Example", BaseDN: "dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := db.PutPolicyRevision(t.Context(), management.PolicyRevision{Policy: management.Policy{ID: "versions", Name: "Versions", RootDN: root.BaseDN, Scope: management.ScopeRoot, ScopeDN: root.BaseDN}, Revision: 1, RootID: root.ID, Enabled: true}); err != nil {
		t.Fatal(err)
	}
	s, err := New(directory.NewMemoryStore(), WithAuthenticationDisabled(), WithOperationalStore(db))
	if err != nil {
		t.Fatal(err)
	}

	for _, test := range []struct {
		path string
		want []string
	}{
		{path: "/policies/versions/settings/new", want: []string{"Available settings", "Minimum operating system version"}},
		{path: "/policies/versions/settings/new?setting=minimum_os_version", want: []string{`name="value.platform.apple"`, `name="value.platform.android"`, "Enter a version"}},
		{path: "/policies/versions/settings/new?setting=block_screenshots", want: []string{`name="value.shared"`, `<option value="true"`, `<option value="false"`}},
	} {
		rec := httptest.NewRecorder()
		s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, test.path, nil))
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d; body = %s", test.path, rec.Code, rec.Body.String())
		}
		for _, expected := range test.want {
			if !strings.Contains(rec.Body.String(), expected) {
				t.Fatalf("GET %s does not contain %q; body = %s", test.path, expected, rec.Body.String())
			}
		}
	}

	postForm(t, s, "/policies/versions/settings", url.Values{
		"setting_key":            {"minimum_os_version"},
		"value.platform.apple":   {"17"},
		"value.platform.android": {"12"},
	})
	revisions, err := db.PolicyRevisions(t.Context(), "versions")
	if err != nil {
		t.Fatal(err)
	}
	if revisions[0].Revision != 2 || revisions[0].Policy.Settings[0].ValuesFor(management.PlatformApple)[0] != "17" || revisions[0].Policy.Settings[0].ValuesFor(management.PlatformAndroid)[0] != "12" {
		t.Fatalf("revision after add = %#v", revisions[0])
	}

	postForm(t, s, "/policies/versions/settings/minimum_os_version", url.Values{
		"value.platform.apple":   {"18"},
		"value.platform.android": {"13"},
	})
	revisions, err = db.PolicyRevisions(t.Context(), "versions")
	if err != nil {
		t.Fatal(err)
	}
	if revisions[0].Revision != 3 || len(revisions) != 3 || revisions[0].Policy.Settings[0].ValuesFor(management.PlatformApple)[0] != "18" {
		t.Fatalf("revision after edit = %#v", revisions)
	}

	postForm(t, s, "/policies/versions/settings/minimum_os_version/delete", nil)
	revisions, err = db.PolicyRevisions(t.Context(), "versions")
	if err != nil {
		t.Fatal(err)
	}
	if revisions[0].Revision != 4 || len(revisions[0].Policy.Settings) != 0 {
		t.Fatalf("revision after delete = %#v", revisions[0])
	}
}

func TestPolicyDetailShowsDynamicPlatformTabs(t *testing.T) {
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := management.ManagedRoot{ID: "example", Name: "Example", BaseDN: "dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := db.PutPolicyRevision(t.Context(), management.PolicyRevision{
		Policy: management.Policy{
			ID: "dynamic-platforms", Name: "Dynamic platforms", RootDN: root.BaseDN, Scope: management.ScopeRoot, ScopeDN: root.BaseDN,
			Settings: []management.Setting{{Key: management.SettingMinimumOSVersion, Variants: []management.SettingVariant{{Platform: management.PlatformLinux, Values: []string{"9"}}}}},
		},
		Revision: 1, RootID: root.ID, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	s, err := New(directory.NewMemoryStore(), WithAuthenticationDisabled(), WithOperationalStore(db))
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/policies/dynamic-platforms?platform=linux", nil))
	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", recorder.Code, recorder.Body.String())
	}
	body := recorder.Body.String()
	for _, expected := range []string{"Apple", "Android", "Microsoft", "Linux", `aria-selected="true" class="active" href="/policies/dynamic-platforms?platform=linux"`, "Linux mapping"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("body does not contain %q; body = %s", expected, body)
		}
	}
	if strings.Contains(body, "Apple mapping") {
		t.Fatalf("body includes an inactive mapping panel; body = %s", body)
	}
}

func TestValidatePolicyValueTypes(t *testing.T) {
	tests := []struct {
		name      string
		valueType management.ValueType
		value     string
		valid     bool
	}{
		{name: "boolean", valueType: management.ValueBoolean, value: "true", valid: true},
		{name: "invalid boolean", valueType: management.ValueBoolean, value: "yes"},
		{name: "integer", valueType: management.ValueInteger, value: "17", valid: true},
		{name: "invalid integer", valueType: management.ValueInteger, value: "17.2"},
		{name: "decimal", valueType: management.ValueDecimal, value: "17.2", valid: true},
		{name: "version", valueType: management.ValueVersion, value: "17.4-beta", valid: true},
		{name: "invalid version", valueType: management.ValueVersion, value: "17 / beta"},
		{name: "application identifier", valueType: management.ValueAppID, value: "org.example.app", valid: true},
		{name: "invalid application identifier", valueType: management.ValueAppID, value: "org.example app"},
		{name: "URL", valueType: management.ValueURL, value: "https://example.test/path", valid: true},
		{name: "invalid URL", valueType: management.ValueURL, value: "example.test"},
		{name: "date", valueType: management.ValueDate, value: "2026-08-09", valid: true},
		{name: "invalid date", valueType: management.ValueDate, value: "09/08/2026"},
		{name: "date-time", valueType: management.ValueDateTime, value: "2026-08-09T17:00:00Z", valid: true},
		{name: "invalid date-time", valueType: management.ValueDateTime, value: "2026-08-09 17:00"},
		{name: "duration", valueType: management.ValueDuration, value: "8h30m", valid: true},
		{name: "invalid duration", valueType: management.ValueDuration, value: "eight hours"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := validatePolicyValue(management.SettingDefinition{ValueType: test.valueType}, test.value)
			if (err == nil) != test.valid {
				t.Fatalf("validatePolicyValue(%q) error = %v, valid = %t", test.value, err, test.valid)
			}
		})
	}
}

func postForm(t *testing.T, server *Server, path string, form url.Values) *httptest.ResponseRecorder {
	t.Helper()
	if form == nil {
		form = url.Values{}
	}
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("POST %s status = %d; body = %s", path, rec.Code, rec.Body.String())
	}
	return rec
}

func TestDeviceManagementPolicyPreview(t *testing.T) {
	device := directory.Computer{
		ID:    "c-201",
		DN:    "cn=device-1,ou=ManagedDevices,dc=example,dc=test",
		Name:  "device-1",
		Owner: "uid=alex,ou=People,dc=example,dc=test",
	}
	store := policyStore{MemoryStore: directory.NewMemoryStore(), device: device}
	s, err := New(store, WithAuthenticationDisabled())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/computers/c-201/policy?platform=linux", nil))
	body := rec.Body.String()
	for _, expected := range []string{"Effective policy", "Directory baseline", "Device location policy", "Apple", "Android", "Microsoft", "Linux preview", `aria-selected="true" class="active" href="/computers/c-201/policy?platform=linux"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("policy preview does not contain %q; body = %s", expected, body)
		}
	}
	if strings.Contains(body, "Apple preview") {
		t.Fatalf("policy preview includes an inactive platform panel; body = %s", body)
	}
}

func TestPlatformMappingViewsRestrictsKnownDevicePlatform(t *testing.T) {
	catalog := management.BuiltInCatalog()
	views := platformMappingViews("/computers/c-201/policy", catalog, management.EffectivePolicy{}, management.PlatformApple, management.PlatformAndroid)
	if len(views) != 1 || views[0].Key != "android" || !views[0].Active {
		t.Fatalf("platformMappingViews() = %#v", views)
	}
}

func TestDeviceManagementPolicyUsesOperationalDatabase(t *testing.T) {
	device := directory.Computer{
		ID: "c-201", DN: "cn=device-1,ou=ManagedDevices,dc=example,dc=test", Name: "device-1",
	}
	store := policyStore{MemoryStore: directory.NewMemoryStore(), device: device}
	db, err := database.OpenSQLite(t.Context(), filepath.Join(t.TempDir(), "dappy.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	root := management.ManagedRoot{ID: "example", Name: "Example", BaseDN: "dc=example,dc=test"}
	if err := db.PutManagedRoot(t.Context(), root); err != nil {
		t.Fatal(err)
	}
	if err := db.PutPolicyRevision(t.Context(), management.PolicyRevision{
		Policy: management.Policy{
			ID: "stored", Name: "Stored policy", RootDN: root.BaseDN,
			Scope: management.ScopeRoot, ScopeDN: root.BaseDN,
			Settings: []management.Setting{{Key: management.SettingEncryption, Value: "required"}},
		},
		Revision: 1, RootID: root.ID, Enabled: true,
	}); err != nil {
		t.Fatal(err)
	}
	s, err := New(store, WithAuthenticationDisabled(), WithOperationalStore(db))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/computers/c-201/policy", nil))
	if body := rec.Body.String(); !strings.Contains(body, "Stored policy") || strings.Contains(body, "Device preview") {
		t.Fatalf("policy page did not use stored policy: %s", body)
	}
}

func TestSidebarLinksAdministratorAndServer(t *testing.T) {
	s := testServer(t)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	for _, expected := range []string{"href=\"/directory/admin\"", "href=\"/server-status\"", "Fake development directory", "Online"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("page does not contain %q", expected)
		}
	}
}

func TestSidebarGroupsAdvancedAndAdministrativePages(t *testing.T) {
	s := testServer(t)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/structure", nil))
	body := rec.Body.String()
	for _, expected := range []string{
		`<details class="nav-submenu" open>`,
		`<span>Advanced</span>`,
		`href="/structure"`,
		`href="/directory"`,
		`href="/directory-schema"`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("sidebar does not contain %q", expected)
		}
	}
	if strings.Count(body, `class="nav-divider"`) != 2 {
		t.Fatalf("sidebar divider count = %d, want 2", strings.Count(body, `class="nav-divider"`))
	}
	advanced := strings.Index(body, `<span>Advanced</span>`)
	policies := strings.Index(body, `href="/policies"`)
	audit := strings.Index(body, `href="/audit"`)
	if advanced < 0 || policies < advanced || audit < policies {
		t.Fatalf("sidebar order is not Advanced, Policies, Audit")
	}
	people := strings.Index(body, `href="/users"`)
	groups := strings.Index(body, `href="/groups"`)
	devices := strings.Index(body, `href="/computers"`)
	if people < 0 || groups < people || devices < groups {
		t.Fatalf("sidebar order is not People, Groups, Devices")
	}
	if strings.Contains(body, `href="/certificates"`) {
		t.Fatal("sidebar contains the hidden Certificates link")
	}
}

func TestGroupDetailLinksPersonMembers(t *testing.T) {
	s := testServer(t)
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/groups/g-301", nil))
	body := recorder.Body.String()
	for _, expected := range []string{"Platform team", "2 members", `href="/users/u-101"`, "Maya Chen", `href="/users/u-102"`, "Oskar Lind"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("Group detail does not contain %q; body = %s", expected, body)
		}
	}
}

func TestEntityPagesLinkToLDIF(t *testing.T) {
	s := testServer(t)
	tests := []struct {
		name, pageURL, ldifURL string
	}{
		{name: "person", pageURL: "/users/u-101", ldifURL: "/directory/u-101/ldif"},
		{name: "Group", pageURL: "/groups/g-301", ldifURL: "/directory/g-301/ldif"},
		{name: "Device", pageURL: "/computers/c-201", ldifURL: "/directory/c-201/ldif"},
		{name: "general entry", pageURL: "/directory/admin", ldifURL: "/directory/admin/ldif"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			s.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, test.pageURL, nil))
			if recorder.Code != http.StatusOK {
				t.Fatalf("status = %d; body = %s", recorder.Code, recorder.Body.String())
			}
			if !strings.Contains(recorder.Body.String(), `href="`+test.ldifURL+`">View LDIF</a>`) {
				t.Fatalf("page does not link to %q; body = %s", test.ldifURL, recorder.Body.String())
			}
		})
	}
}

func TestStructureShowsEveryDirectChildType(t *testing.T) {
	s, err := New(mixedStructureStore{MemoryStore: directory.NewMemoryStore()}, WithAuthenticationDisabled())
	if err != nil {
		t.Fatal(err)
	}
	recorder := httptest.NewRecorder()
	s.Handler().ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/structure", nil))
	body := recorder.Body.String()
	for _, expected := range []string{
		"5 child entries",
		"Team",
		"Person One",
		`href="/users/u-1"`,
		"Group One",
		`href="/groups/g-1"`,
		"Device One",
		`href="/computers/c-1"`,
		"Service One",
		`href="/directory/a-1"`,
	} {
		if !strings.Contains(body, expected) {
			t.Fatalf("Structure page does not contain %q; body = %s", expected, body)
		}
	}
}

func TestDashboardUsesAdministratorNameAndDeviceLanguage(t *testing.T) {
	s := testServer(t)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	for _, expected := range []string{"Welcome, Test administrator", "<small>Devices</small>", "<h2>Devices</h2>"} {
		if !strings.Contains(body, expected) {
			t.Fatalf("dashboard does not contain %q", expected)
		}
	}
}

func TestDashboardShowsCountsAndFiveTopEntries(t *testing.T) {
	s, err := New(dashboardStore{MemoryStore: directory.NewMemoryStore()}, WithAuthenticationDisabled())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	body := rec.Body.String()
	if got := strings.Count(body, "class=\"person-row\""); got != 5 {
		t.Fatalf("people shown = %d, want 5", got)
	}
	if got := strings.Count(body, "class=\"computer-row\""); got != 5 {
		t.Fatalf("devices shown = %d, want 5", got)
	}
	if got := strings.Count(body, "class=\"group-row\""); got != 5 {
		t.Fatalf("Groups shown = %d, want 5", got)
	}
	if got := strings.Count(body, "<span class=\"chevron\">›</span>"); got != 15 {
		t.Fatalf("overview chevrons = %d, want 15", got)
	}
	for _, expected := range []string{"<small>Groups</small><strong>6</strong>", "<h2>Groups</h2>", `href="/groups"`} {
		if !strings.Contains(body, expected) {
			t.Fatalf("dashboard does not contain %q", expected)
		}
	}
}

func TestDashboardUsesOverviewTitleWithoutAdministratorName(t *testing.T) {
	s := testServer(t)
	var page bytes.Buffer
	data := pageData{
		Title:   "Overview",
		Section: "dashboard",
		Schema:  s.store.Schema(),
	}
	if err := s.templates.ExecuteTemplate(&page, "dashboard.html", data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(page.String(), "<h1>Directory overview</h1>") {
		t.Fatal("dashboard fallback title is missing")
	}
}

func TestDirectoryPathUsesHumanReadableNames(t *testing.T) {
	got := directoryPath("uid=anita,ou=People,dc=example,dc=test", "dc=example,dc=test")
	want := []string{"test", "example", "People", "anita"}
	labels := make([]string, 0, len(got.Parts))
	for _, part := range got.Parts {
		labels = append(labels, part.Label)
	}
	if strings.Join(labels, "/") != strings.Join(want, "/") {
		t.Fatalf("directoryPath() labels = %q, want %q", labels, want)
	}
	if got.Parts[0].URL != "" || got.Parts[1].URL == "" || got.Parts[2].URL == "" || got.Parts[3].URL != "" || !got.Parts[3].Current {
		t.Fatalf("directoryPath() links = %#v", got.Parts)
	}
}

func TestLocationPathStartsWithParent(t *testing.T) {
	got := locationPath("ou=Platform,ou=Engineering,dc=example,dc=test", "dc=example,dc=test", "/structure?parent=dc%3Dexample%2Cdc%3Dtest")
	want := []string{"Engineering", "Platform"}
	labels := []string{got.Parts[0].Label, got.Parts[1].Label}
	if strings.Join(labels, "/") != strings.Join(want, "/") || got.UpURL == "" {
		t.Fatalf("locationPath() = %#v, want labels %q with parent URL", got, want)
	}
}

func TestDirectoryRowsAreClickable(t *testing.T) {
	s := testServer(t)
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/directory", nil))
	if strings.Contains(rec.Body.String(), "<tr class=\"clickable-row\"") {
		return
	}
	// The memory store has no general entries. Verify the template contract directly.
	templateSource, err := fs.ReadFile(assets, "templates/directory.html")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(templateSource), "clickable-row") || !strings.Contains(string(templateSource), "row-link") {
		t.Fatal("directory rows do not use the full-row link styles")
	}
}

func TestServerStatusShowsOffline(t *testing.T) {
	s, err := New(offlineStore{MemoryStore: directory.NewMemoryStore()}, WithAuthenticationDisabled())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/server-status", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Offline") || !strings.Contains(rec.Body.String(), "could not read") {
		t.Fatalf("status = %d; body = %s", rec.Code, rec.Body.String())
	}
}

func TestServerStatusUsesSelfReportedSoftwareName(t *testing.T) {
	tests := []struct {
		name     string
		openLDAP bool
		want     string
	}{
		{name: "identified as OpenLDAP", openLDAP: true, want: "Values reported by OpenLDAP"},
		{name: "not identified", want: "Values reported by the server"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			s, err := New(identifiedStore{MemoryStore: directory.NewMemoryStore(), openLDAP: test.openLDAP}, WithAuthenticationDisabled())
			if err != nil {
				t.Fatal(err)
			}
			rec := httptest.NewRecorder()
			s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/server-status", nil))
			if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), test.want) || !strings.Contains(rec.Body.String(), "Server software") {
				t.Fatalf("status = %d; body does not contain %q", rec.Code, test.want)
			}
		})
	}
}

func TestPaginationLinksPreserveSearchAndHistory(t *testing.T) {
	request := httptest.NewRequest(http.MethodGet, "/users?q=anita", nil)
	first := paginationFor(request, []byte("next-cookie"), 50, 120)
	if first.Page != 1 || first.PreviousURL != "" || first.NextURL == "" || !strings.Contains(first.NextURL, "q=anita") {
		t.Fatalf("first pagination = %#v", first)
	}
	secondRequest := httptest.NewRequest(http.MethodGet, first.NextURL, nil)
	second := paginationFor(secondRequest, []byte("last-cookie"), 50, 120)
	if second.Page != 2 || second.PreviousURL != "/users?q=anita" || second.NextURL == "" {
		t.Fatalf("second pagination = %#v", second)
	}
}

func TestPaginationHidesUnavailableLinks(t *testing.T) {
	tests := []struct {
		name         string
		pagination   pagination
		wantPrevious bool
		wantNext     bool
	}{
		{name: "only page", pagination: pagination{Page: 1, Count: 12}},
		{name: "first page", pagination: pagination{Page: 1, Count: 50, NextURL: "/users?cursor=next"}, wantNext: true},
		{name: "last page", pagination: pagination{Page: 3, Count: 20, PreviousURL: "/users?cursor=previous"}, wantPrevious: true},
		{name: "middle page", pagination: pagination{Page: 2, Count: 50, PreviousURL: "/users", NextURL: "/users?cursor=next"}, wantPrevious: true, wantNext: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			if err := testServer(t).templates.ExecuteTemplate(&output, "pagination", test.pagination); err != nil {
				t.Fatal(err)
			}
			gotPrevious := strings.Contains(output.String(), "Previous")
			gotNext := strings.Contains(output.String(), "Next")
			if gotPrevious != test.wantPrevious || gotNext != test.wantNext {
				t.Fatalf("pagination links: previous = %t, next = %t; body = %s", gotPrevious, gotNext, output.String())
			}
		})
	}
}

func TestCreateUserValidation(t *testing.T) {
	s := testServer(t)
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(url.Values{"first_name": {"Only"}, "status": {"active"}}.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), "Enter a last name") {
		t.Fatal("validation message is missing")
	}
}

func TestCreateUserRedirectsToDetail(t *testing.T) {
	s := testServer(t)
	form := url.Values{"first_name": {"Nora"}, "last_name": {"Test"}, "username": {"nora.test"}, "email": {"nora@example.test"}, "status": {"active"}}
	req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("status = %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Location"), "/users/u-") {
		t.Fatalf("location = %q", rec.Header().Get("Location"))
	}
}

func TestSecurityHeaders(t *testing.T) {
	s, err := New(directory.NewMemoryStore(), WithAuthenticationDisabled(), WithSecureCookies(true))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	s.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Header().Get("Content-Security-Policy") == "" {
		t.Fatal("CSP is missing")
	}
	if rec.Header().Get("Strict-Transport-Security") == "" {
		t.Fatal("HSTS is missing")
	}
}

func TestProtectedPageRequiresLogin(t *testing.T) {
	server, err := New(directory.NewMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login" {
		t.Fatalf("status = %d, location = %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestAdministratorLogin(t *testing.T) {
	server, err := New(directory.NewMemoryStore())
	if err != nil {
		t.Fatal(err)
	}
	getRec := httptest.NewRecorder()
	server.Handler().ServeHTTP(getRec, httptest.NewRequest(http.MethodGet, "/login", nil))
	cookies := getRec.Result().Cookies()
	if len(cookies) == 0 {
		t.Fatal("login page did not set a session cookie")
	}
	request := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(url.Values{"username": {"admin"}, "password": {"development-only"}, "csrf_token": {"placeholder"}}.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookies[0])
	session, ok := server.sessions.Get(request)
	if !ok {
		t.Fatal("anonymous session is missing")
	}
	request.Form = nil
	request.PostForm = nil
	body := url.Values{"username": {"admin"}, "password": {"development-only"}, "csrf_token": {session.CSRFToken}}.Encode()
	request = httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(body))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.AddCookie(cookies[0])
	rec := httptest.NewRecorder()
	server.Handler().ServeHTTP(rec, request)
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/" {
		t.Fatalf("status = %d, location = %q, body = %s", rec.Code, rec.Header().Get("Location"), rec.Body.String())
	}
}
