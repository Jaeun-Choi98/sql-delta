const numberFormat = new Intl.NumberFormat('ko-KR')

// 천 단위 콤마
export function formatNumber(n: number): string {
  return numberFormat.format(n)
}
