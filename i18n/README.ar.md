**اقرأ هذا بلغات أخرى:** [English](../README.md) | [Deutsch](README.de.md) | [Español](README.es.md) | [Français](README.fr.md) | [Português](README.pt.md) | [Русский](README.ru.md) | [繁體中文](README.zh.md) | [Tiếng Việt](README.vi.md)

<p align="center">
   <img src="../docs/fob.png" width="276" height="108" alt="fob">
</p>

<p align="center">
   <a href="https://makeapullrequest.com"><img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg?style=flat" alt="PRs welcome"></a>
   <a href="https://github.com/ayoisaiah/fob/actions/workflows/test.yml"><img src="https://github.com/ayoisaiah/fob/actions/workflows/test.yml/badge.svg" alt="GitHub Actions"></a>
   <a href="https://go.dev"><img src="https://img.shields.io/badge/Made%20with-Go-1f425f.svg" alt="made-with-Go"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/go.mod"><img src="https://img.shields.io/github/go-mod/go-version/ayoisaiah/fob.svg" alt="Go.mod version"></a>
   <a href="https://github.com/ayoisaiah/fob/blob/master/LICENCE"><img src="https://img.shields.io/github/license/ayoisaiah/fob.svg" alt="LICENCE"></a>
   <a href="https://github.com/ayoisaiah/fob/releases/"><img src="https://img.shields.io/github/release/ayoisaiah/fob.svg" alt="Latest release"></a>
</p>

<h1 align="center">fob - مصادق OTP للطرفية</h1>

يُولّد **fob** رموز المصادقة الثنائية (2FA) داخل الطرفية. يوفّر واجهة سطر أوامر مناسبة للأنابيب والسكربتات (CLI) وواجهة نصية تفاعلية قابلة للبحث (TUI). مكتوب بلغة Go!

![fob TUI](../docs/screenshot.png)

## ما الذي يقدمه fob؟

- **خزائن محلية مشفّرة**: يخزّن الأسرار باستخدام AES-256-GCM واشتقاق مفاتيح Argon2id (`time=3`, `memory=64 MiB`, `threads=4`) مع قفل الملفات والكتابة الذرّية.
- **CLI مناسب للأنابيب**: توليد الرموز الخام، نسخها إلى الحافظة، أو إخراج JSON منظّم مع رموز خروج واضحة.
- **واجهة TUI تفاعلية**: بحث ضبابي، تثبيت الحسابات، وضع الخصوصية، إضافة/تعديل/حذف مباشر، وعرض رمز QR في الطرفية.
- **إضافة سهلة للحسابات**: من صور QR في الحافظة، ملفات الصور، روابط `otpauth://`، الإدخال القياسي (stdin)، أو موجهات مخفية.
- **خزائن متعدّدة وسلسلة مفاتيح النظام**: افصل الحسابات في عدة خزائن وافتحها تلقائيًا اختياريًا عبر سلسلة مفاتيح نظام التشغيل.
- **نسخ احتياطي متعدد الصيغ**: استيراد وتصدير `fob` و`aegis` و`2fas` و`stratum` و`bitwarden` و`ente` و`freeotp` و`andotp` و`keepassxc` و`otpauth` ونسخ Google Authenticator.

يدعم `fob` كلاً من TOTP وHOTP وSteam Guard وYandex.Key (`yaotp`) (لا يدعم المزامنة السحابية).

## ⚡ التثبيت

ثبّت على Linux أو macOS باستخدام:

```sh
curl -fsSL https://raw.githubusercontent.com/ayoisaiah/fob/master/install.sh | sh
```

أو ثبّت من الشيفرة المصدرية (يتطلب Go 1.27.5+):

```sh
go install github.com/ayoisaiah/fob/cmd/fob@latest
```

تجد خيارات التثبيت الأخرى (الأرشيفات الجاهزة، حزم `.deb`/`.rpm`/`.apk`/`.pkg.tar.zst`، والبناءات الليلية) في [دليل البدء](https://fob.freshman.tech/guide/getting-started.html).

يستخدم fob خطًا من [Nerd Font](https://www.nerdfonts.com) لعرض أيقونات الحسابات. إذا ظهرت مربعات فارغة بدلًا منها، فثبّت أحد هذه الخطوط أو أضف `icons: false` إلى ملف الإعدادات. يعرض الأمر `fob config path` مسار الملف.

## 📃 روابط سريعة

- [ما هو fob؟](https://fob.freshman.tech/guide/what-is-fob.html)
- [البدء](https://fob.freshman.tech/guide/getting-started.html)
- [تسجيل الحسابات](https://fob.freshman.tech/guide/enrolling-accounts.html)
- [توليد الرموز](https://fob.freshman.tech/guide/generating-codes.html)
- [واجهة TUI التفاعلية](https://fob.freshman.tech/guide/tui.html)
- [إدارة الخزائن](https://fob.freshman.tech/guide/managing-vaults.html)
- [الفتح عبر سلسلة مفاتيح النظام](https://fob.freshman.tech/guide/keychain.html)
- [الاستيراد والتصدير](https://fob.freshman.tech/guide/import-export.html)
- [الإعدادات](https://fob.freshman.tech/guide/configuration.html)
- [نموذج الأمان](https://fob.freshman.tech/guide/security.html)
- [خيارات سطر الأوامر](https://fob.freshman.tech/reference/cli-options.html)
- [متغيرات البيئة](https://fob.freshman.tech/reference/env-variables.html)
- [رموز الخروج](https://fob.freshman.tech/reference/exit-codes.html)
- [سجل التغييرات](https://fob.freshman.tech/reference/changelog.html)

## 🤝 المساهمة

نرحب ببلاغات الأخطاء واقتراحات الميزات! يرجى فتح issue قبل إنشاء pull request.

## ⚖ الرخصة

من إنشاء Ayooluwa Isaiah ومرخّص بموجب [رخصة MIT](../LICENCE).
