// Package escrowcom calls the Escrow.com API (version 2017-09-01). Product Exit
// is the broker on every transaction: it creates the transaction with the
// buyer and seller as parties and its success fee as a broker_fee item. The
// buyer and seller agree, pay, and accept on Escrow.com's own site, so this
// package never handles payment details.
package escrowcom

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

// API base URLs. Sandbox accounts and data are separate from production.
const (
	ProductionAPI = "https://api.escrow.com/2017-09-01"
	SandboxAPI    = "https://api.escrow-sandbox.com/2017-09-01"
)

// Web hosts where parties view a transaction.
const (
	ProductionWeb = "https://my.escrow.com"
	SandboxWeb    = "https://my.escrow-sandbox.com"
)

// Limits Escrow.com enforces on transaction fields.
const (
	MaxReference   = 24
	maxDescription = 256
	maxItemTitle   = 200
	maxItemDesc    = 500
	minInspection  = 1
	maxInspection  = 30
)

// Fee payers for Escrow.com's own escrow fee (platform_settings.escrow_fee_payer).
const (
	FeePayerBuyer  = "buyer"
	FeePayerSeller = "seller"
	FeePayerSplit  = "split"
)

// ErrNotFound is a 404 from Escrow.com.
var ErrNotFound = errors.New("escrow.com: not found")

// Client is an Escrow.com API client. Auth is HTTP Basic with the platform
// account's email and an API key.
type Client struct {
	email  string
	apiKey string
	base   string
	http   *http.Client
}

// APIError is a non-2xx response from Escrow.com.
type APIError struct {
	Status int
	Body   string
}

func (e *APIError) Error() string { return fmt.Sprintf("escrow.com status %d", e.Status) }

// New builds a client. baseURL empty uses the production API.
func New(email, apiKey, baseURL string) *Client {
	base := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if base == "" {
		base = ProductionAPI
	}
	return &Client{
		email:  email,
		apiKey: apiKey,
		base:   base,
		http: &http.Client{
			Timeout: 20 * time.Second,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}
}

// WebBaseFor picks the site that matches an API base: sandbox for the sandbox
// API, production otherwise.
func WebBaseFor(apiBase string) string {
	if strings.Contains(strings.ToLower(apiBase), "escrow-sandbox.com") {
		return SandboxWeb
	}
	return ProductionWeb
}

// TransactionURL is the page where a party views a transaction on Escrow.com.
func TransactionURL(webBase, transactionID string) string {
	return strings.TrimRight(webBase, "/") + "/transaction.asp?TID=" + url.QueryEscape(transactionID)
}

// NewTransaction describes the sale of one product.
type NewTransaction struct {
	Reference       string // ours, at most 24 characters; GetByReference finds it again
	Description     string
	Currency        string // ISO 4217, e.g. USD
	BuyerEmail      string
	SellerEmail     string
	ItemTitle       string
	ItemDescription string
	AmountCents     int64
	BrokerFeeCents  int64 // Product Exit's success fee, paid by the seller; 0 for none
	InspectionDays  int   // clamped to Escrow.com's 1–30 days
	EscrowFeePayer  string
}

// Currency maps an ISO code to Escrow.com's code. ok is false for currencies
// Escrow.com does not take.
func Currency(iso string) (code string, ok bool) {
	switch strings.ToUpper(strings.TrimSpace(iso)) {
	case "USD":
		return "usd", true
	case "EUR":
		return "euro", true
	case "GBP":
		return "gbp", true
	case "AUD":
		return "aud", true
	case "CAD":
		return "cad", true
	}
	return "", false
}

type partyInput struct {
	Customer string `json:"customer"`
	Role     string `json:"role"`
}

type scheduleInput struct {
	Amount              string `json:"amount"`
	PayerCustomer       string `json:"payer_customer"`
	BeneficiaryCustomer string `json:"beneficiary_customer"`
}

type feeInput struct {
	Type          string      `json:"type"`
	PayerCustomer string      `json:"payer_customer"`
	Split         json.Number `json:"split"`
}

type itemInput struct {
	Reference        string          `json:"reference,omitempty"`
	ParentReference  string          `json:"parent_reference,omitempty"`
	Title            string          `json:"title"`
	Description      string          `json:"description"`
	Type             string          `json:"type"`
	InspectionPeriod int             `json:"inspection_period,omitempty"`
	Quantity         int             `json:"quantity,omitempty"`
	ShippingType     string          `json:"shipping_type,omitempty"`
	Schedule         []scheduleInput `json:"schedule"`
	Fees             []feeInput      `json:"fees,omitempty"`
}

type transactionInput struct {
	Parties     []partyInput `json:"parties"`
	Currency    string       `json:"currency"`
	Description string       `json:"description"`
	Reference   string       `json:"reference"`
	Items       []itemInput  `json:"items"`
}

// Body builds the create-transaction request. It is exported for tests.
func (t NewTransaction) Body() (any, error) {
	currency, ok := Currency(t.Currency)
	if !ok {
		return nil, fmt.Errorf("escrow.com does not support %s", t.Currency)
	}
	if t.AmountCents <= 0 || t.BrokerFeeCents < 0 || t.BrokerFeeCents >= t.AmountCents {
		return nil, errors.New("escrow.com: invalid amounts")
	}
	if t.Reference == "" || len(t.Reference) > MaxReference {
		return nil, errors.New("escrow.com: reference must be 1-24 characters")
	}
	days := min(max(t.InspectionDays, minInspection), maxInspection)

	var fees []feeInput
	switch t.EscrowFeePayer {
	case "", FeePayerBuyer:
		// Escrow.com charges the buyer the whole fee when no fee is sent.
	case FeePayerSeller:
		fees = []feeInput{{Type: "escrow", PayerCustomer: t.SellerEmail, Split: "1"}}
	case FeePayerSplit:
		fees = []feeInput{
			{Type: "escrow", PayerCustomer: t.BuyerEmail, Split: "0.5"},
			{Type: "escrow", PayerCustomer: t.SellerEmail, Split: "0.5"},
		}
	default:
		return nil, fmt.Errorf("escrow.com: unknown escrow fee payer %q", t.EscrowFeePayer)
	}

	items := []itemInput{{
		Reference:        "asset",
		Title:            truncate(t.ItemTitle, maxItemTitle),
		Description:      truncate(t.ItemDescription, maxItemDesc),
		Type:             "general_merchandise",
		InspectionPeriod: days * 86400,
		Quantity:         1,
		ShippingType:     "no_shipping",
		Schedule: []scheduleInput{{
			Amount: Amount(t.AmountCents), PayerCustomer: t.BuyerEmail, BeneficiaryCustomer: t.SellerEmail,
		}},
		Fees: fees,
	}}
	if t.BrokerFeeCents > 0 {
		// The seller pays the success fee out of the sale proceeds at release.
		items = append(items, itemInput{
			ParentReference: "asset",
			Title:           "Product Exit success fee",
			Description:     truncate("Marketplace success fee for "+t.ItemTitle, maxItemDesc),
			Type:            "broker_fee",
			Schedule: []scheduleInput{{
				Amount: Amount(t.BrokerFeeCents), PayerCustomer: t.SellerEmail, BeneficiaryCustomer: "me",
			}},
			Fees: fees, // Escrow.com wants the same fee schedule on every item
		})
	}
	return transactionInput{
		Parties: []partyInput{
			{Customer: "me", Role: "broker"},
			{Customer: t.BuyerEmail, Role: "buyer"},
			{Customer: t.SellerEmail, Role: "seller"},
		},
		Currency:    currency,
		Description: truncate(t.Description, maxDescription),
		Reference:   t.Reference,
		Items:       items,
	}, nil
}

// Create opens a transaction. Escrow.com emails the buyer and seller to agree.
func (c *Client) Create(ctx context.Context, t NewTransaction) (Transaction, error) {
	body, err := t.Body()
	if err != nil {
		return Transaction{}, err
	}
	var out Transaction
	if err := c.do(ctx, http.MethodPost, "/transaction", body, &out); err != nil {
		return Transaction{}, err
	}
	if out.ID == 0 {
		return Transaction{}, errors.New("escrow.com transaction response has no id")
	}
	return out, nil
}

// Get fetches a transaction by Escrow.com id.
func (c *Client) Get(ctx context.Context, id string) (Transaction, error) {
	var out Transaction
	err := c.do(ctx, http.MethodGet, "/transaction/"+url.PathEscape(id), nil, &out)
	return out, err
}

// GetByReference fetches a transaction by our reference. ErrNotFound if none.
func (c *Client) GetByReference(ctx context.Context, reference string) (Transaction, error) {
	var out Transaction
	err := c.do(ctx, http.MethodGet, "/transaction/reference/"+url.PathEscape(reference), nil, &out)
	return out, err
}

func (c *Client) do(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.SetBasicAuth(c.email, c.apiKey)
	req.Header.Set("Accept", "application/json")
	if in != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("escrow.com: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return fmt.Errorf("escrow.com: %w", err)
	}
	if resp.StatusCode == http.StatusNotFound {
		return ErrNotFound
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return &APIError{Status: resp.StatusCode, Body: string(raw)}
	}
	if out != nil && len(bytes.TrimSpace(raw)) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("escrow.com: %w", err)
		}
	}
	return nil
}

// Amount formats cents as Escrow.com's decimal string ("1000.00").
func Amount(cents int64) string {
	return fmt.Sprintf("%d.%02d", cents/100, cents%100)
}

// Cents is an amount Escrow.com sends as a string or a number, parsed to
// integer cents without going through a float.
type Cents int64

// UnmarshalJSON accepts "1000.00", 1000.00, 1000 and "1000.5".
func (c *Cents) UnmarshalJSON(b []byte) error {
	s := strings.Trim(strings.TrimSpace(string(b)), `"`)
	if s == "" || s == "null" {
		*c = 0
		return nil
	}
	v, err := ParseCents(s)
	if err != nil {
		return err
	}
	*c = Cents(v)
	return nil
}

// ParseCents parses a non-negative decimal with at most two fraction digits.
func ParseCents(s string) (int64, error) {
	whole, frac, _ := strings.Cut(s, ".")
	if whole == "" || len(frac) > 2 {
		return 0, fmt.Errorf("escrow.com: bad amount %q", s)
	}
	w, err := strconv.ParseInt(whole, 10, 64)
	if err != nil || w < 0 || w > (1<<62)/100 {
		return 0, fmt.Errorf("escrow.com: bad amount %q", s)
	}
	f := int64(0)
	if frac != "" {
		for len(frac) < 2 {
			frac += "0"
		}
		if f, err = strconv.ParseInt(frac, 10, 64); err != nil || f < 0 {
			return 0, fmt.Errorf("escrow.com: bad amount %q", s)
		}
	}
	return w*100 + f, nil
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}
