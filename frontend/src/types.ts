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
