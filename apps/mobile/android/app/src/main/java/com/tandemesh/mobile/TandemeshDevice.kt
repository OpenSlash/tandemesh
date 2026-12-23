package com.tandemesh.mobile

import android.os.Build
import android.provider.Settings
import android.view.inputmethod.InputMethodManager
import android.view.WindowManager
import android.webkit.WebView
import com.facebook.react.ReactPackage
import com.facebook.react.bridge.Arguments
import com.facebook.react.bridge.NativeModule
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import com.facebook.react.bridge.ReactContextBaseJavaModule
import com.facebook.react.bridge.ReactMethod
import com.facebook.react.uimanager.ViewManager

/**
 * What src/lib/device.ts names the phone after when it pairs: the name the user gave
 * it in the system settings, if any, and its make and model.
 */
class TandemeshDeviceModule(context: ReactApplicationContext) : ReactContextBaseJavaModule(context) {
  override fun getName() = "TandemeshDevice"

  @ReactMethod
  fun info(promise: Promise) {
    val model = model()
    val result = Arguments.createMap().apply { putString("model", model) }
    // Many phones fill the setting with the model until the user renames them; that
    // is no name of the user's, and two such phones would read the same.
    userName()?.takeUnless { it.equals(model, true) || it.equals(Build.MODEL, true) }?.let { result.putString("name", it) }
    promise.resolve(result)
  }

  @ReactMethod
  fun setScreenAwake(enabled: Boolean) {
    reactApplicationContext.runOnUiQueueThread {
      val window = reactApplicationContext.currentActivity?.window ?: return@runOnUiQueueThread
      val flag = WindowManager.LayoutParams.FLAG_KEEP_SCREEN_ON
      if (enabled) window.addFlags(flag) else window.clearFlags(flag)
    }
  }

  // Older system WebViews focus the textarea without requesting the keyboard.
  // Only the currently focused WebView may receive the request, never a modal editor.
  @ReactMethod
  fun showTerminalKeyboard() {
    reactApplicationContext.runOnUiQueueThread {
      val web = reactApplicationContext.currentActivity?.currentFocus as? WebView ?: return@runOnUiQueueThread
      web.post {
        if (web.isFocused && web.isShown && web.hasWindowFocus()) {
          web.context.getSystemService(InputMethodManager::class.java)?.showSoftInput(web, 0)
        }
      }
    }
  }

  private fun userName(): String? {
    if (Build.VERSION.SDK_INT < Build.VERSION_CODES.N_MR1) return null
    return Settings.Global.getString(reactApplicationContext.contentResolver, Settings.Global.DEVICE_NAME)
      ?.trim()
      ?.takeIf { it.isNotEmpty() }
  }
}

// "Pixel 8" already carries its maker on some phones; others need it ("Xiaomi 23127PN0CC").
private fun model(): String {
  val maker = Build.MANUFACTURER.replaceFirstChar { it.titlecase() }
  return if (Build.MODEL.startsWith(Build.MANUFACTURER, ignoreCase = true)) Build.MODEL else "$maker ${Build.MODEL}"
}

class TandemeshDevicePackage : ReactPackage {
  override fun createNativeModules(context: ReactApplicationContext): List<NativeModule> =
    listOf(TandemeshDeviceModule(context), TandemeshScannerModule(context))

  override fun createViewManagers(context: ReactApplicationContext): List<ViewManager<*, *>> = emptyList()
}
