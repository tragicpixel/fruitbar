import React from 'react';
import ResourceList from '../shared/ResourceList';
import { readProductsList } from '../../api/ProductAPI';
import { money } from '../../utils/format';
import useToken from '../App/useToken';
const columns = [
  { label: 'Product', render: product => <span className="product-name">{product.symbol && <span className="product-symbol" aria-hidden="true">{product.symbol}</span>}<span>{product.name}</span></span> },
  { label: 'Price', render: product => money(product.price) },
  { label: 'Stock', render: product => <span className="badge">{product.numInStock}</span> },
];
const sortOptions = [
  { value: 'id', label: 'ID' }, { value: 'name', label: 'Name' },
  { value: 'price', label: 'Price' }, { value: 'stock', label: 'Stock' },
  { value: 'created_at', label: 'Created' }, { value: 'updated_at', label: 'Last updated' },
];
export default function ListProducts() {
  const { claims } = useToken();
  return <ResourceList title="Products" singular="product" eyebrow="Catalog" description="Keep fruit prices and stock up to date." readList={readProductsList} columns={columns} searchable sortOptions={sortOptions} allowCreate={claims.UserRole === 'admin'} />;
}
