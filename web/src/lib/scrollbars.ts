// Long enough to move the pointer to the bar and take hold of it.
const LINGER = 1000

/** Marks what is being scrolled, so index.css draws a scrollbar only then. */
export function showScrollbarsWhileScrolling() {
  const timers = new WeakMap<Element, number>()
  const mark = (element: Element) => {
    window.clearTimeout(timers.get(element))
    element.setAttribute('data-scrolling', '')
    timers.set(element, window.setTimeout(() => element.removeAttribute('data-scrolling'), LINGER))
  }
  // Scroll events do not bubble, but they can be captured.
  document.addEventListener('scroll', ({ target }) => mark(target instanceof Element ? target : document.documentElement), { capture: true, passive: true })
  // A terminal draws and moves its own scrollbar, without scroll events.
  document.addEventListener('wheel', ({ target }) => {
    const terminal = target instanceof Element && target.closest('.xterm')
    if (terminal) mark(terminal)
  }, { capture: true, passive: true })
}
