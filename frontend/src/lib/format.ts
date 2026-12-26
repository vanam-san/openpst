const units = ['bytes', 'KB', 'MB', 'GB', 'TB']

export function size(bytes: number): string {
  let n = bytes
  let unit = 0
  while (n >= 1024 && unit < units.length - 1) {
    n /= 1024
    unit++
  }
  if (unit === 0) return n === 1 ? '1 byte' : `${n} bytes`
  return `${n < 10 ? n.toFixed(1).replace(/\.0$/, '') : Math.round(n)} ${units[unit]}`
}

const numbers = new Intl.NumberFormat('en-GB')

export function count(n: number, one?: string, many = `${one}s`): string {
  const text = numbers.format(n)
  return one ? `${text} ${n === 1 ? one : many}` : text
}

const day = new Intl.DateTimeFormat('en-GB', {
  day: 'numeric',
  month: 'short',
  year: 'numeric',
})
const time = new Intl.DateTimeFormat('en-GB', {
  hour: '2-digit',
  minute: '2-digit',
})

export function date(unix: number): string {
  return unix ? day.format(unix * 1000) : 'No date'
}

export function dateTime(unix: number): string {
  return unix
    ? `${day.format(unix * 1000)}, ${time.format(unix * 1000)}`
    : 'No date'
}

/** Percentage that only says 100 when everything is done. */
export function percent(done: number, total: number): number {
  if (total <= 0) return 0
  return done >= total ? 100 : Math.min(99, Math.floor((done / total) * 100))
}

export function drive(info: { name: string; kind: string }): string {
  const kinds: Record<string, string> = {
    SSD: 'SSD',
    'Hard drive': 'mechanical',
    Network: 'network',
  }
  return [info.name, kinds[info.kind]].filter(Boolean).join(' ') || 'Unknown'
}

/** The text of a date field (yyyy-mm-dd) as Unix seconds in local time, or 0. */
export function fromField(value: string, addDays = 0): number {
  const [y, m, d] = value.split('-').map(Number)
  if (!y || !m || !d || y < 1970) return 0
  return Math.floor(new Date(y, m - 1, d + addDays).getTime() / 1000)
}
