package modelcatalog

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAModelHiddenByItsVendorOrByTheOperatorIsSaidSo(t *testing.T) {
	sources := Sources{hidden: map[string]bool{"cedar-user": true}}
	vendor := sources.entryOf("cedar", contracts.ModelSpec{ID: "cedar-vendor", Hidden: true})
	user := sources.entryOf("cedar", contracts.ModelSpec{ID: "cedar-user"})
	shown := sources.entryOf("cedar", contracts.ModelSpec{ID: "cedar-shown"})

	if !vendor.Hidden || vendor.HiddenBy != HiddenByVendor {
		t.Fatalf("vendor hidden entry = %+v, want hidden by vendor", vendor)
	}
	if !user.Hidden || user.HiddenBy != HiddenByUser {
		t.Fatalf("user hidden entry = %+v, want hidden by user", user)
	}
	if shown.Hidden || shown.HiddenBy != "" {
		t.Fatalf("shown entry = %+v, want neither hidden nor hidden by anyone", shown)
	}
}
