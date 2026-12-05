// Store URL (slug) rules; the server enforces the same in
// services/marketplace-api/internal/platform/store (ValidateNewSlug).
export const SLUG_PATTERN = /^[a-z0-9][a-z0-9-]{1,61}[a-z0-9]$/;

// A slug ending in "admin" would be served the admin app (*admin.<base>).
export const isReservedSlug = (slug: string) => slug.endsWith("admin");

export const RESERVED_SLUG_MESSAGE = 'Store URLs can\'t end in "admin"';
