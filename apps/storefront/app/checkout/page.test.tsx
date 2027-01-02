// @vitest-environment jsdom
// @vitest-environment-options {"url":"https://fanzonebattleground.com/checkout"}
import { act, cleanup, fireEvent, render, waitFor } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import CheckoutPage from "./page";
import { fetchPaymentMethods, fetchShippingOptions, fetchShippingRates } from "@/lib/api/checkout-api";

vi.mock("next/navigation",()=>({usePathname:()=>"/checkout",useRouter:()=>({push:vi.fn(),refresh:vi.fn()})}));
const cart=vi.hoisted(()=>({items:[] as unknown[]}));
vi.mock("@/components/CartProvider",()=>({useCart:()=>({storeSlug:"new-demo-store",items:cart.items,subtotal:0,count:cart.items.length,clear:vi.fn(),holdExpiresAt:null})}));
vi.mock("@/components/personalisation/usePersonalisationPreviews",()=>({usePersonalisationPreviews:()=>new Map()}));
vi.mock("@/lib/api/checkout-api",async(importOriginal)=>({...(await importOriginal<typeof import("@/lib/api/checkout-api")>()),fetchPaymentMethods:vi.fn(async()=>[]),fetchShippingOptions:vi.fn(async()=>[]),fetchShippingRates:vi.fn(async()=>[])}));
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
it("shows a single delivery rate without a radio choice",async()=>{
 cart.items=[{id:"i1",product_id:"p1",variant_id:"v1",name:"Saree",price:1499,quantity:1}];
 const saved={id:"a1",name:"Asha Rao",line1:"1 MG Road",city:"Pune",region:"MH",postal_code:"411001",country_code:"IN",phone:"9876543210"};
 vi.stubGlobal("fetch",vi.fn(async(url:string)=>Response.json({data:String(url).includes("addresses")?[saved]:[]})));
 vi.mocked(fetchShippingRates).mockResolvedValue([{service:"std",carrier:"delhivery",service_name:"Standard Shipping",price:"56.78",currency_code:"INR",estimated_days:7}] as never);
 let view!: ReturnType<typeof render>;
 await act(async()=>{ view=render(<CheckoutPage/>); });
 await waitFor(()=>expect(view.getByText("1 MG Road",{exact:false})).toBeTruthy());
 fireEvent.click(view.getByText("1 MG Road",{exact:false}).closest("button")!);
 await waitFor(()=>expect(fetchShippingRates).toHaveBeenCalled(),{timeout:3000});
 await waitFor(()=>expect(view.getByText("Standard Shipping")).toBeTruthy(),{timeout:3000});
 expect(view.container.querySelector('input[name="shipping-method"]')).toBeNull();
 expect(view.queryByText("Choose a delivery option")).toBeNull();
 cart.items=[];
});
it("opens checkout for a store that ships to one country",async()=>{
 cart.items=[{id:"i1",product_id:"p1",variant_id:"v1",name:"Dish",price:22,quantity:1}];
 vi.stubGlobal("fetch",vi.fn(async()=>Response.json({data:[]})));
 vi.mocked(fetchShippingOptions).mockResolvedValueOnce([{carrier:"auspost",services:["standard"],supported_countries:["AU"]}] as never);
 let view!: ReturnType<typeof render>;
 await act(async()=>{ view=render(<CheckoutPage/>); });
 await waitFor(()=>expect(view.getByText("Only destination served")).toBeTruthy());
 expect(view.getByText("Australia")).toBeTruthy();
 cart.items=[];
});
