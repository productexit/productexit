package repos

import (
	"encoding/json"
	"reflect"
	"sort"
	"testing"
)

// The admin pages read these rows as the API sends them, so the names are part of the contract.
func TestAdminRowsUseAPIFieldNames(t *testing.T) {
	for _, tc := range []struct {
		name string
		row  any
		want []string
	}{
		{"flagged referral", ReferralAdminRow{}, []string{
			"createdAt", "flags", "id", "perkGrantedAt", "referredEmail", "referredName", "referredUserId", "referrerId", "referrerName", "status",
		}},
		{"service request", ServiceRequestAdmin{}, []string{
			"assigneeId", "assigneeName", "buyerName", "createdAt", "dealId", "dealNumber", "deliveredAt", "id", "notes", "sellerConsentedAt", "status", "userId",
		}},
	} {
		raw, err := json.Marshal(tc.row)
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]any
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		got := make([]string, 0, len(fields))
		for k := range fields {
			got = append(got, k)
		}
		sort.Strings(got)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: fields = %v, want %v", tc.name, got, tc.want)
		}
	}
}
