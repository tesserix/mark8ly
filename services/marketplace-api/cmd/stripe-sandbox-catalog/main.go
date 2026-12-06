// Command stripe-sandbox-catalog creates mark8ly's subscription Products and
// Prices in a Stripe SANDBOX from the compiled catalog (internal/billing/pricing),
// so checkout's lookup_key resolution works on a non-production stack.
//
// Production's catalog is published by the console (#303 retired the old
// bootstrap); this command refuses live keys and exists only for sandboxes.
//
// Idempotent: a price whose lookup_key already exists is left alone, and one
// whose amount differs is reported, never changed. Dry run unless -apply.
//
//	STRIPE_BILLING_SECRET_KEY=sk_test_... go run ./cmd/stripe-sandbox-catalog [-apply]
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"

	sdk "github.com/stripe/stripe-go/v82"

	"github.com/mark8ly/marketplace-api/internal/billing/pricing"
)

// Stripe's zero-decimal currencies: the catalog stores ×100 for every
// currency, so these divide back down at the Stripe boundary (see catalog.go).
var zeroDecimal = map[string]bool{
	"bif": true, "clp": true, "djf": true, "gnf": true, "jpy": true, "kmf": true, "krw": true,
	"mga": true, "pyg": true, "rwf": true, "ugx": true, "vnd": true, "vuv": true, "xaf": true,
	"xof": true, "xpf": true,
}

func stripeAmount(a pricing.Amount) int64 {
	if zeroDecimal[a.Currency] {
		return a.UnitAmountMinor / 100
	}
	return a.UnitAmountMinor
}

func interval(p pricing.Period) string {
	if p == pricing.PeriodAnnual {
		return string(sdk.PriceRecurringIntervalYear)
	}
	return string(sdk.PriceRecurringIntervalMonth)
}

func main() {
	apply := flag.Bool("apply", false, "create the missing products and prices (default: dry run)")
	flag.Parse()
	if err := run(context.Background(), os.Getenv("STRIPE_BILLING_SECRET_KEY"), *apply); err != nil {
		fmt.Fprintln(os.Stderr, "stripe-sandbox-catalog:", err)
		os.Exit(1)
	}
}

func checkKey(key string) error {
	if !strings.HasPrefix(key, "sk_test_") && !strings.HasPrefix(key, "rk_test_") {
		return errors.New("STRIPE_BILLING_SECRET_KEY must be a test-mode key (sk_test_/rk_test_); this command never touches live mode")
	}
	return nil
}

func run(ctx context.Context, key string, apply bool) error {
	if err := checkKey(key); err != nil {
		return err
	}
	sc := sdk.NewClient(key)

	products := map[pricing.Plan]string{}
	for p, err := range sc.V1Products.List(ctx, &sdk.ProductListParams{Active: sdk.Bool(true)}) {
		if err != nil {
			return fmt.Errorf("list products: %w", err)
		}
		if plan := p.Metadata["plan"]; plan != "" {
			products[pricing.Plan(plan)] = p.ID
		}
	}

	var created, existing, mismatched int
	for _, d := range pricing.AllDescriptors() {
		var found *sdk.Price
		for p, err := range sc.V1Prices.List(ctx, &sdk.PriceListParams{LookupKeys: []*string{sdk.String(d.LookupKey)}, Active: sdk.Bool(true)}) {
			if err != nil {
				return fmt.Errorf("look up %s: %w", d.LookupKey, err)
			}
			found = p
			break
		}
		if found != nil {
			existing++
			if string(found.Currency) != d.Currency || found.UnitAmount != stripeAmount(d.Baseline) {
				mismatched++
				fmt.Printf("MISMATCH %s: Stripe has %d %s, catalog says %d %s (left alone)\n",
					d.LookupKey, found.UnitAmount, found.Currency, stripeAmount(d.Baseline), d.Currency)
			}
			continue
		}

		fmt.Printf("create   %s  %s %d/%s (+%d currency options)\n",
			d.LookupKey, d.Currency, stripeAmount(d.Baseline), interval(d.Period), len(d.Options)-1)
		created++
		if !apply {
			continue
		}

		productID := products[d.Plan]
		if productID == "" {
			p, err := sc.V1Products.Create(ctx, &sdk.ProductCreateParams{
				Name:     sdk.String("mark8ly " + strings.ToUpper(string(d.Plan[:1])) + string(d.Plan[1:])),
				Metadata: map[string]string{"plan": string(d.Plan)},
			})
			if err != nil {
				return fmt.Errorf("create product %s: %w", d.Plan, err)
			}
			productID = p.ID
			products[d.Plan] = productID
		}
		if _, err := sc.V1Prices.Create(ctx, priceParams(d, productID)); err != nil {
			return fmt.Errorf("create price %s: %w", d.LookupKey, err)
		}
	}

	verb := "would create"
	if apply {
		verb = "created"
	}
	fmt.Printf("\n%s %d, already present %d, amount mismatches %d (of %d)\n",
		verb, created, existing, mismatched, len(pricing.AllDescriptors()))
	if mismatched > 0 {
		return fmt.Errorf("%d prices differ from the catalog; Stripe prices are immutable, so archive them in the dashboard and re-run", mismatched)
	}
	return nil
}

func priceParams(d pricing.PriceDescriptor, productID string) *sdk.PriceCreateParams {
	params := &sdk.PriceCreateParams{
		Product:    sdk.String(productID),
		Currency:   sdk.String(d.Currency),
		UnitAmount: sdk.Int64(stripeAmount(d.Baseline)),
		LookupKey:  sdk.String(d.LookupKey),
		Recurring:  &sdk.PriceCreateRecurringParams{Interval: sdk.String(interval(d.Period))},
		Metadata:   map[string]string{"plan": string(d.Plan), "period": string(d.Period), "tier": string(d.Tier)},
	}
	if d.Baseline.TaxBehavior != "" {
		params.TaxBehavior = sdk.String(d.Baseline.TaxBehavior)
	}
	curs := make([]string, 0, len(d.Options))
	for c := range d.Options {
		if c != d.Currency {
			curs = append(curs, c)
		}
	}
	sort.Strings(curs)
	if len(curs) > 0 {
		params.CurrencyOptions = map[string]*sdk.PriceCreateCurrencyOptionsParams{}
		for _, c := range curs {
			o := &sdk.PriceCreateCurrencyOptionsParams{UnitAmount: sdk.Int64(stripeAmount(d.Options[c]))}
			if t := d.Options[c].TaxBehavior; t != "" {
				o.TaxBehavior = sdk.String(t)
			}
			params.CurrencyOptions[c] = o
		}
	}
	return params
}
