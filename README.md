# PhoneMic

একই WiFi-তে ফোনকে Windows 10 পিসির মাইক্রোফোন হিসেবে ব্যবহার করুন।

- `pc/` — পিসির অ্যাপ (Go)
- `android/` — Android অ্যাপ (Java)

## ডাউনলোড
**Actions** ট্যাব → সর্বশেষ সফল **build** → **Artifacts** থেকে `PhoneMic-PC` ও `PhoneMic-Android` নামান।

## ব্যবহার
1. পিসিতে VB-CABLE ইনস্টল করুন (https://vb-audio.com/Cable/)।
2. `PhoneMic-PC.exe` চালিয়ে **CABLE Input** বেছে নিন।
3. ফোনের অ্যাপে পিসির IP ও PIN লিখে চালু করুন।
4. Zoom ইত্যাদিতে মাইক হিসেবে **CABLE Output** বেছে নিন।

অ্যাপ প্রথম সংযোগে পিসির সার্টিফিকেট মনে রাখে। "PC certificate changed" দেখালে অ্যাপের data clear করুন।
