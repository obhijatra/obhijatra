THIS FILE IS A BACKUP OF AN OBHIJATRA SERVER
============================================

It holds everything the server had when the backup was made: people, forms, records,
photos and settings. All of it is encrypted. Do not unpack this file and do not change
it. Obhijatra reads it as it is.

If the name of the file ends in "before-update", it was made before a new version of
Obhijatra changed the database. Then it holds no photos and other files: they are taken
from the data folder of the same server, so it is of use only there.

What you need to put it back
----------------------------
1. This file.
2. ONE of these:
   - the backup code of the server (6 groups of 4 letters and digits), or
   - the organisation's own secret key, if one was chosen instead of a code, or
   - a copy of the server's key file (keys.json). Never keep one beside this file.
   Without one of them nobody can open the backup, not even the makers of Obhijatra.
3. The Obhijatra server program, in the version named in backup.json or a newer one.

What to do
----------
Stop the server if it is running. Then, on the computer that is to be the server:

    obhijatra restore --try THIS-FILE.zip     only tests the backup, changes nothing
    obhijatra restore THIS-FILE.zip           puts it back on a new computer
    obhijatra restore --replace THIS-FILE.zip puts it in place of what is there, which is
                                              moved aside and not deleted

If the server is started with --data, --keys or --database, type the same options here,
before the name of the file. With PostgreSQL, name a new, empty database instead of the
one in use, and start the server with that one from then on. The program asks for the
code and says what to do next.


এই ফাইলটি একটি অভিযাত্রা সার্ভারের ব্যাকআপ (খসড়া অনুবাদ)
============================================

ব্যাকআপ নেওয়ার সময় সার্ভারে যা যা ছিল, সবই এখানে আছে: মানুষ, ফর্ম, রেকর্ড, ছবি ও সেটিংস।
সবকিছু এনক্রিপ্ট করা। ফাইলটি খুলবেন না বা বদলাবেন না; অভিযাত্রা এটি এভাবেই পড়ে।

ফাইলের নামের শেষে "before-update" থাকলে এটি অভিযাত্রার নতুন সংস্করণ ডাটাবেস বদলানোর আগে তৈরি।
তখন এতে ছবি ও অন্যান্য ফাইল নেই; সেগুলো একই সার্ভারের ডেটা ফোল্ডার থেকে নেওয়া হয়, তাই এটি শুধু
সেখানেই কাজে লাগে।

ফেরত আনতে যা লাগবে
----------------------------
১. এই ফাইল।
২. নিচের যেকোনো একটি:
   - সার্ভারের ব্যাকআপ কোড (৪টি করে অক্ষর ও অঙ্কের ৬টি ভাগ), অথবা
   - কোডের বদলে প্রতিষ্ঠানের নিজের গোপন চাবি বেছে নেওয়া হলে সেই চাবি, অথবা
   - সার্ভারের চাবির ফাইলের (keys.json) একটি কপি। এই ফাইলের পাশে কখনো তা রাখবেন না।
   এগুলোর একটিও না থাকলে কেউ ব্যাকআপটি খুলতে পারবেন না, অভিযাত্রার নির্মাতারাও না।
৩. অভিযাত্রার সার্ভার প্রোগ্রাম: backup.json ফাইলে লেখা সংস্করণ বা তার চেয়ে নতুন।

যা করবেন
----------
সার্ভার চালু থাকলে বন্ধ করুন। তারপর যে কম্পিউটারটি সার্ভার হবে, সেখানে লিখুন:

    obhijatra restore --try THIS-FILE.zip     শুধু পরীক্ষা করে, কিছু বদলায় না
    obhijatra restore THIS-FILE.zip           নতুন কম্পিউটারে ব্যাকআপ ফেরত আনে
    obhijatra restore --replace THIS-FILE.zip যা আছে তার জায়গায় ফেরত আনে; আগেরটি সরিয়ে রাখা
                                              হয়, মুছে ফেলা হয় না

সার্ভার চালু করতে --data, --keys বা --database লেখা হলে এখানেও ফাইলের নামের আগে সেগুলো লিখুন।
PostgreSQL থাকলে চালু ডাটাবেসের বদলে নতুন একটি খালি ডাটাবেসের নাম দিন, আর এরপর থেকে সার্ভার সেটি দিয়েই চালু করুন।
প্রোগ্রামটি কোড চাইবে এবং এরপর কী করতে হবে তা বলবে।
