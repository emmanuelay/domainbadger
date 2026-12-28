package app

// forSaleUnknown is used when the for-sale check failed or was skipped
const forSaleUnknown = "unknown"

// DomainLookupResult encapsulates a single domain lookup
type DomainLookupResult struct {
	Domain         string
	Available      bool
	Reserved       bool // Not registered, but the registry says it can't be
	Error          error
	ExpirationDate string
	UpdatedDate    string
	Registrant     string
	ForSale        string // Empty if not advertised for sale
}
