import React from 'react';
import ResourceList from '../shared/ResourceList';
import { readProductsPage } from '../../api/ProductAPI';
import { money } from '../../utils/format';
import useToken from '../App/useToken';
const columns = [
  { label: 'Product', render: product => `${product.symbol} ${product.name}` },
  { label: 'Price', render: product => money(product.price) },
  { label: 'Stock', render: product => product.numInStock },
];
export default function ListProducts() {
  const { claims } = useToken();
  return <ResourceList title="Products" singular="product" readPage={readProductsPage} columns={columns} allowCreate={claims.UserRole === 'admin'} />;
}
