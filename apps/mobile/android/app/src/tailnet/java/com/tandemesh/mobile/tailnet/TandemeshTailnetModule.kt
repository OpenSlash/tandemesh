package com.tandemesh.mobile.tailnet

import com.facebook.react.bridge.Promise
import com.facebook.react.bridge.ReactApplicationContext
import com.facebook.react.bridge.ReactContextBaseJavaModule
import com.facebook.react.bridge.ReactMethod
import java.io.File
import java.util.concurrent.Executors
import mobiletailnet.Mobiletailnet

/**
 * Exposes the embedded Tailscale node (pkg/mobiletailnet, built by
 * scripts/build-mobile-tailnet.sh android) to JavaScript. Its state lives in
 * the app's files directory, so the device keeps its identity across launches.
 */
class TandemeshTailnetModule(context: ReactApplicationContext) : ReactContextBaseJavaModule(context) {
  // The node can block for seconds; keep it off the JS and UI threads.
  private val worker = Executors.newCachedThreadPool()

  override fun getName() = "TandemeshTailnet"

  private fun stateDir(): String = File(reactApplicationContext.filesDir, "tailnet").apply { mkdirs() }.path

  @ReactMethod
  fun start(hostname: String, controlURL: String, authKey: String, promise: Promise) {
    worker.execute {
      try {
        Mobiletailnet.start(stateDir(), hostname, controlURL, authKey)
        promise.resolve(null)
      } catch (e: Exception) {
        promise.reject("E_TAILNET", e.message, e)
      }
    }
  }

  @ReactMethod
  fun status(promise: Promise) {
    worker.execute { promise.resolve(Mobiletailnet.status()) }
  }

  @ReactMethod
  fun forward(target: String, promise: Promise) {
    worker.execute {
      try {
        promise.resolve(Mobiletailnet.forward(target).toDouble())
      } catch (e: Exception) {
        promise.reject("E_TAILNET", e.message, e)
      }
    }
  }

  // After the app was in the background: reopens the loopback ports and rebinds.
  @ReactMethod
  fun resume(promise: Promise) {
    worker.execute {
      try {
        Mobiletailnet.resume()
        promise.resolve(null)
      } catch (e: Exception) {
        promise.reject("E_TAILNET", e.message, e)
      }
    }
  }

  @ReactMethod
  fun stop(promise: Promise) {
    worker.execute {
      Mobiletailnet.stop()
      promise.resolve(null)
    }
  }
}
