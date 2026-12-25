import { noAccess, ReadOnlyFor, WriteControls } from "@/components/layout/NoAccess";
import { getServerSessionContext } from "@/lib/auth/serverSession";
import { listCategories } from "@/lib/api/marketplace-api";
import { listShippingConfigs } from "@/lib/api/settings-api";

import { AdminPage } from "@/components/layout";
import { CategoriesFeaturedManager } from "@/components/products/CategoriesFeaturedManager";

export default async function CategoriesPage() {
  const denied = await noAccess("/products/categories");
  if (denied) return denied;

  const session = await getServerSessionContext();
  const { currentStore, userId, tenantId } = session;

  if (!currentStore) {
    return (
      <AdminPage readOnlyNotice={<ReadOnlyFor route="/products/categories" />}
        eyebrow="Catalogue"
        title="Categories"
        description="Select a store to manage categories."
      >
        <p className="text-sm text-foreground-secondary">
          No store selected.
        </p>
      </AdminPage>
    );
  }

  const [categories, shipping] = await Promise.all([
    listCategories(currentStore.id, { userId, tenantId }),
    listShippingConfigs(currentStore.id, { userId, tenantId }).catch(() => []),
  ]);
  const usesEasyship = shipping.some((c) => c.provider === "easyship");

  return (
    <AdminPage readOnlyNotice={<ReadOnlyFor route="/products/categories" />}
      eyebrow="Catalogue"
      title="Categories"
      description="Feature up to a handful of categories — those will surface on the storefront products page. The rest remain browsable via the full /categories listing."
    >
      <WriteControls route="/products/categories">
        <CategoriesFeaturedManager
          storeId={currentStore.id}
          categories={categories}
          showEasyshipType={usesEasyship}
        />
      </WriteControls>
    </AdminPage>
  );
}
