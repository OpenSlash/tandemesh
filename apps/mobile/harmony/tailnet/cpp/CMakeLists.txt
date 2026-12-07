# The embedded Tailscale node. Built only for arm64 and only when
# scripts/build-ohos-tailnet.sh has produced libtandemesh_tailnet.so;
# otherwise the app has no built-in Tailscale, as on iOS without the framework.
set(TANDEMESH_TAILNET_LIB "${CMAKE_CURRENT_SOURCE_DIR}/../../entry/libs/arm64-v8a/libtandemesh_tailnet.so")
if(OHOS_ARCH STREQUAL "arm64-v8a" AND EXISTS "${TANDEMESH_TAILNET_LIB}")
  add_library(tandemesh_tailnet_go SHARED IMPORTED)
  set_target_properties(tandemesh_tailnet_go PROPERTIES IMPORTED_LOCATION "${TANDEMESH_TAILNET_LIB}")
  add_library(rnoh_tandemesh_tailnet SHARED TandemeshTailnetModule.cpp)
  target_include_directories(rnoh_tandemesh_tailnet PUBLIC ${CMAKE_CURRENT_SOURCE_DIR})
  target_link_libraries(rnoh_tandemesh_tailnet PUBLIC rnoh tandemesh_tailnet_go libnet_connection.so)
  set(TANDEMESH_TAILNET ON PARENT_SCOPE)
endif()
