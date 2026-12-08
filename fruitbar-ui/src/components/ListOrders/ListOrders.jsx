import React from 'react';
import ResourceList from '../shared/ResourceList';
import { readOrdersList } from '../../api/OrderAPI';
import { money } from '../../utils/format';
import useToken from '../App/useToken';
const columns = [
  { label: 'Account', render: order => order.ownername || 'Account unavailable' },
  { label: 'Items', render: order => (order.items || []).reduce((count, item) => count + item.quantity, 0) },
  { label: 'Total', render: order => money(order.total) },
];
const sortOptions = [
  { value: 'id', label: 'ID' }, { value: 'total', label: 'Total' },
  { value: 'created_at', label: 'Created' }, { value: 'updated_at', label: 'Last updated' },
];
export default function ListOrders() {
  const { claims } = useToken();
  return <ResourceList title="Orders" singular="order" eyebrow="Orders" description="Create and manage fruit orders." readList={readOrdersList} columns={columns} ownerFilter={claims.UserRole === 'admin' || claims.UserRole === 'employee'} sortOptions={sortOptions} />;
}
