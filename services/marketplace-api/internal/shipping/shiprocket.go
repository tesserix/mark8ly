package shipping

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/shopspring/decimal"
)

// ShiprocketCarrier owns one API user's session. Never share it between stores.
type ShiprocketCarrier struct {
	client                *http.Client
	base, email, password string
	simulated             bool
	mu                    sync.Mutex
	token                 string
	expires               time.Time
}

// NewShiprocketCarrier creates a dedicated live client for a single merchant.
// Deployment metadata cannot select this constructor during the development pilot.
func NewShiprocketCarrier(email, password string) (*ShiprocketCarrier, error) {
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email || strings.TrimSpace(password) == "" {
		return nil, ErrCarrierAuthentication
	}
	return newShiprocketCarrier(email, password, &http.Client{}, false), nil
}

func newShiprocketCarrier(email, password string, client *http.Client, simulated bool) *ShiprocketCarrier {
	base := "https://apiv2.shiprocket.in/v1/external"
	if simulated {
		base = "https://simulation.shiprocket.invalid/v1/external"
	}
	scoped := *client
	scoped.Timeout = 15 * time.Second
	scoped.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &ShiprocketCarrier{client: &scoped, base: base, email: email, password: password, simulated: simulated}
}

func (c *ShiprocketCarrier) ProviderName() string         { return "shiprocket" }
func (c *ShiprocketCarrier) SupportedCountries() []string { return []string{"IN"} }

var errRocketResponse = errors.New("shiprocket: request failed or invalid response")
var indiaPIN = regexp.MustCompile("^[1-9][0-9]{5}$")
var rocketAWB = regexp.MustCompile("^[A-Za-z0-9_-]{1,64}$")

func (c *ShiprocketCarrier) request(ctx context.Context, path, token string, body, out any) error {
	method := http.MethodGet
	var data io.Reader
	if body != nil {
		method = http.MethodPost
		encoded, err := json.Marshal(body)
		if err != nil {
			return errRocketResponse
		}
		data = bytes.NewReader(encoded)
	}
	r, err := http.NewRequestWithContext(ctx, method, c.base+path, data)
	if err != nil {
		return errRocketResponse
	}
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := c.client.Do(r)
	if err != nil {
		return errRocketResponse
	}
	defer resp.Body.Close()
	if resp.StatusCode == 401 || resp.StatusCode == 403 {
		return ErrCarrierAuthentication
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return errRocketResponse
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, (2<<20)+1))
	if err != nil || len(raw) > 2<<20 || json.Unmarshal(raw, out) != nil {
		return errRocketResponse
	}
	return nil
}

func (c *ShiprocketCarrier) login(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && time.Now().Before(c.expires) {
		return c.token, nil
	}
	var result struct{ Token string }
	if err := c.request(ctx, "/auth/login", "", map[string]string{"email": c.email, "password": c.password}, &result); err != nil {
		return "", err
	}
	if result.Token == "" || strings.ContainsAny(result.Token, " \r\n") {
		return "", ErrCarrierAuthentication
	}
	c.token, c.expires = result.Token, time.Now().Add(9*24*time.Hour)
	return result.Token, nil
}

func (c *ShiprocketCarrier) call(ctx context.Context, path string, body, out any) error {
	token, err := c.login(ctx)
	if err != nil {
		return err
	}
	err = c.request(ctx, path, token, body, out)
	if errors.Is(err, ErrCarrierAuthentication) {
		c.mu.Lock()
		if c.token == token {
			c.token = ""
		}
		c.mu.Unlock()
		// Only replay reads. A failed booking may already have incurred postage.
		if body == nil {
			token, err = c.login(ctx)
			if err == nil {
				err = c.request(ctx, path, token, nil, out)
			}
		}
	}
	return err
}

func rocketWeight(r RateRequest) (string, error) {
	if r.CurrencyCode != "INR" || r.FromAddress.CountryCode != "IN" || r.ToAddress.CountryCode != "IN" || !indiaPIN.MatchString(r.FromAddress.PostalCode) || !indiaPIN.MatchString(r.ToAddress.PostalCode) {
		return "", errors.New("shiprocket: domestic INR and two Indian PIN codes required")
	}
	total := decimal.Zero
	for _, it := range r.Items {
		if it.Quantity <= 0 || it.WeightGrams <= 0 {
			return "", errors.New("shiprocket: positive quantity and weight required")
		}
		total = total.Add(decimal.NewFromInt(int64(it.Quantity)).Mul(decimal.NewFromInt(int64(it.WeightGrams))))
	}
	if !total.IsPositive() {
		return "", errors.New("shiprocket: missing parcel")
	}
	return total.Shift(-3).StringFixed(3), nil
}

type rocketQuote struct {
	ID            int64           `json:"courier_company_id"`
	Name          string          `json:"courier_name"`
	Days          json.Number     `json:"estimated_delivery_days"`
	Price         decimal.Decimal `json:"rate"`
	Blocked       int
	International int `json:"is_international"`
}

func (c *ShiprocketCarrier) GetRates(ctx context.Context, r RateRequest) ([]Rate, error) {
	weight, err := rocketWeight(r)
	if err != nil {
		return nil, err
	}
	q := url.Values{"pickup_postcode": {r.FromAddress.PostalCode}, "delivery_postcode": {r.ToAddress.PostalCode}, "weight": {weight}, "cod": {"0"}}
	var result struct {
		Currency string
		Status   int
		Data     struct {
			Companies []rocketQuote `json:"available_courier_companies"`
		}
	}
	if err = c.call(ctx, "/courier/serviceability/?"+q.Encode(), nil, &result); err != nil {
		return nil, err
	}
	if result.Currency != "INR" || result.Status != 200 {
		return nil, errRocketResponse
	}
	var rates []Rate
	for _, x := range result.Data.Companies {
		if x.ID <= 0 || strings.TrimSpace(x.Name) == "" || !x.Price.IsPositive() || x.Blocked != 0 || x.International != 0 {
			continue
		}
		days, _ := strconv.Atoi(x.Days.String())
		rates = append(rates, Rate{CarrierID: strconv.FormatInt(x.ID, 10), Carrier: "shiprocket", Service: x.Name, Price: x.Price, CurrencyCode: "INR", EstimatedDays: max(0, days)})
	}
	if len(rates) == 0 {
		return nil, errors.New("shiprocket: no domestic service available")
	}
	return rates, nil
}
