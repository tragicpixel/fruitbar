import React from 'react';
import ResourceList from '../shared/ResourceList';
import { readUsersList } from '../../api/UserAPI';
import useToken from '../App/useToken';
const columns = [{ label: 'Name', render: user => user.name }, { label: 'Role', render: user => <span className="badge">{user.role}</span> }];
const sortOptions = [
  { value: 'id', label: 'ID' }, { value: 'name', label: 'Name' }, { value: 'role', label: 'Role' },
  { value: 'created_at', label: 'Created' }, { value: 'updated_at', label: 'Last updated' },
];
export default function ListUsers() {
  const { claims } = useToken();
  return <ResourceList title="Users" singular="user" eyebrow="People" description="Manage demo accounts and access roles." readList={readUsersList} columns={columns} searchable roleFilter sortOptions={sortOptions} allowCreate={claims.UserRole === 'admin'} />;
}
