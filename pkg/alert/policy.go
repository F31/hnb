package alert

import "regexp"

type NotificationMatcher struct {
	Name    string `json:"name"`
	Value   string `json:"value"`
	IsRegex bool   `json:"isRegex"`
}

type NotificationPolicy struct {
	ID                   string
	TenantScope          string
	Matchers             []NotificationMatcher
	ContactGroupID       string
	Channels             []string
	RecoveryNotification bool
}

func policyMatches(matchers []NotificationMatcher, labels map[string]string) bool {
	for _, matcher := range matchers {
		value, ok := labels[matcher.Name]
		if !ok {
			return false
		}
		if matcher.IsRegex {
			pattern, err := regexp.Compile(matcher.Value)
			if err != nil || !pattern.MatchString(value) {
				return false
			}
			continue
		}
		if value != matcher.Value {
			return false
		}
	}
	return true
}
