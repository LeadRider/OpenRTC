# The generated gomobile AAR is produced by scripts/build-android-aar.sh.
# Keep the class names and method signatures stable: they are the Java surface
# emitted by gomobile bind from core/go/mobileapi.
-keep class com.leadrider.openrtc.mobileapi.** { *; }
-dontwarn com.leadrider.openrtc.mobileapi.**
