# Tandemesh Mobile

React Native 0.82 app for Android, iOS and HarmonyOS (RNOH 0.82). HarmonyOS build
steps are in [`harmony/README.md`](harmony/README.md). User guide: [`docs/mobile.md`](../../docs/mobile.md).

## Pairing

The app pairs with a Tandemesh plane using a one-time code generated in
`Settings -> Mobile devices` on the desktop or web UI. Scan the QR code, or open:

```text
tandemesh://pair?host=http://192.168.1.10:8080&code=ABCD-EFGH
```

Android reads the QR code with ZXing (`TandemeshScanner.kt`) rather than
`react-native-camera-kit`, whose Google ML Kit reports usage to Google; iOS uses the
library and HarmonyOS the system scanner.

The plane token is kept in the Keychain (iOS), Keystore (Android) or HUKS-backed
secure storage (HarmonyOS); see `src/lib/session.ts`.

## Run

```text
Node 20+, pnpm
Java 17+
Android SDK 36 + build-tools 36
NDK 27.1.12297006
Xcode + CocoaPods (iOS)
```

```bash
pnpm install
pnpm start
pnpm android   # or: pnpm ios
```

Debug APK:

```bash
cd android
./gradlew assembleDebug -PreactNativeArchitectures=arm64-v8a
```

Checks:

```bash
pnpm typecheck
pnpm lint
```

## Known limits

- No push notifications yet: badges and approvals refresh only while the app is
  in the foreground.
- No release signing or store packaging.
