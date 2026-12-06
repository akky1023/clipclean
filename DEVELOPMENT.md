# 開発ガイド

## テスト

Go 1.26 以降で共通処理をテストできます。

```powershell
go test ./...
```

## ビルド

### Windows

Windows の PowerShell で実行すると、`dist/ClipClean-Windows.zip` が生成されます。ビルドと実行に Java は不要です。

```powershell
.\windows\package.ps1
```

### Android

JDK 17、Gradle 8.11.1、Android SDK Platform 35、Android NDK r28 以降を用意し、`JAVA_HOME` と `ANDROID_HOME` を設定します。サイドバイサイドでインストールした NDK は自動検出されます。`ANDROID_NDK_HOME` で個別に指定できます。Go Mobile は Go モジュールに記録されたバージョンを Gradle が呼び出します。

```powershell
gradle :android-app:debugApk
```

`dist/ClipClean-Android-debug.apk` が生成されます。デバッグ版のアプリIDは `net.neomenia.clipclean.debug` です。Android の画面、共有メニュー、クリップボード連携には Java を使い、URL整理と設定処理は Windows と同じ Go コードを呼び出します。

## Go から利用する

`net.neomenia/clipclean/core` の `core.Clean(text, settings)` で、整理後の文字列、対応URLの有無、変更の有無を取得できます。`core.Settings{}` は初期設定です。`core.DecodeSettings` に既存の設定JSONを渡すと、保存済みの設定を使えます。
