/** Prints a page made by Go. It gets the same kind of frame as an email: no scripts can run. */
export function printPage(html: string) {
  const frame = document.createElement('iframe')
  frame.setAttribute('sandbox', 'allow-same-origin allow-modals')
  frame.title = 'Page to print'
  frame.tabIndex = -1
  frame.className = 'fixed -left-[2000px] top-0 h-[1000px] w-[800px]'
  frame.srcdoc = html
  frame.onload = () => {
    const page = frame.contentWindow
    if (!page) return frame.remove()
    page.addEventListener('afterprint', () => setTimeout(() => frame.remove()))
    page.focus()
    page.print()
  }
  document.body.append(frame)
}
