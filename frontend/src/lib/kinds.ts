export const kinds: Record<string, { one: string; many: string }> = {
  email: { one: 'email', many: 'emails' },
  contact: { one: 'contact', many: 'contacts' },
  event: { one: 'calendar item', many: 'calendar items' },
  task: { one: 'task', many: 'tasks' },
  note: { one: 'note', many: 'notes' },
}

const sample: Record<string, string> = {
  '{date}': '2026-03-14',
  '{time}': '09.26.00',
  '{subject}': 'Harbour contract',
  '{from}': 'Priya Raman',
  '{to}': 'Tom Okafor',
  '{folder}': 'Inbox',
  '{number}': '1',
}
export const nameFields = Object.keys(sample)

/** Shows what a pattern for file names makes. */
export function sampleName(pattern: string, ending: string): string {
  return (
    pattern.trim().replace(/\{\w+\}/g, (field) => sample[field] ?? field) +
    ending
  )
}
