package models

import "testing"

func TestNDAHidesCodeCardWithTech(t *testing.T) {
	d := ListingDetail{Tech: ListingTech{Code: &ListingCode{Verified: true, RepoNames: []string{"acme/app"}}}}
	NDASettings{Mode: NDABuiltin, Hidden: []string{NDASectionTech}}.MaskDetail(&d)
	if d.Tech.Code != nil {
		t.Fatalf("code card leaked behind an NDA: %+v", d.Tech.Code)
	}
}
