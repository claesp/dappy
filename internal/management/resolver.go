package management

import (
	"errors"
	"slices"
	"strings"

	"github.com/go-ldap/ldap/v3"
)

var ErrOutsideManagedRoots = errors.New("device is outside the managed directory roots")

type candidate struct {
	policy Policy
	rank   int
	depth  int
}

func Resolve(roots []string, device Device, policies []Policy) (EffectivePolicy, error) {
	rootDN := matchingRoot(roots, device.DN)
	if rootDN == "" {
		return EffectivePolicy{Settings: []ResolvedSetting{}}, ErrOutsideManagedRoots
	}

	candidates := make([]candidate, 0, len(policies))
	for _, policy := range policies {
		if !strings.EqualFold(strings.TrimSpace(policy.RootDN), rootDN) || !matches(policy, device) {
			continue
		}
		candidates = append(candidates, candidate{
			policy: policy,
			rank:   scopeRank(policy.Scope),
			depth:  dnDepth(policy.ScopeDN),
		})
	}
	slices.SortStableFunc(candidates, func(a, b candidate) int {
		if a.rank != b.rank {
			return a.rank - b.rank
		}
		if a.depth != b.depth {
			return a.depth - b.depth
		}
		return strings.Compare(a.policy.ID, b.policy.ID)
	})

	settings := map[SettingKey]ResolvedSetting{}
	order := []SettingKey{}
	for _, item := range candidates {
		for _, setting := range item.policy.Settings {
			if _, exists := settings[setting.Key]; !exists {
				order = append(order, setting.Key)
			}
			settings[setting.Key] = ResolvedSetting{
				Key:      setting.Key,
				Value:    setting.Value,
				Values:   setting.ValuesList(),
				PolicyID: item.policy.ID,
				Policy:   item.policy.Name,
				Scope:    item.policy.Scope,
				ScopeDN:  item.policy.ScopeDN,
			}
		}
	}
	resolved := make([]ResolvedSetting, 0, len(order))
	for _, key := range order {
		resolved = append(resolved, settings[key])
	}
	return EffectivePolicy{RootDN: rootDN, DeviceID: device.ID, Settings: resolved}, nil
}

func matchingRoot(roots []string, deviceDN string) string {
	best := ""
	for _, rootDN := range roots {
		rootDN = strings.TrimSpace(rootDN)
		if within(deviceDN, rootDN) && dnDepth(rootDN) > dnDepth(best) {
			best = rootDN
		}
	}
	return best
}

func matches(policy Policy, device Device) bool {
	switch policy.Scope {
	case ScopeRoot:
		return strings.EqualFold(strings.TrimSpace(policy.ScopeDN), strings.TrimSpace(policy.RootDN))
	case ScopeContainer:
		return within(device.DN, policy.ScopeDN) && !strings.EqualFold(device.DN, policy.ScopeDN)
	case ScopeGroup:
		return slices.ContainsFunc(device.Groups, func(group string) bool { return strings.EqualFold(group, policy.ScopeID) })
	case ScopePerson:
		return strings.EqualFold(strings.TrimSpace(device.OwnerDN), strings.TrimSpace(policy.ScopeDN))
	case ScopeDevice, ScopeException:
		return strings.EqualFold(strings.TrimSpace(device.DN), strings.TrimSpace(policy.ScopeDN))
	default:
		return false
	}
}

func scopeRank(scope ScopeKind) int {
	switch scope {
	case ScopeRoot:
		return 10
	case ScopeContainer:
		return 20
	case ScopeGroup:
		return 30
	case ScopeDevice:
		return 40
	case ScopePerson:
		return 50
	case ScopeException:
		return 60
	default:
		return 0
	}
}

func within(dn, root string) bool {
	parsedDN, err := ldap.ParseDN(strings.TrimSpace(dn))
	if err != nil {
		return false
	}
	parsedRoot, err := ldap.ParseDN(strings.TrimSpace(root))
	if err != nil || len(parsedDN.RDNs) < len(parsedRoot.RDNs) {
		return false
	}
	offset := len(parsedDN.RDNs) - len(parsedRoot.RDNs)
	return (&ldap.DN{RDNs: parsedDN.RDNs[offset:]}).Equal(parsedRoot)
}

func dnDepth(dn string) int {
	parsed, err := ldap.ParseDN(strings.TrimSpace(dn))
	if err != nil {
		return 0
	}
	return len(parsed.RDNs)
}
