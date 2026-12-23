package mobiletailnet

// Android 11 and later do not let apps list network interfaces, so the node
// failed to start with "permission denied". Tailscale has a fallback for that,
// but tsnet does not include it unless the program imports it.
import _ "tailscale.com/feature/androidbin"
