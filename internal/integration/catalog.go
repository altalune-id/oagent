package integration

// Catalog lists the listings this deployment offers.
type Catalog interface {
	Listings() []Listing
	Listing(id string) (Listing, bool)
}

// StaticCatalog holds the first-party listings whose URL is configured.
type StaticCatalog struct{ listings []Listing }

func firstParty() []Listing {
	return []Listing{{
		ID:          "yasaku",
		Name:        "yasaku",
		Description: "Record expenses and read budgets in yasaku.",
		ToolPrefix:  "yasaku",
		Scopes:      []string{"yasaku:read", "yasaku:write", "offline_access"},
	}}
}

// NewStaticCatalog keeps each first-party listing whose id has a non-empty URL in urls.
func NewStaticCatalog(urls map[string]string) *StaticCatalog {
	c := &StaticCatalog{}
	for _, l := range firstParty() {
		if u := urls[l.ID]; u != "" {
			l.URL = u
			c.listings = append(c.listings, l)
		}
	}
	return c
}

// Listings returns every listing, in catalog order.
func (c *StaticCatalog) Listings() []Listing { return c.listings }

// Listing returns the listing with id.
func (c *StaticCatalog) Listing(id string) (Listing, bool) {
	for _, l := range c.listings {
		if l.ID == id {
			return l, true
		}
	}
	return Listing{}, false
}
