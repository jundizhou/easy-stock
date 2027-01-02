# Keep gomobile generated Go binding classes and Kotlinx Serialization models
-keep class org.easystock.mobile.** { *; }
-keep class mobile.** { *; }
-keep class go.** { *; }
-keepattributes *Annotation*, InnerClasses
-keepclassmembers class org.easystock.core.bridges.AStockJsBridge {
    @android.webkit.JavascriptInterface <methods>;
}
