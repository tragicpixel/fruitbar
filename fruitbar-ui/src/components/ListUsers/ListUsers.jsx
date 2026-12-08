import React from 'react';
import ResourceList from '../shared/ResourceList';
import { readUsersPage } from '../../api/UserAPI';
import useToken from '../App/useToken';
const columns = [{ label: 'Name', render: user => user.name }, { label: 'Role', render: user => user.role }];
export default function ListUsers() {
  const { claims } = useToken();
  return <ResourceList title="Users" singular="user" readPage={readUsersPage} columns={columns} allowCreate={claims.UserRole === 'admin'} />;
}
