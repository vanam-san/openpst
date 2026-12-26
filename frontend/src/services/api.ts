// The one place that talks to Go. Everything else imports from here, so tests can replace it.
import { Events } from '@wailsio/runtime'
import * as service from '../../bindings/github.com/vanam-san/openpst/internal/app/service.js'
import type {
  Email,
  ExportState,
  File as MailFile,
  List,
  Listing,
  Preview,
  Rejected,
  Row as ListRow,
  Saved,
  State,
  TreeFolder,
} from '../../bindings/github.com/vanam-san/openpst/internal/app/models.js'
import type {
  Email as Row,
  Folder,
  Query,
  Term,
} from '../../bindings/github.com/vanam-san/openpst/internal/index/models.js'

import type { Options } from '../../bindings/github.com/vanam-san/openpst/internal/export/models.js'
import type {
  Person,
  Property,
} from '../../bindings/github.com/vanam-san/openpst/internal/mail/models.js'

export type {
  Email,
  ExportState,
  Folder,
  List,
  Listing,
  ListRow,
  MailFile,
  Options,
  Person,
  Preview,
  Property,
  Query,
  Rejected,
  Row,
  Saved,
  State,
  Term,
  TreeFolder,
}
export type Attachment = NonNullable<Email['attachments']>[number]

export const api = service

/** Calls fn for every event with this name. Returns a function that stops it. */
export function on<T>(name: string, fn: (data: T) => void): () => void {
  return Events.On(name, (event: { data: unknown }) => {
    // Wails wraps the data in a list when Go sends it as extra arguments.
    const data = Array.isArray(event.data) ? event.data[0] : event.data
    fn((name === 'dropped' ? event.data : data) as T)
  })
}

/** Turns anything thrown by a Go call into a sentence. */
export function message(cause: unknown): string {
  let text = cause instanceof Error ? cause.message : String(cause)
  // Wails sends Go errors as JSON with a "message" field.
  if (text.startsWith('{')) {
    try {
      const parsed: unknown = JSON.parse(text)
      if (parsed && typeof parsed === 'object' && 'message' in parsed)
        text = String(parsed.message)
    } catch {
      // It was not JSON after all.
    }
  }
  return text || 'Something went wrong. Try again.'
}
