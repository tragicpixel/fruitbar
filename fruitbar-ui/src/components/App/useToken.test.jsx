import { expect, it } from 'vitest';
import { tokenClaims } from './useToken';

it('rejects malformed UTF-8 instead of exposing a corrupted username', () => {
  const payload = btoa('{"UserName":"\xC3("}');
  expect(tokenClaims(`header.${payload}.signature`)).toEqual({});
});

it.each(['broken', 'header.%%%.signature', `header.${btoa('{broken json}')}.signature`])(
  'handles malformed JWT payloads without throwing: %s', token => {
    expect(tokenClaims(token)).toEqual({});
  },
);
