import {
  CHECKED_ON_LABEL,
  INDIA_COST_TABLE,
  REGIONS,
  type CellValue,
  type RegionId,
} from "@/lib/competitors";

/* Price + feature table for the comparison landing pages. A real <table>
   so a screen reader can navigate it; ticks carry a visually hidden "Yes"
   and blanks carry "Not stated", so nothing is conveyed by a glyph alone.
   Data, and the source URL behind every competitor column, lives in
   lib/competitors.ts. */

function Cell({ value }: { value: CellValue }) {
  if (value === true) {
    return (
      <>
        <span aria-hidden="true">✓</span>
        <span className="sr-only">Yes</span>
      </>
    );
  }
  if (value === false) {
    return (
      <>
        <span aria-hidden="true">✗</span>
        <span className="sr-only">No</span>
      </>
    );
  }
  if (value === null) {
    return (
      <>
        <span aria-hidden="true">—</span>
        <span className="sr-only">Not stated by the vendor</span>
      </>
    );
  }
  return <>{value}</>;
}

const LINK =
  "text-foreground underline decoration-moss-700 decoration-2 underline-offset-4 hover:text-moss-700";

export function ComparisonTable({
  region,
  includeCostTable = false,
}: {
  region: RegionId;
  includeCostTable?: boolean;
}) {
  const data = REGIONS[region];
  const sources = data.vendors.flatMap((v) => v.sources);
  const uniqueSources = sources.filter(
    (s, i) => sources.findIndex((o) => o.url === s.url) === i,
  );

  return (
    <section className="border-t border-border-subtle py-16 sm:py-24">
      <div className="mx-auto max-w-6xl px-6">
        <p className="eyebrow mb-5">Prices and features</p>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[40rem] border-collapse text-left text-sm">
            <caption className="mb-4 text-left text-base text-foreground">
              {data.caption}
            </caption>
            <thead>
              <tr className="border-b border-border-subtle">
                <td className="px-4 py-4">
                  <span className="sr-only">Feature</span>
                </td>
                <th scope="col" className="px-4 py-4 align-bottom font-serif text-lg font-medium text-moss-700">
                  Mark8ly Studio
                </th>
                {data.vendors.map((v) => (
                  <th
                    key={v.id}
                    scope="col"
                    className="px-4 py-4 align-bottom font-medium text-foreground-secondary"
                  >
                    {v.name}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {data.rows.map((row) => (
                <tr key={row.label} className="border-b border-border-subtle">
                  <th scope="row" className="px-4 py-4 align-top font-medium text-foreground">
                    {row.label}
                  </th>
                  {row.values.map((value, i) => (
                    <td
                      key={i}
                      className={`px-4 py-4 align-top ${i === 0 ? "font-medium text-foreground" : "text-foreground-secondary"}`}
                    >
                      <Cell value={value} />
                      {i > 0 && row.sources?.[i - 1] ? (
                        <>
                          {" "}
                          <a
                            href={row.sources[i - 1]!}
                            className={LINK}
                            aria-label={`Source for ${data.vendors[i - 1]!.name}: ${row.label}`}
                          >
                            [source]
                          </a>
                        </>
                      ) : null}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>

        {includeCostTable ? (
          <div className="mt-14 overflow-x-auto">
            <table className="w-full min-w-[32rem] border-collapse text-left text-sm">
              <caption className="mb-4 text-left text-base text-foreground">
                {INDIA_COST_TABLE.caption}
              </caption>
              <thead>
                <tr className="border-b border-border-subtle">
                  <td className="px-4 py-4">
                    <span className="sr-only">Plan</span>
                  </td>
                  {INDIA_COST_TABLE.salesColumns.map((s) => (
                    <th key={s} scope="col" className="px-4 py-4 text-right font-medium text-foreground-secondary">
                      ₹{s.toLocaleString("en-IN")} in sales
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {INDIA_COST_TABLE.rows.map((row) => (
                  <tr key={row.name} className="border-b border-border-subtle">
                    <th scope="row" className="px-4 py-4 font-medium text-foreground">
                      {row.name}
                    </th>
                    {row.costs.map((c, i) => (
                      <td key={i} className="px-4 py-4 text-right tabular-nums text-foreground-secondary">
                        ₹{c.toLocaleString("en-IN")}
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
            <p className="mt-4 max-w-3xl text-sm text-foreground-tertiary">{INDIA_COST_TABLE.note}</p>
          </div>
        ) : null}

        <p className="mt-6 max-w-3xl text-sm text-foreground-tertiary">
          {data.currencyNote} Prices checked on {CHECKED_ON_LABEL} from each company&rsquo;s pricing
          page: {uniqueSources.map((s, i) => (
            <span key={s.url}>
              {i > 0 ? ", " : ""}
              <a href={s.url} className={LINK}>
                {s.label}
              </a>
            </span>
          ))}
          . Prices change, so check the vendor before you decide. A dash means the vendor&rsquo;s page
          does not state it.
        </p>
      </div>
    </section>
  );
}
