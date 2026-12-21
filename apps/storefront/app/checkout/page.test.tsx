// @vitest-environment jsdom
// @vitest-environment-options {"url":"https://fanzonebattleground.com/checkout"}
import { act, cleanup, render, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import CheckoutPage from "./page";
import { fetchPaymentMethods, fetchShippingOptions } from "@/lib/api/checkout-api";

vi.mock("next/navigation",()=>({usePathname:()=>"/checkout",useRouter:()=>({push:vi.fn(),refresh:vi.fn()})}));
const cart=vi.hoisted(()=>({items:[] as unknown[]}));
vi.mock("@/components/CartProvider",()=>({useCart:()=>({storeSlug:"new-demo-store",items:cart.items,subtotal:0,count:cart.items.length,clear:vi.fn(),holdExpiresAt:null})}));
vi.mock("@/components/personalisation/usePersonalisationPreviews",()=>({usePersonalisationPreviews:()=>new Map()}));
vi.mock("@/lib/api/checkout-api",async(importOriginal)=>({...(await importOriginal<typeof import("@/lib/api/checkout-api")>()),fetchPaymentMethods:vi.fn(async()=>[]),fetchShippingOptions:vi.fn(async()=>[])}));
afterEach(()=>{ cleanup(); vi.unstubAllGlobals(); });
it("loads checkout APIs for the resolved cart store on a custom domain",async()=>{
 vi.stubGlobal("fetch",vi.fn(async()=>Response.json({data:[]})));
 await act(async()=>{ render(<CheckoutPage/>); });
 await waitFor(()=>expect(fetchPaymentMethods).toHaveBeenCalledWith("new-demo-store"));
 expect(fetchShippingOptions).toHaveBeenCalledWith("new-demo-store");
});
it("shows a single payment method without a radio choice, and a choice when there are two",async()=>{
 cart.items=[{id:"i1",product_id:"p1",variant_id:"v1",name:"Saree",price:1499,quantity:1}];
 vi.stubGlobal("fetch",vi.fn(async()=>Response.json({data:[]})));
 vi.mocked(fetchPaymentMethods).mockResolvedValueOnce([{provider:"razorpay"}] as never);
 let view!: ReturnType<typeof render>;
 await act(async()=>{ view=render(<CheckoutPage/>); });
 await waitFor(()=>expect(view.getByText("Card, UPI, or Netbanking")).toBeTruthy());
 expect(view.container.querySelector('input[name="payment-provider"]')).toBeNull();
 cleanup();
 vi.mocked(fetchPaymentMethods).mockResolvedValueOnce([{provider:"razorpay"},{provider:"stripe"}] as never);
 await act(async()=>{ view=render(<CheckoutPage/>); });
 await waitFor(()=>expect(view.container.querySelectorAll('input[name="payment-provider"]').length).toBe(2));
 cart.items=[];
});
