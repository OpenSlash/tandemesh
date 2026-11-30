// Product display name, set at build time from TANDEMESH_PRODUCT_NAME.
export const PRODUCT_NAME = __PRODUCT_NAME__

// Slash command for task comments; mirrors brand.Command in Go.
export const PRODUCT_COMMAND = '/' + (PRODUCT_NAME.toLowerCase().replace(/[^a-z0-9-]/g, '') || 'tandemesh')
