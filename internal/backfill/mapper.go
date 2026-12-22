package backfill

import "strings"

var userRoleMap = map[int]string{
	0:  "owner",
	1:  "shop_owner",
	2:  "shop_manager",
	3:  "shop_employee",
	4:  "importer",
	5:  "admin",
	6:  "volunteer",
	7:  "commentor_trinhtham",
	8:  "commentor_vanhoc",
	9:  "commentor_selfhelp",
	10: "commentor_kinhte",
	11: "shopee_owner",
	12: "partner_data",
	13: "obook_data",
	14: "reward_admin",
	15: "reward_super_admin_assigned",
}

func MapUserRole(code int) string {
	if role, ok := userRoleMap[code]; ok {
		return role
	}
	return "owner"
}

var collectionTypeMap = map[int]string{
	0: "collection",
	1: "shelf",
	2: "vote",
	3: "obook_data",
}

func MapCollectionType(code int) string {
	if ct, ok := collectionTypeMap[code]; ok {
		return ct
	}
	return "collection"
}

func MapVotableType(raw string) (string, bool) {
	switch raw {
	case "Post", "ProductReview":
		return "review", true
	case "Comment":
		return "comment", true
	case "ProductCollection":
		return "collection_book", true
	default:
		return "", false
	}
}

func ClampVoteStar(star int32) int32 {
	if star < 0 {
		return 0
	}
	if star > 5 {
		return 5
	}
	return star
}

func NormalizeEmail(raw string) string {
	return strings.TrimSpace(strings.ToLower(raw))
}
