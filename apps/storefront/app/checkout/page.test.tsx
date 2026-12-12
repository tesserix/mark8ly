// @vitest-environment jsdom
// @vitest-environment-options {"url":"https://fanzonebattleground.com/checkout"}
import { act, cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import CheckoutPage from "./page";
import { fetchPaymentMethods, fetchShippingOptions } from "@/lib/api/checkout-api";

vi.mock("next/navigation",()=>({usePathname:()=>"/checkout",useRouter:()=>({push:vi.fn(),refresh:vi.fn()})}));
vi.mock("@/components/CartProvider",()=>({useCart:()=>({storeSlug:"new-demo-store",items:[],subtotal:0,count:0,clear:vi.fn(),holdExpiresAt:null})}));
vi.mock("@/components/personalisation/usePersonalisationPreviews",()=>({usePersonalisationPreviews:()=>new Map()}));
vi.mock("@/lib/api/checkout-api",async(importOriginal)=>({...(await importOriginal<typeof import("@/lib/api/checkout-api")>()),fetchPaymentMethods:vi.fn(async()=>[]),fetchShippingOptions:vi.fn(async()=>[])}));
afterEach(()=>{ cleanup(); vi.unstubAllGlobals(); });
it("loads checkout APIs for the resolved cart store on a custom domain",async()=>{
 vi.stubGlobal("fetch",vi.fn(async()=>Response.json({data:[]})));
 await act(async()=>{ render(<CheckoutPage/>); });
 await waitFor(()=>expect(fetchPaymentMethods).toHaveBeenCalledWith("new-demo-store"));
 expect(fetchShippingOptions).toHaveBeenCalledWith("new-demo-store");
});
