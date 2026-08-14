package directory

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	ldap "github.com/go-ldap/ldap/v3"
)

type LDAPConfig struct {
	URL, BaseDN, PeopleDN, ComputersDN, BindDN, BindPassword, AdminDN, CAFile string
	InsecureSkipVerify                                                        bool
}

type LDAPStore struct {
	config LDAPConfig
	schema SchemaInfo
}

func NewLDAPStore(config LDAPConfig) (*LDAPStore, error) {
	if config.URL == "" || config.BaseDN == "" || config.BindDN == "" || config.BindPassword == "" {
		return nil, errors.New("LDAP URL, base DN, bind DN, and bind password are required")
	}
	if config.PeopleDN == "" {
		config.PeopleDN = "ou=people," + config.BaseDN
	}
	if config.ComputersDN == "" {
		config.ComputersDN = "ou=computers," + config.BaseDN
	}
	if config.AdminDN == "" {
		config.AdminDN = "cn=admin," + config.BaseDN
	}
	store := &LDAPStore{config: config}
	conn, err := store.connect(config.BindDN, config.BindPassword)
	if err != nil {
		return nil, fmt.Errorf("connect to LDAP: %w", err)
	}
	defer conn.Close()
	store.schema, err = discoverSchema(conn, config)
	if err != nil {
		return nil, fmt.Errorf("discover LDAP schema: %w", err)
	}
	return store, nil
}

func (s *LDAPStore) Schema() SchemaInfo { return s.schema }

func (s *LDAPStore) ServerInfo() (ServerInfo, error) {
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return ServerInfo{}, err
	}
	defer conn.Close()
	rootResult, err := conn.Search(ldap.NewSearchRequest("", ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=*)", []string{"*", "+"}, nil))
	if err != nil {
		return ServerInfo{}, fmt.Errorf("read LDAP server information: %w", err)
	}
	if len(rootResult.Entries) != 1 {
		return ServerInfo{}, errors.New("LDAP server information is unavailable")
	}
	baseResult, err := conn.Search(ldap.NewSearchRequest(s.config.BaseDN, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=*)", []string{"*", "+"}, nil))
	if err != nil {
		return ServerInfo{}, fmt.Errorf("read directory base information: %w", err)
	}
	if len(baseResult.Entries) != 1 {
		return ServerInfo{}, errors.New("directory base information is unavailable")
	}
	rootEntry, baseEntry := rootResult.Entries[0], baseResult.Entries[0]
	vendorName := strings.TrimSpace(rootEntry.GetAttributeValue("vendorName"))
	vendorVersion := strings.TrimSpace(rootEntry.GetAttributeValue("vendorVersion"))
	software := strings.TrimSpace(strings.Join([]string{vendorName, vendorVersion}, " "))
	name := first(vendorName, baseEntry.GetAttributeValue("o"), baseEntry.GetAttributeValue("dc"), "Directory server")
	return ServerInfo{
		Name: name, URL: s.config.URL, BaseDN: s.config.BaseDN, SchemaDN: s.schema.SchemaDN, Software: software, IsOpenLDAP: selfReportsOpenLDAP(vendorName, vendorVersion), Online: true,
		Sections: []ServerSection{serverSection("LDAP server information", rootEntry), serverSection("Directory base information", baseEntry)},
	}, nil
}

func selfReportsOpenLDAP(values ...string) bool {
	for _, value := range values {
		if strings.Contains(strings.ToLower(value), "openldap") {
			return true
		}
	}
	return false
}

func serverSection(name string, entry *ldap.Entry) ServerSection {
	section := ServerSection{Name: name}
	for _, attribute := range entry.Attributes {
		if strings.EqualFold(attribute.Name, "userPassword") {
			continue
		}
		section.Attributes = append(section.Attributes, ServerAttribute{Name: attribute.Name, Label: FriendlyName(attribute.Name), Values: append([]string(nil), attribute.Values...)})
	}
	slices.SortFunc(section.Attributes, func(a, b ServerAttribute) int { return strings.Compare(a.Label, b.Label) })
	return section
}

func (s *LDAPStore) connect(bindDN, password string) (*ldap.Conn, error) {
	parsed, err := url.Parse(s.config.URL)
	if err != nil {
		return nil, fmt.Errorf("parse LDAP URL: %w", err)
	}
	options := []ldap.DialOpt{ldap.DialWithDialer(&net.Dialer{Timeout: 5 * time.Second})}
	if parsed.Scheme == "ldaps" {
		roots, err := x509.SystemCertPool()
		if err != nil || roots == nil {
			roots = x509.NewCertPool()
		}
		if s.config.CAFile != "" {
			certificate, err := os.ReadFile(s.config.CAFile)
			if err != nil {
				return nil, fmt.Errorf("read LDAP CA certificate: %w", err)
			}
			if !roots.AppendCertsFromPEM(certificate) {
				return nil, errors.New("LDAP CA file has no valid certificates")
			}
		}
		options = append(options, ldap.DialWithTLSConfig(&tls.Config{MinVersion: tls.VersionTLS12, ServerName: parsed.Hostname(), RootCAs: roots, InsecureSkipVerify: s.config.InsecureSkipVerify}))
	} // #nosec G402 -- explicit development option.
	conn, err := ldap.DialURL(s.config.URL, options...)
	if err != nil {
		return nil, err
	}
	if err := conn.Bind(bindDN, password); err != nil {
		conn.Close()
		return nil, err
	}
	return conn, nil
}

func discoverSchema(conn *ldap.Conn, config LDAPConfig) (SchemaInfo, error) {
	root, err := conn.Search(ldap.NewSearchRequest("", ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=*)", []string{"subschemaSubentry"}, nil))
	if err != nil || len(root.Entries) != 1 {
		return SchemaInfo{}, fmt.Errorf("read server information: %w", err)
	}
	schemaDN := root.Entries[0].GetAttributeValue("subschemaSubentry")
	result, err := conn.Search(ldap.NewSearchRequest(schemaDN, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 10, false, "(objectClass=*)", []string{"objectClasses", "attributeTypes", "nameForms", "dITContentRules", "dITStructureRules"}, nil))
	if err != nil || len(result.Entries) != 1 {
		return SchemaInfo{}, fmt.Errorf("read schema: %w", err)
	}
	definitions := strings.Join(result.Entries[0].GetAttributeValues("objectClasses"), "\n")
	info := SchemaInfo{BaseDN: config.BaseDN, PeopleDN: config.PeopleDN, ComputersDN: config.ComputersDN, SchemaDN: schemaDN, Live: true}
	if strings.Contains(definitions, "NAME 'inetOrgPerson'") {
		info.PersonClass = "inetOrgPerson"
		info.PersonAttributes = []string{"Username", "First name", "Last name", "Display name", "Email address", "Department", "Job title", "Phone number"}
	}
	if strings.Contains(definitions, "NAME 'device'") {
		info.ComputerClass = "device"
		info.ComputerAttributes = []string{"Computer name", "Serial number", "Owner", "Location", "Description"}
	}
	if strings.Contains(definitions, "NAME 'posixAccount'") {
		info.LinuxAccountClass = "posixAccount"
		info.PersonAttributes = append(info.PersonAttributes, "Linux user ID", "Primary group ID", "Home folder", "Login shell")
	}
	if strings.Contains(definitions, "NAME 'ipHost'") {
		info.NetworkHostClass = "ipHost"
		info.ComputerAttributes = append(info.ComputerAttributes, "Network address")
	}
	for _, definition := range result.Entries[0].GetAttributeValues("objectClasses") {
		info.ObjectClasses = append(info.ObjectClasses, parseObjectClass(definition))
	}
	for _, definition := range result.Entries[0].GetAttributeValues("attributeTypes") {
		info.AttributeTypes = append(info.AttributeTypes, parseAttributeType(definition))
	}
	for _, definition := range result.Entries[0].GetAttributeValues("nameForms") {
		info.NameForms = append(info.NameForms, parseNameForm(definition))
	}
	for _, definition := range result.Entries[0].GetAttributeValues("dITContentRules") {
		info.ContentRules = append(info.ContentRules, parseContentRule(definition))
	}
	for _, definition := range result.Entries[0].GetAttributeValues("dITStructureRules") {
		info.StructureRules = append(info.StructureRules, parseStructureRule(definition))
	}
	slices.SortFunc(info.ObjectClasses, func(a, b ObjectClass) int { return strings.Compare(a.Name, b.Name) })
	slices.SortFunc(info.AttributeTypes, func(a, b AttributeType) int { return strings.Compare(a.Name, b.Name) })
	info.GroupClasses = DiscoverGroupClasses(info)
	return info, nil
}

func (s *LDAPStore) Authenticate(identifier, password string) (Identity, error) {
	if strings.TrimSpace(password) == "" {
		return Identity{}, errors.New("invalid credentials")
	}
	dn, username := strings.TrimSpace(identifier), strings.TrimSpace(identifier)
	if !strings.Contains(dn, "=") {
		if strings.EqualFold(dn, "admin") {
			dn = s.config.AdminDN
		} else {
			return Identity{}, errors.New("administrator access is required")
		}
	}
	if !strings.EqualFold(dn, s.config.AdminDN) {
		return Identity{}, errors.New("administrator access is required")
	}
	conn, err := s.connect(dn, password)
	if err != nil {
		return Identity{}, errors.New("invalid credentials")
	}
	conn.Close()
	return Identity{ID: encodeID(dn), DN: dn, Name: "Directory administrator", Username: username}, nil
}

func (s *LDAPStore) Users(query, status string) []User {
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return nil
	}
	defer conn.Close()
	filter := "(objectClass=inetOrgPerson)"
	if q := strings.TrimSpace(query); q != "" {
		q = ldap.EscapeFilter(q)
		filter = fmt.Sprintf("(&(objectClass=inetOrgPerson)(|(cn=*%s*)(uid=*%s*)(mail=*%s*)(departmentNumber=*%s*)))", q, q, q, q)
	}
	res, err := conn.Search(ldap.NewSearchRequest(s.config.PeopleDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 10, false, filter, []string{"*", "createTimestamp"}, nil))
	if err != nil {
		return nil
	}
	users := make([]User, 0, len(res.Entries))
	for _, entry := range res.Entries {
		users = append(users, userFromLDAP(entry))
	}
	slices.SortFunc(users, func(a, b User) int { return strings.Compare(a.DisplayName, b.DisplayName) })
	return users
}

func (s *LDAPStore) UserPage(query, status string, pageRequest PageRequest) (Page[User], error) {
	filter := "(objectClass=inetOrgPerson)"
	if q := strings.TrimSpace(query); q != "" {
		q = ldap.EscapeFilter(q)
		filter = fmt.Sprintf("(&(objectClass=inetOrgPerson)(|(cn=*%s*)(uid=*%s*)(mail=*%s*)(departmentNumber=*%s*)))", q, q, q, q)
	}
	result, nextCookie, total, err := s.pagedSearch(s.config.PeopleDN, filter, []string{"*", "createTimestamp"}, pageRequest)
	if err != nil {
		return Page[User]{}, err
	}
	users := make([]User, 0, len(result.Entries))
	for _, entry := range result.Entries {
		users = append(users, userFromLDAP(entry))
	}
	slices.SortFunc(users, func(a, b User) int { return strings.Compare(a.DisplayName, b.DisplayName) })
	return Page[User]{Items: users, NextCookie: nextCookie, Total: total}, nil
}

func (s *LDAPStore) User(id string) (User, bool) {
	dn, err := decodeID(id)
	if err != nil {
		return User{}, false
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return User{}, false
	}
	defer conn.Close()
	res, err := conn.Search(ldap.NewSearchRequest(dn, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=inetOrgPerson)", []string{"*", "createTimestamp"}, nil))
	if err != nil || len(res.Entries) != 1 {
		return User{}, false
	}
	return userFromLDAP(res.Entries[0]), true
}

func userFromLDAP(entry *ldap.Entry) User {
	return User{ID: encodeID(entry.DN), DN: entry.DN, Username: entry.GetAttributeValue("uid"), FirstName: entry.GetAttributeValue("givenName"), LastName: entry.GetAttributeValue("sn"), DisplayName: first(entry.GetAttributeValue("displayName"), entry.GetAttributeValue("cn")), Email: entry.GetAttributeValue("mail"), Department: entry.GetAttributeValue("departmentNumber"), Title: entry.GetAttributeValue("title"), Phone: entry.GetAttributeValue("telephoneNumber"), Status: StatusActive, CreatedAt: ldapTime(entry.GetAttributeValue("createTimestamp")), UIDNumber: entry.GetAttributeValue("uidNumber"), GIDNumber: entry.GetAttributeValue("gidNumber"), HomeFolder: entry.GetAttributeValue("homeDirectory"), LoginShell: entry.GetAttributeValue("loginShell")}
}

func (s *LDAPStore) CreateUser(in UserInput) (User, error) {
	dn := "uid=" + ldap.EscapeDN(in.Username) + "," + s.config.PeopleDN
	request := ldap.NewAddRequest(dn, nil)
	classes := []string{"top", "person", "organizationalPerson", "inetOrgPerson"}
	if s.schema.LinuxAccountClass != "" {
		classes = append(classes, "posixAccount")
	}
	request.Attribute("objectClass", classes)
	addUserAttributes(request, in)
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return User{}, err
	}
	defer conn.Close()
	if err := conn.Add(request); err != nil {
		return User{}, err
	}
	return s.loadUser(dn)
}

func addUserAttributes(request *ldap.AddRequest, in UserInput) {
	request.Attribute("uid", []string{in.Username})
	request.Attribute("cn", []string{strings.TrimSpace(in.FirstName + " " + in.LastName)})
	request.Attribute("sn", []string{in.LastName})
	for name, value := range map[string]string{"givenName": in.FirstName, "displayName": strings.TrimSpace(in.FirstName + " " + in.LastName), "mail": in.Email, "departmentNumber": in.Department, "title": in.Title, "telephoneNumber": in.Phone, "uidNumber": in.UIDNumber, "gidNumber": in.GIDNumber, "homeDirectory": in.HomeFolder, "loginShell": in.LoginShell} {
		if value != "" {
			request.Attribute(name, []string{value})
		}
	}
}

func (s *LDAPStore) UpdateUser(id string, in UserInput) (User, error) {
	dn, err := decodeID(id)
	if err != nil {
		return User{}, ErrNotFound
	}
	request := ldap.NewModifyRequest(dn, nil)
	for name, value := range map[string]string{"uid": in.Username, "cn": strings.TrimSpace(in.FirstName + " " + in.LastName), "sn": in.LastName, "givenName": in.FirstName, "displayName": strings.TrimSpace(in.FirstName + " " + in.LastName), "mail": in.Email, "departmentNumber": in.Department, "title": in.Title, "telephoneNumber": in.Phone, "uidNumber": in.UIDNumber, "gidNumber": in.GIDNumber, "homeDirectory": in.HomeFolder, "loginShell": in.LoginShell} {
		if value == "" {
			request.Delete(name, nil)
		} else {
			request.Replace(name, []string{value})
		}
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return User{}, err
	}
	defer conn.Close()
	if err := conn.Modify(request); err != nil {
		return User{}, err
	}
	return s.loadUser(dn)
}

func (s *LDAPStore) loadUser(dn string) (User, error) {
	user, ok := s.User(encodeID(dn))
	if !ok {
		return User{}, ErrNotFound
	}
	return user, nil
}
func (s *LDAPStore) DeleteUser(id string) error { return s.deleteID(id) }

func (s *LDAPStore) GroupPage(query string, pageRequest PageRequest) (Page[Group], error) {
	filter := s.groupFilter()
	if filter == "" {
		return Page[Group]{}, nil
	}
	if groupQuery := strings.TrimSpace(query); groupQuery != "" {
		escaped := ldap.EscapeFilter(groupQuery)
		filter = "(&" + filter + "(|(cn=*" + escaped + "*)(description=*" + escaped + "*)))"
	}
	result, nextCookie, total, err := s.pagedSearch(s.config.BaseDN, filter, []string{"objectClass", "cn", "description", "member", "uniqueMember", "memberUid"}, pageRequest)
	if err != nil {
		return Page[Group]{}, err
	}
	groups := make([]Group, 0, len(result.Entries))
	for _, entry := range result.Entries {
		groups = append(groups, s.groupFromLDAP(entry, nil, nil))
	}
	slices.SortFunc(groups, func(a, b Group) int { return strings.Compare(a.Name, b.Name) })
	return Page[Group]{Items: groups, NextCookie: nextCookie, Total: total}, nil
}

func (s *LDAPStore) Group(id string) (Group, bool) {
	dn, err := decodeID(id)
	if err != nil {
		return Group{}, false
	}
	filter := s.groupFilter()
	if filter == "" {
		return Group{}, false
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return Group{}, false
	}
	defer conn.Close()
	result, err := conn.Search(ldap.NewSearchRequest(dn, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 10, false, filter, []string{"objectClass", "cn", "description", "member", "uniqueMember", "memberUid"}, nil))
	if err != nil || len(result.Entries) != 1 {
		return Group{}, false
	}
	peopleByDN, peopleByUsername := map[string]User{}, map[string]User{}
	if s.schema.PersonClass != "" {
		people, searchErr := conn.Search(ldap.NewSearchRequest(s.config.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 15, false, "(objectClass="+ldap.EscapeFilter(s.schema.PersonClass)+")", []string{"uid", "cn", "displayName"}, nil))
		if searchErr != nil {
			return Group{}, false
		}
		for _, entry := range people.Entries {
			person := userFromLDAP(entry)
			peopleByDN[strings.ToLower(entry.DN)] = person
			if person.Username != "" {
				peopleByUsername[strings.ToLower(person.Username)] = person
			}
		}
	}
	return s.groupFromLDAP(result.Entries[0], peopleByDN, peopleByUsername), true
}

func (s *LDAPStore) groupFilter() string {
	filters := make([]string, 0, len(s.schema.GroupClasses))
	for _, class := range s.schema.GroupClasses {
		filters = append(filters, "(objectClass="+ldap.EscapeFilter(class.Name)+")")
	}
	if len(filters) == 0 {
		return ""
	}
	if len(filters) == 1 {
		return filters[0]
	}
	return "(|" + strings.Join(filters, "") + ")"
}

func (s *LDAPStore) groupFromLDAP(entry *ldap.Entry, peopleByDN, peopleByUsername map[string]User) Group {
	group := Group{ID: encodeID(entry.DN), DN: entry.DN, Name: first(entry.GetAttributeValue("cn"), entry.DN), Description: entry.GetAttributeValue("description")}
	types := []string{}
	for _, class := range s.schema.GroupClasses {
		if containsFold(entry.GetAttributeValues("objectClass"), class.Name) {
			types = append(types, FriendlyName(class.Name))
		}
	}
	group.Type = strings.Join(types, ", ")
	seen := map[string]bool{}
	for _, attribute := range []string{"member", "uniqueMember", "memberUid"} {
		for _, value := range entry.GetAttributeValues(attribute) {
			member := groupMember(value, strings.EqualFold(attribute, "memberUid"), peopleByDN, peopleByUsername)
			key := strings.ToLower(first(member.DN, member.Username, member.Name))
			if key == "" || seen[key] {
				continue
			}
			seen[key] = true
			group.Members = append(group.Members, member)
		}
	}
	slices.SortFunc(group.Members, func(a, b GroupMember) int { return strings.Compare(a.Name, b.Name) })
	group.MemberCount = len(group.Members)
	return group
}

func groupMember(value string, usernameReference bool, peopleByDN, peopleByUsername map[string]User) GroupMember {
	value = strings.TrimSpace(value)
	if usernameReference {
		if person, exists := peopleByUsername[strings.ToLower(value)]; exists {
			return GroupMember{ID: person.ID, DN: person.DN, Name: person.DisplayName, Username: person.Username, Person: true}
		}
		return GroupMember{Name: value, Username: value}
	}
	dn := value
	if hash := strings.LastIndex(dn, "#"); hash > 0 {
		if _, err := ldap.ParseDN(dn); err != nil {
			dn = dn[:hash]
		}
	}
	if person, exists := peopleByDN[strings.ToLower(dn)]; exists {
		return GroupMember{ID: person.ID, DN: person.DN, Name: person.DisplayName, Username: person.Username, Person: true}
	}
	name := dn
	if parsed, err := ldap.ParseDN(dn); err == nil && len(parsed.RDNs) > 0 && len(parsed.RDNs[0].Attributes) > 0 {
		name = parsed.RDNs[0].Attributes[0].Value
	}
	return GroupMember{ID: encodeID(dn), DN: dn, Name: name}
}

func (s *LDAPStore) Computers(query, status string) []Computer {
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return nil
	}
	defer conn.Close()
	filter := "(objectClass=device)"
	if q := strings.TrimSpace(query); q != "" {
		q = ldap.EscapeFilter(q)
		filter = fmt.Sprintf("(&(objectClass=device)(|(cn=*%s*)(ipHostNumber=*%s*)(serialNumber=*%s*)(description=*%s*)))", q, q, q, q)
	}
	res, err := conn.Search(ldap.NewSearchRequest(s.config.ComputersDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 10, false, filter, []string{"*", "modifyTimestamp"}, nil))
	if err != nil {
		return nil
	}
	computers := make([]Computer, 0, len(res.Entries))
	for _, entry := range res.Entries {
		computers = append(computers, computerFromLDAP(entry))
	}
	slices.SortFunc(computers, func(a, b Computer) int { return strings.Compare(a.Name, b.Name) })
	return computers
}

func (s *LDAPStore) ComputerPage(query, status string, pageRequest PageRequest) (Page[Computer], error) {
	filter := "(objectClass=device)"
	if q := strings.TrimSpace(query); q != "" {
		q = ldap.EscapeFilter(q)
		filter = fmt.Sprintf("(&(objectClass=device)(|(cn=*%s*)(ipHostNumber=*%s*)(serialNumber=*%s*)(description=*%s*)))", q, q, q, q)
	}
	result, nextCookie, total, err := s.pagedSearch(s.config.ComputersDN, filter, []string{"*", "modifyTimestamp"}, pageRequest)
	if err != nil {
		return Page[Computer]{}, err
	}
	computers := make([]Computer, 0, len(result.Entries))
	for _, entry := range result.Entries {
		computers = append(computers, computerFromLDAP(entry))
	}
	slices.SortFunc(computers, func(a, b Computer) int { return strings.Compare(a.Name, b.Name) })
	return Page[Computer]{Items: computers, NextCookie: nextCookie, Total: total}, nil
}

func (s *LDAPStore) Computer(id string) (Computer, bool) {
	dn, err := decodeID(id)
	if err != nil {
		return Computer{}, false
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return Computer{}, false
	}
	defer conn.Close()
	res, err := conn.Search(ldap.NewSearchRequest(dn, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=device)", []string{"*", "modifyTimestamp"}, nil))
	if err != nil || len(res.Entries) != 1 {
		return Computer{}, false
	}
	return computerFromLDAP(res.Entries[0]), true
}
func computerFromLDAP(entry *ldap.Entry) Computer {
	return Computer{ID: encodeID(entry.DN), DN: entry.DN, Name: entry.GetAttributeValue("cn"), IPAddress: entry.GetAttributeValue("ipHostNumber"), OS: entry.GetAttributeValue("serialNumber"), Owner: entry.GetAttributeValue("owner"), Location: entry.GetAttributeValue("l"), Status: StatusActive, LastSeen: ldapTime(entry.GetAttributeValue("modifyTimestamp")), Description: entry.GetAttributeValue("description")}
}
func (s *LDAPStore) CreateComputer(in ComputerInput) (Computer, error) {
	dn := "cn=" + ldap.EscapeDN(in.Name) + "," + s.config.ComputersDN
	request := ldap.NewAddRequest(dn, nil)
	classes := []string{"top", "device"}
	if s.schema.NetworkHostClass != "" && in.IPAddress != "" {
		classes = append(classes, "ipHost")
	}
	request.Attribute("objectClass", classes)
	request.Attribute("cn", []string{in.Name})
	addComputerAttributes(request, in)
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return Computer{}, err
	}
	defer conn.Close()
	if err := conn.Add(request); err != nil {
		return Computer{}, err
	}
	return s.loadComputer(dn)
}
func addComputerAttributes(request *ldap.AddRequest, in ComputerInput) {
	for name, value := range map[string]string{"ipHostNumber": in.IPAddress, "serialNumber": in.OS, "owner": in.Owner, "l": in.Location, "description": in.Description} {
		if value != "" {
			request.Attribute(name, []string{value})
		}
	}
}
func (s *LDAPStore) UpdateComputer(id string, in ComputerInput) (Computer, error) {
	dn, err := decodeID(id)
	if err != nil {
		return Computer{}, ErrNotFound
	}
	request := ldap.NewModifyRequest(dn, nil)
	for name, value := range map[string]string{"cn": in.Name, "ipHostNumber": in.IPAddress, "serialNumber": in.OS, "owner": in.Owner, "l": in.Location, "description": in.Description} {
		if value == "" {
			request.Delete(name, nil)
		} else {
			request.Replace(name, []string{value})
		}
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return Computer{}, err
	}
	defer conn.Close()
	if err := conn.Modify(request); err != nil {
		return Computer{}, err
	}
	return s.loadComputer(dn)
}
func (s *LDAPStore) loadComputer(dn string) (Computer, error) {
	computer, ok := s.Computer(encodeID(dn))
	if !ok {
		return Computer{}, ErrNotFound
	}
	return computer, nil
}
func (s *LDAPStore) DeleteComputer(id string) error { return s.deleteID(id) }

func (s *LDAPStore) Entries(query string) ([]DirectoryEntry, error) {
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return nil, err
	}
	defer conn.Close()
	filter := "(objectClass=*)"
	if strings.TrimSpace(query) != "" {
		escaped := ldap.EscapeFilter(strings.TrimSpace(query))
		filter = fmt.Sprintf("(|(cn=*%s*)(uid=*%s*)(ou=*%s*)(o=*%s*)(dc=*%s*)(description=*%s*))", escaped, escaped, escaped, escaped, escaped, escaped)
	}
	result, err := conn.Search(ldap.NewSearchRequest(s.config.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, 15, false, filter, []string{"*", "+"}, nil))
	if err != nil {
		return nil, err
	}
	entries := make([]DirectoryEntry, 0, len(result.Entries))
	for _, entry := range result.Entries {
		entries = append(entries, s.directoryEntry(entry))
	}
	slices.SortFunc(entries, func(a, b DirectoryEntry) int { return strings.Compare(a.DN, b.DN) })
	return entries, nil
}

func (s *LDAPStore) EntryPage(query string, classes []string, pageRequest PageRequest) (Page[DirectoryEntry], error) {
	return s.entryPage(s.config.BaseDN, ldap.ScopeWholeSubtree, query, classes, pageRequest)
}

func (s *LDAPStore) ChildEntryPage(parentDN, query string, classes []string, pageRequest PageRequest) (Page[DirectoryEntry], error) {
	parentDN = strings.TrimSpace(parentDN)
	if parentDN == "" {
		parentDN = s.config.BaseDN
	}
	base := strings.ToLower(s.config.BaseDN)
	parent := strings.ToLower(parentDN)
	if parent != base && !strings.HasSuffix(parent, ","+base) {
		return Page[DirectoryEntry]{}, errors.New("directory location is outside the configured base")
	}
	return s.entryPage(parentDN, ldap.ScopeSingleLevel, query, classes, pageRequest)
}

func (s *LDAPStore) entryPage(baseDN string, scope int, query string, classes []string, pageRequest PageRequest) (Page[DirectoryEntry], error) {
	var classFilters []string
	for _, class := range classes {
		classFilters = append(classFilters, "(objectClass="+ldap.EscapeFilter(class)+")")
	}
	classFilter := "(objectClass=*)"
	if len(classFilters) == 1 {
		classFilter = classFilters[0]
	} else if len(classFilters) > 1 {
		classFilter = "(|" + strings.Join(classFilters, "") + ")"
	}
	filter := classFilter
	if q := strings.TrimSpace(query); q != "" {
		escaped := ldap.EscapeFilter(q)
		searchFilter := fmt.Sprintf("(|(cn=*%s*)(uid=*%s*)(ou=*%s*)(o=*%s*)(dc=*%s*)(description=*%s*))", escaped, escaped, escaped, escaped, escaped, escaped)
		filter = "(&" + classFilter + searchFilter + ")"
	}
	result, nextCookie, total, err := s.pagedSearchWithScope(baseDN, scope, filter, []string{"*", "+"}, pageRequest)
	if err != nil {
		return Page[DirectoryEntry]{}, err
	}
	entries := make([]DirectoryEntry, 0, len(result.Entries))
	for _, entry := range result.Entries {
		entries = append(entries, s.directoryEntry(entry))
	}
	slices.SortFunc(entries, func(a, b DirectoryEntry) int { return strings.Compare(a.DN, b.DN) })
	return Page[DirectoryEntry]{Items: entries, NextCookie: nextCookie, Total: total}, nil
}

func (s *LDAPStore) pagedSearch(baseDN, filter string, attributes []string, pageRequest PageRequest) (*ldap.SearchResult, []byte, int, error) {
	return s.pagedSearchWithScope(baseDN, ldap.ScopeWholeSubtree, filter, attributes, pageRequest)
}

func (s *LDAPStore) pagedSearchWithScope(baseDN string, scope int, filter string, attributes []string, pageRequest PageRequest) (*ldap.SearchResult, []byte, int, error) {
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return nil, nil, 0, err
	}
	defer conn.Close()
	size := pageRequest.Size
	if size == 0 {
		size = 50
	}
	offset := 0
	if len(pageRequest.Cookie) > 0 {
		parsed, parseErr := strconv.Atoi(string(pageRequest.Cookie))
		if parseErr == nil && parsed >= 0 && parsed <= 100000 && parsed%int(size) == 0 {
			offset = parsed
		}
	}
	control := ldap.NewControlPaging(size)
	targetPage := offset / int(size)
	for pageIndex := 0; ; pageIndex++ {
		request := ldap.NewSearchRequest(baseDN, scope, ldap.NeverDerefAliases, 0, 15, false, filter, attributes, []ldap.Control{control})
		result, searchErr := conn.Search(request)
		if searchErr != nil {
			return nil, nil, 0, searchErr
		}
		responseControl, _ := ldap.FindControl(result.Controls, ldap.ControlTypePaging).(*ldap.ControlPaging)
		total := 0
		if responseControl != nil {
			total = int(responseControl.PagingSize)
		}
		if pageIndex == targetPage {
			var nextCookie []byte
			if responseControl != nil && len(responseControl.Cookie) > 0 {
				nextCookie = []byte(strconv.Itoa(offset + int(size)))
			}
			return result, nextCookie, total, nil
		}
		if responseControl == nil || len(responseControl.Cookie) == 0 {
			return &ldap.SearchResult{}, nil, total, nil
		}
		control.SetCookie(responseControl.Cookie)
	}
}

func (s *LDAPStore) Entry(id string) (DirectoryEntry, error) {
	dn, err := decodeID(id)
	if err != nil {
		return DirectoryEntry{}, ErrNotFound
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return DirectoryEntry{}, err
	}
	defer conn.Close()
	result, err := conn.Search(ldap.NewSearchRequest(dn, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=*)", []string{"*", "+"}, nil))
	if err != nil || len(result.Entries) != 1 {
		return DirectoryEntry{}, ErrNotFound
	}
	return s.directoryEntry(result.Entries[0]), nil
}

func (s *LDAPStore) EntryByUUID(entryUUID string) (DirectoryEntry, error) {
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return DirectoryEntry{}, err
	}
	defer conn.Close()
	result, err := conn.Search(ldap.NewSearchRequest(s.config.BaseDN, ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 2, 5, false,
		"(entryUUID="+ldap.EscapeFilter(strings.TrimSpace(entryUUID))+")", []string{"*", "+"}, nil))
	if err != nil || len(result.Entries) != 1 {
		return DirectoryEntry{}, ErrNotFound
	}
	return s.directoryEntry(result.Entries[0]), nil
}

func (s *LDAPStore) directoryEntry(entry *ldap.Entry) DirectoryEntry {
	values := map[string][]string{}
	for _, attribute := range entry.Attributes {
		values[attribute.Name] = append([]string(nil), attribute.Values...)
	}
	classes := entry.GetAttributeValues("objectClass")
	name := entry.DN
	if parsed, err := ldap.ParseDN(entry.DN); err == nil && len(parsed.RDNs) > 0 && len(parsed.RDNs[0].Attributes) > 0 {
		name = parsed.RDNs[0].Attributes[0].Value
	}
	return DirectoryEntry{ID: encodeID(entry.DN), DN: entry.DN, Name: name, ObjectClasses: classes, Fields: s.schema.FieldsFor(classes, values)}
}

func (s *LDAPStore) CreateEntry(parentDN string, classes []string, namingAttribute string, values map[string][]string) (DirectoryEntry, error) {
	if !dnWithin(parentDN, s.config.BaseDN) {
		return DirectoryEntry{}, errors.New("parent is outside the directory base")
	}
	allowedNaming := s.schema.NamingAttributes(classes)
	if len(allowedNaming) > 0 && !containsFold(allowedNaming, namingAttribute) {
		return DirectoryEntry{}, errors.New("the selected field cannot name this entry")
	}
	for _, className := range classes {
		for _, class := range s.schema.ObjectClasses {
			if class.Kind == "AUXILIARY" && s.schema.classReferenceMatches(class.Name, className) && !s.schema.AllowsAuxiliary(className, classes) {
				return DirectoryEntry{}, errors.New("the selected auxiliary class is not allowed by the content rule")
			}
		}
	}
	if err := s.validatePlacement(parentDN, classes); err != nil {
		return DirectoryEntry{}, err
	}
	namingFields := []string{namingAttribute}
	if form, ok := s.schema.ApplicableNameForm(classes); ok {
		namingFields = append([]string(nil), form.Required...)
		if containsFold(form.Allowed, namingAttribute) && !containsFold(namingFields, namingAttribute) {
			namingFields = append(namingFields, namingAttribute)
		}
	}
	var rdnParts []string
	for _, name := range namingFields {
		namingValues := valuesFor(values, name)
		if len(namingValues) == 0 || strings.TrimSpace(namingValues[0]) == "" {
			return DirectoryEntry{}, fmt.Errorf("%s is required to name this entry", FriendlyName(name))
		}
		rdnParts = append(rdnParts, ldap.EscapeDN(name)+"="+ldap.EscapeDN(namingValues[0]))
	}
	dn := strings.Join(rdnParts, "+") + "," + parentDN
	request := ldap.NewAddRequest(dn, nil)
	request.Attribute("objectClass", classes)
	for name, attributeValues := range values {
		if strings.EqualFold(name, "objectClass") || len(attributeValues) == 0 {
			continue
		}
		request.Attribute(name, attributeValues)
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return DirectoryEntry{}, err
	}
	defer conn.Close()
	if err := conn.Add(request); err != nil {
		return DirectoryEntry{}, err
	}
	return s.Entry(encodeID(dn))
}

func (s *LDAPStore) validatePlacement(parentDN string, classes []string) error {
	rules := s.schema.StructureRulesFor(classes)
	if len(rules) == 0 {
		return nil
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return err
	}
	defer conn.Close()
	result, err := conn.Search(ldap.NewSearchRequest(parentDN, ldap.ScopeBaseObject, ldap.NeverDerefAliases, 1, 5, false, "(objectClass=*)", []string{"governingStructureRule"}, nil))
	if err != nil || len(result.Entries) != 1 {
		return nil
	}
	parentRule := result.Entries[0].GetAttributeValue("governingStructureRule")
	if parentRule == "" {
		return nil
	}
	for _, rule := range rules {
		if containsFold(rule.SuperiorRules, parentRule) {
			return nil
		}
	}
	return errors.New("the directory structure rules do not allow this parent location")
}

func containsFold(values []string, want string) bool {
	for _, value := range values {
		if strings.EqualFold(value, want) {
			return true
		}
	}
	return false
}

func (s *LDAPStore) UpdateEntry(id string, values map[string][]string) (DirectoryEntry, error) {
	current, err := s.Entry(id)
	if err != nil {
		return DirectoryEntry{}, err
	}
	request := ldap.NewModifyRequest(current.DN, nil)
	for _, field := range current.Fields {
		if field.ReadOnly {
			continue
		}
		newValues, submitted := submittedValues(values, field.Name)
		if !submitted {
			continue
		}
		if field.Sensitive && len(newValues) == 0 {
			continue
		}
		if slices.Equal(field.Values, newValues) {
			continue
		}
		if len(newValues) == 0 {
			request.Delete(field.Name, nil)
		} else {
			request.Replace(field.Name, newValues)
		}
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return DirectoryEntry{}, err
	}
	defer conn.Close()
	if err := conn.Modify(request); err != nil {
		return DirectoryEntry{}, err
	}
	return s.Entry(id)
}

func submittedValues(values map[string][]string, name string) ([]string, bool) {
	for key, value := range values {
		if strings.EqualFold(key, name) {
			return value, true
		}
	}
	return nil, false
}
func (s *LDAPStore) DeleteEntry(id string) error { return s.deleteID(id) }
func dnWithin(dn, base string) bool {
	parsed, err := ldap.ParseDN(dn)
	if err != nil {
		return false
	}
	parsedBase, err := ldap.ParseDN(base)
	if err != nil {
		return false
	}
	return parsedBase.AncestorOfFold(parsed) || parsed.EqualFold(parsedBase)
}
func (s *LDAPStore) deleteID(id string) error {
	dn, err := decodeID(id)
	if err != nil {
		return ErrNotFound
	}
	conn, err := s.connect(s.config.BindDN, s.config.BindPassword)
	if err != nil {
		return err
	}
	defer conn.Close()
	return conn.Del(ldap.NewDelRequest(dn, nil))
}

func encodeID(dn string) string { return base64.RawURLEncoding.EncodeToString([]byte(dn)) }
func decodeID(id string) (string, error) {
	value, err := base64.RawURLEncoding.DecodeString(id)
	if err != nil || len(value) == 0 {
		return "", ErrNotFound
	}
	return string(value), nil
}
func first(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return "Unknown"
}
func ldapTime(value string) time.Time {
	for _, layout := range []string{"20060102150405Z", "20060102150405.000000Z"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed
		}
	}
	return time.Time{}
}
