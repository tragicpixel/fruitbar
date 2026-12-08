import React, { useState } from 'react';
import { afterEach, expect, it, vi } from 'vitest';
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import AccountPicker from './AccountPicker';
import { readAccounts } from '../../api/UserAPI';

vi.mock('../../api/UserAPI', () => ({ readAccounts: vi.fn() }));
afterEach(() => { cleanup(); vi.resetAllMocks(); });

function Picker({ initial = '1', ...props }) {
  const [value, setValue] = useState(initial);
  return <AccountPicker token="session" value={value} onChange={setValue} {...props} />;
}

it('keeps the selected account when searching and paging, and chooses accounts by name', async () => {
  const selected = { ID: 1, name: 'Original owner' };
  const later = { ID: 99, name: 'Later account' };
  readAccounts.mockImplementation(async (_, query) => {
    if (query.id) return { data: [String(query.id) === '99' ? later : selected] };
    if (query.q === 'Later') return { data: [later], range: 'accounts=99-99/1' };
    if (query.offset) return { data: [later], range: 'accounts=99-99/51' };
    return { data: Array.from({ length: 50 }, (_, i) => ({ ID: i + 2, name: `Account ${i + 2}` })), range: 'accounts=2-51/51' };
  });
  render(<Picker />);
  await screen.findByRole('option', { name: selected.name });
  await waitFor(() => expect(screen.getByLabelText('Account')).toBeEnabled());
  expect(screen.getByLabelText('Account')).toHaveValue('1');
  expect(screen.getByLabelText('Account')).toBeRequired();
  expect(screen.getByLabelText('Account')).toHaveAttribute('name', 'ownerid');
  fireEvent.click(screen.getByRole('button', { name: 'Next accounts' }));
  await screen.findByRole('option', { name: later.name });
  expect(screen.getByLabelText('Account')).toHaveValue('1');
  fireEvent.change(screen.getByLabelText('Search accounts'), { target: { value: 'Later' } });
  fireEvent.keyDown(screen.getByLabelText('Search accounts'), { key: 'Enter' });
  await waitFor(() => expect(readAccounts).toHaveBeenCalledWith('session', { q: 'Later', offset: 0, limit: 50 }, expect.any(AbortSignal)));
  await waitFor(() => expect(screen.getByLabelText('Account')).toBeEnabled());
  expect(screen.getByRole('option', { name: selected.name })).toBeInTheDocument();
  fireEvent.change(screen.getByLabelText('Account'), { target: { value: '99' } });
  expect(screen.getByLabelText('Account')).toHaveValue('99');
  await waitFor(() => expect(readAccounts).toHaveBeenCalledWith('session', { id: '99' }, expect.any(AbortSignal)));
});

it('shows a customer their own named account without fetching an account list', async () => {
  readAccounts.mockResolvedValue({ data: [{ ID: 3, name: 'Customer' }] });
  render(<Picker initial="3" readOnly />);
  await screen.findByRole('option', { name: 'Customer' });
  expect(screen.getByLabelText('Account')).toHaveValue('3');
  expect(screen.getByLabelText('Account')).toBeDisabled();
  expect(screen.queryByLabelText('Search accounts')).not.toBeInTheDocument();
  expect(readAccounts).toHaveBeenCalledTimes(1);
  expect(readAccounts).toHaveBeenCalledWith('session', { id: '3' }, expect.any(AbortSignal));
});

it('offers retry after a lookup failure without discarding the saved selection', async () => {
  readAccounts.mockRejectedValue(new Error('Unavailable'));
  render(<Picker readOnly />);
  expect(await screen.findByRole('alert')).toHaveTextContent('Could not load the selected account.');
  expect(screen.getByLabelText('Account')).toHaveValue('1');
  readAccounts.mockResolvedValue({ data: [{ ID: 1, name: 'Restored account' }] });
  fireEvent.click(screen.getByRole('button', { name: 'Retry accounts' }));
  await screen.findByRole('option', { name: 'Restored account' });
  expect(screen.queryByRole('alert')).not.toBeInTheDocument();
});

it('ignores a late name lookup after a different account is selected', async () => {
  let finishFirst;
  readAccounts.mockImplementation((_, query) => {
    if (query.id === '1') return new Promise(resolve => { finishFirst = resolve; });
    if (query.id === '2') return Promise.resolve({ data: [{ ID: 2, name: 'Chosen account' }] });
    return Promise.resolve({ data: [{ ID: 2, name: 'Chosen account' }], range: 'accounts=2-2/1' });
  });
  render(<Picker />);
  await screen.findByRole('option', { name: 'Chosen account' });
  fireEvent.change(screen.getByLabelText('Account'), { target: { value: '2' } });
  await waitFor(() => expect(readAccounts).toHaveBeenCalledWith('session', { id: '2' }, expect.any(AbortSignal)));
  finishFirst({ data: [{ ID: 1, name: 'Outdated account' }] });
  await waitFor(() => expect(screen.getByLabelText('Account')).toHaveValue('2'));
  expect(screen.queryByRole('option', { name: 'Outdated account' })).not.toBeInTheDocument();
});

it('supports an optional named filter without changing the editor defaults', async () => {
  readAccounts.mockResolvedValue({ data: [{ ID: 3, name: 'Customer' }] });
  render(<Picker initial="" id="account-filter" name="owner_id" required={false} emptyLabel="All accounts" />);
  await screen.findByRole('option', { name: 'Customer' });
  const picker = screen.getByLabelText('Account');
  expect(picker).toHaveAttribute('id', 'account-filter');
  expect(picker).toHaveAttribute('name', 'owner_id');
  expect(picker).not.toBeRequired();
  expect(picker).toHaveValue('');
  expect(screen.getByRole('option', { name: 'All accounts' })).toBeInTheDocument();
  expect(screen.getByLabelText('Search accounts')).toHaveAttribute('id', 'account-filter-search');
  expect(readAccounts).toHaveBeenCalledTimes(1);
});
