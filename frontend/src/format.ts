const priceFormat = new Intl.NumberFormat("fi-FI", { style: "currency", currency: "EUR" })

export function formatPrice(cents: number): string {
  return priceFormat.format(cents / 100)
}