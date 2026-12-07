// apps/admin/app/products/[id]/page.tsx
//
// Product detail edit page. Fetches the product + categories server-side
// and renders the shared ProductForm in "edit" mode.

import { noAccess, ReadOnlyFor, WriteControls } from "@/components/layout/NoAccess";
import { notFound } from "next/navigation";

import { getServerSessionContext } from "@/lib/auth/serverSession";
import {
  getProduct,
  listCategories,
  listPersonalisationFields,
} from "@/lib/api/marketplace-api";
import { listWarehouses } from "@/lib/api/warehouses-api";
import { Breadcrumbs } from "@/components/layout";
import { ProductForm } from "@/components/products/ProductForm";

interface PageProps {
  params: Promise<{ id: string }>;
}

export default async function ProductDetailPage({ params }: PageProps) {
  const denied = await noAccess("/products/[id]");
  if (denied) return denied;

  const { id } = await params;
  const session = await getServerSessionContext();
  const { tenantName, email, currentStore, role, userId, tenantId } = session;

  if (!currentStore) {
    notFound();
  }

  const [product, categories, warehouses, personalisationFields] = await Promise.all([
    getProduct(currentStore.id, id, { userId, tenantId }),
    listCategories(currentStore.id, { userId, tenantId }),
    // Drives the per-warehouse stock editor (#177 PR 5e). With fewer than
    // two the form renders exactly as it did before.
    listWarehouses(currentStore.id, { userId, tenantId }),
    // Personalisation fields (#962). Returns [] for a role that cannot
    // see them, so the page still renders.
    listPersonalisationFields(currentStore.id, id, { userId, tenantId }),
  ]);

  if (!product) {
    notFound();
  }

  return (
    <main className="flex flex-col gap-8">
      <Breadcrumbs
        items={[
          { label: "Products", href: "/products" },
          { label: product.title },
        ]}
      />
      <ReadOnlyFor route="/products/[id]" />
      <WriteControls route="/products/[id]">
        <ProductForm
          mode="edit"
          storeId={currentStore.id}
          initialProduct={product}
          categories={categories}
          currencyCode={currentStore.currency_code}
          storeCountryCode={currentStore.country_code}
          canDelete={role === "owner"}
          canArchive={role === "owner" || role === "admin"}
          session={{ userId, tenantId }}
          storeSlug={currentStore.slug}
          warehouses={warehouses}
          initialPersonalisationFields={personalisationFields}
        />
      </WriteControls>
    </main>
  );
}
