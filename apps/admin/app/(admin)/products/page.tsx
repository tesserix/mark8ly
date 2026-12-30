import { noAccess, ReadOnlyFor } from "@/components/layout/NoAccess";
import Link from "next/link";

import { SafeLink } from "@/components/SafeLink";
import { Plus } from "lucide-react";

import { getServerSessionContext } from "@/lib/auth/serverSession";
import { canView } from "@/lib/auth/page-access";
import {
  listProducts,
  listCategories,
  fetchAssistedStatus,
  type ListProductsQuery,
  type AdminStore,
} from "@/lib/api/marketplace-api";

import { AdminPage } from "@/components/layout";
import { ProductsListFilters } from "@/components/products/ProductsListFilters";
import { ProductsListSummary } from "@/components/products/ProductsListSummary";
import { ProductsList } from "@/components/products/ProductsList";
import { ProductsListPagination } from "@/components/products/ProductsListPagination";
import { ProductsListEmpty } from "@/components/products/ProductsListEmpty";

interface ProductsPageProps {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}

export default async function ProductsPage({
  searchParams,
}: ProductsPageProps) {
  const denied = await noAccess("/products");
  if (denied) return denied;

  const session = await getServerSessionContext();
  const { currentStore, role, userId, tenantId, stores } = session;
  const params = await searchParams;

  const query = parseSearchParams(params);
  const canCreate = role === "owner" || role === "admin";

  const description =
    "Every item you sell across this store — inventory, pricing, variants, and visibility.";

  if (!currentStore) {
    return (
      <AdminPage readOnlyNotice={<ReadOnlyFor route="/products" />} eyebrow="Catalogue" title="Products" description={description}>
        <ProductsListEmpty variant="no-products" />
      </AdminPage>
    );
  }

  const [response, categories] = await Promise.all([
    listProducts(currentStore.id, query, { userId, tenantId }),
    listCategories(currentStore.id, { userId, tenantId }),
  ]);

  const products = response?.data ?? [];

  // Map platform-api Store[] to AdminStore[] for the copy dialog
  const adminStores: AdminStore[] = stores.map((s) => ({
    id: s.id,
    name: s.name,
    slug: s.slug,
    country_code: s.country_code,
    currency_code: s.currency_code,
    status: s.status,
  }));
  const meta = response?.meta ?? {
    page: 1,
    page_size: query.pageSize ?? 20,
    total: 0,
    total_pages: 0,
  };
  const hasActiveFilters = !!query.status || !!query.search;
  const isEmpty = products.length === 0;
  const assistedStatus =
    isEmpty && !hasActiveFilters && canView(role, "/support/assisted-setup")
      ? await fetchAssistedStatus(currentStore.id, { userId, tenantId })
      : null;

  const buildHref = (page: number) => {
    const p = new URLSearchParams();
    if (query.status) p.set("status", query.status);
    if (query.search) p.set("search", query.search);
    if (query.pageSize) p.set("page_size", String(query.pageSize));
    if (page > 1) p.set("page", String(page));
    const qs = p.toString();
    return qs ? `/products?${qs}` : "/products";
  };

  return (
    <AdminPage readOnlyNotice={<ReadOnlyFor route="/products" />}
      eyebrow="Catalogue"
      title="Products"
      description={description}
      actions={
        <div className="flex items-center gap-3">
          <Link
            href="/products/categories"
            className="text-sm text-foreground-secondary underline-offset-4 transition-colors hover:text-[color:var(--moss-700)] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]"
          >
            Categories
          </Link>
          {/* Importing goes through Set up from your files: it reads any spreadsheet, matches photos and only adds what is new. */}
          {canCreate ? (
            <Link
              href="/support/assisted-setup"
              className="text-sm text-foreground-secondary underline-offset-4 transition-colors hover:text-[color:var(--moss-700)] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]"
            >
              Import from a spreadsheet
            </Link>
          ) : null}
          {canCreate && !isEmpty ? (
            <Link
              href="/products/photos"
              className="text-sm text-foreground-secondary underline-offset-4 transition-colors hover:text-[color:var(--moss-700)] hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]"
            >
              Add photos
            </Link>
          ) : null}
          {canCreate ? (
            // SafeLink, not a bare <Link> (#1019): a <Link> clicked
            // before the client router is ready has its click silently
            // discarded, and this is the primary CTA on a list page a
            // merchant lands on and clicks immediately.
            <SafeLink
              href="/products/new"
              className="inline-flex items-center gap-2 rounded-md bg-[color:var(--ink-900)] px-4 py-2 text-sm font-medium text-[color:var(--primary-foreground)] transition-colors hover:bg-[color:var(--moss-700)] focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-[color:var(--moss-700)]"
            >
              <Plus className="h-4 w-4" aria-hidden="true" />
              New product
            </SafeLink>
          ) : null}
        </div>
      }
    >
      <div className="flex flex-col gap-4">
        <ProductsListFilters />
        <ProductsListSummary meta={meta} statusFilter={query.status} />
      </div>

      {isEmpty ? (
        <ProductsListEmpty
          variant={hasActiveFilters ? "no-matches" : "no-products"}
          clearFiltersHref={hasActiveFilters ? "/products" : undefined}
          assistedStatus={assistedStatus ?? undefined}
        />
      ) : (
        <>
          <ProductsList
            products={products}
            storeId={currentStore.id}
            role={role}
            stores={adminStores}
            categories={categories}
          />
          <ProductsListPagination
            currentPage={meta.page}
            totalPages={meta.total_pages}
            buildHref={buildHref}
          />
        </>
      )}
    </AdminPage>
  );
}

function parseSearchParams(
  raw: Record<string, string | string[] | undefined>,
): ListProductsQuery {
  const status = typeof raw.status === "string" ? raw.status : undefined;
  const search = typeof raw.search === "string" ? raw.search : undefined;
  const page =
    typeof raw.page === "string" ? Number.parseInt(raw.page, 10) : undefined;
  const pageSize =
    typeof raw.page_size === "string"
      ? Number.parseInt(raw.page_size, 10)
      : undefined;
  const validStatus =
    status === "draft" || status === "active" || status === "archived"
      ? status
      : undefined;
  return {
    status: validStatus,
    search: search || undefined,
    page: page && page > 0 ? page : undefined,
    pageSize:
      pageSize && pageSize > 0 && pageSize <= 100 ? pageSize : undefined,
  };
}
