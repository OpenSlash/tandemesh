// Lets the person looking at a preview point at an element. The plane adds it
// to the pages of a preview; it sleeps until the panel around the page, or
// the mobile app, asks. It uses no markup or style text, which a page's
// security policy may forbid.
(() => {
  document.currentScript?.remove() // before a framework compares the page with its own
  if (window.__tandemeshPick) return
  window.__tandemeshPick = true
  const native = window.ReactNativeWebView
  if (window.parent === window && !native) return

  let origin = '*' // of the panel, once it has spoken
  const tell = (message) => {
    const data = { tandemesh: 'preview', ...message }
    if (native) native.postMessage(JSON.stringify(data))
    else window.parent.postMessage(data, origin)
  }

  let picking = false
  let chosen = null
  let down = null
  let swallowUntil = 0
  let box = null

  let target = null // what the box is around
  let place = { x: 0, y: 0, width: 0, height: 0 }
  let revealUntil = 0

  const outline = (el) => {
    target = el ?? null
    if (!target) box?.remove()
    else fit()
  }
  // Within the page rather than over it, so that both scroll as one. Where the
  // page's own place is not known, the box tells how far off it is.
  const fit = () => {
    if (!target.isConnected) {
      box?.remove()
      return
    }
    if (!box) {
      box = document.createElement('div')
      Object.assign(box.style, {
        position: 'absolute', left: '0', top: '0', zIndex: '2147483647', pointerEvents: 'none', boxSizing: 'border-box', margin: '0',
        border: '2px solid #000', boxShadow: '0 0 0 2px #fff', background: 'rgba(0,0,0,.08)', borderRadius: '2px', transition: 'none',
      })
    }
    if (!box.isConnected) document.documentElement.append(box)
    let rect = target.getBoundingClientRect()
    if (target === chosen && performance.now() < revealUntil && rect.height < innerHeight && (rect.top < 0 || rect.bottom > innerHeight)) {
      target.scrollIntoView({ block: 'nearest', inline: 'nearest', behavior: 'instant' })
      rect = target.getBoundingClientRect()
    }
    const at = box.getBoundingClientRect()
    const next = { x: place.x + rect.left - at.left, y: place.y + rect.top - at.top, width: rect.width, height: rect.height }
    if (['x', 'y', 'width', 'height'].every((key) => Math.abs(next[key] - place[key]) < 0.5)) return
    place = next
    Object.assign(box.style, { transform: `translate(${next.x}px, ${next.y}px)`, width: `${next.width}px`, height: `${next.height}px` })
  }
  // A page goes on moving after it was resized: transitions, late layout,
  // code loaded anew. No event tells of all that.
  let frame = 0
  const follow = () => {
    if (target) fit()
    frame = requestAnimationFrame(follow)
  }
  // A keyboard, or the form for the request, covers part of the page.
  const onResize = () => { revealUntil = performance.now() + 1000 }

  const elementOf = (event) => event.composedPath().find((node) => node instanceof Element)
  const clip = (text, max) => String(text ?? '').replace(/\s+/g, ' ').trim().slice(0, max)

  // What the person typed into the page stays there, also when it is within
  // what they picked.
  const typed = 'input, textarea, select, [contenteditable]:not([contenteditable="false" i])'
  const textOf = (el) => {
    if (el.matches(typed) || el.isContentEditable) return ''
    if (!el.querySelector(typed)) return clip(el.innerText ?? el.textContent, 200)
    const words = []
    const walker = document.createTreeWalker(el, NodeFilter.SHOW_ELEMENT | NodeFilter.SHOW_TEXT, (node) => {
      if (node instanceof Text) return NodeFilter.FILTER_ACCEPT
      const skip = node.matches(`${typed}, script, style`) || node.checkVisibility?.() === false
      return skip ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_SKIP
    })
    while (walker.nextNode() && words.length < 200) words.push(walker.currentNode.data)
    return clip(words.join(' '), 200)
  }

  const selectorOf = (el) => {
    const parts = []
    for (let node = el; node instanceof Element && parts.length < 8; node = node.parentElement) {
      const root = node.getRootNode()
      if (node.id && root.querySelectorAll(`#${CSS.escape(node.id)}`).length === 1) {
        parts.unshift(`#${CSS.escape(node.id)}`)
        break
      }
      const tag = CSS.escape(node.localName)
      const alike = [...(node.parentElement?.children ?? [])].filter((other) => other.localName === node.localName)
      parts.unshift(alike.length > 1 ? `${tag}:nth-of-type(${alike.indexOf(node) + 1})` : tag)
      if (node === document.body) break
    }
    return parts.join(' > ')
  }

  // Development builds know which file an element came from; each framework
  // keeps it elsewhere, and none promises to go on doing so.
  const sourceOf = (el) => {
    for (let node = el; node; node = node.parentElement) {
      const svelte = node.__svelte_meta?.loc
      if (svelte?.file) return { file: svelte.file, line: svelte.line }
      for (let part = node.__vueParentComponent; part; part = part.parent) {
        const file = part.type?.__file
        if (file && !file.includes('node_modules')) return { file, component: part.type.__name || part.type.name }
      }
      const key = Object.keys(node).find((name) => name.startsWith('__reactFiber$'))
      if (key) return reactSource(node[key])
    }
    return {}
  }
  const reactSource = (start) => {
    for (let fiber = start; fiber; fiber = fiber._debugOwner) {
      const owner = fiber._debugOwner
      const component = owner?.type?.displayName || owner?.type?.name || owner?.name
      if (fiber._debugSource?.fileName) return { file: fiber._debugSource.fileName, line: fiber._debugSource.lineNumber, component }
      // Lines in the stack are those of the built file: only its name helps.
      for (const frame of String(fiber._debugStack?.stack ?? '').split('\n')) {
        const file = /(?:https?:\/\/[^/]+|webpack-internal:\/\/\/(?:\([^)]*\)\/)?\.?)\/([^?:()]+\.(?:tsx|jsx|ts|js|mjs))/.exec(frame)?.[1]
        if (file && !/node_modules|_next\/|^@/.test(file)) return { file, component }
      }
    }
    return {}
  }

  const describe = (el) => {
    const rect = el.getBoundingClientRect()
    let source = {}
    try {
      source = sourceOf(el)
    } catch {
      // The framework changed: the rest still names the element.
    }
    return {
      page: clip(location.pathname + (location.hash.startsWith('#/') ? location.hash.split('?')[0] : ''), 300),
      tag: el.localName,
      label: clip(el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.getAttribute('alt') || el.getAttribute('title'), 200),
      text: textOf(el),
      selector: clip(selectorOf(el), 400),
      classes: clip(el.getAttribute('class'), 300),
      width: Math.round(rect.width),
      height: Math.round(rect.height),
      pageWidth: window.innerWidth,
      file: clip(source.file, 300),
      line: Number(source.line) || 0,
      component: clip(source.component, 100),
    }
  }

  const stop = (event) => {
    event.preventDefault()
    event.stopImmediatePropagation()
  }
  const onMove = (event) => {
    if (picking && event.pointerType !== 'touch') outline(elementOf(event))
  }
  const onDown = (event) => {
    if (!picking) return
    event.stopImmediatePropagation()
    down = { x: event.clientX, y: event.clientY }
    outline(elementOf(event))
  }
  // Not the click: a disabled button never gets one.
  const onUp = (event) => {
    if (!picking || !down) return
    stop(event)
    const moved = Math.hypot(event.clientX - down.x, event.clientY - down.y) > 10
    down = null
    const el = elementOf(event)
    if (moved || !el) return
    picking = false
    swallowUntil = performance.now() + 500
    chosen = el
    outline(el)
    tell({ event: 'picked', element: describe(el) })
  }
  const onCancel = () => { down = null } // a finger that scrolls
  const swallow = (event) => {
    if (picking || performance.now() < swallowUntil) stop(event)
  }
  const onKey = (event) => {
    if (!picking || event.key !== 'Escape') return
    stop(event)
    clear()
    tell({ event: 'cancelled' })
  }

  // Only while in use, so that a page nobody points at is left alone.
  const listeners = [
    ['pointermove', onMove], ['pointerdown', onDown], ['pointerup', onUp], ['pointercancel', onCancel],
    ['mousedown', swallow], ['mouseup', swallow], ['click', swallow], ['auxclick', swallow], ['dblclick', swallow],
    ['keydown', onKey], ['resize', onResize],
  ]
  let listening = false
  const listen = (on) => {
    if (on === listening) return
    listening = on
    for (const [name, handler] of listeners) window[on ? 'addEventListener' : 'removeEventListener'](name, handler, true)
    if (on) follow()
    else cancelAnimationFrame(frame)
  }
  const clear = () => {
    picking = false
    chosen = null
    down = null
    outline(null)
    listen(false)
  }

  window.addEventListener('message', (event) => {
    if (event.source !== window.parent || event.data?.tandemesh !== 'pick') return
    if (!native) origin = event.origin
    clear()
    if (!event.data.on) return
    picking = true
    listen(true)
    tell({ event: 'picking' })
  })
  tell({ event: 'ready' })
})()
