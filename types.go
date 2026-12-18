package motsell

import "time"

// Account contains the balance and price revision, in integer USD cents.
type Account struct {
	Currency          string `json:"currency"`
	AvailableCents    int64  `json:"availableCents"`
	ReservedCents     int64  `json:"reservedCents"`
	Frozen            bool   `json:"frozen"`
	PriceBookRevision int64  `json:"priceBookRevision"`
}

// Catalog contains prices for the API account, not a public checkout quote.
type Catalog struct {
	Revision int64         `json:"revision"`
	Items    []CatalogItem `json:"items"`
}

type CatalogItem struct {
	ResourceKind string `json:"resourceKind"`
	ProductCode  string `json:"productCode"`
	TermCode     string `json:"termCode"`
	Name         string `json:"name"`
	UnitCents    int64  `json:"unitCents"`
	Currency     string `json:"currency"`
	Revision     int64  `json:"revision"`
	Active       bool   `json:"active"`
}

// Pointers on required values prevent missing amounts or flags from looking
// like legitimate zero-cent prices or inactive products.
type catalogItemWire struct {
	ResourceKind string `json:"resourceKind"`
	ProductCode  string `json:"productCode"`
	TermCode     string `json:"termCode"`
	Name         string `json:"name"`
	UnitCents    *int64 `json:"unitCents"`
	Currency     string `json:"currency"`
	Revision     *int64 `json:"revision"`
	Active       *bool  `json:"active"`
}

// Location identifies a VPS location; this view omits availability details.
type Location struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	City    string `json:"city"`
	Country string `json:"country"`
}

type Template struct {
	Slug         string `json:"slug"`
	Name         string `json:"name"`
	Type         string `json:"type"`
	Architecture string `json:"architecture"`
}

// Order contains a subset of order records, excluding free-text references,
// error descriptions and account email.
type Order struct {
	ID                string    `json:"id"`
	Kind              string    `json:"kind"`
	ResourceKind      string    `json:"resourceKind"`
	ProductCode       string    `json:"productCode"`
	TermCode          string    `json:"termCode"`
	AmountCents       int64     `json:"amountCents"`
	Currency          string    `json:"currency"`
	PriceBookRevision int64     `json:"priceBookRevision"`
	Status            string    `json:"status"`
	ResourceID        string    `json:"resourceId,omitempty"`
	SubscriptionID    string    `json:"subscriptionId,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

type orderWire struct {
	ID                string    `json:"id"`
	Kind              string    `json:"kind"`
	ResourceKind      string    `json:"resourceKind"`
	ProductCode       string    `json:"productCode"`
	TermCode          string    `json:"termCode"`
	AmountCents       *int64    `json:"amountCents"`
	Currency          string    `json:"currency"`
	PriceBookRevision *int64    `json:"priceBookRevision"`
	Status            string    `json:"status"`
	ResourceID        string    `json:"resourceId,omitempty"`
	SubscriptionID    string    `json:"subscriptionId,omitempty"`
	CreatedAt         time.Time `json:"createdAt"`
	UpdatedAt         time.Time `json:"updatedAt"`
}

func (w *orderWire) order() (Order, error) {
	if w == nil || !validID(w.ID) || w.Kind == "" || w.ResourceKind == "" || w.ProductCode == "" || w.TermCode == "" || w.AmountCents == nil || *w.AmountCents < 0 || w.Currency != "USD" || w.PriceBookRevision == nil || w.Status == "" || w.CreatedAt.IsZero() || w.UpdatedAt.IsZero() {
		return Order{}, ErrInvalidResponse
	}
	return Order{ID: w.ID, Kind: w.Kind, ResourceKind: w.ResourceKind, ProductCode: w.ProductCode, TermCode: w.TermCode, AmountCents: *w.AmountCents, Currency: w.Currency, PriceBookRevision: *w.PriceBookRevision, Status: w.Status, ResourceID: w.ResourceID, SubscriptionID: w.SubscriptionID, CreatedAt: w.CreatedAt, UpdatedAt: w.UpdatedAt}, nil
}

// Server is a narrow status view. It excludes network addresses, passwords
// and other fields returned by the full VPS record.
type Server struct {
	ID             string `json:"id"`
	SubscriptionID string `json:"subscriptionId"`
	Name           string `json:"name"`
	Status         string `json:"status"`
	Location       string `json:"location,omitempty"`
	Image          string `json:"image,omitempty"`
}

func (s Server) valid() bool {
	return validID(s.ID) && s.SubscriptionID != "" && s.Status != ""
}
