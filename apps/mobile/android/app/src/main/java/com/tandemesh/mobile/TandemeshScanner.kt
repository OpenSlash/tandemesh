package com.tandemesh.mobile

import android.app.Activity
import android.content.Intent
import androidx.core.view.ViewCompat
import androidx.core.view.WindowInsetsCompat
import com.facebook.react.bridge.BaseActivityEventListener
import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import com.facebook.react.bridge.ReactContextBaseJavaModule
import com.facebook.react.bridge.ReactMethod
import com.google.zxing.integration.android.IntentIntegrator
import com.journeyapps.barcodescanner.CaptureActivity
import com.journeyapps.barcodescanner.DecoratedBarcodeView

private const val SCAN_REQUEST = 0x5C4E

/** Reads the pairing QR code on the phone itself, so nothing about a scan leaves it. */
class TandemeshScannerModule(context: ReactApplicationContext) : ReactContextBaseJavaModule(context) {
  private var pending: Promise? = null

  init {
    context.addActivityEventListener(
      object : BaseActivityEventListener() {
        override fun onActivityResult(activity: Activity, requestCode: Int, resultCode: Int, data: Intent?) {
          if (requestCode != SCAN_REQUEST) return
          // No contents: the user went back without scanning.
          pending?.resolve(IntentIntegrator.parseActivityResult(resultCode, data).contents ?: "")
          pending = null
        }
      },
    )
  }

  override fun getName() = "TandemeshScanner"

  /** Resolves with the text of the code, or "" when the user cancels. */
  @ReactMethod
  fun scan(prompt: String, promise: Promise) {
    val activity = reactApplicationContext.currentActivity
    if (activity == null || pending != null) {
      promise.resolve("")
      return
    }
    pending = promise
    val intent =
      IntentIntegrator(activity)
        .setCaptureActivity(ScannerActivity::class.java)
        .setDesiredBarcodeFormats(IntentIntegrator.QR_CODE)
        .setOrientationLocked(false)
        .setBeepEnabled(false)
        .setPrompt(prompt)
        .createScanIntent()
    activity.startActivityForResult(intent, SCAN_REQUEST)
  }
}

/** The library's scanner, with its prompt kept above the navigation bar. */
class ScannerActivity : CaptureActivity() {
  override fun initializeContent(): DecoratedBarcodeView {
    val view = super.initializeContent()
    ViewCompat.setOnApplyWindowInsetsListener(view.statusView) { status, insets ->
      status.setPadding(0, 0, 0, insets.getInsets(WindowInsetsCompat.Type.systemBars()).bottom)
      insets
    }
    return view
  }
}
