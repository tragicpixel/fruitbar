import React from 'react';
import { Link } from 'react-router-dom';
import { resourceAPI } from '../../api/client';
import useRecordEditor from '../shared/useRecordEditor';
import EditorStatus from '../shared/EditorStatus';
import Field, { useFieldErrors, ValidationSummary } from '../shared/Field';
const api = resourceAPI('products');
const empty = () => ({ name: '', symbol: '🍎', price: '', numInStock: '0' });
const decode = product => ({ name: product.name, symbol: product.symbol, price: String(product.price), numInStock: String(product.numInStock) });
const numericValue = value => value !== '' && Number.isFinite(Number(value)) ? Number(value) : value;
const stockValue = value => /^\d+$/.test(value) && Number.isSafeInteger(Number(value)) ? Number(value) : value;
const normalizeForm = form => ({ ...form, price: numericValue(form.price), numInStock: stockValue(form.numInStock) });
export default function ViewEditProduct() {
  const editor = useRecordEditor({ singular: 'product', api, empty, decode, normalizeForm });
  const { id, form, setForm, busy, loaded, claims } = editor;
  const validation = useFieldErrors(editor.record, id);
  const canEdit = claims.UserRole === 'admin';
  const change = event => { validation.clear(event.target.name); setForm(value => ({ ...value, [event.target.name]: event.target.value })); };
  function submit(event) {
    event.preventDefault();
    const issues = {};
    if (!form.name.trim()) issues.name = 'Enter a name.';
    else if (new TextEncoder().encode(form.name.trim()).length > 100) issues.name = 'Name must contain at most 100 UTF-8 bytes.';
    if (Array.from(form.symbol).length > 16) issues.symbol = 'The symbol must contain at most 16 Unicode characters.';
    const price = Number(form.price);
    if (form.price === '' || !Number.isFinite(price) || price < 0.01 || price > 1000000 || Math.abs(price * 100 - Math.round(price * 100)) > 0.000001) {
      issues.price = 'Price must be between 0.01 and 1000000.00 with at most two decimal places.';
    }
    if (!/^\d+$/.test(form.numInStock) || !Number.isSafeInteger(Number(form.numInStock))) issues.numInStock = 'Stock must be a non-negative whole number.';
    if (!validation.check(issues, event.currentTarget)) return;
    editor.save({ name: form.name.trim(), symbol: form.symbol.trim(), price: Number(form.price), numInStock: Number(form.numInStock) });
  }
  return <section>
    <Link className="back-link" to="/products">Back to products</Link><div className="editor-card">
    <div className="editor-heading"><span className="eyebrow">Product catalog</span><h2>{id ? (canEdit ? 'View / edit product' : 'Product details') : 'Create product'}</h2><p>Manage the details that make up your catalog.</p></div>
    <EditorStatus editor={editor} />
    <ValidationSummary errors={validation.errors} />
    {!canEdit && <p className="status">You have read-only access. Administrators can change products.</p>}
    <form noValidate onSubmit={submit}><fieldset disabled={busy || !loaded || !canEdit}>
      <div className="form-section"><h3>Product details</h3><div className="form-grid">
      <Field id="product-name" label="Name" error={validation.errors.name}><input name="name" required maxLength="100" placeholder="e.g. Granny Smith apple" value={form.name} onChange={change} /></Field>
      <Field id="product-symbol" label="Symbol (optional)" error={validation.errors.symbol}><input name="symbol" list="fruit-symbols" value={form.symbol} onChange={change} /></Field>
      <datalist id="fruit-symbols">{['🍎', '🍊', '🍌', '🍒', '🍓', '🍐', '🍇', '🍍'].map(symbol => <option key={symbol} value={symbol} />)}</datalist>
      </div></div><div className="form-section"><h3>Price &amp; stock</h3><div className="form-grid">
      <Field id="product-price" label="Price ($)" error={validation.errors.price}><input name="price" type="number" required min="0.01" max="1000000" step="0.01" value={form.price} onChange={change} /></Field>
      <Field id="product-stock" label="Stock" error={validation.errors.numInStock}><input name="numInStock" aria-describedby="stock-help" type="number" required min="0" step="1" value={form.numInStock} onChange={change} /></Field>
      </div><p id="stock-help" className="field-help">Stock is a manual count. Creating an order does not change it.</p></div>
      {canEdit && <div className="form-actions"><button className="button button-primary" type="submit" disabled={editor.conflict}>{id ? 'Update product' : 'Create product'}</button>
      <button type="button" onClick={() => { if (editor.reset()) validation.clearAll(); }}>Reset changes</button>
      {id && <button type="button" className="danger" disabled={editor.conflict} onClick={editor.remove}>Delete product</button>}</div>}
    </fieldset></form>
    </div></section>;
}
