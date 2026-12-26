# What R8 has to know of the form engine when it makes the app smaller. The library carries these rules with it.
#
# None of JavaRosa's own classes has to be kept. It looks classes up by name only to read forms back from its own
# cache, which Obhijatra does not use.

# FormEngine.find() looks for the engine by the name in META-INF/services.
-keepnames interface io.github.obhijatra.app.engine.api.FormEngine
-keep class io.github.obhijatra.app.engine.javarosa.JavaRosaFormEngine { public <init>(); }

# Joda-Time, which JavaRosa writes dates with, has marks for a library that is not there and that nobody needs.
-dontwarn org.joda.convert.FromString
-dontwarn org.joda.convert.ToString

# SLF4J looks for something to write JavaRosa's log with. There is nothing, and then it writes none.
-dontwarn org.slf4j.impl.StaticLoggerBinder

# kXML2 brings its own copy of the org.xmlpull interfaces, which are also part of Android. On a phone Android's
# own are used, whatever the app brings. They must keep their names, and all that is in them: with other names,
# everything in the app that reads XML from Android, such as its drawings, would ask for classes that Android's
# do not know, and the app would stop. The second rule is because Android's reader of its own XML then seems to
# build on a class of the app, which R8 otherwise takes for a mistake and refuses.
-keep class org.xmlpull.v1.* { *; }
-dontwarn android.content.res.XmlResourceParser
