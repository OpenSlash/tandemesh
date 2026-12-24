/** Where the first-run guide stands: '1' hidden, 'open' asked for again, unset until the first run. */
export const GUIDE_STATE = 'tandemesh.guide.dismissed'
/** The steps passed over, by id. */
export const GUIDE_SKIPPED = 'tandemesh.guide.skipped'

/** Brings the whole guide back, also after a first run. */
export function reopenGuide() {
  localStorage.setItem(GUIDE_STATE, 'open')
  localStorage.removeItem(GUIDE_SKIPPED)
}
