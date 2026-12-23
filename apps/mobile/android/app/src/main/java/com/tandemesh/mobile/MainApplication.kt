package com.tandemesh.mobile

import android.app.Application
import com.facebook.react.PackageList
import com.facebook.react.ReactApplication
import com.facebook.react.ReactHost
import com.facebook.react.ReactPackage
import com.facebook.react.ReactNativeApplicationEntryPoint.loadReactNative
import com.facebook.react.defaults.DefaultReactHost.getDefaultReactHost
import com.facebook.react.modules.network.OkHttpClientProvider
import java.util.concurrent.TimeUnit

class MainApplication : Application(), ReactApplication {

  override val reactHost: ReactHost by lazy {
    getDefaultReactHost(
      context = applicationContext,
      packageList =
        PackageList(this).packages.apply {
          add(TandemeshDevicePackage())
          tailnetPackage()?.let { add(it) }
        },
    )
  }

  override fun onCreate() {
    super.onCreate()
    // HTTP/2 sends every request over one connection. When the network changes that
    // connection dies silently and each retry waits on it again, so only restarting the
    // app helped. Unanswered pings close it and the next request opens a new one.
    OkHttpClientProvider.setOkHttpClientFactory {
      OkHttpClientProvider.createClientBuilder(this).pingInterval(5, TimeUnit.SECONDS).build()
    }
    loadReactNative(this)
  }
}

// The built-in Tailscale node is in the build only when its library was built
// first (scripts/build-mobile-tailnet.sh android); see app/build.gradle.
private fun tailnetPackage(): ReactPackage? =
  runCatching {
    Class.forName("com.tandemesh.mobile.tailnet.TandemeshTailnetPackage").getDeclaredConstructor().newInstance() as ReactPackage
  }.getOrNull()
