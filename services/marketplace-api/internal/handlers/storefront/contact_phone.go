package storefront

import "github.com/mark8ly/marketplace-api/internal/contactinfo"

func validContactPhone(s string) bool { return contactinfo.ValidPhone(s) }
