// Bundled at build time (terminal-assets.cjs). This view never receives a
// plane URL, access token or executable code from the remote machine.
const xterm = '__XTERM_JS__'
const fit = '__FIT_JS__'
const style = '__XTERM_CSS__'

export const terminalPage = { html: `<!doctype html><html><head>
<meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1">
<meta http-equiv="Content-Security-Policy" content="default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'">
<style>${style}
html,body,#screen{margin:0;width:100%;height:100%;overflow:hidden;background:#0b1220}
</style></head><body><div id="screen"></div>
<script>${xterm}
</script><script>${fit}
</script><script>
const emit = (frame) => window.ReactNativeWebView.postMessage(JSON.stringify(frame));
const term = new Terminal({fontSize:12,disableStdin:true,scrollback:5000,
  theme:{background:'#0b1220',foreground:'#d6e2f3'}});
const fit = new FitAddon.FitAddon();
term.loadAddon(fit);
term.open(document.getElementById('screen'));
let grant = 0;
function layout() {
  fit.fit();
  if (grant) emit({type:'resize',lease:grant,cols:term.cols,rows:term.rows});
}
term.onData(data => { if (grant) emit({type:'input',lease:grant,data}); });
window.receive = frame => {
  switch (frame.type) {
    case 'output': term.write(frame.data); break;
    case 'control':
      grant=frame.lease||0;
      term.options.disableStdin=!grant;
      if (!grant) term.blur();
      layout(); break;
    case 'focus': if(grant) term.focus(); break;
    case 'zoom': term.options.fontSize=Math.max(8,Math.min(26,term.options.fontSize+frame.delta)); layout(); break;
  }
};
new ResizeObserver(layout).observe(document.body);
emit({type:'ready'});
</script></body></html>` }
