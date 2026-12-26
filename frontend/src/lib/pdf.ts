import type { PDFDocumentLoadingTask } from 'pdfjs-dist'

const base = `${import.meta.env.BASE_URL}pdfjs/`

/** Loads the PDF reader the first time it is needed. Everything comes from inside the app. */
export async function openPdf(url: string): Promise<PDFDocumentLoadingTask> {
  const [pdfjs, worker] = await Promise.all([
    import('pdfjs-dist'),
    import('pdfjs-dist/build/pdf.worker.min.mjs?url'),
  ])
  pdfjs.GlobalWorkerOptions.workerSrc = worker.default
  return pdfjs.getDocument({
    url: new URL(url, window.location.href).href,
    disableRange: true,
    disableStream: true,
    cMapUrl: `${base}cmaps/`,
    cMapPacked: true,
    standardFontDataUrl: `${base}standard_fonts/`,
    wasmUrl: `${base}wasm/`,
    iccUrl: `${base}iccs/`,
    enableXfa: false,
  })
}
