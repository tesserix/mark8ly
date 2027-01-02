"use client";

// apps/storefront/app/checkout/page.tsx
//
// Checkout page. Reads items from CartProvider, collects shipping
// address, fetches shipping rates + payment methods, and submits
// the order via the extended checkout endpoint. On success redirects
// to /orders/[id].

import { checkoutEstimate } from "@/lib/checkout/estimate";
import { regionLabel } from "@/lib/checkout/region-label";
import { taxRowLabel } from "@/lib/tax-label";
import { deliveryNote, isFreeRate, isOwnDelivery, prettyCarrier, rateEstimate, rateLabel } from "@/lib/shipping-display";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useRouter } from "next/navigation";
import { ProductImage } from "@/components/ProductImage";
import Link from "next/link";
import { HoldCountdown } from "@/components/HoldCountdown";
import { useCart } from "@/components/CartProvider";
import { ORDERS_PAUSED_MESSAGE, OrdersPausedNotice, useOrdersAccepting } from "@/components/OrdersPausedNotice";
import { StorefrontNav } from "@/components/StorefrontNav";
import { SelectMenu } from "@/components/forms/SelectMenu";
import type { State } from "@/lib/api/platform-api";
import { toast } from "@/lib/toast";
import { isIndia, normalizeInPhone } from "@/lib/checkout/phone";
import { FIELD_INPUT_ID, addressFieldErrors, emailError, readyForRates, type AddressField } from "@/lib/checkout/address-errors";
import {
  isEmbeddedProvider,
  openEmbeddedCheckout,
} from "@/lib/payments/launch";
import { CouponInput } from "@/components/checkout/CouponInput";
import { GiftCardInput } from "@/components/checkout/GiftCardInput";
import { LoyaltyRedemption } from "@/components/checkout/LoyaltyRedemption";
import {
  fetchPaymentMethods,
  fetchShippingOptions,
  fetchShippingRates,
  fetchTaxPreview,
  submitCheckout,
  isOutOfStock,
  isNotAcceptingOrders,
  isMaintenance,
  isAccountBlocked,
  type PaymentMethod,
  type ShippingOption,
  type ShippingRate,
  type CheckoutBody,
  type CheckoutItemBody,
  type CheckoutAddressBody,
} from "@/lib/api/checkout-api";
import { fallbackParcelWeight } from "@/lib/checkout/parcel-weight";
import { lineKey } from "@/lib/cart";
import { useStore } from "@/components/StoreProvider";
import { toCheckoutPersonalisation } from "@/lib/personalisation";
import {
  PersonalisationSummary,
  hasExpiredUpload,
} from "@/components/personalisation/PersonalisationSummary";
import { usePersonalisationPreviews } from "@/components/personalisation/usePersonalisationPreviews";
import { moneyLocale } from "@/lib/money-locale";

// ---------------------------------------------------------------------------
// Address form state
// ---------------------------------------------------------------------------

interface AddressFields {
  name: string;
  line1: string;
  line2: string;
  city: string;
  region: string;
  postal_code: string;
  country_code: string;
  phone: string;
}

interface SavedAddress {
  id: string;
  label?: string;
  name?: string;
  line1: string;
  line2?: string;
  city?: string;
  region?: string;
  postal_code?: string;
  country_code: string;
  phone?: string;
  is_default?: boolean;
}

const EMPTY_ADDRESS: AddressFields = {
  name: "",
  line1: "",
  line2: "",
  city: "",
  region: "",
  postal_code: "",
  country_code: "",
  phone: "",
};

// Returns human-readable reasons the shipping address can't be used yet,
// ordered to match how the fields appear in the form. An empty list means
// the address is ready. Callers that only need a yes/no use isAddressFilled,
// which is derived from this so there's a single source of truth for the
// rules and the messages the buyer sees.
function getAddressBlockers(a: AddressFields): string[] {
  // Single source of truth: the inline field errors, in page order. First and
  // last are kept apart so a carrier never needs a padded "Mahesh Mahesh".
  return Object.values(addressFieldErrors(a));
}

function isAddressFilled(a: AddressFields): boolean {
  return getAddressBlockers(a).length === 0;
}

function toCheckoutAddress(a: AddressFields): CheckoutAddressBody {
  return {
    name: a.name.trim(),
    line1: a.line1.trim(),
    line2: a.line2.trim() || undefined,
    city: a.city.trim(),
    region: a.region.trim() || undefined,
    postal_code: a.postal_code.trim() || undefined,
    country_code: a.country_code.trim().toUpperCase(),
    // Send the normalized 10-digit form for IN — Delhivery's
    // shipment-create rejects a "+91 " prefixed number.
    phone:
      (isIndia(a.country_code)
        ? normalizeInPhone(a.phone)
        : a.phone.trim()) || undefined,
  };
}

// ---------------------------------------------------------------------------
// Price formatting
// ---------------------------------------------------------------------------

function formatPrice(amount: number, currencyCode: string): string {
  try {
    return new Intl.NumberFormat(moneyLocale(currencyCode), {
      style: "currency",
      currency: currencyCode,
    }).format(amount);
  } catch {
    return `${currencyCode} ${amount.toFixed(2)}`;
  }
}

// ---------------------------------------------------------------------------
// Checkout page
// ---------------------------------------------------------------------------

export default function CheckoutPage() {
  const router = useRouter();
  const { storeSlug, items, subtotal, count, clear, holdExpiresAt } = useCart();
  const { name: storeName } = useStore();
  const accepting = useOrdersAccepting(storeSlug);
  // Re-signed on render: the URLs are short-lived and uncacheable, so the
  // review shows the buyer their own artwork rather than a dead link
  // (#966). One request for the whole order summary.
  const previews = usePersonalisationPreviews(storeSlug, items);
  // A line whose upload was swept cannot be bought. The server rejects
  // the whole cart for one of them, so stopping here is kinder than
  // letting someone reach a payment that cannot succeed.
  const expiredLines = items.filter((i) => hasExpiredUpload(i.personalisation, previews)).length;
  const currencyCode = items[0]?.currencyCode ?? "USD";

  // Form state
  const [address, setAddress] = useState<AddressFields>(EMPTY_ADDRESS);
  const [email, setEmail] = useState("");
  const [marketingOptIn, setMarketingOptIn] = useState(false);
  const [customerName, setCustomerName] = useState("");

  // Async state
  const [paymentMethods, setPaymentMethods] = useState<PaymentMethod[]>([]);
  const [shippingRates, setShippingRates] = useState<ShippingRate[]>([]);
  const [shippingOptions, setShippingOptions] = useState<ShippingOption[]>([]);
  // Weight to assume for items whose product carries none. Store-configured
  // (migration 000120), defaulting to the 500g checkout used to inline.
  const visibleOptions = shippingOptions.filter(o => !["easyship", "shippit"].includes(o.carrier));
  const fallbackWeightGrams = fallbackParcelWeight(shippingOptions);
  const [selectedShipping, setSelectedShipping] = useState<string>("");
  const [selectedProvider, setSelectedProvider] = useState<string>("");
  const [loadingRates, setLoadingRates] = useState(false);
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  // "Save this address to my profile" prompt. Shown only when the
  // current form address doesn't match any of the customer's saved
  // addresses (exact-compare on line1 + postal_code + country).
  const [savedAddresses, setSavedAddresses] = useState<SavedAddress[]>([]);
  const [saveAddress, setSaveAddress] = useState(false);
  const [saveAddressLabel, setSaveAddressLabel] = useState<"Home" | "Office" | "Other">("Home");

  // Coupon state
  const [couponCode, setCouponCode] = useState<string | null>(null);
  const [couponDiscount, setCouponDiscount] = useState(0);
  const [couponFreeShipping, setCouponFreeShipping] = useState(false);

  // Gift card state
  const [giftCardCode, setGiftCardCode] = useState<string | null>(null);
  const [giftCardAmount, setGiftCardAmount] = useState(0);

  // Loyalty points state — populated via /api/checkout/loyalty/init once
  // an email is entered. `loyaltyBalance > 0` gates the redemption toggle.
  const [redeemPoints, setRedeemPoints] = useState<number | null>(null);
  const [loyaltyBalance, setLoyaltyBalance] = useState(0);
  const [loyaltyPointsValue, setLoyaltyPointsValue] = useState("0.00");
  const [loyaltyPointsCurrency, setLoyaltyPointsCurrency] = useState("points");
  const [loyaltyMinRedeem, setLoyaltyMinRedeem] = useState(100);

  // Tax preview state. Fetched from /tax-preview whenever the buyer's
  // shipping address + items + shipping_total are all known. Same
  // calculator runs at order-submit time, so the number here is what
  // they'll be charged.
  const [taxTotal, setTaxTotal] = useState<number | null>(null);
  const [taxInclusive, setTaxInclusive] = useState(false);
  const [taxLoading, setTaxLoading] = useState(false);

  // Computed totals
  const selectedRate = shippingRates.find((r) => r.service === selectedShipping);
  const shippingTotal = selectedRate ? Number.parseFloat(selectedRate.price) : 0;
  const loyaltyDiscount = redeemPoints ? redeemPoints * parseFloat(loyaltyPointsValue) : 0;
  const { total, giftCardDeduction } = checkoutEstimate(
    subtotal + (couponFreeShipping ? 0 : shippingTotal) - couponDiscount - loyaltyDiscount,
    taxTotal,
    giftCardAmount,
    taxLoading,
    taxInclusive,
  );

  // Every reason "Place order" can't proceed, in the order the buyer would
  // work down the page. Rendered under the button so a disabled state always
  // explains itself (e.g. a missing last name) instead of silently blocking.
  const submitBlockers: string[] = [];
  if (items.length === 0) submitBlockers.push("Add an item to your cart");
  const emailProblem = emailError(email);
  if (emailProblem) submitBlockers.push(emailProblem);
  submitBlockers.push(...getAddressBlockers(address));
  if (selectedShipping === "") submitBlockers.push("Choose a shipping method");
  if (total === null) submitBlockers.push("Updating tax and order total…");
  if (selectedProvider === "") submitBlockers.push("Choose a payment method");
  // An upload swept at 72h (#966). Checkout would reject the whole cart
  // for one of these, so catching it here turns a failed payment into a
  // sentence the buyer can act on. The per-line detail is in the order
  // summary beside the affected item; this is the pointer to it.
  if (expiredLines > 0) {
    submitBlockers.push(
      expiredLines === 1
        ? "Re-upload the photo for the item marked in your order summary"
        : `Re-upload the photos for the ${expiredLines} items marked in your order summary`,
    );
  }
  const canSubmit = submitBlockers.length === 0 && !submitting && accepting;
  // Problems that belong to a field are shown under that field; these are the rest.
  const fieldBlockers = new Set([...(emailProblem ? [emailProblem] : []), ...getAddressBlockers(address)]);
  const otherBlockers = submitBlockers.filter((b) => !fieldBlockers.has(b));
  const [attempted, setAttempted] = useState(false);
  const [emailTouched, setEmailTouched] = useState(false);
  const showEmailError = !!emailProblem && (attempted || emailTouched);
  const onPlaceOrder = () => {
    if (canSubmit) return void handleSubmit();
    setAttempted(true);
    // Take the buyer to the first field that needs them.
    const errs = addressFieldErrors(address);
    const first = emailProblem
      ? "email"
      : (Object.keys(errs) as AddressField[]).map((f) => FIELD_INPUT_ID[f])[0];
    if (first) {
      const el = document.getElementById(first);
      el?.scrollIntoView({ behavior: "smooth", block: "center" });
      el?.focus({ preventScroll: true });
    }
  };

  // Fetch payment methods on mount
  useEffect(() => {
    let cancelled = false;
    fetchPaymentMethods(storeSlug).then((methods) => {
      if (!cancelled) {
        setPaymentMethods(methods);
        // Pre-select the merchant's preferred gateway. The API returns methods
        // ordered by the country's payment_providers array, so methods[0] is
        // the intended default (Razorpay in India) and the rest — render
        // beneath it as options the buyer can pick instead.
        // Previously this only auto-selected when exactly one method existed,
        // which left every multi-gateway store starting on "Choose a payment
        // method" — an extra required click for the option we already know we
        // want. Deliberately reads position rather than naming a provider, so
        // changing the default stays a migration and not a deploy.
        if (methods.length > 0) setSelectedProvider(methods[0]!.provider);
      }
    });
    // Also pull the merchant's configured carrier list so we can render
    // a helpful fallback when the address is outside any shipping zone.
    fetchShippingOptions(storeSlug).then((opts) => {
      if (!cancelled) setShippingOptions(opts);
    });
    // And the customer's saved address book — if the typed address is
    // new, we prompt the customer to save it after submit.
    fetch("/api/account/addresses", { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then((body: { data: SavedAddress[] } | null) => {
        if (!cancelled && body?.data) setSavedAddresses(body.data);
      })
      .catch(() => { /* not signed in — ignore */ });
    // Pre-populate Contact (email + full name) from the customer's
    // profile so returning buyers don't retype it. Only sets the field
    // when it's still empty so a guest checkout flow that types an
    // email first isn't overwritten.
    fetch("/api/account/profile", { cache: "no-store" })
      .then((r) => (r.ok ? r.json() : null))
      .then(
        (body: {
          data?: {
            email?: string;
            first_name?: string;
            last_name?: string;
          };
        } | null) => {
          if (cancelled || !body?.data) return;
          setEmail((prev) => prev || (body.data?.email ?? ""));
          const full = [body.data.first_name, body.data.last_name]
            .filter((s): s is string => Boolean(s && s.trim()))
            .join(" ");
          if (full) setCustomerName((prev) => prev || full);
        },
      )
      .catch(() => { /* not signed in — ignore */ });
    return () => { cancelled = true; };
  }, [storeSlug]);

  // Unique destinations the merchant ships to, derived from the loaded
  // shipping_options. Used both to populate the country dropdown and
  // to lock it when the merchant only ships to one country (the typical
  // case in v1 — `australia-store` ships to AU only).
  const shipsToCountries = useMemo(() => {
    const set = new Set<string>();
    for (const o of shippingOptions) {
      for (const c of o.supported_countries) set.add(c);
    }
    return Array.from(set);
  }, [shippingOptions]);

  // Pre-populate the buyer's country from the store's single shipping
  // destination — saves a tap and avoids the "Sorry, we don't ship to
  // <wrong country>" dead-end on an empty form.
  useEffect(() => {
    if (
      shipsToCountries.length === 1 &&
      shipsToCountries[0] &&
      !address.country_code
    ) {
      setAddress((prev) => ({ ...prev, country_code: shipsToCountries[0]! }));
    }
    // address.country_code is a real dependency and is now listed. It
    // costs one extra evaluation after the country is set, which the
    // `!address.country_code` guard above turns into a no-op — so this
    // cannot loop, and the suppression was hiding a true statement
    // rather than protecting anything (#1000).
  }, [shipsToCountries, address.country_code]);

  // Derive whether the current address is already in the book.
  const addressKey = (line1: string, postal: string, country: string): string =>
    `${line1.trim().toLowerCase()}|${postal.trim()}|${country.trim().toUpperCase()}`;
  const currentKey = addressKey(address.line1, address.postal_code, address.country_code);
  const addressAlreadySaved = savedAddresses.some(
    (a) => addressKey(a.line1, a.postal_code ?? "", a.country_code) === currentKey,
  );
  const canOfferSave =
    !addressAlreadySaved &&
    isAddressFilled(address) &&
    savedAddresses.length < 5;

  // A change to contact details alone must not discard the chosen service.
  const readyToQuote = isAddressFilled(address) && readyForRates(address) && items.length > 0;
  const [quoteAttempt, setQuoteAttempt] = useState(0);
  const destination = useMemo(() => ({
    line1: address.line1.trim(),
    city: address.city.trim(),
    region: address.region.trim() || undefined,
    postal_code: address.postal_code.trim() || undefined,
    country_code: address.country_code.trim().toUpperCase(),
  }), [address.line1, address.city, address.region, address.postal_code, address.country_code]);

  const fetchRates = useCallback(async (signal: AbortSignal) => {
    const rates = await fetchShippingRates(storeSlug, {
      items: items.map((i) => ({
        product_id: i.productId,
        variant_id: i.variantId,
        quantity: i.qty,
        // Real weight + dims from the variant the buyer selected.
        // Server falls back to default envelope when these are 0/missing.
        weight_grams:
          i.weightGrams && i.weightGrams > 0 ? i.weightGrams : fallbackWeightGrams,
        length_cm: i.lengthCm,
        width_cm: i.widthCm,
        height_cm: i.heightCm,
      })),
      ship_to: destination,
    });
    if (signal.aborted) return;
    setShippingRates(rates);
    if (rates.length === 1 || rates[0]?.tier) setSelectedShipping(rates[0]!.service);
    setLoadingRates(false);
    // fallbackWeightGrams is derived from shippingOptions, which loads
    // asynchronously after mount. Without it here, fetchRates kept the
    // value computed from an empty options list and quoted every rate
    // against the wrong parcel weight — the exact cost the "that is a
    // guess, and a wrong one costs you the difference on every order"
    // comment above warns about. Including it re-creates fetchRates when
    // the options land, and the debounced effect below re-quotes.
  }, [destination, items, storeSlug, fallbackWeightGrams]);

  useEffect(() => {
    setSelectedShipping("");
    setShippingRates((current) => current.length ? [] : current);
    setLoadingRates(readyToQuote);
    if (readyToQuote) {
      const controller = new AbortController();
      const timer = setTimeout(() => fetchRates(controller.signal), 400);
      return () => {
        controller.abort();
        clearTimeout(timer);
      };
    }
  }, [readyToQuote, fetchRates, quoteAttempt]);

  // Fetch a tax preview whenever the buyer's address + items + selected
  // shipping rate are known. Re-runs on shippingTotal change so the GST
  // line tracks the rate they pick. Debounced so we don't hammer the
  // backend while they're typing the address.
  useEffect(() => {
    if (!isAddressFilled(address) || items.length === 0) {
      setTaxTotal(null);
      return;
    }
    let cancelled = false;
    setTaxLoading(true);
    const timer = setTimeout(async () => {
      const checkoutItems: CheckoutItemBody[] = items.map((i) => ({
        product_id: i.productId,
        variant_id: i.variantId,
        title_snapshot: i.title,
        sku_snapshot: i.variantId,
        unit_price: i.priceAmount,
        quantity: i.qty,
        line_total: (Number.parseFloat(i.priceAmount) * i.qty).toFixed(2),
        currency_code: i.currencyCode,
        image_url: i.imageUrl,
        tax_code: i.taxCode,
        tax_rate_override: i.taxRateOverride,
        tax_category: i.taxCategory,
        personalisation: toCheckoutPersonalisation(i.personalisation),
      }));
      const result = await fetchTaxPreview(storeSlug, {
        items: checkoutItems,
        shipping_address: toCheckoutAddress(address),
        subtotal: subtotal.toFixed(2),
        shipping_total: (couponFreeShipping ? 0 : shippingTotal).toFixed(2),
        discount_total: (couponDiscount + loyaltyDiscount).toFixed(2),
      });
      if (cancelled) return;
      if (result) {
        const parsed = Number.parseFloat(result.tax_total);
        setTaxTotal(Number.isFinite(parsed) ? parsed : 0);
        setTaxInclusive(result.tax_inclusive === true);
      } else {
        setTaxTotal(null);
      }
      setTaxLoading(false);
    }, 500);
    return () => {
      cancelled = true;
      clearTimeout(timer);
      setTaxLoading(false);
    };
  }, [address, items, shippingTotal, couponFreeShipping, couponDiscount, loyaltyDiscount, storeSlug, subtotal]);

  // Fetch loyalty program + balance when email is entered. Debounced so we
  // don't hammer the API while the user is still typing. Clears redemption
  // state when the email becomes invalid or the customer isn't enrolled.
  useEffect(() => {
    const trimmed = email.trim();
    if (!trimmed || !trimmed.includes("@")) {
      setLoyaltyBalance(0);
      setRedeemPoints(null);
      return;
    }
    let cancelled = false;
    const timer = setTimeout(async () => {
      try {
        // The route reads the buyer from their session; the typed email only
        // decides when to re-check.
        const qs = new URLSearchParams({ store: storeSlug }).toString();
        const res = await fetch(`/api/checkout/loyalty/init?${qs}`, {
          cache: "no-store",
        });
        if (!res.ok || cancelled) return;
        const body = (await res.json()) as {
          program: {
            is_active: boolean;
            points_value: string;
            points_currency: string;
            min_redeem_points: number;
          } | null;
          customer: { points_balance: number } | null;
        };
        if (cancelled) return;
        if (!body.program || !body.program.is_active || !body.customer) {
          setLoyaltyBalance(0);
          setRedeemPoints(null);
          return;
        }
        setLoyaltyPointsValue(body.program.points_value);
        setLoyaltyPointsCurrency(body.program.points_currency);
        setLoyaltyMinRedeem(body.program.min_redeem_points);
        setLoyaltyBalance(body.customer.points_balance);
      } catch {
        if (!cancelled) {
          setLoyaltyBalance(0);
          setRedeemPoints(null);
        }
      }
    }, 500);
    return () => {
      cancelled = true;
      clearTimeout(timer);
    };
  }, [email, storeSlug]);

  // Submit checkout
  const handleSubmit = async () => {
    if (!canSubmit) return;
    setSubmitting(true);
    setError(null);

    const checkoutItems: CheckoutItemBody[] = items.map((i) => ({
      product_id: i.productId,
      variant_id: i.variantId,
      title_snapshot: i.title,
      sku_snapshot: i.variantId,
      unit_price: i.priceAmount,
      quantity: i.qty,
      line_total: (Number.parseFloat(i.priceAmount) * i.qty).toFixed(2),
      currency_code: i.currencyCode,
      image_url: i.imageUrl,
      tax_code: i.taxCode,
      tax_rate_override: i.taxRateOverride,
      tax_category: i.taxCategory,
      // Without this the server sees no answers and correctly reports a
      // required field as missing, making the product unbuyable (#966).
      personalisation: toCheckoutPersonalisation(i.personalisation),
    }));

    const body: CheckoutBody = {
      idempotency_key: crypto.randomUUID(),
      customer_email: email.trim(),
      marketing_opt_in: marketingOptIn || undefined,
      customer_name: customerName.trim() || undefined,
      items: checkoutItems,
      shipping_address: toCheckoutAddress(address),
      shipping_service: selectedShipping,
      payment_provider: selectedProvider,
      subtotal: subtotal.toFixed(2),
      coupon_code: couponCode ?? undefined,
      gift_card_code: giftCardCode ?? undefined,
      redeem_points: redeemPoints ?? undefined,
    };

    const result = await submitCheckout(storeSlug, body);

    // Someone else took the stock while this buyer was checking out
    // (#230/#232). This is not a site fault and must not read as one: the
    // shopper can remove that line and try again. Before this, every
    // non-2xx collapsed into "something went wrong", which told them
    // nothing and looked like the store was broken.
    if (isOutOfStock(result)) {
      const item = result.variantId
        ? items.find((i) => i.variantId === result.variantId)
        : undefined;
      const named = item ? `"${item.title}"` : "One of your items";
      setError(
        `${named} just sold out while you were checking out. Remove it from your cart to continue — your card was not charged.`,
      );
      setSubmitting(false);
      return;
    }

    if (isAccountBlocked(result)) {
      setError(result.message);
      setSubmitting(false);
      return;
    }

    if (isMaintenance(result)) {
      setError(`${result.message} Your cart is saved and you have not been charged.`);
      setSubmitting(false);
      return;
    }

    if (isNotAcceptingOrders(result)) {
      setError(ORDERS_PAUSED_MESSAGE);
      setSubmitting(false);
      return;
    }

    if (!result) {
      setError("Something went wrong placing your order. Please try again.");
      setSubmitting(false);
      return;
    }

    // Safety net: every checkout response must give us a way to actually
    // collect payment. Hosted providers (Stripe) ship a redirect URL;
    // embedded providers (Razorpay) ship a payment_token + a known
    // client integration. Without one of those, the buyer has nowhere to
    // pay — bail out before clearing the cart so the merchant doesn't
    // end up with an unpaid "completed" order.
    const hasRedirect =
      typeof result.payment_redirect_url === "string" &&
      result.payment_redirect_url.length > 0;
    const hasEmbeddedPath =
      isEmbeddedProvider(result.provider) &&
      typeof result.payment_token === "string" &&
      result.payment_token.length > 0;
    if (!hasRedirect && !hasEmbeddedPath) {
      setError(
        "We couldn't start the payment for this order. Please contact the store — your card was not charged.",
      );
      setSubmitting(false);
      return;
    }

    // Hosted checkout (Stripe): redirect immediately and let the
    // provider's success_url bring the buyer back to /orders/[id]. Don't
    // clear the cart yet — if the buyer cancels mid-flow the items
    // should still be there. The webhook flips payment_status to paid.
    if (hasRedirect) {
      toast({
        title: `Order ${result.order_number} reserved`,
        description: "Redirecting to secure payment…",
        tone: "success",
      });
      if (typeof window !== "undefined") {
        window.location.assign(result.payment_redirect_url!);
      }
      return;
    }

    // Stash everything the order page needs to re-open the payment widget
    // before clearing the cart. Keyed by order id so a customer juggling
    // two checkouts in different tabs doesn't cross streams. This is the
    // fallback the "Pay now" button reads if the buyer dismisses the sheet
    // we're about to open below.
    const grandTotal = (
      subtotal +
      Number.parseFloat(result.shipping_total ?? "0") +
      (result.tax_inclusive ? 0 : Number.parseFloat(result.tax_total ?? "0")) -
      Number.parseFloat(result.discount_total ?? "0") -
      Number.parseFloat(result.gift_card_applied ?? "0")
    ).toFixed(2);
    const pm = paymentMethods.find((p) => p.provider === result.provider);
    const pending = {
      orderId: result.order_id,
      provider: result.provider,
      paymentToken: result.payment_token,
      publicKey: pm?.public_key ?? "",
      amount: grandTotal,
      currencyCode: items[0]?.currencyCode ?? "INR",
      // An embedded SDK selects sandbox vs production from the gateway mode
      // rather than from a key prefix, so the retry path on /orders/[id]
      // needs it stashed alongside the token.
      mode: pm?.mode,
      customerName: customerName.trim() || undefined,
      customerEmail: email.trim() || undefined,
    };
    if (typeof window !== "undefined") {
      try {
        sessionStorage.setItem(
          `mark8ly.pendingPayment.${result.order_id}`,
          JSON.stringify(pending),
        );
      } catch {
        // sessionStorage may be unavailable in incognito; fall through.
      }
    }

    // If the customer asked to save this shipping address, do that
    // best-effort — failures shouldn't block the order from completing.
    if (saveAddress) {
      try {
        await fetch("/api/account/addresses", {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({
            label: saveAddressLabel,
            name: address.name,
            line1: address.line1,
            line2: address.line2 || undefined,
            city: address.city,
            region: address.region || undefined,
            postal_code: address.postal_code || undefined,
            country_code: address.country_code,
          }),
        });
      } catch {
        // ignore — user can still save the address from /account/addresses
      }
    }

    // Order is reserved server-side; empty the cart now (matches hosted
    // checkout, where the redirect leaves an empty cart behind too).
    clear();

    // Open the payment sheet right away — one click from "Place order" to
    // paying, no intermediate "Pay now". On success the server has already
    // verified/confirmed the payment and we land on the order page in its paid
    // state; if the buyer dismisses the sheet or it errors, we still route to
    // the order page where the stashed context powers the "Pay now" retry, so
    // nobody is left with an unpayable reserved order.
    const orderPath = `/orders/${result.order_id}`;
    await openEmbeddedCheckout(
      result.provider,
      {
        orderId: result.order_id,
        paymentToken: pending.paymentToken ?? "",
        publicKey: pending.publicKey,
        amount: pending.amount,
        currencyCode: pending.currencyCode,
        storeName: storeName ?? "",
        mode: pending.mode,
        customerName: pending.customerName,
        customerEmail: pending.customerEmail,
      },
      {
        onSuccess: () => {
          if (typeof window !== "undefined") {
            sessionStorage.removeItem(
              `mark8ly.pendingPayment.${result.order_id}`,
            );
          }
          toast({
            title: "Payment received",
            description: "Your order is confirmed.",
            tone: "success",
          });
          router.push(orderPath);
        },
        onDismiss: () => {
          toast({
            title: "Payment not finished",
            description: `Order ${result.order_number} is reserved. Complete payment to confirm it.`,
            tone: "warn",
          });
          router.push(orderPath);
        },
        onError: (message) => {
          toast({
            title: "Couldn't complete payment",
            description: message,
            tone: "error",
          });
          router.push(orderPath);
        },
      },
    );
  };

  if (items.length === 0 && !submitting) {
    return (
      <main id="main" className="min-h-screen bg-[color:var(--storefront-background,var(--paper-200))]">
        {/* The nav sets its own max-width and gutters (matches home,
            products, cart, etc). The narrower max-w-3xl is only for the
            checkout content below. */}
        <StorefrontNav />
        <div className="mx-auto max-w-3xl px-6 pb-8 sm:px-8">
          <h1 className="font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-3xl text-[color:var(--storefront-text,var(--ink-900))]">
            Checkout
          </h1>
          <div className="mt-12 text-center">
            <p className="text-lg text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
              Your cart is empty.
            </p>
            <Link
              href="/products"
              className="mt-4 inline-block text-sm font-semibold text-[color:var(--storefront-accent,var(--moss-700))] transition-opacity hover:opacity-80 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
            >
              Continue shopping
            </Link>
          </div>
        </div>
      </main>
    );
  }

  return (
    <main id="main" className="min-h-screen bg-[color:var(--storefront-background,var(--paper-200))]">
      <StorefrontNav />
      <div className="mx-auto max-w-3xl px-6 pb-8 sm:px-8">
        <Link
          href="/cart"
          className="text-xs font-semibold uppercase tracking-[0.18em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60 transition-opacity hover:opacity-100 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
        >
          ← Back to cart
        </Link>
        <h1 className="mt-4 font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-3xl text-[color:var(--storefront-text,var(--ink-900))]">
          Checkout
        </h1>

        {!accepting ? <OrdersPausedNotice /> : null}

        {/* #232 — how long these items stay reserved. Renders nothing when
            there is no hold, which is a normal state. */}
        <div className="mt-2">
          <HoldCountdown expiresAt={holdExpiresAt} />
        </div>

        {/* Step indicator */}
        <CheckoutSteps
          contactDone={email.trim() !== ""}
          addressDone={isAddressFilled(address)}
          shippingDone={selectedShipping !== ""}
          paymentDone={selectedProvider !== ""}
        />

        {/* Order summary */}
        <section aria-labelledby="order-summary-heading" className="mt-8">
          <h2
            id="order-summary-heading"
            className="text-sm font-semibold uppercase tracking-[0.12em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60"
          >
            Order summary
          </h2>
          <ul className="mt-4 divide-y divide-[color:var(--storefront-text,var(--ink-900))]/10">
            {items.map((item) => {
              const lineTotal = Number.parseFloat(item.priceAmount) * item.qty;
              return (
                <li
                  // lineKey, not productId-variantId (#964). Two
                  // personalisations of one variant are two lines, so the
                  // old pair collided here — the cart page was fixed when
                  // personalisation shipped and this summary was missed.
                  key={lineKey(item)}
                  className="flex gap-4 py-4"
                >
                  {item.imageUrl ? (
                    <div className="relative h-16 w-16 shrink-0 overflow-hidden rounded-md bg-[color:var(--storefront-background,var(--paper-200))]">
                      <ProductImage
                        src={item.imageUrl}
                        alt={item.title}
                        fill
                        sizes="64px"
                        className="object-cover"
                      />
                    </div>
                  ) : (
                    <div className="h-16 w-16 shrink-0 rounded-md bg-[color:var(--storefront-accent,var(--ink-900))]/5" />
                  )}
                  <div className="flex flex-1 items-start justify-between">
                    <div>
                      <p className="text-sm font-medium text-[color:var(--storefront-text,var(--ink-900))]">
                        {item.title}
                      </p>
                      <p className="mt-0.5 text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-50">
                        Qty {item.qty}
                      </p>
                      {/* The buyer saw their artwork on the cart; losing
                          it on the page where they pay is where a wrong
                          order gets confirmed (#966). */}
                      <PersonalisationSummary
                        entries={item.personalisation}
                        previews={previews}
                        size="compact"
                      />
                    </div>
                    <p
                      className="shrink-0 whitespace-nowrap text-sm font-semibold text-[color:var(--storefront-text,var(--ink-900))]"
                      style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
                    >
                      {formatPrice(lineTotal, item.currencyCode)}
                    </p>
                  </div>
                </li>
              );
            })}
          </ul>
        </section>

        {/* Coupon input — below order summary */}
        <div className="mt-6">
          <CouponInput
            storeSlug={storeSlug}
            customerEmail={email}
            subtotal={subtotal}
            currencyCode={currencyCode}
            onApplied={(result) => {
              setCouponCode(result.code);
              setCouponDiscount(Number.parseFloat(result.discount_amount));
              setCouponFreeShipping(result.free_shipping);
            }}
            onRemoved={() => {
              setCouponCode(null);
              setCouponDiscount(0);
              setCouponFreeShipping(false);
            }}
          />
        </div>

        {/* Gift card input — below coupon */}
        <div className="mt-4">
          <GiftCardInput
            storeSlug={storeSlug}
            currencyCode={currencyCode}
            onApplied={(code, balance) => {
              setGiftCardCode(code);
              setGiftCardAmount(Number.parseFloat(balance));
            }}
            onRemoved={() => {
              setGiftCardCode(null);
              setGiftCardAmount(0);
            }}
          />
        </div>

        {/* Contact */}
        <section aria-labelledby="contact-heading" className="mt-10">
          <h2
            id="contact-heading"
            className="text-sm font-semibold uppercase tracking-[0.12em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60"
          >
            Contact
          </h2>
          <div className="mt-4 grid gap-4 sm:grid-cols-2">
            <div className="sm:col-span-2">
              <label htmlFor="email" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
                Email address
              </label>
              <input
                id="email"
                type="email"
                required
                autoComplete="email"
                value={email}
                onChange={(e) => setEmail(e.target.value)}
                onBlur={() => setEmailTouched(true)}
                aria-invalid={showEmailError || undefined}
                aria-describedby={showEmailError ? "email-error" : undefined}
                className="mt-1 w-full rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/15 bg-[color:var(--storefront-surface)] px-3 py-2 text-sm text-[color:var(--storefront-text,var(--ink-900))] placeholder:opacity-40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
                placeholder="you@example.com"
              />
              {showEmailError && <FieldError id="email-error">{emailProblem}</FieldError>}
            </div>
            <div className="sm:col-span-2">
              <label htmlFor="customer-name" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
                Full name
              </label>
              <input
                id="customer-name"
                type="text"
                autoComplete="name"
                value={customerName}
                onChange={(e) => setCustomerName(e.target.value)}
                className="mt-1 w-full rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/15 bg-[color:var(--storefront-surface)] px-3 py-2 text-sm text-[color:var(--storefront-text,var(--ink-900))] placeholder:opacity-40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
                placeholder="Jane Doe"
              />
            </div>
            <label className="flex items-start gap-2 text-sm text-[color:var(--storefront-text,var(--ink-900))] sm:col-span-2">
              <input
                type="checkbox"
                checked={marketingOptIn}
                onChange={(e) => setMarketingOptIn(e.target.checked)}
                className="mt-0.5 h-4 w-4 accent-[color:var(--storefront-accent,var(--moss-700))]"
              />
              <span>Email me news and offers from this store. Unsubscribe any time.</span>
            </label>
          </div>
        </section>

        {/* Shipping address */}
        <section aria-labelledby="shipping-heading" className="mt-10">
          <h2
            id="shipping-heading"
            className="text-sm font-semibold uppercase tracking-[0.12em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60"
          >
            Shipping address
          </h2>
          {savedAddresses.length > 0 &&
            savedAddresses.some((a) =>
              shipsToCountries.length === 0 ||
              shipsToCountries.includes(a.country_code.toUpperCase()),
            ) && (
            <SavedAddressPicker
              addresses={savedAddresses}
              shipsToCountries={shipsToCountries}
              currentLine1={address.line1}
              currentPostal={address.postal_code}
              onSelect={(a) =>
                setAddress({
                  name: a.name ?? "",
                  line1: a.line1 ?? "",
                  line2: a.line2 ?? "",
                  city: a.city ?? "",
                  region: a.region ?? "",
                  postal_code: a.postal_code ?? "",
                  country_code: a.country_code.toUpperCase(),
                  phone: a.phone ?? "",
                })
              }
              onUseNew={() => setAddress(EMPTY_ADDRESS)}
            />
          )}
          <AddressForm
            address={address}
            onChange={setAddress}
            showErrors={attempted}
            shipsToCountries={shipsToCountries}
          />

          {canOfferSave && (
            <div className="mt-4 rounded-md border border-[color:var(--storefront-accent,var(--moss-700))]/20 bg-[color:var(--storefront-accent,var(--moss-700))]/5 px-4 py-3">
              <div className="flex flex-wrap items-center gap-3 text-sm text-[color:var(--storefront-text,var(--ink-900))]">
                <label className="flex items-center gap-3">
                  <input
                    type="checkbox"
                    checked={saveAddress}
                    onChange={(e) => setSaveAddress(e.target.checked)}
                    className="h-4 w-4 accent-[color:var(--storefront-accent,var(--moss-700))]"
                  />
                  <span>Save this address to my profile as</span>
                </label>
                <SelectMenu
                  id="save-address-label"
                  value={saveAddressLabel}
                  options={[
                    { value: "Home", label: "Home" },
                    { value: "Office", label: "Office" },
                    { value: "Other", label: "Other" },
                  ]}
                  onChange={(v) => setSaveAddressLabel(v as "Home" | "Office" | "Other")}
                  placeholder="Home"
                  disabled={!saveAddress}
                  className="w-32 rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/15 bg-[color:var(--storefront-surface)] px-2 py-1 text-sm focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))] disabled:opacity-40"
                />
              </div>
            </div>
          )}
          {addressAlreadySaved && (
            <p className="mt-3 text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
              This address is already in your address book.
            </p>
          )}
        </section>

        {/* Shipping method */}
        <section aria-labelledby="shipping-method-heading" className="mt-10">
          <h2
            id="shipping-method-heading"
            className="text-sm font-semibold uppercase tracking-[0.12em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60"
          >
            Shipping method
          </h2>
          <div aria-live="polite" aria-atomic="true">
          {!isAddressFilled(address) ? (
            <div className="mt-4 space-y-2">
              <p className="text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
                {isOwnDelivery(shippingOptions)
                  ? "Enter your address to see delivery options."
                  : "Enter your address to see available delivery methods and prices."}
              </p>
              {visibleOptions.length > 0 && (
                <div className="rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/10 bg-[color:var(--storefront-background,var(--paper-200))] px-4 py-3 text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-80">
                  <p className="mb-1 font-semibold uppercase tracking-wider opacity-70">
                    {isOwnDelivery(shippingOptions) ? "Delivery options" : "Delivery methods"}
                  </p>
                  <ul className="space-y-1">
                    {visibleOptions.map((o) => (
                      <li key={o.carrier} className="flex flex-wrap items-baseline gap-1.5">
                        <span className="font-medium">{prettyCarrier(o.carrier)}</span>
                        <span className="opacity-60">
                          ({o.services.map((s) => s.charAt(0).toUpperCase() + s.slice(1)).join(" / ")})
                        </span>
                        <span className="opacity-60">
                          — {o.carrier === "easyship" ? "availability checked by destination" : `ships to ${o.supported_countries.join(", ")}`}
                        </span>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </div>
          ) : loadingRates ? (
            <p className="mt-4 text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-40">
              Loading shipping rates...
            </p>
          ) : shippingRates.length === 0 ? (
            <div>
              <NoShippingFallback options={visibleOptions} country={address.country_code} />
              <button type="button" className="mt-3 rounded-md border px-4 py-2 text-sm font-medium"
                onClick={() => setQuoteAttempt((attempt) => attempt + 1)}>
                Check rates again
              </button>
            </div>
          ) : shippingRates.length === 1 ? (
            // One rate needs no choice; it is already selected once quoted.
            <div className="mt-4 flex items-start justify-between gap-3 text-sm">
              <p>
                <span className="font-medium text-[color:var(--storefront-text,var(--ink-900))]">
                  {rateLabel(shippingRates[0]!)}
                </span>
                <span className="block text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-50">
                  {rateEstimate(shippingRates[0]!)}
                  {deliveryNote(shippingRates[0]!) && <span className="block">{deliveryNote(shippingRates[0]!)}</span>}
                </span>
              </p>
              <span
                className="shrink-0 whitespace-nowrap font-semibold text-[color:var(--storefront-text,var(--ink-900))]"
                style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
              >
                {isFreeRate(shippingRates[0]!) ? "Free" : formatPrice(Number.parseFloat(shippingRates[0]!.price), shippingRates[0]!.currency_code)}
              </span>
            </div>
          ) : (
            <fieldset className="mt-4">
              <legend className="mb-3 text-sm">Choose a delivery option</legend>
              <div className="space-y-3">
                {shippingRates.map((rate) => (
                  <label
                    key={rate.service}
                    className={`flex cursor-pointer items-center justify-between gap-3 rounded-md border px-4 py-3 focus-within:ring-2 transition-colors duration-150 ${
                      selectedShipping === rate.service
                        ? "border-[color:var(--storefront-accent,var(--moss-700))] bg-[color:var(--storefront-accent,var(--moss-700))]/5"
                        : "border-[color:var(--storefront-text,var(--ink-900))]/15 hover:border-[color:var(--storefront-text,var(--ink-900))]/30"
                    }`}
                  >
                    <div className="flex items-center gap-3">
                      <input
                        type="radio"
                        name="shipping-method"
                        value={rate.service}
                        checked={selectedShipping === rate.service}
                        onChange={() => setSelectedShipping(rate.service)}
                        className="accent-[color:var(--storefront-accent,var(--moss-700))]"
                      />
                      <div>
                        <p className="text-sm font-medium text-[color:var(--storefront-text,var(--ink-900))]">
                          {rateLabel(rate)}
                        </p>
                        <p className="text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-50">
                          {rateEstimate(rate)}
                          {deliveryNote(rate) && <span className="block">{deliveryNote(rate)}</span>}
                        </p>
                      </div>
                    </div>
                    <span
                      className="shrink-0 whitespace-nowrap text-sm font-semibold text-[color:var(--storefront-text,var(--ink-900))]"
                      style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
                    >
                      {isFreeRate(rate) ? "Free" : formatPrice(Number.parseFloat(rate.price), rate.currency_code)}
                    </span>
                  </label>
                ))}
              </div>
            </fieldset>
          )}
          </div>
        </section>

        {/* Payment */}
        <section aria-labelledby="payment-heading" className="mt-10">
          <h2
            id="payment-heading"
            className="text-sm font-semibold uppercase tracking-[0.12em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60"
          >
            Payment
          </h2>
          {paymentMethods.length === 0 ? (
            <p className="mt-4 text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-40">
              Payment methods are being loaded. If this persists, please refresh the page.
            </p>
          ) : paymentMethods.length === 1 ? (
            // One method needs no choice; it is already selected on load.
            <p className="mt-4 text-sm">
              <span className="font-medium text-[color:var(--storefront-text,var(--ink-900))]">
                {providerBrand(paymentMethods[0]!.provider)}
              </span>
              <span className="block text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
                {providerLabel(paymentMethods[0]!.provider)}
              </span>
            </p>
          ) : (
            <fieldset className="mt-4">
              <legend className="sr-only">Select a payment method</legend>
              <div className="space-y-3">
                {paymentMethods.map((pm, i) => (
                  <label
                    key={pm.provider}
                    className={`flex cursor-pointer items-center gap-3 rounded-md border px-4 py-3 transition-colors duration-150 ${
                      selectedProvider === pm.provider
                        ? "border-[color:var(--storefront-accent,var(--moss-700))] bg-[color:var(--storefront-accent,var(--moss-700))]/5"
                        : "border-[color:var(--storefront-text,var(--ink-900))]/15 hover:border-[color:var(--storefront-text,var(--ink-900))]/30"
                    }`}
                  >
                    <input
                      type="radio"
                      name="payment-provider"
                      value={pm.provider}
                      checked={selectedProvider === pm.provider}
                      onChange={() => setSelectedProvider(pm.provider)}
                      className="accent-[color:var(--storefront-accent,var(--moss-700))]"
                    />
                    <span className="flex flex-col">
                      <span className="flex items-center gap-2 text-sm font-medium text-[color:var(--storefront-text,var(--ink-900))]">
                        {providerBrand(pm.provider)}
                        {/* The API returns methods in preference order, so the
                            first entry is the merchant's preferred gateway.
                            Only worth badging when there is something to
                            prefer it over. */}
                        {i === 0 && paymentMethods.length > 1 && (
                          <span className="rounded-full bg-[color:var(--storefront-accent,var(--moss-700))]/10 px-2 py-0.5 text-[10px] font-semibold uppercase tracking-[0.08em] text-[color:var(--storefront-accent,var(--moss-700))]">
                            Recommended
                          </span>
                        )}
                      </span>
                      <span className="text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
                        {providerLabel(pm.provider)}
                      </span>
                    </span>
                  </label>
                ))}
              </div>
            </fieldset>
          )}
          <p className="mt-3 text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-40">
            Your payment is processed securely. We never store your card details.
          </p>
        </section>

        {/* Order totals */}
        <section aria-labelledby="totals-heading" className="mt-10 border-t border-[color:var(--storefront-text,var(--ink-900))]/10 pt-6">
          <h2 id="totals-heading" className="sr-only">
            Order totals
          </h2>
          <dl aria-live="polite" className="space-y-2 text-sm text-[color:var(--storefront-text,var(--ink-900))]">
            <div className="flex justify-between">
              <dt className="opacity-60">Subtotal ({count} {count === 1 ? "item" : "items"})</dt>
              <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                {formatPrice(subtotal, currencyCode)}
              </dd>
            </div>
            {loyaltyBalance > 0 && (
              <LoyaltyRedemption
                pointsBalance={loyaltyBalance}
                pointsValue={loyaltyPointsValue}
                pointsCurrency={loyaltyPointsCurrency}
                currencyCode={currencyCode}
                minRedeemPoints={loyaltyMinRedeem}
                onToggle={setRedeemPoints}
              />
            )}
            {loyaltyDiscount > 0 && (
              <div className="flex justify-between">
                <dt className="opacity-60">Loyalty discount</dt>
                <dd className="text-[color:var(--storefront-accent,var(--moss-700))]" style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  −{formatPrice(loyaltyDiscount, currencyCode)}
                </dd>
              </div>
            )}
            <div className="flex justify-between">
              <dt className="opacity-60">Shipping</dt>
              <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                {!selectedRate ? "--" : isFreeRate(selectedRate) ? "Free" : formatPrice(shippingTotal, currencyCode)}
              </dd>
            </div>
            {couponDiscount > 0 && (
              <div className="flex justify-between">
                <dt className="opacity-60">Discount</dt>
                <dd className="text-[color:var(--storefront-accent,var(--moss-700))]" style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  −{formatPrice(couponDiscount, currencyCode)}
                </dd>
              </div>
            )}
            {couponFreeShipping && (
              <div className="flex justify-between">
                <dt className="opacity-60">Shipping</dt>
                <dd className="text-[color:var(--storefront-accent,var(--moss-700))]" style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  Free
                </dd>
              </div>
            )}
            {giftCardDeduction > 0 && (
              <div className="flex justify-between">
                <dt className="opacity-60">Gift card</dt>
                <dd className="text-[color:var(--storefront-accent,var(--moss-700))]" style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  −{formatPrice(giftCardDeduction, currencyCode)}
                </dd>
              </div>
            )}
            {/* Tax — live from /tax-preview. Same calculator runs at
                submit time so this number IS what they pay. We render
                three states: "Enter address" before address is filled,
                "Calculating…" while in flight, and the actual value
                otherwise. Hidden entirely when address is filled and
                the resolved tax is zero (US no-tax states, etc.).
                Where prices include GST/VAT it sits under the total as
                "Includes GST", since it is not added (F153). */}
            {!isAddressFilled(address) ? (
              <div className="flex justify-between">
                <dt className="opacity-60">Tax</dt>
                <dd className="opacity-40" style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  Enter address
                </dd>
              </div>
            ) : taxLoading ? (
              <div className="flex justify-between">
                <dt className="opacity-60">Tax</dt>
                <dd className="opacity-40" style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  Calculating…
                </dd>
              </div>
            ) : taxTotal !== null && taxTotal > 0 && !taxInclusive ? (
              <div className="flex justify-between">
                <dt className="opacity-60">Tax</dt>
                <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  {formatPrice(taxTotal, currencyCode)}
                </dd>
              </div>
            ) : null}
            <div className="flex justify-between border-t border-[color:var(--storefront-text,var(--ink-900))]/10 pt-2 font-medium">
              <dt>Estimated total</dt>
              <dd
                className="font-[family-name:var(--storefront-heading-font,var(--font-source-serif))] text-lg"
                style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}
              >
                {total === null ? "Calculating…" : formatPrice(total, currencyCode)}
              </dd>
            </div>
            {isAddressFilled(address) && !taxLoading && taxInclusive && taxTotal !== null && taxTotal > 0 && (
              <div className="flex justify-between text-xs opacity-60">
                <dt>{taxRowLabel(true, currencyCode)}</dt>
                <dd style={{ fontFeatureSettings: '"tnum" 1, "lnum" 1' }}>
                  {formatPrice(taxTotal, currencyCode)}
                </dd>
              </div>
            )}
          </dl>
        </section>

        {/* Error */}
        {error && (
          <div role="alert" className="mt-6 rounded-md border border-[color:var(--storefront-danger)]/20 bg-[color:var(--storefront-danger)]/5 px-4 py-3 text-sm text-[color:var(--storefront-danger)]">
            {error}
          </div>
        )}

        {/* Place order */}
        <div className="mt-8">
          <button
            type="button"
            // Only a running submit or a total still being worked out holds the button;
            // anything the buyer must fix is shown at the field when they press it.
            disabled={submitting || !accepting || total === null || items.length === 0}
            onClick={onPlaceOrder}
            className="w-full rounded-md bg-[color:var(--storefront-accent,var(--ink-900))] px-6 py-3 text-sm font-medium text-[color:var(--storefront-on-accent,var(--paper-200))] transition-opacity duration-150 hover:opacity-90 active:opacity-80 disabled:cursor-not-allowed disabled:opacity-40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]"
          >
            {submitting ? "Placing order..." : "Place order"}
          </button>
          {!submitting && attempted && submitBlockers.length > 0 && (
            <div role="alert" className="mt-3 text-sm text-[color:var(--storefront-danger)]">
              {fieldBlockers.size > 0 && <p>Check the highlighted details above.</p>}
              {otherBlockers.map((b) => (
                <p key={b}>{b}</p>
              ))}
            </div>
          )}
        </div>
      </div>
    </main>
  );
}

function FieldError({ id, children }: { id: string; children: React.ReactNode }) {
  return (
    <p id={id} className="mt-1.5 text-sm text-[color:var(--storefront-danger)]">
      {children}
    </p>
  );
}

// ---------------------------------------------------------------------------
// Address form sub-component
// ---------------------------------------------------------------------------

interface AddressFormProps {
  address: AddressFields;
  onChange: (address: AddressFields) => void;
  /**
   * ISO alpha-2 country codes the merchant accepts shipments to,
   * derived from the store's shipping_options. When the list has a
   * single entry the country select is locked to it (no point letting
   * the buyer pick a country the store can't ship to).
   */
  shipsToCountries?: string[];
  /** Show every field's error (the buyer pressed Place order). */
  showErrors?: boolean;
}

function AddressForm({ address, onChange, shipsToCountries, showErrors = false }: AddressFormProps) {
  // A field's error shows once the buyer leaves it, or after they press Place order.
  const [touched, setTouched] = useState<Partial<Record<AddressField, boolean>>>({});
  const errors = addressFieldErrors(address);
  const errorFor = (f: AddressField) => (showErrors || touched[f] ? errors[f] : undefined);
  const blur = (f: AddressField) => () => setTouched((t) => (t[f] ? t : { ...t, [f]: true }));
  const invalid = (f: AddressField) =>
    errorFor(f) ? { "aria-invalid": true as const, "aria-describedby": `${FIELD_INPUT_ID[f]}-error` } : {};
  const shownError = (f: AddressField) => {
    const msg = errorFor(f);
    return msg ? <FieldError id={`${FIELD_INPUT_ID[f]}-error`}>{msg}</FieldError> : null;
  };
  const update = (field: keyof AddressFields, value: string) =>
    onChange({ ...address, [field]: value });

  // Same source as the address book, so a saved "NSW" matches the menu here.
  const [states, setStates] = useState<State[]>([]);
  useEffect(() => {
    let cancelled = false;
    if (!address.country_code) {
      setStates([]);
      return;
    }
    fetch(`/api/locations/countries/${encodeURIComponent(address.country_code)}/states`, { cache: "no-store" })
      .then((r) => (r.ok ? (r.json() as Promise<{ data?: State[] }>) : { data: [] }))
      .then((b) => !cancelled && setStates(b.data ?? []))
      .catch(() => !cancelled && setStates([]));
    return () => {
      cancelled = true;
    };
  }, [address.country_code]);

  // Split address.name into first/last on render and recombine on edit.
  // CouriersPlease (and several Aramex variants) require a non-empty
  // last_name on every address, so accepting "Mahesh" as a single-word
  // full name forced us to pad the carrier payload with "Mahesh Mahesh"
  // — which then printed on the label. Capturing first + last as
  // distinct fields fixes it at the source.
  const firstSpace = address.name.indexOf(" ");
  const firstName = firstSpace === -1 ? address.name : address.name.slice(0, firstSpace);
  const lastName = firstSpace === -1 ? "" : address.name.slice(firstSpace + 1);
  const setFirst = (v: string) => {
    const f = v.trim();
    const l = lastName.trim();
    onChange({ ...address, name: l ? `${f} ${l}` : f });
  };
  const setLast = (v: string) => {
    const f = firstName.trim();
    const l = v.trim();
    onChange({ ...address, name: l ? `${f} ${l}` : f });
  };

  const inputClass =
    "mt-1 w-full rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/15 bg-[color:var(--storefront-surface)] px-3 py-2 text-sm text-[color:var(--storefront-text,var(--ink-900))] placeholder:opacity-40 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--storefront-accent,var(--moss-700))]";


  return (
    <div className="mt-4 grid gap-4 sm:grid-cols-2">
      <div>
        <label htmlFor="ship-first-name" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
          First name
        </label>
        <input
          id="ship-first-name"
          type="text"
          required
          autoComplete="shipping given-name"
          value={firstName}
          onChange={(e) => setFirst(e.target.value)}
          onBlur={blur("first")}
          {...invalid("first")}
          className={inputClass}
          placeholder="Jane"
        />
        {shownError("first")}
      </div>
      <div>
        <label htmlFor="ship-last-name" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
          Last name
        </label>
        <input
          id="ship-last-name"
          type="text"
          required
          autoComplete="shipping family-name"
          value={lastName}
          onChange={(e) => setLast(e.target.value)}
          onBlur={blur("last")}
          {...invalid("last")}
          className={inputClass}
          placeholder="Doe"
        />
        {shownError("last")}
      </div>
      <div className="sm:col-span-2">
        <label htmlFor="ship-line1" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
          Address line 1
        </label>
        <input
          id="ship-line1"
          type="text"
          required
          autoComplete="shipping address-line1"
          value={address.line1}
          onChange={(e) => update("line1", e.target.value)}
          onBlur={blur("line1")}
          {...invalid("line1")}
          className={inputClass}
          placeholder="123 Main St"
        />
        {shownError("line1")}
      </div>
      <div className="sm:col-span-2">
        <label htmlFor="ship-line2" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
          Address line 2
        </label>
        <input
          id="ship-line2"
          type="text"
          autoComplete="shipping address-line2"
          value={address.line2}
          onChange={(e) => update("line2", e.target.value)}
          className={inputClass}
          placeholder="Apt, suite, etc. (optional)"
        />
      </div>
      <div>
        <label htmlFor="ship-city" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
          City
        </label>
        <input
          id="ship-city"
          type="text"
          required
          autoComplete="shipping address-level2"
          value={address.city}
          onChange={(e) => update("city", e.target.value)}
          onBlur={blur("city")}
          {...invalid("city")}
          className={inputClass}
        />
        {shownError("city")}
      </div>
      <div>
        <label htmlFor="ship-region" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
          {regionLabel(address.country_code)}
        </label>
        {states.length > 0 ? (
          <SelectMenu
            id="ship-region"
            value={address.region}
            options={states.map((s) => ({ value: s.code, label: s.name }))}
            onChange={(code) => update("region", code)}
            placeholder="Select state"
            className={inputClass}
          />
        ) : (
          <input
            id="ship-region"
            type="text"
            autoComplete="shipping address-level1"
            value={address.region}
            onChange={(e) => update("region", e.target.value)}
            className={inputClass}
          />
        )}
      </div>
      <div>
        <label htmlFor="ship-postal" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
          Postal code
        </label>
        <input
          id="ship-postal"
          type="text"
          autoComplete="shipping postal-code"
          value={address.postal_code}
          onChange={(e) => update("postal_code", e.target.value)}
          onBlur={blur("postal")}
          {...invalid("postal")}
          className={inputClass}
        />
        {shownError("postal")}
      </div>
      <div>
        <label htmlFor="ship-phone" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
          Phone number
          {address.country_code.trim().toUpperCase() === "IN" && (
            <span className="ml-1 opacity-60">(required)</span>
          )}
        </label>
        <input
          id="ship-phone"
          type="tel"
          autoComplete="shipping tel"
          required={isIndia(address.country_code)}
          value={address.phone}
          onChange={(e) => update("phone", e.target.value)}
          onBlur={blur("phone")}
          {...invalid("phone")}
          className={inputClass}
          placeholder={
            isIndia(address.country_code) ? "10-digit mobile e.g. 9876543210" : ""
          }
        />
        {shownError("phone")}
      </div>
      <div>
        <label htmlFor="ship-country" className="block text-sm text-[color:var(--storefront-text,var(--ink-900))]">
          Country
        </label>
        {shipsToCountries && shipsToCountries.length === 1 ? (
          <div
            id="ship-country"
            aria-readonly
            className={`${inputClass} flex cursor-not-allowed items-center gap-2 bg-[color:var(--storefront-text,var(--ink-900))]/[0.04]`}
          >
            <span>
              {countryNames.of(address.country_code) ?? address.country_code}
            </span>
            <span className="ml-auto text-[10px] uppercase tracking-[0.12em] opacity-50">
              Only destination served
            </span>
          </div>
        ) : (
          <SelectMenu
            id="ship-country"
            value={address.country_code}
            options={(shipsToCountries && shipsToCountries.length > 0
              ? shipsToCountries.map((code) => ({ code, name: countryNames.of(code) ?? code })).sort((a,b) => a.name.localeCompare(b.name))
              : SUPPORTED_COUNTRIES
            ).map((c) => ({ value: c.code, label: c.name }))}
            // A new country's states differ, so the old pick can't carry over.
            onChange={(code) => onChange({ ...address, country_code: code, region: "" })}
            placeholder="Select country"
            className={inputClass}
          />
        )}
        {shownError("country")}
      </div>
    </div>
  );
}

// ---------------------------------------------------------------------------
// Supported countries (matches migration 000008 seed)
// ---------------------------------------------------------------------------

const displayNames = new Intl.DisplayNames(["en"], { type: "region" });
// DisplayNames throws on an empty or malformed code (the country is "" until
// the single-destination effect fills it in), which took the page down.
const countryNames = {
  of(code: string): string | undefined {
    try {
      return code ? displayNames.of(code) : undefined;
    } catch {
      return undefined;
    }
  },
};
const SUPPORTED_COUNTRIES = [
  { code: "AU", name: "Australia" },
  { code: "CA", name: "Canada" },
  { code: "DE", name: "Germany" },
  { code: "ES", name: "Spain" },
  { code: "FR", name: "France" },
  { code: "GB", name: "United Kingdom" },
  { code: "IN", name: "India" },
  { code: "IT", name: "Italy" },
  { code: "NL", name: "Netherlands" },
  { code: "US", name: "United States" },
];

// ---------------------------------------------------------------------------
// Provider label helper
// ---------------------------------------------------------------------------

function providerLabel(provider: string): string {
  switch (provider) {
    case "stripe": return "Credit / Debit card";
    case "razorpay": return "Card, UPI, or Netbanking";
    case "paypal": return "PayPal";
    case "square": return "Card, Apple Pay or Google Pay (Square)";
    default: return provider.charAt(0).toUpperCase() + provider.slice(1);
  }
}

// SavedAddressPicker — radio list of the customer's saved addresses
// rendered above the AddressForm. Picking one fills the entire form so
// returning customers don't have to re-type their home / office address.
// Filtered to addresses in the store's ship-to country (an address in
// US is useless to a buyer checking out at an AU-only store).
function SavedAddressPicker({
  addresses,
  shipsToCountries,
  currentLine1,
  currentPostal,
  onSelect,
  onUseNew,
}: {
  addresses: SavedAddress[];
  shipsToCountries: string[];
  currentLine1: string;
  currentPostal: string;
  onSelect: (a: SavedAddress) => void;
  onUseNew: () => void;
}) {
  const usable =
    shipsToCountries.length === 0
      ? addresses
      : addresses.filter((a) =>
          shipsToCountries.includes(a.country_code.toUpperCase()),
        );

  // "selected" mirrors the form state — exact-compare on line1+postal so
  // the radio updates when the AddressForm is edited by hand below.
  const selectedId =
    usable.find(
      (a) =>
        a.line1.trim().toLowerCase() === currentLine1.trim().toLowerCase() &&
        (a.postal_code ?? "").trim() === currentPostal.trim() &&
        currentLine1.trim() !== "",
    )?.id ?? null;
  const usingNew = selectedId === null && currentLine1.trim() !== "";

  if (usable.length === 0) return null;

  return (
    <div className="mt-4 space-y-2">
      <p className="text-xs font-semibold uppercase tracking-[0.12em] text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
        Use a saved address
      </p>
      <ul className="space-y-2">
        {usable.map((a) => {
          const active = a.id === selectedId;
          return (
            <li key={a.id}>
              <button
                type="button"
                onClick={() => onSelect(a)}
                className={`flex w-full items-start gap-3 rounded-md border px-4 py-3 text-left text-sm transition-colors ${
                  active
                    ? "border-[color:var(--storefront-accent,var(--moss-700))] bg-[color:var(--storefront-accent,var(--moss-700))]/[0.06]"
                    : "border-[color:var(--storefront-text,var(--ink-900))]/15 bg-[color:var(--storefront-surface)] hover:border-[color:var(--storefront-text,var(--ink-900))]/30"
                }`}
              >
                <span
                  aria-hidden
                  className={`mt-0.5 inline-block h-4 w-4 flex-shrink-0 rounded-full border ${
                    active
                      ? "border-[color:var(--storefront-accent,var(--moss-700))] bg-[color:var(--storefront-accent,var(--moss-700))]"
                      : "border-[color:var(--storefront-text,var(--ink-900))]/30"
                  }`}
                />
                <span className="flex-1">
                  <span className="flex flex-wrap items-baseline gap-2">
                    <span className="font-medium text-[color:var(--storefront-text,var(--ink-900))]">
                      {a.label || "Home"}
                    </span>
                    {a.is_default && (
                      <span className="rounded-full bg-[color:var(--storefront-accent,var(--moss-700))]/10 px-2 py-0.5 text-[10px] font-medium uppercase tracking-wider text-[color:var(--storefront-accent,var(--moss-700))]">
                        Default
                      </span>
                    )}
                  </span>
                  <span className="mt-1 block text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-70">
                    {a.name && <>{a.name} · </>}
                    {a.line1}
                    {a.line2 ? `, ${a.line2}` : ""}
                    {a.city ? `, ${a.city}` : ""}
                    {a.region ? `, ${a.region}` : ""}
                    {a.postal_code ? ` ${a.postal_code}` : ""}
                    {`, ${a.country_code}`}
                  </span>
                </span>
              </button>
            </li>
          );
        })}
        <li>
          <button
            type="button"
            onClick={onUseNew}
            className={`flex w-full items-start gap-3 rounded-md border px-4 py-3 text-left text-sm transition-colors ${
              usingNew
                ? "border-[color:var(--storefront-accent,var(--moss-700))] bg-[color:var(--storefront-accent,var(--moss-700))]/[0.06]"
                : "border-dashed border-[color:var(--storefront-text,var(--ink-900))]/20 bg-transparent hover:border-[color:var(--storefront-text,var(--ink-900))]/40"
            }`}
          >
            <span
              aria-hidden
              className={`mt-0.5 inline-block h-4 w-4 flex-shrink-0 rounded-full border ${
                usingNew
                  ? "border-[color:var(--storefront-accent,var(--moss-700))] bg-[color:var(--storefront-accent,var(--moss-700))]"
                  : "border-[color:var(--storefront-text,var(--ink-900))]/30"
              }`}
            />
            <span className="font-medium text-[color:var(--storefront-text,var(--ink-900))]">
              Use a new address
            </span>
          </button>
        </li>
      </ul>
    </div>
  );
}

// NoShippingFallback — renders when /shipping-rates comes back empty.
// If the merchant has any carriers configured, surface them (and the
// countries they cover) so the customer understands why their address
// didn't get a rate instead of seeing a generic dead-end message.
function NoShippingFallback({
  options,
  country,
}: {
  options: ShippingOption[];
  country: string;
}) {
  const pretty = (code: string): string =>
    countryNames.of(code) ?? code;
  const serviceLabel = (s: string): string =>
    s.charAt(0).toUpperCase() + s.slice(1);

  if (options.length === 0) {
    return (
      <p className="mt-4 text-sm text-[color:var(--storefront-text,var(--ink-900))] opacity-60">
        We couldn&apos;t find shipping options for this address. Please double-check your details or try a different address.
      </p>
    );
  }

  const shipsHere = options.some((o) =>
    country ? o.supported_countries.includes(country) : false,
  );
  const allCountries = Array.from(
    new Set(options.flatMap((o) => o.supported_countries)),
  );

  return (
    <div className="mt-4 space-y-3 rounded-md border border-[color:var(--storefront-text,var(--ink-900))]/15 bg-[color:var(--storefront-background,var(--paper-200))] px-4 py-3 text-sm">
      <p className="text-[color:var(--storefront-text,var(--ink-900))]">
        {shipsHere
          ? "We couldn\u2019t get a live rate for this address right now. Please try again in a moment \u2014 if it keeps happening, the store\u2019s shipping settings may need attention."
          : `Sorry \u2014 we don\u2019t currently ship to ${pretty(country) || "this country"}.`}
      </p>
      <div className="space-y-1.5 text-xs text-[color:var(--storefront-text,var(--ink-900))] opacity-80">
        <p className="font-semibold uppercase tracking-wider opacity-70">
          {isOwnDelivery(options) ? "Delivery options" : "Delivery methods"}
        </p>
        <ul className="space-y-1">
          {options.map((o) => (
            <li key={o.carrier} className="flex flex-wrap items-baseline gap-1.5">
              <span className="font-medium">{prettyCarrier(o.carrier)}</span>
              <span className="opacity-60">
                ({o.services.map(serviceLabel).join(" / ")})
              </span>
              <span className="opacity-60">
                — {o.carrier === "easyship" ? "availability checked by destination" : o.supported_countries.map(pretty).join(", ")}
              </span>
            </li>
          ))}
        </ul>
        {!shipsHere && allCountries.length > 0 && allCountries.length < 20 && (
          <p className="mt-1 opacity-60">
            Try one of: {allCountries.map(pretty).join(", ")}.
          </p>
        )}
      </div>
    </div>
  );
}

function providerBrand(provider: string): string {
  switch (provider) {
    case "stripe": return "Stripe";
    case "razorpay": return "Razorpay";
    case "paypal": return "PayPal";
    default: return provider.charAt(0).toUpperCase() + provider.slice(1);
  }
}

// ---------------------------------------------------------------------------
// Step indicator
// ---------------------------------------------------------------------------

interface CheckoutStepsProps {
  contactDone: boolean;
  addressDone: boolean;
  shippingDone: boolean;
  paymentDone: boolean;
}

function CheckoutSteps({ contactDone, addressDone, shippingDone, paymentDone }: CheckoutStepsProps) {
  const steps = [
    { label: "Contact", done: contactDone },
    { label: "Address", done: addressDone },
    { label: "Shipping", done: shippingDone },
    { label: "Payment", done: paymentDone },
  ];
  return (
    <nav aria-label="Checkout progress" className="mt-6 flex items-center gap-1">
      {steps.map((step, i) => (
        <div key={step.label} className="flex items-center gap-1">
          {i > 0 && (
            <div className={`h-px w-6 ${step.done || steps[i - 1]!.done ? "bg-[color:var(--storefront-accent,var(--moss-700))]" : "bg-[color:var(--storefront-accent,var(--ink-900))]/15"}`} />
          )}
          <span
            className={`text-xs tracking-wide ${
              step.done
                ? "font-semibold text-[color:var(--storefront-accent,var(--moss-700))]"
                : "text-[color:var(--storefront-text,var(--ink-900))] opacity-40"
            }`}
          >
            {step.label}
          </span>
        </div>
      ))}
    </nav>
  );
}
