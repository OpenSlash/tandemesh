const EVENT = 'tandemesh:ask-assistant'

/** Opens the assistant on a new chat with the start of a message, for the user to finish. */
export function askAssistant(draft: string) {
  window.dispatchEvent(new CustomEvent(EVENT, { detail: draft }))
}

/** Hears askAssistant. Returns how to stop. */
export function onAskAssistant(listener: (draft: string) => void) {
  const handle = (event: Event) => listener((event as CustomEvent<string>).detail)
  window.addEventListener(EVENT, handle)
  return () => window.removeEventListener(EVENT, handle)
}
