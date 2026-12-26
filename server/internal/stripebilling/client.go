// Package stripebilling calls the parts of the Stripe API that Product Exit
// uses to charge its own users: customers, products and prices, Checkout, the
// Customer Portal and subscriptions. Card details never reach this server.
package stripebilling

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const defaultBaseURL = "https://api.stripe.com/v1"

// Client is a Stripe API client. Auth is a bearer secret key.
type Client struct {
	secretKey string
	base      string
	http      *http.Client
}

// APIError is a non-2xx response from Stripe.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string { return fmt.Sprintf("stripe status %d", e.Status) }

// New builds a client. An empty baseURL uses the production API (test mode is
// chosen by the key, not the URL).
func New(secretKey, baseURL string) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = defaultBaseURL
	}
	return &Client{
		secretKey: secretKey,
		base:      base,
		http: &http.Client{
			Timeout:       20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}
}

type idResponse struct {
	ID string `json:"id"`
}

// CreateCustomer makes a Stripe customer. The idempotency key makes a retry
// return the same customer.
func (c *Client) CreateCustomer(ctx context.Context, userID, email, name, idempotencyKey string) (string, error) {
	form := url.Values{}
	form.Set("email", email)
	if name != "" {
		form.Set("name", name)
	}
	form.Set("metadata[user_id]", userID)
	var out idResponse
	if err := c.do(ctx, http.MethodPost, "/customers", form, idempotencyKey, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("stripe customer response has no id")
	}
	return out.ID, nil
}

// CreateProduct makes the Stripe product a catalog entry's prices hang from.
func (c *Client) CreateProduct(ctx context.Context, key, name, description string) (string, error) {
	form := url.Values{}
	form.Set("name", name)
	if description != "" {
		form.Set("description", description)
	}
	form.Set("metadata[product_key]", key)
	var out idResponse
	if err := c.do(ctx, http.MethodPost, "/products", form, "", &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("stripe product response has no id")
	}
	return out.ID, nil
}

// UpdateProduct renames a product.
func (c *Client) UpdateProduct(ctx context.Context, id, name, description string) error {
	form := url.Values{}
	form.Set("name", name)
	form.Set("description", description)
	return c.do(ctx, http.MethodPost, "/products/"+url.PathEscape(id), form, "", nil)
}

// Price describes a price to create. Interval is empty for a one-time price.
type Price struct {
	ProductID   string
	AmountCents int64
	Currency    string
	Interval    string
	Key         string
}

// CreatePrice makes a price. Prices are immutable in Stripe.
func (c *Client) CreatePrice(ctx context.Context, p Price) (string, error) {
	form := url.Values{}
	form.Set("product", p.ProductID)
	form.Set("unit_amount", strconv.FormatInt(p.AmountCents, 10))
	form.Set("currency", p.Currency)
	if p.Interval != "" {
		form.Set("recurring[interval]", p.Interval)
	}
	form.Set("metadata[product_key]", p.Key)
	var out idResponse
	if err := c.do(ctx, http.MethodPost, "/prices", form, "", &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("stripe price response has no id")
	}
	return out.ID, nil
}

// ArchivePrice stops a price from being used for new purchases.
func (c *Client) ArchivePrice(ctx context.Context, id string) error {
	form := url.Values{}
	form.Set("active", "false")
	return c.do(ctx, http.MethodPost, "/prices/"+url.PathEscape(id), form, "", nil)
}

// CheckoutParams is what a Checkout Session needs.
type CheckoutParams struct {
	CustomerID   string
	PriceID      string
	Subscription bool
	UserID       string
	Metadata     map[string]string
	SuccessURL   string
	CancelURL    string
	AutomaticTax bool
}

// CheckoutSession is the part of a Session we use. URL is where the user pays.
type CheckoutSession struct {
	ID            string            `json:"id"`
	URL           string            `json:"url"`
	Mode          string            `json:"mode"`
	Status        string            `json:"status"`
	PaymentStatus string            `json:"payment_status"`
	PaymentIntent string            `json:"payment_intent"`
	Subscription  string            `json:"subscription"`
	AmountTotal   int64             `json:"amount_total"`
	Currency      string            `json:"currency"`
	ClientRef     string            `json:"client_reference_id"`
	Metadata      map[string]string `json:"metadata"`
}

// CreateCheckoutSession starts hosted Checkout. client_reference_id and
// metadata trace the session back to the user and catalog key.
func (c *Client) CreateCheckoutSession(ctx context.Context, p CheckoutParams) (CheckoutSession, error) {
	form := url.Values{}
	if p.Subscription {
		form.Set("mode", "subscription")
	} else {
		form.Set("mode", "payment")
		form.Set("invoice_creation[enabled]", "true")
	}
	form.Set("customer", p.CustomerID)
	form.Set("client_reference_id", p.UserID)
	form.Set("line_items[0][price]", p.PriceID)
	form.Set("line_items[0][quantity]", "1")
	form.Set("success_url", p.SuccessURL)
	form.Set("cancel_url", p.CancelURL)
	for k, v := range p.Metadata {
		form.Set("metadata["+k+"]", v)
		if p.Subscription {
			form.Set("subscription_data[metadata]["+k+"]", v)
		} else {
			form.Set("payment_intent_data[metadata]["+k+"]", v)
		}
	}
	if p.AutomaticTax {
		// Stripe Tax needs a billing address to work out VAT or sales tax, and
		// the buyer or seller may add a VAT ID, which Stripe validates.
		form.Set("automatic_tax[enabled]", "true")
		form.Set("billing_address_collection", "required")
		form.Set("tax_id_collection[enabled]", "true")
		form.Set("customer_update[address]", "auto")
		form.Set("customer_update[name]", "auto")
	}
	var out CheckoutSession
	if err := c.do(ctx, http.MethodPost, "/checkout/sessions", form, "", &out); err != nil {
		return CheckoutSession{}, err
	}
	if out.ID == "" || out.URL == "" {
		return CheckoutSession{}, fmt.Errorf("stripe checkout session response is missing an id or url")
	}
	return out, nil
}

// GetCheckoutSession retrieves a session, for when the user returns before the webhook does.
func (c *Client) GetCheckoutSession(ctx context.Context, id string) (CheckoutSession, error) {
	var out CheckoutSession
	if err := c.do(ctx, http.MethodGet, "/checkout/sessions/"+url.PathEscape(id), nil, "", &out); err != nil {
		return CheckoutSession{}, err
	}
	return out, nil
}

// CreatePortalSession opens the Customer Portal for a customer.
func (c *Client) CreatePortalSession(ctx context.Context, customerID, returnURL string) (string, error) {
	form := url.Values{}
	form.Set("customer", customerID)
	form.Set("return_url", returnURL)
	var out struct {
		URL string `json:"url"`
	}
	if err := c.do(ctx, http.MethodPost, "/billing_portal/sessions", form, "", &out); err != nil {
		return "", err
	}
	if out.URL == "" {
		return "", fmt.Errorf("stripe portal session response has no url")
	}
	return out.URL, nil
}

// GetSubscription retrieves a subscription.
func (c *Client) GetSubscription(ctx context.Context, id string) (Subscription, error) {
	var out Subscription
	if err := c.do(ctx, http.MethodGet, "/subscriptions/"+url.PathEscape(id), nil, "", &out); err != nil {
		return Subscription{}, err
	}
	return out, nil
}

// CancelSubscription ends a subscription now, without a refund. One Stripe no
// longer has, or has already ended, is not an error.
func (c *Client) CancelSubscription(ctx context.Context, id string) error {
	err := c.do(ctx, http.MethodDelete, "/subscriptions/"+url.PathEscape(id), nil, "", nil)
	var refused *APIError
	if errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		return nil
	}
	return err
}

// InvoiceOfPayment returns the id of the invoice a payment settled, or "" when
// it settled none.
func (c *Client) InvoiceOfPayment(ctx context.Context, paymentIntent string) (string, error) {
	query := url.Values{"payment[type]": {"payment_intent"}, "payment[payment_intent]": {paymentIntent}, "limit": {"1"}}
	var page struct {
		Data []struct {
			Invoice string `json:"invoice"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/invoice_payments?"+query.Encode(), nil, "", &page); err != nil || len(page.Data) == 0 {
		return "", err
	}
	return page.Data[0].Invoice, nil
}

// ExistingInvoice is what a retry needs to know about an invoice that already exists.
type ExistingInvoice struct {
	ID       string
	Status   string // draft, open, paid, void or uncollectible
	HasLines bool
}

// FindInvoice looks through a customer's invoices for the one with this
// metadata. Stripe forgets idempotency keys after a day or so, so a retry has
// to look before it creates. An invoice that isn't void is preferred.
func (c *Client) FindInvoice(ctx context.Context, customerID string, metadata map[string]string) (found ExistingInvoice, ok bool, err error) {
	query := url.Values{"customer": {customerID}, "limit": {"100"}}
	for {
		var page struct {
			Data []struct {
				ID       string            `json:"id"`
				Status   string            `json:"status"`
				Metadata map[string]string `json:"metadata"`
				Lines    struct {
					Data []json.RawMessage `json:"data"`
				} `json:"lines"`
			} `json:"data"`
			HasMore bool `json:"has_more"`
		}
		if err := c.do(ctx, http.MethodGet, "/invoices?"+query.Encode(), nil, "", &page); err != nil {
			return ExistingInvoice{}, false, err
		}
		for _, in := range page.Data {
			matches := true
			for k, v := range metadata {
				matches = matches && in.Metadata[k] == v
			}
			if !matches {
				continue
			}
			found, ok = ExistingInvoice{ID: in.ID, Status: in.Status, HasLines: len(in.Lines.Data) > 0}, true
			if in.Status != "void" {
				return found, true, nil
			}
		}
		if !page.HasMore || len(page.Data) == 0 {
			return found, ok, nil
		}
		query.Set("starting_after", page.Data[len(page.Data)-1].ID)
	}
}

// CreateInvoice makes a draft invoice that the customer pays from an emailed
// link. Items are added with CreateInvoiceItem, then it is finalised and sent.
// Stripe returns the same invoice for a repeated idempotency key.
// CreateInvoice starts a draft invoice. autoTax asks Stripe Tax to work out tax on its items.
func (c *Client) CreateInvoice(ctx context.Context, customerID, currency string, daysUntilDue int, autoTax bool, metadata map[string]string, idempotencyKey string) (string, error) {
	form := url.Values{}
	form.Set("customer", customerID)
	form.Set("currency", currency)
	form.Set("collection_method", "send_invoice")
	form.Set("days_until_due", strconv.Itoa(daysUntilDue))
	form.Set("auto_advance", "false")
	if autoTax {
		form.Set("automatic_tax[enabled]", "true")
	}
	for k, v := range metadata {
		form.Set("metadata["+k+"]", v)
	}
	var out idResponse
	if err := c.do(ctx, http.MethodPost, "/invoices", form, idempotencyKey, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", fmt.Errorf("stripe invoice response has no id")
	}
	return out.ID, nil
}

// CreateInvoiceItem adds a one-off charge to a draft invoice. Amounts are in the smallest currency unit.
func (c *Client) CreateInvoiceItem(ctx context.Context, customerID, invoiceID string, amount int64, currency, description, idempotencyKey string) error {
	form := url.Values{}
	form.Set("customer", customerID)
	form.Set("invoice", invoiceID)
	form.Set("amount", strconv.FormatInt(amount, 10))
	form.Set("currency", currency)
	form.Set("description", description)
	return c.do(ctx, http.MethodPost, "/invoiceitems", form, idempotencyKey, nil)
}

// FinalizeInvoice locks a draft invoice so it can be sent.
func (c *Client) FinalizeInvoice(ctx context.Context, invoiceID, idempotencyKey string) error {
	return c.do(ctx, http.MethodPost, "/invoices/"+url.PathEscape(invoiceID)+"/finalize", nil, idempotencyKey, nil)
}

// SendInvoice emails the finalised invoice to the customer.
func (c *Client) SendInvoice(ctx context.Context, invoiceID, idempotencyKey string) error {
	return c.do(ctx, http.MethodPost, "/invoices/"+url.PathEscape(invoiceID)+"/send", nil, idempotencyKey, nil)
}

func (c *Client) do(ctx context.Context, method, path string, form url.Values, idempotencyKey string, out any) error {
	var body io.Reader
	if form != nil {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.secretKey)
	req.Header.Set("Accept", "application/json")
	if form != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	if idempotencyKey != "" {
		req.Header.Set("Idempotency-Key", idempotencyKey)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("stripe: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("stripe: %w", err)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{Status: resp.StatusCode, Body: string(raw)}
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("stripe: %w", err)
		}
	}
	return nil
}

// PayInvoiceOutOfBand marks a finalised invoice paid without charging the
// customer. Use it when the money was collected elsewhere, such as Escrow.com.
func (c *Client) PayInvoiceOutOfBand(ctx context.Context, invoiceID, idempotencyKey string) error {
	form := url.Values{}
	form.Set("paid_out_of_band", "true")
	return c.do(ctx, http.MethodPost, "/invoices/"+url.PathEscape(invoiceID)+"/pay", form, idempotencyKey, nil)
}
