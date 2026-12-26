// Bundled at build time (terminal-assets.cjs). This view never receives a
// plane URL, access token or executable code from the remote machine.
const xterm = '__XTERM_JS__'
const fit = '__FIT_JS__'
const search = '__SEARCH_JS__'
const style = '__XTERM_CSS__'

export const terminalPage = { html: `<!doctype html><html><head>
<meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'">
<style>${style}
html,body,#screen{margin:0;width:100%;height:100%;overflow:hidden;background:#0b1220}
</style></head><body><div id="screen"></div>
<script>
// The DOM renderer replaces each row on every draw. WebView < 86 lacks this API.
if (!Element.prototype.replaceChildren) {
  Element.prototype.replaceChildren = function(...nodes) {
    this.textContent = '';
    this.append(...nodes);
  };
}
</script><script>${xterm}
</script><script>${search}
</script><script>${fit}
</script><script>
const emit = (frame) => window.ReactNativeWebView.postMessage(JSON.stringify(frame));
const term = new Terminal({allowProposedApi:true,fontSize:12,disableStdin:true,scrollback:5000,
  theme:{background:'#0b1220',foreground:'#d6e2f3'}});
const fit = new FitAddon.FitAddon();
term.loadAddon(fit);
const finder = new SearchAddon.SearchAddon();
term.loadAddon(finder);
const marks = { matchBackground: '#745910', matchOverviewRuler: '#fbbf24', activeMatchBackground: '#1d4ed8', activeMatchColorOverviewRuler: '#60a5fa' };
let query = null;
let seeking = false;
finder.onDidChangeResults(({resultIndex,resultCount}) => {
  // The addon's own refreshes may land on another match; only a search moves it.
  if (query && seeking) query.index = resultIndex;
  emit({type:'matches',data:(resultIndex+1)+'/'+resultCount});
});
// Resizing clears the selection, so the addon's refresh (200 ms later) falls
// back to the last match. Android resizes when Enter dismisses the IME.
let reselect = 0;
term.onResize(() => {
  clearTimeout(reselect);
  if (!query) return;
  const { text, options, index } = query;
  reselect = setTimeout(() => {
    if (!query || query.text !== text) return;
    finder.clearDecorations();
    term.clearSelection();
    seeking = true;
    for (let i = 0; i <= Math.max(index, 0); i++) finder.findNext(text, options);
    seeking = false;
  }, 250);
});
term.open(document.getElementById('screen'));
let grant = 0;
// Resizing for the IME must not change the user's regular zoom.
const sizes = {regular:12,compact:10};
let viewport = 'regular';
function layout() {
  fit.fit();
  if (grant) emit({type:'resize',lease:grant,cols:term.cols,rows:term.rows});
}
term.onData(data => { if (grant) emit({type:'input',lease:grant,data}); });
// The native editor reviews even system keyboard pastes before xterm sees them.
document.addEventListener('paste', event => {
  event.preventDefault();
  event.stopPropagation();
  const text = event.clipboardData && event.clipboardData.getData('text/plain');
  if (grant && text) emit({type:'compose',lease:grant,data:text});
}, true);
function recentOutput() {
  const buffer = term.buffer.active;
  const lines = [];
  for (let i = Math.max(0, buffer.length - 500); i < buffer.length; i++) {
    const line = buffer.getLine(i);
    if (!line) continue;
    if (lines.length && !line.isWrapped) lines.push('\\n');
    const next = buffer.getLine(i + 1);
    lines.push(line.translateToString(!next || !next.isWrapped));
  }
  return lines.join('').trimEnd();
}
window.receive = frame => {
  switch (frame.type) {
    case 'output': term.write(frame.data); break;
    case 'search':
      if (frame.text) {
        const options = {caseSensitive:frame.exact,decorations:marks};
        if (!query || query.text !== frame.text || query.options.caseSensitive !== options.caseSensitive) query = { text: frame.text, options, index: -1 };
        seeking = true;
        finder[frame.previous ? 'findPrevious' : 'findNext'](frame.text, options);
        seeking = false;
      } else { query = null; finder.clearDecorations(); term.clearSelection(); }
      if (frame.latest) term.scrollToBottom();
      break;
    case 'control':
      grant=frame.lease||0;
      term.options.disableStdin=!grant;
      // A viewer's tap focuses the input while it is read-only. Focusing it again
      // would then change nothing, and iOS would never bring up the keyboard.
      term.blur();
      layout(); break;
    case 'copy': term.blur(); emit({type:'copy',data:recentOutput()}); break;
    case 'paste': if (grant && grant===frame.lease) term.paste(frame.data); break;
    case 'blur': term.blur(); break;
    case 'focus':
      if (!grant || grant !== frame.lease) break;
      term.focus();
      if (frame.notify && document.activeElement === term.textarea) emit({type:'focused',lease:grant});
      break;
    case 'compact':
      viewport = frame.enabled ? 'compact' : 'regular';
      term.options.fontSize = sizes[viewport];
      layout(); break;
    case 'zoom':
      sizes[viewport] = Math.max(8, Math.min(26, sizes[viewport] + frame.delta));
      term.options.fontSize = sizes[viewport];
      layout(); break;
    case 'theme':
      // The app's light or dark palette; on a light one xterm raises the contrast of text that would vanish.
      term.options.theme = frame.theme;
      term.options.minimumContrastRatio = frame.contrast || 1;
      document.documentElement.style.background = frame.theme.background;
      document.body.style.background = frame.theme.background;
      document.getElementById('screen').style.background = frame.theme.background;
      break;
  }
};
new ResizeObserver(layout).observe(document.body);
emit({type:'ready'});
</script></body></html>` }
