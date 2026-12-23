module.exports = {
  dependencies: {
    // Its Android side reads codes with Google ML Kit, which reports usage to Google.
    // Android scans with TandemeshScanner.kt instead; iOS still uses the library.
    'react-native-camera-kit': { platforms: { android: null } },
  },
}
