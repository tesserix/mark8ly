# ShipStation V2 setup

Manual delivery remains available. On development, simulated shipping lets a store test checkout without buying postage. Production accepts only live ShipStation accounts. A paused live connection does not supply rates. To use your own account, sign in as the store owner.

1. Create a warehouse in Mark8ly with a complete address and phone number. Select it in shipping settings.
2. In ShipStation, open **Settings → Account → API Settings**, select **V2** and generate a key. Use **Live** for a ShipStation web account, even when Mark8ly is running in development. Only a sandbox key starting with `TEST_` uses **Test**. V1 key and secret pairs cannot be used.
3. Paste the key into the ShipStation form and choose **Check ShipStation account**. This reads carriers and compares warehouse addresses without saving or publishing. If there are no usable carriers, complete [carrier activation](https://docs.shipstation.com/using-shipstation-carriers) and billing steps in ShipStation. An account balance alone does not guarantee rates. Untick **Active** to save a paused connection.
4. To publish the selected location as both ship-from and return address, tick the warehouse checkbox and save. Matching addresses are reused. Resolve conflicting names in ShipStation first. After an interrupted save, check again before retrying. A remote warehouse can exist even if saving locally failed.
5. Check again and activate when ready. Verify the store's delivery mode and test a quote with a supported destination and parcel weight. Live labels consume real postage. Confirm the carrier, service and amount before purchasing.

## What syncs

Quick rate requests avoid creating orders for abandoned carts. Label creation sends shipment details with the Mark8ly order reference. ShipStation calls API shipments orders in its web app, and labels appear as shipments. Manual delivery, simulations and historical orders are not exported. Tracking, return labels and voids depend on carrier support. A void request requires carrier confirmation.

The existing provider identifier `shipengine` is retained for stored configurations and clients. Owner-only POST `settings/shipping/shipstation/check` previews the same input as PUT `settings/shipping/shipengine`. Use `warehouse_id`, `mode`, `is_active` and one `api_key`. Only PUT with `publish_warehouse: true` may create a location. Leave the key blank on edits to reuse it. Keys are stored as immutable tenant and store scoped SSM SecureStrings. Retirement of superseded parameters is a separate control-plane operation.

[API access](https://help.shipstation.com/hc/en-us/articles/360025856212-ShipStation-API) · [V2 reference](https://docs.shipstation.com/) · [Rates](https://docs.shipstation.com/rate-shopping) · [Labels](https://docs.shipstation.com/create-labels)
