import Foundation
import React
import Tailnet

/// gomobile reports errors through an NSError pointer; these turn that into throws.
func tailnetStart(_ dir: String, _ hostname: String, _ control: String, _ authKey: String) throws {
  var err: NSError?
  if !MobiletailnetStart(dir, hostname, control, authKey, &err) {
    throw err ?? NSError(domain: "Tailnet", code: 1)
  }
}

func tailnetResume() throws {
  var err: NSError?
  if !MobiletailnetResume(&err) {
    throw err ?? NSError(domain: "Tailnet", code: 3)
  }
}

func tailnetForward(_ target: String) throws -> Int {
  var port = 0
  var err: NSError?
  if !MobiletailnetForward(target, &port, &err) {
    throw err ?? NSError(domain: "Tailnet", code: 2)
  }
  return port
}

/// Exposes the embedded Tailscale node to JavaScript. The node's state lives
/// in Application Support, so the device keeps its identity across launches.
@objc(TandemeshTailnet)
final class TandemeshTailnet: NSObject {
  @objc static func requiresMainQueueSetup() -> Bool { false }

  private static func stateDir() throws -> String {
    let base = try FileManager.default.url(for: .applicationSupportDirectory, in: .userDomainMask, appropriateFor: nil, create: true)
    let dir = base.appendingPathComponent("tailnet", isDirectory: true)
    try FileManager.default.createDirectory(at: dir, withIntermediateDirectories: true)
    return dir.path
  }

  @objc func start(_ hostname: String, controlURL: String, authKey: String,
                   resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
    DispatchQueue.global(qos: .userInitiated).async {
      do {
        try tailnetStart(try Self.stateDir(), hostname, controlURL, authKey)
        resolve(nil)
      } catch {
        reject("E_TAILNET", error.localizedDescription, error)
      }
    }
  }

  @objc func status(_ resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
    DispatchQueue.global(qos: .userInitiated).async { resolve(MobiletailnetStatus()) }
  }

  @objc func forward(_ target: String, resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
    DispatchQueue.global(qos: .userInitiated).async {
      do {
        resolve(try tailnetForward(target))
      } catch {
        reject("E_TAILNET", error.localizedDescription, error)
      }
    }
  }

  /// After the app was in the background: reopens the loopback ports and rebinds.
  @objc func resume(_ resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
    DispatchQueue.global(qos: .userInitiated).async {
      do {
        try tailnetResume()
        resolve(nil)
      } catch {
        reject("E_TAILNET", error.localizedDescription, error)
      }
    }
  }

  @objc func stop(_ resolve: @escaping RCTPromiseResolveBlock, reject: @escaping RCTPromiseRejectBlock) {
    DispatchQueue.global(qos: .userInitiated).async {
      MobiletailnetStop()
      resolve(nil)
    }
  }
}
