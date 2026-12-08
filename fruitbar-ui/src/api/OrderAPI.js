import { resourceAPI } from './client';
const api = resourceAPI('orders');
export const pageDirectionAfter = 'after';
export const pageDirectionBefore = 'before';
export const createOrder = api.create;
export const readSingleOrder = api.read;
export const readOrdersPage = api.page;
export const updateOrderFull = api.update;
export const deleteOrder = api.remove;
