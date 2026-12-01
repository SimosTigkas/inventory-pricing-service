import { useEffect, useState } from 'react'
import { Link, useParams } from 'react-router'
import type { ItemWithStock, PriceChange } from '../types'
import { formatPrice } from '../format'
import './ItemDetailPage.css'

function ItemDetailPage() {
  const [item, setItem] = useState<ItemWithStock  | null>(null)
  const [history, setHistory] = useState<PriceChange[]>([])
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState<boolean>(true)
  const [price, setPrice] = useState('')
  const [changedBy, setChangedBy] = useState('')
  const [formError, setFormError] = useState<string | null>(null)
  const [version, setVersion] = useState(0)
  const [delta, setDelta] = useState('')
  const [stockError, setStockError] = useState<string | null>(null)
  const [priceSaving, setPriceSaving] = useState(false)
  const [stockSaving, setStockSaving] = useState(false)
  const { id } = useParams()


  useEffect(() => {
  const controller = new AbortController()
    async function load() {
    try {
      setLoading(true)
      const [itemRes, historyRes] = await Promise.all([
        fetch(`/api/items/${id}`, { signal: controller.signal }),
        fetch(`/api/items/${id}/price-history`, { signal: controller.signal}),
    ])
    const itemBody = await itemRes.json()
    if (!itemRes.ok) { setError(itemBody.error); return }
    const historyBody = await historyRes.json()
    if (!historyRes.ok) { setError(historyBody.error); return }
    setItem(itemBody)
    setHistory(historyBody)
    } catch {
      if (controller.signal.aborted) return
      setError('Could not reach the server')
    } finally {
      setLoading(false)
    }
  }
  load()
  return () => controller.abort()
}, [id, version])

async function handleSubmit(e: React.FormEvent) {
  e.preventDefault()
  setFormError(null)
  const cents = Math.round(Number(price.replace(',', '.')) * 100)
  if (price.trim() === '' || Number.isNaN(cents)) {
    setFormError('Enter a price like 4,50')
    return
  }
  setPriceSaving(true)
  try {
    const res = await fetch(`/api/items/${id}`, {
      method: 'PATCH',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ price_cents: cents, changed_by: changedBy }),
    })
    const body = await res.json()
    if (!res.ok) { setFormError(body.error); return }
    setPrice('')
    setChangedBy('')
    setVersion((v) => v + 1)
  } catch {
    setFormError('Could not reach the server')
  } finally {
    setPriceSaving(false)
  }
}

async function handleAdjustStock(e: React.FormEvent) {
  e.preventDefault()
  setStockError(null)

  const n = Number(delta)
  if (!Number.isInteger(n) || n === 0) { 
    setStockError('Enter a whole number like 10 or -3')
    return
  }
  setStockSaving(true)
  try {
    const res = await fetch(`/api/items/${id}/stock-adjustments`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ delta: n }),
    })
    const body = await res.json()
    if (!res.ok) { setStockError(body.error); return }
    setDelta('')
    setVersion((v) => v + 1)
    setStockSaving(false)
  } catch {
    setStockError('Could not reach the server')
  }
}

if (loading) return <p>Loading…</p>
if (error) return <p role="alert">{error}</p>
if (!item) return null
return (
  <div className="detail">
    <Link to="/" className="back-link">← All items</Link>
    <h1>{item.name}</h1>
    <dl className="stats">
      <div><dt>SKU</dt><dd className="mono">{item.sku}</dd></div>
      <div><dt>Price</dt><dd className="num">{formatPrice(item.price_cents)}</dd></div>
      <div><dt>On hand</dt><dd className="num">{item.on_hand}</dd></div>
      <div><dt>Reserved</dt><dd className="num">{item.reserved}</dd></div>
      <div>
        <dt>Available</dt>
        <dd className="num">{item.available === 0 ? <span className="badge-out">Out of stock</span> : item.available}</dd>
      </div>
    </dl>
    <div className="forms">
      <form onSubmit={handleSubmit} className="card">
        <h2>Change price</h2>
        <label htmlFor="price">New price (€)</label>
        <input id="price" inputMode="decimal" value={price} onChange={(e) => setPrice(e.target.value)} />
        <label htmlFor="changed-by">Changed by</label>
        <input id="changed-by" value={changedBy} onChange={(e) => setChangedBy(e.target.value)} />
        {formError && <p role="alert" className="form-error">{formError}</p>}
        <button type="submit" disabled={priceSaving}>
          {priceSaving ? 'Saving…' : 'Change price'}
        </button>
      </form>
      <form onSubmit={handleAdjustStock} className="card">
        <h2>Adjust stock</h2>
        <label htmlFor="delta">Units (+ restock, − remove)</label>
        <input id="delta" inputMode="numeric" value={delta} onChange={(e) => setDelta(e.target.value)} />
        {stockError && <p role="alert" className="form-error">{stockError}</p>}
        <button type="submit" disabled={stockSaving}>
          {stockSaving ? 'Adjusting…' : 'Adjust stock'}
        </button>
      </form>
    </div>
    <div className="table-wrap">
    <table className="items-table">
      <caption>Price history</caption>
      <thead>
      <tr>
        <th>Changed at</th>
        <th className="num">Old price</th>
        <th className="num">New price</th>
        <th>Changed by</th>
      </tr>
      </thead>
      <tbody>
        {history.map((change) => (
          <tr key={change.id}>
            <td>{new Date(change.changed_at).toLocaleString('fi-FI')}</td>
            <td className="num">{formatPrice(change.old_price_cents)}</td>
            <td className="num">{formatPrice(change.new_price_cents)}</td>
            <td>{change.changed_by}</td>
          </tr>
        ))}
      </tbody>
    </table>
    </div>
  </div>
)
}

export default ItemDetailPage
