// Clipboard API requires a secure context. Keep the legacy fallback inside
// the active dialog, otherwise its focus trap can prevent the selection.
function copyWithSelection(text: string, source?: HTMLElement | null): boolean {
  const previous = document.activeElement
  const dialog = source?.closest('[role="dialog"], [role="alertdialog"]')
    ?? previous?.closest('[role="dialog"], [role="alertdialog"]')
  const textarea = document.createElement('textarea')
  textarea.value = text
  textarea.readOnly = true
  textarea.tabIndex = -1
  textarea.style.cssText = 'position:fixed;top:0;left:0;width:1px;height:1px;opacity:0;pointer-events:none;font-size:16px;'
  let copied = false
  function onCopy(event: ClipboardEvent) {
    if (document.activeElement !== textarea || !event.clipboardData) return
    event.clipboardData.setData('text/plain', text)
    event.preventDefault()
    copied = true
  }
  try {
    (dialog ?? document.body).appendChild(textarea)
    textarea.focus({ preventScroll: true })
    textarea.select()
    textarea.setSelectionRange(0, text.length)
    if (document.activeElement !== textarea || textarea.selectionStart !== 0 || textarea.selectionEnd !== text.length) return false
    textarea.addEventListener('copy', onCopy)
    return document.execCommand('copy') && copied
  } catch {
    return false
  } finally {
    textarea.removeEventListener('copy', onCopy)
    textarea.remove()
    if (previous instanceof HTMLElement && previous.isConnected) previous.focus({ preventScroll: true })
  }
}

export async function copyText(text: string, source?: HTMLElement | null): Promise<void> {
  if (!text) throw new Error('Nothing to copy')
  if (window.isSecureContext && navigator.clipboard?.writeText) {
    try {
      await navigator.clipboard.writeText(text)
      return
    } catch {
      // Permissions or browser policy may reject the modern API.
    }
  }
  if (!copyWithSelection(text, source)) throw new Error('Clipboard write failed')
}
