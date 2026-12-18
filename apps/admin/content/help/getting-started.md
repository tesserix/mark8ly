---
title: "Getting Started with Mark8ly"
category: "Getting Started"
order: 1
---

Welcome to Mark8ly. This guide walks you through everything you need to launch your first store — from configuring the basics to placing a test order — in under an hour.

Your admin dashboard is the control center for products, orders, customers, payments, and store configuration. The sidebar on the left is your primary navigation; almost every task is one or two clicks away.

## 1. Confirm your store details

Go to **Settings → Store Settings** and check that the following are correct:

- Business name
- Default currency
- Country and address
- Contact email

These values appear on invoices, transactional emails, and your storefront, so accuracy matters from day one.

## 2. Customize your storefront

Open **Settings → Storefront** to choose a theme and adjust your store's look.

- Pick a primary color and heading font that match your brand.
- Upload a logo (SVG or high-resolution PNG) and a favicon.
- Preview changes in real time before publishing.

> Mark8ly storefronts are designed to look polished out of the box — you only need to change what you actually want to. Don't over-customize on day one.

## 3. Connect a domain (optional)

Your store is live immediately at `yourstore.mark8ly.com`. To use your own domain, go to **Settings → Domains** and follow the setup flow.

See the [Custom Domains](/support/help/domains) article for the full DNS guide.

## 4. Add your first product

Navigate to **Products** and click **Add product**. At minimum, every listing needs:

- A clear, descriptive title
- One or more variants with a price
- At least one product image

Save the product as a **Draft** while you build it out, then switch the status to **Active** when it's ready to be visible on your storefront.

## 5. Set up payments

Customers can't check out until you've connected a payment gateway. Open **Settings → Payments** and configure one or both:

| Gateway | Best for | Methods |
| --- | --- | --- |
| Stripe | Most countries | Cards, Apple Pay, Google Pay |
| Razorpay | India | UPI, netbanking, wallets, cards |

Follow [Setting Up Payments](/support/help/payments) to connect Stripe in the browser or configure an existing sandbox with the CLI. Confirm test mode before placing a test order.

## 6. Configure shipping

Open **Settings → Shipping** to set up shipping zones and rates. A typical first setup is one domestic zone and one international zone, each with a flat rate or a free-shipping threshold.

## 7. Place a test order

Before flipping the switch on real traffic, place a test order from your storefront using your gateway's test card credentials. Walk through the full flow:

1. Add a product to the cart.
2. Enter shipping details.
3. Complete payment in test mode.
4. Confirm the order, confirmation email, and admin notification all appear correctly.

This catches misconfigured tax, shipping, or payment settings before a real customer hits them.

## Next steps

Once your test order succeeds, your store is ready for real customers. From here, you might want to:

- Set up tax rules under **Settings → Tax**.
- Invite teammates under **Settings → Team**.
- Explore **Marketing** for coupons, campaigns, and gift cards.

Need help? Open a ticket under **Support → Tickets** and our team will get back to you within one business day.
