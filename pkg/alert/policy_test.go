package alert

import "testing"

func TestNotificationPolicyMatchersAreAllRequired(t *testing.T) {
	matchers := []NotificationMatcher{{Name: "severity", Value: "critical"}, {Name: "cluster", Value: "^prod-", IsRegex: true}}
	labels := map[string]string{"severity": "critical", "cluster": "prod-a"}
	if !policyMatches(matchers, labels) {
		t.Fatal("matching policy was rejected")
	}
	labels["severity"] = "warning"
	if policyMatches(matchers, labels) {
		t.Fatal("policy matched when one matcher failed")
	}
}
