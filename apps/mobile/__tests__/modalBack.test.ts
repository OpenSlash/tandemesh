import { Keyboard } from 'react-native'

describe('closeUnlessTyping', () => {
  let hidden: (() => void) | undefined

  beforeEach(() => {
    jest.resetModules()
    jest.spyOn(Keyboard, 'addListener').mockImplementation(((event: string, listener: () => void) => {
      if (event === 'keyboardDidHide') hidden = listener
      return { remove: () => {} }
    }) as typeof Keyboard.addListener)
    jest.spyOn(Keyboard, 'dismiss').mockImplementation(() => {})
  })

  afterEach(() => jest.restoreAllMocks())

  const load = () => require('../src/lib/modalBack') as typeof import('../src/lib/modalBack')

  it('closes when no keyboard is involved', () => {
    jest.spyOn(Keyboard, 'isVisible').mockReturnValue(false)
    const close = jest.fn()
    load().closeUnlessTyping(close)()
    expect(close).toHaveBeenCalledTimes(1)
  })

  it('only hides an open keyboard', () => {
    jest.spyOn(Keyboard, 'isVisible').mockReturnValue(true)
    const close = jest.fn()
    load().closeUnlessTyping(close)()
    expect(Keyboard.dismiss).toHaveBeenCalled()
    expect(close).not.toHaveBeenCalled()
  })

  it('ignores the back press that just hid the keyboard', () => {
    jest.spyOn(Keyboard, 'isVisible').mockReturnValue(false)
    const now = jest.spyOn(Date, 'now').mockReturnValue(1_000)
    const { closeUnlessTyping } = load()
    hidden?.()
    const close = jest.fn()
    now.mockReturnValue(1_100)
    closeUnlessTyping(close)()
    expect(close).not.toHaveBeenCalled()
    now.mockReturnValue(2_000)
    closeUnlessTyping(close)()
    expect(close).toHaveBeenCalledTimes(1)
  })
})
