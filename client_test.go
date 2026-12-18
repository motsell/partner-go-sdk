package motsell

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"
)

const (
	mockToken       = "local-test-value"
	mockExtra       = "fixture-extra-field"
	accountResponse = `{"id":"fixture-extra-field","currency":"USD","availableCents":0,"reservedCents":1090,"frozen":false,"priceBookRevision":10}`
	catalogResponse = `{"revision":10,"items":[{"resourceKind":"server","productCode":"plan-demo","termCode":"1m","name":"Synthetic plan","unitCents":1090,"currency":"USD","revision":10,"active":true}]}`
	orderResponse   = `{"id":"ORD-fixture","kind":"provision","resourceKind":"server","productCode":"plan-demo","termCode":"1m","amountCents":1090,"currency":"USD","priceBookRevision":10,"status":"fulfilled","resourceId":"SRV-fixture","subscriptionId":"SUB-fixture","createdAt":"2026-01-01T10:00:00Z","updatedAt":"2026-01-01T10:01:00Z","unselectedField":"fixture-extra-field"}`
	serverResponse  = `{"id":"SRV-fixture","subscriptionId":"SUB-fixture","name":"Synthetic server","status":"running","location":"fixture-location","image":"fixture-image","unselectedField":"fixture-extra-field"}`
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func response(status int, content string) *http.Response {
	return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(content)), ContentLength: int64(len(content))}
}

func mockClient(t *testing.T, handler roundTripFunc) *Client {
	t.Helper()
	client, err := newClient(mockToken, handler)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func assertRequest(t *testing.T, req *http.Request, pathQuery string) {
	t.Helper()
	if req.Method != http.MethodGet || req.URL.String() != baseURL+pathQuery || req.Body != nil {
		t.Fatalf("unexpected method, destination or body: %s %s", req.Method, req.URL)
	}
	if req.Header.Get("Authorization") != "Bearer "+mockToken || req.Header.Get("Accept") != "application/json" {
		t.Fatal("incorrect request headers")
	}
	if _, ok := req.Context().Deadline(); !ok {
		t.Fatal("request lacks a deadline")
	}
}

func TestReadOnlyEndpoints(t *testing.T) {
	fixtures := map[string]string{
		"/account":             accountResponse,
		"/catalog?locale=ru":   catalogResponse,
		"/catalog?locale=en":   catalogResponse,
		"/catalog/locations":   `{"items":[{"code":"hel1","name":"Helsinki","city":"Helsinki","country":"FI","unselectedField":"fixture-extra-field"}]}`,
		"/catalog/templates":   `{"items":[{"slug":"ubuntu-demo","name":"Ubuntu","type":"system","architecture":"x86"}]}`,
		"/orders?limit=50":     `{"items":[` + orderResponse + `]}`,
		"/orders/ORD-fixture":  orderResponse,
		"/servers":             `{"items":[` + serverResponse + `]}`,
		"/servers/SRV-fixture": serverResponse,
	}
	seen := make(map[string]int)
	c := mockClient(t, func(req *http.Request) (*http.Response, error) {
		if !strings.HasPrefix(req.URL.String(), baseURL) {
			t.Fatal("request left official host")
		}
		pathQuery := strings.TrimPrefix(req.URL.String(), baseURL)
		content, ok := fixtures[pathQuery]
		if !ok {
			t.Fatal("unexpected endpoint")
		}
		assertRequest(t, req, pathQuery)
		seen[pathQuery]++
		return response(http.StatusOK, content), nil
	})
	ctx := context.Background()
	a, err := c.Account(ctx)
	if err != nil || a.AvailableCents != 0 || a.ReservedCents != 1090 || a.Frozen || a.PriceBookRevision != 10 {
		t.Fatal("incorrect account decode", err)
	}
	cat, err := c.Catalog(ctx, "ru")
	if err != nil || cat.Revision != 10 || len(cat.Items) != 1 || cat.Items[0].UnitCents != 1090 || !cat.Items[0].Active {
		t.Fatal("incorrect catalog decode", err)
	}
	if _, err := c.Catalog(ctx, ""); err != nil {
		t.Fatal(err)
	}
	loc, err := c.Locations(ctx)
	if err != nil || len(loc) != 1 || loc[0].Country != "FI" {
		t.Fatal("incorrect locations decode", err)
	}
	tpl, err := c.Templates(ctx)
	if err != nil || len(tpl) != 1 || tpl[0].Type != "system" {
		t.Fatal("incorrect templates decode", err)
	}
	orders, err := c.Orders(ctx, 50)
	if err != nil || len(orders) != 1 || orders[0].AmountCents != 1090 || orders[0].Status != "fulfilled" {
		t.Fatal("incorrect orders decode", err)
	}
	order, err := c.Order(ctx, "ORD-fixture")
	if err != nil || order.ID != "ORD-fixture" || order.ResourceID != "SRV-fixture" || order.CreatedAt.IsZero() {
		t.Fatal("incorrect order decode", err)
	}
	servers, err := c.Servers(ctx)
	if err != nil || len(servers) != 1 || servers[0].Status != "running" {
		t.Fatal("incorrect server list decode", err)
	}
	server, err := c.Server(ctx, "SRV-fixture")
	if err != nil || server != servers[0] {
		t.Fatal("incorrect server decode", err)
	}
	for _, value := range []any{a, loc, order, server} {
		data, err := json.Marshal(value)
		if err != nil || strings.Contains(string(data), mockExtra) {
			t.Fatal("unselected field was exposed", err)
		}
	}
	if len(seen) != len(fixtures) {
		t.Fatal("not all endpoint shapes checked")
	}
	for _, count := range seen {
		if count != 1 {
			t.Fatal("duplicate request")
		}
	}
}

func TestInvalidInputNeverSendsRequest(t *testing.T) {
	c := mockClient(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("request sent for invalid input")
		return nil, nil
	})
	ctx := context.Background()
	for _, value := range []string{"", " ", "x\r\ny", "bearer x", "тест", strings.Repeat("x", 2049)} {
		if _, err := New(value); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid token accepted")
		}
	}
	for _, id := range []string{"", ".", "..", "../account", "x/y", "x\\y", "x%2fy", "x?locale=ru", "x#top", "https://example.invalid", strings.Repeat("x", 129)} {
		if _, err := c.Order(ctx, id); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid order ID accepted")
		}
		if _, err := c.Server(ctx, id); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid server ID accepted")
		}
	}
	if _, err := c.Catalog(ctx, "pt-BR"); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("invalid locale accepted")
	}
	for _, limit := range []int{0, -1, 201} {
		if _, err := c.Orders(ctx, limit); !errors.Is(err, ErrInvalidInput) {
			t.Fatal("invalid limit accepted")
		}
	}
	if _, err := c.Account(nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("nil context accepted")
	}
	var zero Client
	if _, err := zero.Account(ctx); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("zero-value client accepted")
	}
	var nilClient *Client
	if _, err := nilClient.Account(ctx); !errors.Is(err, ErrInvalidInput) {
		t.Fatal("nil client accepted")
	}
}

func TestRedirectsAndStatusErrors(t *testing.T) {
	for _, status := range []int{http.StatusFound, http.StatusTemporaryRedirect, 401, 403, 404, 429, 500, 201} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			calls := 0
			c := mockClient(t, func(req *http.Request) (*http.Response, error) {
				assertRequest(t, req, "/account")
				calls++
				r := response(status, mockExtra)
				r.Header.Set("Location", "https://example.invalid")
				return r, nil
			})
			_, err := c.Account(context.Background())
			var statusErr *HTTPStatusError
			if !errors.As(err, &statusErr) || statusErr.StatusCode != status || strings.Contains(err.Error(), mockExtra) || calls != 1 {
				t.Fatal("unsafe redirect or status error", err)
			}
		})
	}
}

func TestResponseSizeAndFormat(t *testing.T) {
	for _, test := range []struct {
		name    string
		content string
		length  int64
		want    error
	}{
		{"declared too large", "{}", maxResponseBytes + 1, ErrResponseTooLarge},
		{"stream too large", strings.Repeat("x", maxResponseBytes+1), -1, ErrResponseTooLarge},
		{"truncated", `{"currency":`, -1, ErrInvalidResponse},
		{"null", `null`, -1, ErrInvalidResponse},
		{"array", `[]`, -1, ErrInvalidResponse},
		{"trailing object", accountResponse + "{}", -1, ErrInvalidResponse},
		{"missing required values", `{"currency":"USD"}`, -1, ErrInvalidResponse},
		{"wrong currency", strings.Replace(accountResponse, `"USD"`, `"EUR"`, 1), -1, ErrInvalidResponse},
	} {
		t.Run(test.name, func(t *testing.T) {
			c := mockClient(t, func(*http.Request) (*http.Response, error) {
				r := response(200, test.content)
				r.ContentLength = test.length
				return r, nil
			})
			if _, err := c.Account(context.Background()); !errors.Is(err, test.want) {
				t.Fatal("unexpected response error", err)
			}
		})
	}
}

func TestInvalidCatalogOrderAndList(t *testing.T) {
	ctx := context.Background()
	for _, value := range []string{`{"revision":10}`, `{"revision":10,"items":[null]}`, strings.Replace(catalogResponse, `"unitCents":1090,`, "", 1), strings.Replace(catalogResponse, `"unitCents":1090`, `"unitCents":-1`, 1)} {
		c := mockClient(t, func(*http.Request) (*http.Response, error) { return response(200, value), nil })
		if _, err := c.Catalog(ctx, "en"); !errors.Is(err, ErrInvalidResponse) {
			t.Fatal("invalid catalog accepted", err)
		}
	}
	for _, value := range []string{`{}`, `{"items":{}}`, `{"items":[null]}`} {
		c := mockClient(t, func(*http.Request) (*http.Response, error) { return response(200, value), nil })
		if _, err := c.Servers(ctx); !errors.Is(err, ErrInvalidResponse) {
			t.Fatal("invalid servers list accepted", err)
		}
	}
	for _, value := range []string{`{"items":[]}`, `{"items":null}`} {
		c := mockClient(t, func(*http.Request) (*http.Response, error) { return response(200, value), nil })
		if items, err := c.Servers(ctx); err != nil || len(items) != 0 {
			t.Fatal("empty list rejected", err)
		}
	}
	for _, value := range []string{strings.Replace(orderResponse, `"amountCents":1090,`, "", 1), strings.Replace(orderResponse, "ORD-fixture", "ORD-other", 1)} {
		c := mockClient(t, func(*http.Request) (*http.Response, error) { return response(200, value), nil })
		if _, err := c.Order(ctx, "ORD-fixture"); !errors.Is(err, ErrInvalidResponse) {
			t.Fatal("invalid order accepted", err)
		}
	}
}

func TestCancellationAndErrorRedaction(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	c := mockClient(t, func(req *http.Request) (*http.Response, error) {
		cancel()
		return nil, req.Context().Err()
	})
	if _, err := c.Account(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("cancellation lost", err)
	}
	c = mockClient(t, func(*http.Request) (*http.Response, error) { return nil, errors.New(mockExtra + mockToken) })
	if _, err := c.Account(context.Background()); !errors.Is(err, ErrTransport) || strings.Contains(err.Error(), mockToken) || strings.Contains(err.Error(), mockExtra) {
		t.Fatal("transport error not redacted", err)
	}
	for _, format := range []string{"%v", "%+v", "%#v"} {
		if strings.Contains(fmt.Sprintf(format, c), mockToken) || strings.Contains(fmt.Sprintf(format, *c), mockToken) {
			t.Fatal("token in formatted client")
		}
	}
	noRequests := mockClient(t, func(*http.Request) (*http.Response, error) { t.Fatal("canceled request sent"); return nil, nil })
	if _, err := noRequests.Account(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal("canceled context lost", err)
	}
	expired, stop := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer stop()
	if _, err := noRequests.Account(expired); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatal("expired context lost", err)
	}
}

type trackedBody struct {
	reads  int
	closed bool
}

func (b *trackedBody) Read(_ []byte) (int, error) {
	b.reads++
	return 0, errors.New(mockExtra)
}

func (b *trackedBody) Close() error {
	b.closed = true
	return nil
}

func TestResponseBodyClosedAndStatusBodyNotRead(t *testing.T) {
	for _, fixture := range []struct {
		status int
		length int64
		reads  int
	}{
		{403, -1, 0},
		{200, maxResponseBytes + 1, 0},
		{200, -1, 1},
	} {
		body := &trackedBody{}
		c := mockClient(t, func(*http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: fixture.status, Header: make(http.Header), Body: body, ContentLength: fixture.length}, nil
		})
		_, err := c.Account(context.Background())
		if err == nil || strings.Contains(err.Error(), mockExtra) || !body.closed || body.reads != fixture.reads {
			t.Fatal("unexpected response body handling", err)
		}
	}
}

func TestNewUsesDirectSecureTransport(t *testing.T) {
	c, err := New(mockToken)
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := c.http.Transport.(*http.Transport)
	if !ok || transport.Proxy != nil || transport.TLSClientConfig != nil || c.http.Timeout != 15*time.Second || transport.MaxResponseHeaderBytes != 64<<10 {
		t.Fatal("unexpected production transport")
	}
}
