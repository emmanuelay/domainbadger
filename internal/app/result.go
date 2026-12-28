package app

// DomainLookupResult encapsulates a single domain lookup
type DomainLookupResult struct {
	Domain         string
	Available      bool
	Error          error
	ExpirationDate string
	UpdatedDate    string
	Registrant     string
	ForSale        string // Empty if not advertised for sale
}
