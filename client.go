// Package motsell reads account, catalog, orders and VPS status from the MOTSELL API.
package motsell

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	baseURL          = "https://api.motsell.com/api/external/v1"
	maxResponseBytes = 4 << 20
)

var (
	ErrInvalidInput     = errors.New("motsell: invalid input")
	ErrTransport        = errors.New("motsell: request failed")
	ErrInvalidResponse  = errors.New("motsell: invalid API response")
	ErrResponseTooLarge = errors.New("motsell: API response too large")
)

// HTTPStatusError reports the HTTP status without copying response bodies,
// request URLs, headers or keys into error messages.
type HTTPStatusError struct {
	StatusCode int
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("motsell: HTTP status %d", e.StatusCode)
}

// Client sends only GET requests to the official API. Create it with New.
// It is safe for concurrent calls.
type Client struct {
	token string
	http  *http.Client
}

// New creates a client using an ordinary MOTSELL API key. It does not make
// a request or read environment variables. Prefer a read-only key.
func New(token string) (*Client, error) {
	return newClient(token, &http.Transport{
		DialContext:            (&net.Dialer{Timeout: 5 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		ForceAttemptHTTP2:      true,
		TLSHandshakeTimeout:    5 * time.Second,
		ResponseHeaderTimeout:  10 * time.Second,
		IdleConnTimeout:        90 * time.Second,
		MaxIdleConnsPerHost:    2,
		MaxIdleConns:           4,
		MaxResponseHeaderBytes: 64 << 10,
	})
}

// The transport is injectable only inside the package, for offline tests.
func newClient(token string, transport http.RoundTripper) (*Client, error) {
	if token == "" || len(token) > 2048 || transport == nil {
		return nil, ErrInvalidInput
	}
	for _, char := range token {
		if char < '!' || char > '~' {
			return nil, ErrInvalidInput
		}
	}
	return &Client{token: token, http: &http.Client{
		Timeout:   15 * time.Second,
		Transport: transport,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}}, nil
}

// String and GoString redact the key from ordinary fmt formatting.
func (c Client) String() string   { return "motsell.Client" }
func (c Client) GoString() string { return "motsell.Client" }

func requestError(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return context.Canceled
	case errors.Is(err, context.DeadlineExceeded):
		return context.DeadlineExceeded
	default:
		return ErrTransport
	}
}

func (c *Client) get(ctx context.Context, path string, query url.Values, dst any) error {
	if c == nil || c.http == nil || ctx == nil {
		return ErrInvalidInput
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	endpoint := baseURL + path
	if len(query) != 0 {
		endpoint += "?" + query.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ErrInvalidInput
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return requestError(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &HTTPStatusError{StatusCode: resp.StatusCode}
	}
	if resp.ContentLength > maxResponseBytes {
		return ErrResponseTooLarge
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return requestError(err)
	}
	if len(body) > maxResponseBytes {
		return ErrResponseTooLarge
	}
	if !bytes.HasPrefix(bytes.TrimSpace(body), []byte("{")) || json.Unmarshal(body, dst) != nil {
		return ErrInvalidResponse
	}
	return nil
}

func validID(id string) bool {
	if id == "" || len(id) > 128 || id == "." || id == ".." {
		return false
	}
	for _, char := range id {
		if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '-' || char == '_' || char == '.') {
			return false
		}
	}
	return true
}

type listEnvelope struct {
	Items json.RawMessage `json:"items"`
}

func decodeItems[T any](raw json.RawMessage) ([]T, error) {
	var items []T
	if len(raw) == 0 || json.Unmarshal(raw, &items) != nil {
		return nil, ErrInvalidResponse
	}
	return items, nil
}

func getList[T any](c *Client, ctx context.Context, path string, query url.Values) ([]T, error) {
	var envelope listEnvelope
	if err := c.get(ctx, path, query, &envelope); err != nil {
		return nil, err
	}
	return decodeItems[T](envelope.Items)
}

// Account returns balance information without the account email.
func (c *Client) Account(ctx context.Context) (Account, error) {
	var wire struct {
		Currency          string `json:"currency"`
		AvailableCents    *int64 `json:"availableCents"`
		ReservedCents     *int64 `json:"reservedCents"`
		Frozen            *bool  `json:"frozen"`
		PriceBookRevision *int64 `json:"priceBookRevision"`
	}
	if err := c.get(ctx, "/account", nil, &wire); err != nil {
		return Account{}, err
	}
	if wire.Currency != "USD" || wire.AvailableCents == nil || wire.ReservedCents == nil || wire.Frozen == nil || wire.PriceBookRevision == nil {
		return Account{}, ErrInvalidResponse
	}
	return Account{Currency: wire.Currency, AvailableCents: *wire.AvailableCents, ReservedCents: *wire.ReservedCents, Frozen: *wire.Frozen, PriceBookRevision: *wire.PriceBookRevision}, nil
}

// Catalog returns the account's plan and term prices. Locale is ru, en, or
// empty (en). Prices are integer USD cents.
func (c *Client) Catalog(ctx context.Context, locale string) (Catalog, error) {
	if locale == "" {
		locale = "en"
	}
	if locale != "ru" && locale != "en" {
		return Catalog{}, ErrInvalidInput
	}
	var wire struct {
		Revision *int64             `json:"revision"`
		Items    []*catalogItemWire `json:"items"`
	}
	if err := c.get(ctx, "/catalog", url.Values{"locale": {locale}}, &wire); err != nil {
		return Catalog{}, err
	}
	if wire.Revision == nil || wire.Items == nil {
		return Catalog{}, ErrInvalidResponse
	}
	items := make([]CatalogItem, 0, len(wire.Items))
	for _, item := range wire.Items {
		if item == nil || item.UnitCents == nil || *item.UnitCents < 0 || item.Currency != "USD" || item.Revision == nil || item.Active == nil || item.ResourceKind == "" || item.ProductCode == "" || item.TermCode == "" {
			return Catalog{}, ErrInvalidResponse
		}
		items = append(items, CatalogItem{ResourceKind: item.ResourceKind, ProductCode: item.ProductCode, TermCode: item.TermCode, Name: item.Name, UnitCents: *item.UnitCents, Currency: item.Currency, Revision: *item.Revision, Active: *item.Active})
	}
	return Catalog{Revision: *wire.Revision, Items: items}, nil
}

// Locations lists VPS locations. The list is not a stock guarantee.
func (c *Client) Locations(ctx context.Context) ([]Location, error) {
	items, err := getList[Location](c, ctx, "/catalog/locations", nil)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.Code == "" {
			return nil, ErrInvalidResponse
		}
	}
	return items, nil
}

// Templates lists VPS images.
func (c *Client) Templates(ctx context.Context) ([]Template, error) {
	items, err := getList[Template](c, ctx, "/catalog/templates", nil)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if item.Slug == "" {
			return nil, ErrInvalidResponse
		}
	}
	return items, nil
}

// Orders returns up to limit orders. The supported range is 1 through 200.
func (c *Client) Orders(ctx context.Context, limit int) ([]Order, error) {
	if limit < 1 || limit > 200 {
		return nil, ErrInvalidInput
	}
	wire, err := getList[*orderWire](c, ctx, "/orders", url.Values{"limit": {strconv.Itoa(limit)}})
	if err != nil {
		return nil, err
	}
	orders := make([]Order, 0, len(wire))
	for _, item := range wire {
		order, err := item.order()
		if err != nil {
			return nil, err
		}
		orders = append(orders, order)
	}
	return orders, nil
}

// Order reads the state of one existing order.
func (c *Client) Order(ctx context.Context, id string) (Order, error) {
	if !validID(id) {
		return Order{}, ErrInvalidInput
	}
	var wire orderWire
	if err := c.get(ctx, "/orders/"+id, nil, &wire); err != nil {
		return Order{}, err
	}
	order, err := wire.order()
	if err != nil || order.ID != id {
		return Order{}, ErrInvalidResponse
	}
	return order, nil
}

// Servers lists existing VPS resources. IPs and credentials are not exposed.
func (c *Client) Servers(ctx context.Context) ([]Server, error) {
	items, err := getList[Server](c, ctx, "/servers", nil)
	if err != nil {
		return nil, err
	}
	for _, item := range items {
		if !item.valid() {
			return nil, ErrInvalidResponse
		}
	}
	return items, nil
}

// Server reads the status of one existing VPS.
func (c *Client) Server(ctx context.Context, id string) (Server, error) {
	if !validID(id) {
		return Server{}, ErrInvalidInput
	}
	var result Server
	if err := c.get(ctx, "/servers/"+id, nil, &result); err != nil {
		return Server{}, err
	}
	if result.ID != id || !result.valid() {
		return Server{}, ErrInvalidResponse
	}
	return result, nil
}
