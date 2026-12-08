import { expect } from '@playwright/test';

export async function reloadSavedProduct(page, product) {
  await expect(page).toHaveURL(url => url.pathname === '/product' && url.searchParams.get('id') === String(product.ID));
  const origin = new URL(page.url()).origin;
  const [response] = await Promise.all([
    page.waitForResponse(response => {
      const url = new URL(response.url());
      return response.request().method() === 'GET' && url.origin === origin && url.pathname === '/api/products' && url.searchParams.get('id') === String(product.ID);
    }),
    page.reload(),
  ]);
  if (response.status() !== 200) throw new Error(`Product reload failed (HTTP ${response.status()}).`);
  // Zero is also the unloaded form's default, so require the loaded editor first.
  await expect(page.getByLabel('Name', { exact: true })).toHaveValue(product.name);
  await expect(page.getByRole('button', { name: 'Update product', exact: true })).toBeEnabled();
  await expect(page.getByLabel('Stock', { exact: true })).toHaveValue(String(product.numInStock));
  await page.getByRole('button', { name: 'Update product', exact: true }).scrollIntoViewIfNeeded();
}
