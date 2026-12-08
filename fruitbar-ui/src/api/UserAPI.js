import { resourceAPI } from './client';
const api = resourceAPI('users');
export const pageDirectionAfter = 'after';
export const pageDirectionBefore = 'before';
export const createUser = api.create;
export const readSingleUser = api.read;
export const readUsersPage = api.page;
export const updateUserFull = api.update;
export const deleteUser = api.remove;
