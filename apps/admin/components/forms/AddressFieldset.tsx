"use client";

// AddressFieldset — shared warehouse / shipping address inputs backed by
// platform-api's /locations reference data via admin proxy routes.
// Country comes from the seeded countries list; State/Region is a
// dropdown when subdivisions are seeded for the chosen country,
// otherwise a free-form text input.
//
// Why proxy: PLATFORM_API_URL is a server-only env var (no NEXT_PUBLIC_
// prefix) so client components can't hit platform-api directly. The
// admin's /api/locations/* routes do the SSR-side fetch and forward.

import { useEffect, useRef, useState } from "react";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@tesserix/web";

import type { Country, State } from "@/lib/api/platform-api";

interface AddressSuggestion {
  description: string;
  line1: string;
  city: string;
  region: string;
  postal: string;
  country: string;
}

export interface AddressValue {
  name: string;
  line1: string;
  line2: string;
  city: string;
  region: string;
  postal: string;
  country: string;
  phone: string;
}

export const EMPTY_ADDRESS: AddressValue = {
  name: "",
  line1: "",
  line2: "",
  city: "",
  region: "",
  postal: "",
  country: "",
  phone: "",
};

interface AddressFieldsetProps {
  value: AddressValue;
  onChange: (next: AddressValue) => void;
  /**
   * ISO 3166 alpha-2 country code used to pre-select the country
   * dropdown when `value.country` is empty. Typically the store's
   * `country_code`.
   */
  defaultCountryCode?: string;
  /** Disables every input. Useful while a server action is pending. */
  disabled?: boolean;
  /** Prefix for input ids/labels so multiple fieldsets can coexist. */
  idPrefix?: string;
  /** Suppresses the "Warehouse name" row when the consumer manages it elsewhere. */
  hideName?: boolean;
  /**
   * Section token for browser autofill. "shipping" lets browsers /
   * password managers offer the user's shipping address; "billing"
   * targets billing-address autofill. Default "shipping".
   */
  autocompleteSection?: "shipping" | "billing";
  /**
   * When true, render the country as a read-only badge instead of a
   * Select. Use for surfaces where the country is fixed by upstream
   * context (e.g. shipping settings inherits the store's country).
   */
  lockCountry?: boolean;
}

const inputClass =
  "w-full rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--paper-200)] px-3 py-2 text-sm text-[color:var(--ink-900)] placeholder:text-[color:var(--ink-900)]/30 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)] disabled:opacity-50";

async function fetchJSON<T>(url: string): Promise<T[]> {
  try {
    const res = await fetch(url, { cache: "no-store" });
    if (!res.ok) return [];
    const body = (await res.json()) as { data: T[] };
    return body.data ?? [];
  } catch {
    return [];
  }
}

export function AddressFieldset({
  value,
  onChange,
  defaultCountryCode,
  disabled = false,
  idPrefix = "addr",
  hideName = false,
  autocompleteSection = "shipping",
  lockCountry = false,
}: AddressFieldsetProps) {
  const [countries, setCountries] = useState<Country[]>([]);
  const [states, setStates] = useState<State[]>([]);
  const [statesLoading, setStatesLoading] = useState(false);

  // Photon-backed address autocomplete on Address line 1.
  const [suggestions, setSuggestions] = useState<AddressSuggestion[]>([]);
  const [showSuggestions, setShowSuggestions] = useState(false);
  const fetchTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const blurTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // One-shot fetch of the country reference list via admin proxy.
  useEffect(() => {
    let cancelled = false;
    fetchJSON<Country>("/api/locations/countries").then((data) => {
      if (!cancelled) setCountries(data);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  // Pre-populate country from defaultCountryCode the first time the
  // fieldset mounts with an empty value.
  useEffect(() => {
    if (!value.country && defaultCountryCode) {
      onChange({ ...value, country: defaultCountryCode });
    }
    // Full deps are safe here BECAUSE of the guard above: onChange sets
    // country, value changes, this re-runs, the condition is now false and
    // it does nothing. It converges instead of looping, so the dependency
    // list can be honest (#1000).
  }, [defaultCountryCode, value, onChange]);

  // Re-fetch states whenever the chosen country changes.
  useEffect(() => {
    let cancelled = false;
    if (!value.country) {
      setStates([]);
      return;
    }
    setStatesLoading(true);
    fetchJSON<State>(
      `/api/locations/countries/${encodeURIComponent(value.country)}/states`,
    )
      .then((data) => {
        if (!cancelled) setStates(data);
      })
      .finally(() => {
        if (!cancelled) setStatesLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [value.country]);

  const update = (field: keyof AddressValue, fieldValue: string) =>
    onChange({ ...value, [field]: fieldValue });

  const updateCountry = (countryCode: string) => {
    onChange({ ...value, country: countryCode, region: "" });
  };

  const stateInUse = states.length > 0;
  const selectedCountry = countries.find((c) => c.code === value.country);

  function onLine1Change(text: string) {
    update("line1", text);
    if (fetchTimerRef.current) clearTimeout(fetchTimerRef.current);
    if (text.trim().length < 3) {
      setSuggestions([]);
      setShowSuggestions(false);
      return;
    }
    fetchTimerRef.current = setTimeout(async () => {
      const params = new URLSearchParams({ q: text });
      if (value.country) params.set("country", value.country);
      try {
        const res = await fetch(
          `/api/locations/autocomplete?${params.toString()}`,
          { cache: "no-store" },
        );
        if (!res.ok) return;
        const body = (await res.json()) as { data: AddressSuggestion[] };
        setSuggestions(body.data ?? []);
        setShowSuggestions(true);
      } catch {
        // Silent — autocomplete is best-effort.
      }
    }, 250);
  }

  function selectSuggestion(s: AddressSuggestion) {
    onChange({
      ...value,
      line1: s.line1 || value.line1,
      city: s.city || value.city,
      region: s.region || value.region,
      postal: s.postal || value.postal,
      // When the country is locked by the parent, never overwrite it
      // from a Photon hit — the merchant picked the wrong row.
      country: lockCountry ? value.country : s.country || value.country,
    });
    setSuggestions([]);
    setShowSuggestions(false);
  }

  // Browser autofill works best when each input has a `name` attribute
  // matching the autocomplete value (some Chromium versions ignore
  // autocomplete without a name) AND a section token so 1Password /
  // iCloud / Chrome can distinguish shipping vs billing.
  const ac = (token: string) => `${autocompleteSection} ${token}`;

  return (
    <div className="space-y-4">
      {!hideName && (
        <Field label="Warehouse name" htmlFor={`${idPrefix}-name`}>
          <input
            id={`${idPrefix}-name`}
            name="organization"
            type="text"
            autoComplete={ac("organization")}
            value={value.name}
            disabled={disabled}
            onChange={(e) => update("name", e.target.value)}
            className={inputClass}
            placeholder="e.g. Main Warehouse"
          />
          {/* #505 warned here that a mistyped name would silently create a
              SECOND warehouse and strand the stock on the first. That was a
              mitigation for the carrier form's name-keyed upsert, which
              #177 PR 5d deleted — the carrier now picks a warehouse by id
              and this fieldset's only consumer is the warehouses page,
              where creating a second warehouse is the point. Keeping the
              old warning there would tell the merchant that doing the
              intended thing breaks their store. */}
          <p className="text-xs text-[color:var(--ink-900)]/40 mt-1">
            How this location appears in your admin and on carrier pickup
            requests.
          </p>
        </Field>
      )}

      <Field label="Address line 1" htmlFor={`${idPrefix}-line1`}>
        <div className="relative">
          <input
            id={`${idPrefix}-line1`}
            name="address-line1"
            type="text"
            autoComplete={ac("address-line1")}
            value={value.line1}
            disabled={disabled}
            onChange={(e) => onLine1Change(e.target.value)}
            onFocus={() => {
              if (suggestions.length > 0) setShowSuggestions(true);
            }}
            onBlur={() => {
              // Delay so onMouseDown on a suggestion fires before the
              // popover is removed.
              if (blurTimerRef.current) clearTimeout(blurTimerRef.current);
              blurTimerRef.current = setTimeout(
                () => setShowSuggestions(false),
                150,
              );
            }}
            className={inputClass}
          />
          {showSuggestions && suggestions.length > 0 && (
            <ul
              role="listbox"
              className="absolute z-20 mt-1 w-full overflow-hidden rounded-md border border-[color:var(--ink-900)]/10 bg-[color:var(--background-elevated,#FFFFFF)] shadow-[0_8px_24px_-12px_rgba(14,14,12,0.18)]"
            >
              {suggestions.map((s, i) => (
                <li
                  key={`${s.description}-${i}`}
                  role="option"
                  aria-selected="false"
                  onMouseDown={(e) => {
                    e.preventDefault();
                    selectSuggestion(s);
                  }}
                  className="cursor-pointer px-3 py-2 text-sm text-[color:var(--ink-900)] hover:bg-[color:var(--moss-700)]/[0.06]"
                >
                  {s.description}
                </li>
              ))}
              <li
                aria-hidden
                className="border-t border-[color:var(--ink-900)]/5 px-3 py-1.5 text-[10px] uppercase tracking-[0.12em] text-[color:var(--ink-900)]/40"
              >
                Suggestions by Photon · OpenStreetMap contributors
              </li>
            </ul>
          )}
        </div>
      </Field>

      <Field label="Address line 2" htmlFor={`${idPrefix}-line2`}>
        <input
          id={`${idPrefix}-line2`}
          name="address-line2"
          type="text"
          autoComplete={ac("address-line2")}
          value={value.line2}
          disabled={disabled}
          onChange={(e) => update("line2", e.target.value)}
          className={inputClass}
          placeholder="Apt, suite, unit (optional)"
        />
      </Field>

      <div className="grid gap-4 sm:grid-cols-2">
        <Field label="Country" htmlFor={`${idPrefix}-country`}>
          {lockCountry ? (
            <div
              id={`${idPrefix}-country`}
              aria-readonly
              className={`${inputClass} flex cursor-not-allowed items-center gap-2 bg-[color:var(--ink-900)]/[0.03]`}
            >
              {selectedCountry ? (
                <>
                  <span aria-hidden>{selectedCountry.flag_emoji}</span>
                  <span>{selectedCountry.name}</span>
                </>
              ) : value.country ? (
                <span>{value.country}</span>
              ) : (
                <span className="text-[color:var(--ink-900)]/30">—</span>
              )}
              <span className="ml-auto text-[10px] uppercase tracking-[0.12em] text-[color:var(--ink-900)]/40">
                Set by store
              </span>
            </div>
          ) : (
            <Select
              value={value.country || undefined}
              onValueChange={updateCountry}
              disabled={disabled || countries.length === 0}
            >
              <SelectTrigger id={`${idPrefix}-country`} className="w-full">
                <SelectValue
                  placeholder={
                    countries.length === 0 ? "Loading…" : "Select country"
                  }
                />
              </SelectTrigger>
              <SelectContent>
                {countries.map((c) => (
                  <SelectItem key={c.code} value={c.code}>
                    <span aria-hidden className="mr-2">
                      {c.flag_emoji}
                    </span>
                    {c.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          )}
        </Field>

        <Field label="State / Region" htmlFor={`${idPrefix}-region`}>
          {stateInUse ? (
            <Select
              value={value.region || undefined}
              onValueChange={(v) => update("region", v)}
              disabled={disabled}
            >
              <SelectTrigger id={`${idPrefix}-region`} className="w-full">
                <SelectValue placeholder="Select state" />
              </SelectTrigger>
              <SelectContent>
                {states.map((s) => (
                  <SelectItem key={s.id} value={s.code}>
                    {s.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          ) : (
            <input
              id={`${idPrefix}-region`}
              name="address-level1"
              type="text"
              autoComplete={ac("address-level1")}
              value={value.region}
              disabled={disabled || statesLoading}
              onChange={(e) => update("region", e.target.value)}
              className={inputClass}
              placeholder={
                !value.country
                  ? "Select a country first"
                  : statesLoading
                    ? "Loading…"
                    : "Enter state or region"
              }
            />
          )}
        </Field>
      </div>

      <div className="grid gap-4 sm:grid-cols-3">
        <Field label="City / Suburb" htmlFor={`${idPrefix}-city`}>
          <input
            id={`${idPrefix}-city`}
            name="address-level2"
            type="text"
            autoComplete={ac("address-level2")}
            value={value.city}
            disabled={disabled}
            onChange={(e) => update("city", e.target.value)}
            className={inputClass}
          />
        </Field>

        <Field label="Postal code" htmlFor={`${idPrefix}-postal`}>
          <input
            id={`${idPrefix}-postal`}
            name="postal-code"
            type="text"
            autoComplete={ac("postal-code")}
            value={value.postal}
            disabled={disabled}
            onChange={(e) => update("postal", e.target.value)}
            className={inputClass}
          />
        </Field>

        <Field label="Phone" htmlFor={`${idPrefix}-phone`}>
          <input
            id={`${idPrefix}-phone`}
            name="tel"
            type="tel"
            autoComplete={ac("tel")}
            value={value.phone}
            disabled={disabled}
            onChange={(e) => update("phone", e.target.value)}
            className={inputClass}
            aria-describedby={`${idPrefix}-phone-help`}
          />
          <p
            id={`${idPrefix}-phone-help`}
            className="text-xs text-[color:var(--ink-900)]/40 mt-1"
          >
            Required by carriers. ShipStation rejects rate requests for an
            origin address with no phone, and the storefront then shows no
            delivery options at all.
          </p>
        </Field>
      </div>
    </div>
  );
}

function Field({
  label,
  htmlFor,
  children,
}: {
  label: string;
  htmlFor: string;
  children: React.ReactNode;
}) {
  return (
    <div className="space-y-1.5">
      <label
        htmlFor={htmlFor}
        className="block text-sm font-medium text-[color:var(--ink-900)]"
      >
        {label}
      </label>
      {children}
    </div>
  );
}
