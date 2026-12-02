import { useEffect, useState } from 'react'
import type { ListItemsResponse } from '../types'
import { Link, useSearchParams } from 'react-router'
import { formatPrice } from '../format'
import './ItemsPage.css'

const PAGE_SIZE = 16

function ItemsPage() {
  const [data, setData] = useState<ListItemsResponse | null>(null)
  const [error, setError] = useState<string | null>(null)
  const [loading, setLoading] = useState<boolean>(true)
  const [searchParams, setSearchParams] = useSearchParams()
  const after = searchParams.get('after')
  
  useEffect(() => {
  const controller = new AbortController()

  async function load() {
    try {
      setLoading(true)
      const params = new URLSearchParams({ limit: String(PAGE_SIZE) })
      if (after !== null) params.set('after', after)
      const url = `/api/items?${params}`
      const res = await fetch(url, { signal: controller.signal })
      const body = await res.json()
      if (!res.ok) {
        setError(body.error)
        return
      }
      setData(body)
    } catch {
      if (controller.signal.aborted) return
      setError('Could not reach the server')
    } finally {
      setLoading(false)
    }
  }
  load()
  return () => controller.abort()
}, [after])

  if (loading) return <p>Loading…</p>
  if (error) return <p role="alert">{error}</p>
  return (
    <div>
  <div className="table-wrap">
  <table className="items-table">
    <caption>Items</caption>
    <thead>
      <tr>
        <th>SKU</th>
        <th>Name</th>
        <th className="num">Price</th>
        <th className="num">On hand</th>
        <th className="num">Reserved</th>
        <th className="num">Available</th>
      </tr>
    </thead>
    <tbody>
      {data?.items.map((item) => (
        <tr key={item.id}>
          <td className="mono">{item.sku}</td>
          <td><Link to={`/items/${item.id}`}>{item.name}</Link></td>
          <td className="num">{formatPrice(item.price_cents)}</td>
          <td className="num">{item.on_hand}</td>
          <td className="num">{item.reserved}</td>
          <td className="num">{item.available === 0 ? <span className="badge-out">Out of stock</span> : item.available}</td>
        </tr>
      ))}
    </tbody>
    </table>
    </div>
    {data?.next_after != null && (
      <div className="pager">
        <button onClick={() => setSearchParams({ after: String(data.next_after) })}>Next</button>
      </div>
    )}
  </div>
)
}
export default ItemsPage
