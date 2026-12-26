# kXML2 brings its own copy of the org.xmlpull interfaces, which are also part of Android. On a phone Android's
# own are used, whatever the app brings, so it does no harm that Android's classes seem to build on the app's.
-dontwarn org.xmlpull.v1.**
-dontwarn android.content.res.XmlResourceParser
