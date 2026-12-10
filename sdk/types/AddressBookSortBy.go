package types

type AddressBookSortBy string

const (
	AddressBookSortBy_DATE_ADDED AddressBookSortBy = "date-added"
	AddressBookSortBy_TYPE AddressBookSortBy = "type"
	AddressBookSortBy_NAME AddressBookSortBy = "name"
	AddressBookSortBy_LAST_USED AddressBookSortBy = "last-used"
	AddressBookSortBy_USAGE_COUNT AddressBookSortBy = "usage-count"
)
