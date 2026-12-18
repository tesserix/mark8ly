"use client";
import { useState, useTransition } from "react";
import type { Warehouse } from "@/lib/api/warehouses-api";
import { connectShiprocket } from "@/app/(admin)/settings/shipping/shiprocket-actions";

export function ShiprocketConnection({
  warehouses,
  saved,
}: {
  warehouses: Warehouse[];
  saved: boolean;
}) {
  const [pending, start] = useTransition();
  const [message, setMessage] = useState("");
  const eligible = warehouses.filter(
    (w) => w.country_code === "IN" && !w.archived_at,
  );
  return (
    <details className="mt-3 border-t pt-3">
      <summary className="cursor-pointer font-medium">
        Verify a real Shiprocket account (optional)
      </summary>
      <p className="my-2">
        This contacts Shiprocket for login and pickup verification only. Live
        bookings remain off.
      </p>
      <ol className="list-decimal pl-5">
        <li>Verify your Indian pickup location in Shiprocket.</li>
        <li>
          Under Settings → API → Add New API User, create a dedicated user with
          pickup access and a separate email from your dashboard login.
        </li>
        <li>
          Choose the matching warehouse and enter the API user details. Mark8ly
          encrypts them for this store.
        </li>
      </ol>
      {eligible.length === 0 ? (
        <p>Add an Indian warehouse under Ships from first.</p>
      ) : (
        <form
          data-private="true"
          className="ph-no-capture mt-3 grid gap-3"
          autoComplete="off"
          onSubmit={(event) => {
            event.preventDefault();
            const form = event.currentTarget;
            const data = new FormData(form);
            const input = {
              warehouse_id: data.get("warehouse_id"),
              ...(saved && !data.get("email") && !data.get("password")
                ? {}
                : { email: data.get("email"), password: data.get("password") }),
            };
            form.reset();
            if (window.location.protocol !== "https:") {
              setMessage("Open settings over HTTPS to continue.");
              return;
            }
            setMessage("");
            start(async () => {
              try {
                setMessage(await connectShiprocket(input));
              } catch {
                setMessage(
                  "Refresh settings to check whether verification completed.",
                );
              }
            });
          }}
        >
          {saved && (
            <p>
              Credentials saved. Leave both fields blank to recheck, or enter
              both to replace them.
            </p>
          )}
          <label>
            Pickup warehouse
            <select
              required
              name="warehouse_id"
              className="block w-full rounded border p-2"
            >
              {eligible.map((w) => (
                <option key={w.id} value={w.id}>
                  {w.name}
                </option>
              ))}
            </select>
          </label>
          <label>
            API user email
            <input
              data-private="true"
              type="email"
              required={!saved}
              name="email"
              autoComplete="off"
              className="block w-full rounded border p-2"
            />
          </label>
          <label>
            API user password
            <input
              data-private="true"
              type="password"
              required={!saved}
              name="password"
              autoComplete="new-password"
              className="block w-full rounded border p-2"
            />
          </label>
          <button
            disabled={pending}
            className="rounded bg-foreground p-2 text-background"
            type="submit"
          >
            {pending ? "Verifying…" : "Verify and save"}
          </button>
        </form>
      )}
      <p role="status">{message}</p>
    </details>
  );
}
