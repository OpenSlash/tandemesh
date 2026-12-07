#include "TandemeshTailnetModule.h"

#include <ReactCommon/TurboModuleUtils.h>
#include <network/netmanager/net_connection.h>
#include <network/netmanager/net_connection_type.h>
#include <memory>
#include <mutex>
#include <string>
#include <thread>

extern "C" {
char* TandemeshTailnetStart(char* dir, char* hostname, char* controlURL, char* authKey);
char* TandemeshTailnetStatus();
int TandemeshTailnetForward(char* target, char** err);
char* TandemeshTailnetNetworkChanged(char* iface, char* addrs);
void TandemeshTailnetStop();
void TandemeshTailnetFree(char* s);
}

namespace rnoh {
using namespace facebook;

namespace {

// The app's private files directory; the node keeps its key and state here.
constexpr const char* kStateDir = "/data/storage/el2/base/files/tailnet";

std::string take(char* s) {
  if (s == nullptr) {
    return "";
  }
  std::string out(s);
  TandemeshTailnetFree(s);
  return out;
}

std::string arg(jsi::Runtime& rt, const jsi::Value* args, size_t count, size_t i) {
  return i < count && args[i].isString() ? args[i].asString(rt).utf8(rt) : "";
}

// Tells the node about the network the system routes through now: its
// interface and addresses. The node uses them when the app sandbox hides the
// interfaces from it, and looks at the network again either way.
void reportDefaultNetwork() {
  std::string iface;
  std::string addrs;
  int32_t has = 0;
  NetConn_NetHandle handle{};
  NetConn_ConnectionProperties props{};
  if (OH_NetConn_HasDefaultNet(&has) == 0 && has != 0 && OH_NetConn_GetDefaultNet(&handle) == 0 &&
      OH_NetConn_GetConnectionProperties(&handle, &props) == 0) {
    iface = props.ifaceName;
    for (int32_t i = 0; i < props.netAddrListSize && i < NETCONN_MAX_ADDR_SIZE; i++) {
      if (!addrs.empty()) {
        addrs += ',';
      }
      addrs += props.netAddrList[i].address;
      addrs += '/' + std::to_string(props.netAddrList[i].prefixlen);
    }
  }
  // Rebinding waits on the node; keep it off the system's callback thread.
  std::thread([iface, addrs]() {
    std::string i = iface;
    std::string a = addrs;
    take(TandemeshTailnetNetworkChanged(i.data(), a.data()));
  }).detach();
}

void onAvailable(NetConn_NetHandle*) { reportDefaultNetwork(); }
void onLost(NetConn_NetHandle*) { reportDefaultNetwork(); }

void watchNetwork() {
  static std::once_flag once;
  std::call_once(once, []() {
    static NetConn_NetConnCallback callback{};
    callback.onNetworkAvailable = onAvailable;
    callback.onNetLost = onLost;
    uint32_t id = 0;
    // Without the callback the node still notices switches itself, later.
    OH_NetConn_RegisterDefaultNetConnCallback(&callback, &id);
  });
}

// What a call settles its promise with.
struct CallResult {
  enum Kind { Undefined, String, Number } kind = Undefined;
  std::string value;
  std::string error;
};

// Runs work on its own thread (the node can block for seconds) and settles
// the promise on the JS thread.
template <typename Work>
jsi::Value async(jsi::Runtime& rt, react::TurboModule& module, Work work) {
  auto invoker = static_cast<TandemeshTailnetModule&>(module).invoker();
  return react::createPromiseAsJSIValue(rt, [invoker, work](jsi::Runtime&, std::shared_ptr<react::Promise> promise) {
    std::thread([invoker, work, promise]() {
      CallResult result = work();
      invoker->invokeAsync([promise, result](jsi::Runtime& rt) {
        if (!result.error.empty()) {
          promise->reject(result.error);
        } else if (result.kind == CallResult::String) {
          promise->resolve(jsi::String::createFromUtf8(rt, result.value));
        } else if (result.kind == CallResult::Number) {
          promise->resolve(jsi::Value(std::stod(result.value)));
        } else {
          promise->resolve(jsi::Value::undefined());
        }
      });
    }).detach();
  });
}

} // namespace

TandemeshTailnetModule::TandemeshTailnetModule(const TurboModule::Context ctx, const std::string name)
    : TurboModule(ctx, name) {
  methodMap_["start"] = MethodMetadata{3, [](jsi::Runtime& rt, react::TurboModule& m, const jsi::Value* args, size_t count) {
    std::string hostname = arg(rt, args, count, 0), control = arg(rt, args, count, 1), key = arg(rt, args, count, 2);
    return async(rt, m, [hostname, control, key]() {
      std::string dir = kStateDir, h = hostname, c = control, k = key;
      // The system's network reaches the node as early as possible: the
      // sandbox hides the interfaces from it.
      watchNetwork();
      CallResult result;
      result.error = take(TandemeshTailnetStart(dir.data(), h.data(), c.data(), k.data()));
      return result;
    });
  }};
  methodMap_["status"] = MethodMetadata{0, [](jsi::Runtime& rt, react::TurboModule& m, const jsi::Value*, size_t) {
    return async(rt, m, []() { return CallResult{CallResult::String, take(TandemeshTailnetStatus()), ""}; });
  }};
  methodMap_["forward"] = MethodMetadata{1, [](jsi::Runtime& rt, react::TurboModule& m, const jsi::Value* args, size_t count) {
    std::string target = arg(rt, args, count, 0);
    return async(rt, m, [target]() {
      std::string t = target;
      char* err = nullptr;
      int port = TandemeshTailnetForward(t.data(), &err);
      if (port < 0) {
        return CallResult{CallResult::Undefined, "", take(err)};
      }
      return CallResult{CallResult::Number, std::to_string(port), ""};
    });
  }};
  methodMap_["stop"] = MethodMetadata{0, [](jsi::Runtime& rt, react::TurboModule& m, const jsi::Value*, size_t) {
    return async(rt, m, []() {
      TandemeshTailnetStop();
      return CallResult{};
    });
  }};
}

} // namespace rnoh
