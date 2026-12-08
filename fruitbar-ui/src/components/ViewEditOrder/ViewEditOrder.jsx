import React, { useEffect, useState } from 'react';
import { Link } from 'react-router-dom';
import { resourceAPI } from '../../api/client';
import { readProductsPage } from '../../api/ProductAPI';
import { money, positiveInteger } from '../../utils/format';
import useRecordEditor from '../shared/useRecordEditor';
import EditorStatus from '../shared/EditorStatus';
import Field, { useFieldErrors, ValidationSummary } from '../shared/Field';
import AccountPicker from '../shared/AccountPicker';
const api = resourceAPI('orders');
const empty = claims => ({ ownerid: String(claims.UserID || ''), paymentCash: true, items: [] });
const decode = order => ({ ownerid: String(order.ownerid), paymentCash: order.paymentinfo?.cash ?? true, items: (order.items || []).map(item => ({ productid: item.productid, quantity: item.quantity, unitprice: item.unitprice })) });
const numericValue = value => positiveInteger(value) ? Number(value) : value;
const normalizeForm = form => ({ ...form, ownerid: numericValue(form.ownerid), items: form.items.map(item => ({ ...item, quantity: numericValue(item.quantity) })) });
export default function ViewEditOrder() {
  const [productId, setProductId] = useState('');
  const [quantity, setQuantity] = useState('1');
  const editor = useRecordEditor({ singular: 'order', api, empty, decode, normalizeForm, idempotentCreate: true, extraDirty: productId !== '' || quantity !== '1' });
  const { id, token, claims, form, setForm, busy, loaded, record } = editor;
  const [catalog, setCatalog] = useState([]);
  const [catalogLoading, setCatalogLoading] = useState(true);
  const [catalogError, setCatalogError] = useState('');
  const [catalogRevision, setCatalogRevision] = useState(0);
  const validation = useFieldErrors(record, id);
  useEffect(() => { setProductId(''); setQuantity('1'); }, [id]);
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
  function addItem(formElement) {
    const issues = {};
    if (!productFor(productId)) issues.productId = 'Choose a product.';
    if (!positiveInteger(quantity) || Number(quantity) > 1000000) issues.quantity = 'Quantity must be a whole number from 1 to 1000000.';
    const productid = Number(productId);
    const existing = form.items.find(item => item.productid === productid);
    if (!existing && form.items.length >= 100) issues.productId = 'An order can contain at most 100 different products.';
    if (Number(existing?.quantity || 0) + Number(quantity) > 1000000) issues.quantity = 'The combined quantity cannot exceed 1000000.';
    if (!validation.check(issues, formElement, ['productId', 'quantity'])) return;
    setForm(value => ({ ...value, items: existing
      ? value.items.map(item => item.productid === productid ? { ...item, quantity: Number(item.quantity) + Number(quantity) } : item)
      : [...value.items, { productid, quantity: Number(quantity) }],
    }));
    const combinedQuantity = Number(existing?.quantity || 0) + Number(quantity);
    if (existing && positiveInteger(combinedQuantity) && combinedQuantity <= 1000000) validation.clear(`quantity-${productid}`);
    setProductId(''); setQuantity('1'); editor.setError('');
  }
  async function submit(event) {
    event.preventDefault();
    const issues = {};
    if (!positiveInteger(form.ownerid)) issues.ownerid = 'Choose an account.';
    if (!form.items.length) issues.productId = 'Add at least one item.';
    form.items.forEach(item => {
      if (!positiveInteger(item.quantity) || Number(item.quantity) > 1000000) issues[`quantity-${item.productid}`] = 'Quantity must be a whole number from 1 to 1000000.';
    });
    if (!validation.check(issues, event.currentTarget)) return;
    if ((productId !== '' || quantity !== '1') && !window.confirm('Save without the pending item? Its unsaved product selection and quantity will be discarded.')) return;
    const saved = await editor.save({ ownerid: Number(form.ownerid), items: form.items.map(item => ({ productid: item.productid, quantity: Number(item.quantity) })), paymentinfo: { cash: form.paymentCash } });
    if (saved) { setProductId(''); setQuantity('1'); }
  }
  function reset() {
    const accepted = editor.reset();
    if (accepted) { validation.clearAll(); setProductId(''); setQuantity('1'); }
    return accepted;
  }
  return <section>
    <Link className="back-link" to="/orders">Back to orders</Link><div className="editor-card">
    <div className="editor-heading"><span className="eyebrow">Order management</span><h2>{id ? 'View / edit order' : 'Create order'}</h2><p>A few fresh picks, ready to keep track of.</p></div>
    <EditorStatus editor={{ ...editor, reset, retryCreate: async () => {
      const saved = await editor.retryCreate();
      if (saved) { validation.clearAll(); setProductId(''); setQuantity('1'); }
    }, reload: () => {
      if (editor.reload()) { validation.clearAll(); setProductId(''); setQuantity('1'); }
    } }} />
    <ValidationSummary errors={validation.errors} />
    {catalogLoading && <p role="status">Loading product catalog…</p>}
    {catalogError && <p role="alert">{catalogError} <button type="button" onClick={() => setCatalogRevision(value => value + 1)}>Retry catalog</button></p>}
    <form noValidate onSubmit={submit}><fieldset disabled={busy || !loaded || Boolean(editor.pendingCreate)}>
      <div className="order-grid"><div>
      <h3>Items</h3>
      {!form.items.length && <div className="empty-state"><p>No items yet. Choose a product below.</p></div>}
      {form.items.length > 0 && <div className="table-scroll" tabIndex="0" role="region" aria-label="Order items"><table>
        <caption className="sr-only">Products in this order</caption>
        <thead><tr><th scope="col">Product</th><th scope="col">Unit price</th><th scope="col">Quantity</th><th scope="col">Subtotal</th><th scope="col">Actions</th></tr></thead>
        <tbody>{form.items.map(item => {
          const product = productFor(item.productid);
          const label = product ? `${product.symbol} ${product.name}` : `Product ${item.productid}`;
          return <tr key={item.productid}><th scope="row">{label}</th><td>{money(priceFor(item))}</td>
            <td><Field className="quantity-field" id={`order-quantity-${item.productid}`} label={`Quantity for ${product?.name || item.productid}`} error={validation.errors[`quantity-${item.productid}`]}><input name={`quantity-${item.productid}`} type="number" min="1" max="1000000" step="1" required value={item.quantity} onChange={event => {
              const quantity = event.target.value;
              validation.clear(`quantity-${item.productid}`);
              setForm(value => ({ ...value, items: value.items.map(row => row.productid === item.productid ? { ...row, quantity } : row) }));
            }} /></Field></td>
            <td>{money(Number(item.quantity || 0) * priceFor(item))}</td>
            <td><button type="button" aria-label={`Remove ${product?.name || item.productid}`} onClick={() => { validation.clear(`quantity-${item.productid}`); setForm(value => ({ ...value, items: value.items.filter(row => row.productid !== item.productid) })); }}>Remove</button></td>
          </tr>;
        })}</tbody>
      </table></div>}
      <div className="add-item-controls" onKeyDown={event => {
        if (event.key === 'Enter' && event.target.tagName !== 'BUTTON') { event.preventDefault(); addItem(event.currentTarget.closest('form')); }
      }}>
        <Field id="order-product" label="Product" error={validation.errors.productId}><select name="productId" value={productId} disabled={catalogLoading || Boolean(catalogError)} onChange={event => { setProductId(event.target.value); validation.clear('productId'); }}>
          <option value="">Choose a product</option>{catalog.map(product => <option key={product.ID} value={product.ID}>{product.symbol} {product.name}</option>)}
        </select></Field>
        <Field id="order-add-quantity" label="Quantity to add" error={validation.errors.quantity}><input name="quantity" type="text" inputMode="numeric" value={quantity} onChange={event => { setQuantity(event.target.value); validation.clear('quantity'); }} /></Field>
        <button type="button" disabled={catalogLoading || Boolean(catalogError)} onClick={event => addItem(event.currentTarget.form)}>Add item</button>
      </div>
      <p className="field-help">Saved items keep their original unit price when catalog prices change.</p>
      </div><aside className="order-summary" aria-label="Order details"><h3>Order details</h3>
      <AccountPicker token={token} value={form.ownerid} readOnly={claims.UserRole === 'customer'} error={validation.errors.ownerid} onChange={ownerid => { validation.clear('ownerid'); setForm(value => ({ ...value, ownerid })); }} />
      <label>Payment method<select value={form.paymentCash ? 'cash' : 'mock'} onChange={event => setForm(value => ({ ...value, paymentCash: event.target.value === 'cash' }))}>
        <option value="cash">Cash</option><option value="mock">Mock payment</option>
      </select></label>
      <p className="field-help">This demo does not process payments.</p>
      <div className="summary-divider"><p className="summary-price"><span>Items subtotal</span><strong>{money(subtotal)}</strong></p>
      <p className="field-help">Tax and final total are calculated when saved.</p>
      {record && <><p className="summary-price"><span>Saved total</span><strong>{money(record.total)}</strong></p><p className="field-help">Includes {money(record.tax)} tax.</p></>}</div>
      </aside></div>
      <div className="form-actions"><button className="button button-primary" type="submit" disabled={editor.conflict}>{id ? 'Update order' : 'Create order'}</button>
        <button type="button" onClick={reset}>Reset changes</button>
        {id && <button type="button" className="danger" disabled={editor.conflict} onClick={editor.remove}>Delete order</button>}
      </div>
    </fieldset></form>
  </div></section>;
}
