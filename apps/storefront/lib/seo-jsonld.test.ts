import { describe, expect, it } from "vitest";
import { jsonLdText, parseMerchantJsonLd } from "./seo";

describe("merchant JSON-LD", () => {
  it("cannot break out of the script tag, even when < is written as \\u003c", () => {
    // \u003c survives the edge firewall and JSON.parse turns it back into "<".
    const raw = '{"@type":"Store","name":"\\u003c/script\\u003e\\u003cb id=x\\u003e"}';
    const data = parseMerchantJsonLd(raw);
    expect(data).not.toBeNull();
    const text = jsonLdText(data);
    expect(text).not.toContain("<");
    expect(JSON.parse(text)).toEqual(data);
  });

  it("drops invalid JSON and non-object values", () => {
    expect(parseMerchantJsonLd("{not json")).toBeNull();
    expect(parseMerchantJsonLd('"just a string"')).toBeNull();
    expect(parseMerchantJsonLd(null)).toBeNull();
    expect(parseMerchantJsonLd('[{"@type":"Store"}]')).toEqual([{ "@type": "Store" }]);
  });
});
