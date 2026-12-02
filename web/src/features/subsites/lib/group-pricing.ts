import Decimal from 'decimal.js-light'

export function groupRatioCeiling(base: number, maxMarkup: number): number {
  return Math.min(100000, new Decimal(base).times(maxMarkup).toNumber())
}

// 例如 0.7 × 3 在后端以二进制浮点数保存，站长看到的上限仍为十进制的 2.1。
export function displayRetailRatio(
  retail: number,
  base: number,
  maxMarkup: number
): number {
  return retail === base * maxMarkup
    ? groupRatioCeiling(base, maxMarkup)
    : retail
}

export function clampGroupRatio(
  ratio: number,
  base: number,
  maxMarkup: number
): number {
  // 小数上限与后端 float64 乘积偶尔相差一个浮点间距，提交时取二者中较小的值。
  const ceiling = Math.min(groupRatioCeiling(base, maxMarkup), base * maxMarkup)
  return Math.max(base, Math.min(ratio, ceiling))
}

export function markedUpGroupRatio(
  base: number,
  amount: number,
  maxMarkup: number,
  mode: 'percent' | 'difference' = 'percent'
): number {
  if (!Number.isFinite(amount)) return Number.NaN
  const floor = new Decimal(base)
  const spread = mode === 'percent' ? floor.times(amount).div(100) : amount
  return clampGroupRatio(floor.plus(spread).toNumber(), base, maxMarkup)
}

const formatters = new Map<
  string | undefined,
  { ratio: Intl.NumberFormat; spread: Intl.NumberFormat }
>()

function groupPriceFormats(locale?: string) {
  let formats = formatters.get(locale)
  if (!formats) {
    formats = {
      ratio: new Intl.NumberFormat(locale, { maximumSignificantDigits: 17 }),
      spread: new Intl.NumberFormat(locale, {
        minimumFractionDigits: 4,
        maximumFractionDigits: 20,
        signDisplay: 'exceptZero',
      }),
    }
    formatters.set(locale, formats)
  }
  return formats
}

export function formatGroupRatio(value: number, locale?: string): string {
  return `${groupPriceFormats(locale).ratio.format(value)}x`
}

export function formatGroupSpread(
  retail: number,
  base: number,
  locale?: string
): string {
  const difference = new Decimal(retail).minus(base).toNumber()
  const formats = groupPriceFormats(locale)
  if (difference !== 0 && Math.abs(difference) < 1e-20) {
    return `${difference > 0 ? '+' : ''}${formats.ratio.format(difference)}x`
  }
  const spread = formats.spread.format(Number(difference.toPrecision(15)))
  return `${spread}x`
}
