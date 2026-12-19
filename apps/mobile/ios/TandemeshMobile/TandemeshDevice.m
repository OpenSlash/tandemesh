#import <React/RCTBridgeModule.h>
#import <sys/utsname.h>
#import <UIKit/UIKit.h>

// The phone's model identifier (iPhone13,1); src/lib/device.ts turns it into a name.
// Since iOS 16 the name the user gave the phone reads as a plain "iPhone" without an
// entitlement Apple grants on request, so it is not read here.
@interface TandemeshDevice : NSObject <RCTBridgeModule>
@end

@implementation TandemeshDevice

RCT_EXPORT_MODULE()

+ (BOOL)requiresMainQueueSetup
{
  return NO;
}

RCT_EXPORT_METHOD(setScreenAwake : (BOOL)enabled)
{
  dispatch_async(dispatch_get_main_queue(), ^{
    UIApplication.sharedApplication.idleTimerDisabled = enabled;
  });
}

RCT_EXPORT_METHOD(info : (RCTPromiseResolveBlock)resolve reject : (RCTPromiseRejectBlock)reject)
{
  // The simulator reports the Mac's architecture; it names the simulated model here.
  NSString *model = NSProcessInfo.processInfo.environment[@"SIMULATOR_MODEL_IDENTIFIER"];
  if (model.length == 0) {
    struct utsname system;
    uname(&system);
    model = [NSString stringWithCString:system.machine encoding:NSUTF8StringEncoding];
  }
  resolve(@{@"model" : model ?: @""});
}

@end
