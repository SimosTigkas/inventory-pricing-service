export interface Item {
    id: number
    sku: string
    name: string
    price_cents: number
    created_at: string
    updated_at: string
}

export interface ItemWithStock extends Item {
    on_hand: number
    reserved: number
    available: number
}

export interface ListItemsResponse {
    items: ItemWithStock[]
    next_after: number | null
}

export interface PriceChange {
    id: number
    old_price_cents: number
    new_price_cents: number
    changed_by: string
    changed_at: string
}
