import { noAccess } from "@/components/layout/NoAccess";
import { AdminPage } from "@/components/layout";
import { AddPhotosClient, type PhotoProduct } from "@/components/products/AddPhotosClient";
import { listProducts } from "@/lib/api/marketplace-api";
import { getServerSessionContext } from "@/lib/auth/serverSession";

const PAGE_SIZE = 100; // the API's maximum
const MAX_PAGES = 20;

/** /products/photos: add photos to products the store already has, matched by name. Free: no AI run. */
export default async function AddPhotosPage() {
  const denied = await noAccess("/products/photos");
  if (denied) return denied;

  const { currentStore, userId, tenantId } = await getServerSessionContext();
  const products: PhotoProduct[] = [];
  if (currentStore) {
    // shortcut: loads up to 2,000 products to match against; a bigger catalogue needs a server-side match.
    for (let page = 1; page <= MAX_PAGES; page++) {
      const res = await listProducts(currentStore.id, { page, pageSize: PAGE_SIZE }, { userId, tenantId });
      for (const p of res?.data ?? []) products.push({ id: p.id, title: p.title, handle: p.handle, photos: p.media?.length ?? 0 });
      if (!res || page >= (res.meta.total_pages ?? 1)) break;
    }
  }

  return (
    <AdminPage
      eyebrow="Catalogue"
      title="Add photos"
      description="Add photos to products you already have. We match them by name and you can change any match. Free: no AI and no run used."
    >
      {!currentStore ? (
        <p className="text-sm text-foreground-secondary">Create a store first, then come back here.</p>
      ) : products.length === 0 ? (
        <p className="text-sm text-foreground-secondary">Add products first. Photos are matched to products you already have.</p>
      ) : (
        <AddPhotosClient storeId={currentStore.id} products={products} />
      )}
    </AdminPage>
  );
}
