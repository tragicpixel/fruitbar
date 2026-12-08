import React from 'react';
import { Link } from 'react-router-dom';
import { resourceAPI } from '../../api/client';
import useRecordEditor from '../shared/useRecordEditor';
import EditorStatus from '../shared/EditorStatus';
const api = resourceAPI('products');
const empty = () => ({ name: '', symbol: '🍎', price: '', numInStock: '0' });
const decode = product => ({ name: product.name, symbol: product.symbol, price: String(product.price), numInStock: String(product.numInStock) });
export default function ViewEditProduct() {
  const editor = useRecordEditor({ singular: 'product', api, empty, decode });
  const { id, form, setForm, busy, loaded, claims } = editor;
  const canEdit = claims.UserRole === 'admin';
  const change = event => setForm(value => ({ ...value, [event.target.name]: event.target.value }));
  function submit(event) {
    event.preventDefault();
    if (!form.name.trim()) { editor.setError('Enter a name.'); return; }
    if (Array.from(form.symbol).length > 16) { editor.setError('The symbol must contain at most 16 Unicode characters.'); return; }
    const price = Number(form.price);
    if (form.price === '' || !Number.isFinite(price) || price < 0.01 || price > 1000000 || Math.abs(price * 100 - Math.round(price * 100)) > 0.000001) {
      editor.setError('Price must be between 0.01 and 1000000.00 with at most two decimal places.'); return;
    }
    if (!/^\d+$/.test(form.numInStock) || !Number.isSafeInteger(Number(form.numInStock))) { editor.setError('Stock must be a non-negative whole number.'); return; }
    editor.save({ name: form.name.trim(), symbol: form.symbol.trim(), price: Number(form.price), numInStock: Number(form.numInStock) });
  }
  return <section>
    <Link className="back-link" to="/products">Back to products</Link><div className="editor-card">
    <div className="editor-heading"><span className="eyebrow">Product catalog</span><h2>{id ? (canEdit ? 'View / edit product' : 'Product details') : 'Create product'}</h2><p>Manage the details that make up your catalog.</p></div>
    <EditorStatus editor={editor} />
    {!canEdit && <p className="status">You have read-only access. Administrators can change products.</p>}
    <form onSubmit={submit}><fieldset disabled={busy || !loaded || !canEdit}>
      <div className="form-section"><h3>Product details</h3><div className="form-grid">
      <label>Name<input name="name" required maxLength="100" placeholder="e.g. Granny Smith apple" value={form.name} onChange={change} /></label>
      <label>Symbol (optional)<input name="symbol" list="fruit-symbols" value={form.symbol} onChange={change} /></label>
      <datalist id="fruit-symbols">{['🍎', '🍊', '🍌', '🍒', '🍓', '🍐', '🍇', '🍍'].map(symbol => <option key={symbol} value={symbol} />)}</datalist>
      </div></div><div className="form-section"><h3>Price &amp; stock</h3><div className="form-grid">
      <label>Price ($)<input name="price" type="number" required min="0.01" max="1000000" step="0.01" value={form.price} onChange={change} /></label>
      <label>Stock<input name="numInStock" type="number" required min="0" step="1" value={form.numInStock} onChange={change} /></label>
      </div><p className="field-help">Stock is a manual count. Creating an order does not change it.</p></div>
      {canEdit && <div className="form-actions"><button className="button button-primary" type="submit">{id ? 'Update product' : 'Create product'}</button>
      <button type="button" onClick={editor.reset}>Reset changes</button>
      {id && <button type="button" className="danger" onClick={editor.remove}>Delete product</button>}</div>}
    </fieldset></form>
    </div></section>;
}
