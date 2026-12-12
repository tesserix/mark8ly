import { chromium, expect } from '@playwright/test';
import path from 'node:path';
import { mkdir } from 'node:fs/promises';
const origin = 'https://new-demo-store.dev.mark8ly.com';
const output = path.resolve(process.argv[2] ?? '/tmp/mark8ly-cli-storefront');
await mkdir(output, { recursive: true });
const browser = await chromium.launch({ executablePath: process.env.MARK8LY_CHROMIUM_PATH });
try {
  const page = await browser.newPage({ viewport: { width: 1440, height: 1100 } });
  const errors = [];
  page.on('pageerror', (error) => errors.push(error.name));
  const response = await page.goto(origin, { waitUntil: 'domcontentloaded' });
  if (response.status() !== 200) throw new Error('Storefront homepage did not return 200');
  // Public branding uses a five-minute cache; reload until the saved configuration propagates.
  await expect.poll(async () => {
    await page.reload({ waitUntil: 'domcontentloaded' });
    return page.getByRole('heading', { name: 'Made for everyday adventures.', exact: true }).count();
  }, { timeout: 360_000, intervals: [1_000, 3_000, 5_000] }).toBe(1);
  await expect(page.getByRole('link', {name:'Our story',exact:true})).toHaveAttribute('href','/pages/about');
  await expect(page.getByRole('heading',{name:'Small essentials. More possibilities.',exact:true})).toBeVisible();
  await expect(page.locator('footer').getByRole('link',{name:'Shop the collection',exact:true})).toHaveAttribute('href','/products');
  await expect(page.locator('meta[property="og:image"]').first()).toHaveAttribute('content', /cdn\.dev\.mark8ly\.com/);
  await expect(page.getByText('Canvas Adventure Backpack', { exact: true }).first()).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText('Everyday Ceramic Mug', { exact: true }).first()).toBeVisible();
  await expect(page.getByText('Weekend Trail Sneakers', { exact: true }).first()).toBeVisible();
  await page.getByText('Canvas Adventure Backpack', { exact: true }).first().scrollIntoViewIfNeeded();
  await expect.poll(async () => page.locator('img').evaluateAll((nodes) => nodes.filter((node) => node.complete && node.naturalWidth > 0).length)).toBeGreaterThanOrEqual(3);
  await page.screenshot({ path: path.join(output, 'homepage.png'), fullPage: true });
  const images = await page.locator('img').evaluateAll((nodes) => nodes.map((node) => ({ loaded: node.complete && node.naturalWidth > 0, alt: node.alt })));
  if (images.filter((image) => image.loaded).length < 3) throw new Error('Storefront images did not load');
  await page.goto(`${origin}/products/cli-demo-canvas-backpack`, { waitUntil: 'domcontentloaded' });
  await expect(page.getByRole('heading', { name: 'Canvas Adventure Backpack', exact: true })).toBeVisible();
  await expect(page.getByRole('button', { name: /add to cart/i })).toBeEnabled();
  await page.screenshot({ path: path.join(output, 'product.png'), fullPage: true });
  for (const [slug, title] of [['about', 'About New Demo Store'], ['shipping', 'Shipping and delivery'], ['returns', 'Returns policy']]) {
    const response = await page.goto(`${origin}/pages/${slug}`, { waitUntil: 'domcontentloaded' });
    if (response.status() !== 200) throw new Error(`Page ${slug} did not return 200`);
    await expect(page.getByRole('heading', { name: title, exact: true })).toBeVisible();
  }
  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto(origin, { waitUntil: 'domcontentloaded' });
  await expect(page.getByText('Canvas Adventure Backpack', { exact: true }).first()).toBeVisible();
  await page.screenshot({ path: path.join(output, 'mobile.png'), fullPage: true });
  console.log(JSON.stringify({ origin, verified: ['homepage hero and story', 'footer navigation', 'SEO social image', '3 product cards', 'uploaded images', 'product detail', 'add-to-cart availability', 'published content pages', 'mobile layout'], loadedImages: images.filter((image) => image.loaded).length, browserErrors: errors, screenshots: output }));
} finally {
  await browser.close();
}
