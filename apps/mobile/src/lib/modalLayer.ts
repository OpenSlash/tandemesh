import { createContext, useContext, type RefObject } from 'react'

/** What a Modal offers the menus opened inside it, which iOS would not let open a Modal of their own. */
interface ModalLayer {
  /** The portal host that lies over the Modal's content. */
  hostName: string
  /** Closes the open menu. The back button calls it first: it reaches the Modal, never the menu. */
  closeMenu: RefObject<(() => void) | null>
}

export const ModalLayerContext = createContext<ModalLayer | null>(null)
export const useModalLayer = () => useContext(ModalLayerContext)
