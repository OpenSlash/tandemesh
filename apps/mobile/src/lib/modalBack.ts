import { Keyboard } from 'react-native'

// On Android the back press that hides the keyboard also reaches an open
// Modal, which closed the form and dropped what was typed. A back press that
// arrives with, or just after, the keyboard only closes the keyboard.
let keyboardHiddenAt = 0
Keyboard.addListener('keyboardDidHide', () => {
  keyboardHiddenAt = Date.now()
})

export function closeUnlessTyping(close: () => void): () => void {
  return () => {
    if (Keyboard.isVisible()) {
      Keyboard.dismiss()
      return
    }
    if (Date.now() - keyboardHiddenAt < 400) return
    close()
  }
}
