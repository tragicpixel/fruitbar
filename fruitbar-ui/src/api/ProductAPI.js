import { resourceAPI } from './client';
const api = resourceAPI('products');
export const pageDirectionAfter = 'after';
export const pageDirectionBefore = 'before';
export const createProduct = api.create;
export const readSingleProduct = api.read;
export const readProductsPage = api.page;
export const updateProductFull = api.update;
export const deleteProduct = api.remove;
