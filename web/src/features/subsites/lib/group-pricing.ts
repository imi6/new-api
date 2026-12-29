import Decimal from 'decimal.js-light'

export const maxSubsiteGroupRatio = 100000

export function isSubsiteGroupAwaitingSetup(group: {
  configured?: boolean
  needs_reconfigure?: boolean
}): boolean {
  return group.configured === false || group.needs_reconfigure === true
}

export function clampGroupRatio(ratio: number, base: number): number {
  return Math.max(base, Math.min(ratio, maxSubsiteGroupRatio))
}

export function markedUpGroupRatio(
  base: number,
  amount: number,
  mode: 'percent' | 'difference' = 'percent'
): number {
  if (!Number.isFinite(amount)) return Number.NaN
  const floor = new Decimal(base)
  const spread = mode === 'percent' ? floor.times(amount).div(100) : amount
  return clampGroupRatio(floor.plus(spread).toNumber(), base)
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
