import React from 'react';
import ResourceList from '../shared/ResourceList';
import { readOrdersPage } from '../../api/OrderAPI';
import { money } from '../../utils/format';
const columns = [
  { label: 'Owner', render: order => order.ownerid },
  { label: 'Items', render: order => (order.items || []).reduce((count, item) => count + item.quantity, 0) },
  { label: 'Total', render: order => money(order.total) },
];
export default function ListOrders() {
  return <ResourceList title="Orders" singular="order" readPage={readOrdersPage} columns={columns} />;
}
