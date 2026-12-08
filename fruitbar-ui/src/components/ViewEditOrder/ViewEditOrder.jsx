import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { resourceAPI } from '../../api/client';
import { readProductsPage } from '../../api/ProductAPI';
import { money, positiveInteger } from '../../utils/format';
import useRecordEditor from '../shared/useRecordEditor';
import EditorStatus from '../shared/EditorStatus';
const api = resourceAPI('orders');
const empty = claims => ({ ownerid: String(claims.UserID || ''), paymentCash: true, items: [] });
const decode = order => ({ ownerid: String(order.ownerid), paymentCash: order.paymentinfo?.cash ?? true, items: (order.items || []).map(item => ({ productid: item.productid, quantity: item.quantity, unitprice: item.unitprice })) });
export default function ViewEditOrder() {
  const editor = useRecordEditor({ singular: 'order', api, empty, decode });
  const { id, token, claims, form, setForm, busy, loaded, record } = editor;
  const [catalog, setCatalog] = useState([]);
  const [catalogLoading, setCatalogLoading] = useState(true);
  const [catalogError, setCatalogError] = useState('');
  const [catalogRevision, setCatalogRevision] = useState(0);
  const [productId, setProductId] = useState('');
  const [quantity, setQuantity] = useState('1');
  useEffect(() => {
    let active = true;
    const controller = new AbortController();
    setCatalogLoading(true); setCatalogError('');
    async function loadCatalog() {
      const products = [];
      let cursor = 0;
      while (true) {
        const response = await readProductsPage(token, cursor, 1000, 'after', controller.signal);
        const page = response.data || [];
        products.push(...page);
        if (page.length < 1000) break;
        const next = page[page.length - 1].ID;
        if (next <= cursor) throw new Error('The product catalog returned an invalid page.');
        cursor = next;
      }
      if (active) setCatalog(products);
    }
    loadCatalog().catch(error => { if (active) setCatalogError(error.message); })
      .finally(() => { if (active) setCatalogLoading(false); });
    return () => { active = false; controller.abort(); };
  }, [token, catalogRevision]);
  const productFor = value => catalog.find(product => product.ID === Number(value));
  const priceFor = item => item.unitprice ?? productFor(item.productid)?.price ?? 0;
  const subtotal = form.items.reduce((sum, item) => sum + Number(item.quantity || 0) * priceFor(item), 0);
  function addItem() {
    if (!productFor(productId)) { editor.setError('Choose a product.'); return; }
    if (!positiveInteger(quantity) || Number(quantity) > 1000000) { editor.setError('Quantity must be a whole number from 1 to 1000000.'); return; }
    const productid = Number(productId);
    const existing = form.items.find(item => item.productid === productid);
    if (!existing && form.items.length >= 100) { editor.setError('An order can contain at most 100 different products.'); return; }
    if (Number(existing?.quantity || 0) + Number(quantity) > 1000000) { editor.setError('The combined quantity cannot exceed 1000000.'); return; }
    setForm(value => ({ ...value, items: existing
      ? value.items.map(item => item.productid === productid ? { ...item, quantity: Number(item.quantity) + Number(quantity) } : item)
      : [...value.items, { productid, quantity: Number(quantity) }],
    }));
    setProductId(''); setQuantity('1'); editor.setError('');
  }
  function submit(event) {
    event.preventDefault();
    if (!positiveInteger(form.ownerid)) { editor.setError('Owner ID must be a positive integer.'); return; }
    if (!form.items.length) { editor.setError('Add at least one item.'); return; }
    if (form.items.some(item => !positiveInteger(item.quantity) || Number(item.quantity) > 1000000)) {
      editor.setError('Every quantity must be a whole number from 1 to 1000000.'); return;
    }
    editor.save({ ownerid: Number(form.ownerid), items: form.items.map(item => ({ productid: item.productid, quantity: Number(item.quantity) })), paymentinfo: { cash: form.paymentCash } });
  }
  return <section>
    <Link className="back-link" to="/orders">Back to orders</Link><div className="editor-card">
    <div className="editor-heading"><span className="eyebrow">Order management</span><h2>{id ? 'View / edit order' : 'Create order'}</h2><p>A few fresh picks, ready to keep track of.</p></div>
    <EditorStatus editor={editor} />
    {catalogLoading && <p role="status">Loading product catalog…</p>}
    {catalogError && <p role="alert">{catalogError} <button type="button" onClick={() => setCatalogRevision(value => value + 1)}>Retry catalog</button></p>}
    <form onSubmit={submit}><fieldset disabled={busy || !loaded}>
      <div className="order-grid"><div>
      <h3>Items</h3>
      {!form.items.length && <div className="empty-state"><p>No items yet. Choose a product below.</p></div>}
      {form.items.length > 0 && <div className="table-scroll" tabIndex="0" role="region" aria-label="Order items"><table>
        <caption className="sr-only">Products in this order</caption>
        <thead><tr><th scope="col">Product</th><th scope="col">Unit price</th><th scope="col">Quantity</th><th scope="col">Subtotal</th><th scope="col">Actions</th></tr></thead>
        <tbody>{form.items.map(item => {
          const product = productFor(item.productid);
          const label = product ? `${product.symbol} ${product.name}` : `Product ${item.productid}`;
          return <tr key={item.productid}><td>{label}</td><td>{money(priceFor(item))}</td>
            <td><input aria-label={`Quantity for ${product?.name || item.productid}`} type="number" min="1" max="1000000" step="1" required value={item.quantity} onChange={event => {
              const quantity = event.target.value;
              setForm(value => ({ ...value, items: value.items.map(row => row.productid === item.productid ? { ...row, quantity } : row) }));
            }} /></td>
            <td>{money(Number(item.quantity || 0) * priceFor(item))}</td>
            <td><button type="button" aria-label={`Remove ${product?.name || item.productid}`} onClick={() => setForm(value => ({ ...value, items: value.items.filter(row => row.productid !== item.productid) }))}>Remove</button></td>
          </tr>;
        })}</tbody>
      </table></div>}
      <div className="add-item-controls" onKeyDown={event => {
        if (event.key === 'Enter' && event.target.tagName !== 'BUTTON') { event.preventDefault(); addItem(); }
      }}>
        <label>Product<select value={productId} disabled={catalogLoading || Boolean(catalogError)} onChange={event => setProductId(event.target.value)}>
          <option value="">Choose a product</option>{catalog.map(product => <option key={product.ID} value={product.ID}>{product.symbol} {product.name}</option>)}
        </select></label>
        <label>Quantity to add<input type="text" inputMode="numeric" value={quantity} onChange={event => setQuantity(event.target.value)} /></label>
        <button type="button" disabled={!productId || catalogLoading} onClick={addItem}>Add item</button>
      </div>
      <p className="field-help">Saved items keep their original unit price when catalog prices change.</p>
      </div><aside className="order-summary" aria-label="Order details"><h3>Order details</h3>
      <label>Owner ID<input type="number" min="1" step="1" required value={form.ownerid} readOnly={claims.UserRole === 'customer'} onChange={event => setForm(value => ({ ...value, ownerid: event.target.value }))} /></label>
      <label>Payment method<select value={form.paymentCash ? 'cash' : 'mock'} onChange={event => setForm(value => ({ ...value, paymentCash: event.target.value === 'cash' }))}>
        <option value="cash">Cash</option><option value="mock">Mock payment</option>
      </select></label>
      <p className="field-help">This demo does not process payments.</p>
      <div className="summary-divider"><p className="summary-price"><span>Items subtotal</span><strong>{money(subtotal)}</strong></p>
      <p className="field-help">Tax and final total are calculated when saved.</p>
      {record && <><p className="summary-price"><span>Saved total</span><strong>{money(record.total)}</strong></p><p className="field-help">Includes {money(record.tax)} tax.</p></>}</div>
      </aside></div>
      <div className="form-actions"><button className="button button-primary" type="submit">{id ? 'Update order' : 'Create order'}</button>
        <button type="button" onClick={editor.reset}>Reset changes</button>
        {id && <button type="button" className="danger" onClick={editor.remove}>Delete order</button>}
      </div>
    </fieldset></form>
  </div></section>;
}
