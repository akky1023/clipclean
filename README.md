# ClipClean

X、Instagram、YouTube、Amazon、楽天市場、TikTok、Google マップ、Facebook のURLから共有情報などのクエリパラメータを削除します。処理は端末内で行われます。短縮URLは元の形式のまま使えます。

## Windows

1. `ClipClean-Windows.zip` を展開し、`ClipClean/ClipClean.exe` を実行します。
2. URLをコピーすると、整理したURLがクリップボードに入ります。
3. 通知領域のアイコンをクリックするとメイン画面が開きます。左の名前順の一覧でサービスを選び、右で削除するパラメータを選べます。右上の「設定」から、動作・表示・設定ファイルの項目を開けます。アイコンの右クリックメニューからは、設定、一時停止、終了を選べます。

設定で「Windows ログイン時に自動起動」を ON にすると、今のユーザーのスタートアップにショートカットを登録します。展開フォルダーを移動した場合は、新しい場所から一度起動してください。

画面のライト・ダーク表示は、Windows のアプリのモードに連動します。パラメータのアニメーションは既定で有効です。設定の「表示」で「パラメータのアニメーションを有効にする」のチェックを外すと無効になります。

## Android

Android 8.0 以降で `ClipClean-Android.apk` をインストールできます。共有メニューの「ClipClean で整理してコピー」を選ぶか、URLをコピーした後で ClipClean を開いて「クリップボードを整理」を押します。

## 設定

- 「サービス」で対象を選び、パラメータ名のチップを押すと「削除するパラメータ」と「削除しないパラメータ」を切り替えられます。初期設定では YouTube の再生開始時刻とプレイリスト指定、Amazon のアソシエイト情報を保持します。
- 「サービスを追加」では、ホスト名またはURLを改行で区切って登録できます。同じ削除設定が各ホストに適用されます。ホスト名は完全一致で、`*.example.com` は `example.com` 自体と全階層のサブドメインに一致します。URLを入力した場合はホスト名として登録されます。正規表現は1行全体を `/.../` で囲み、クエリやフラグメントを含むURL全体から検索します。たとえば `/^https://example\.com/path/` は `https://example.com/path` で始まるURLに一致します。正規表現内の `/` はそのまま書けます。デフォルトのサービスも「編集」「削除」で変更できます。組み込みサービスの初期URLはホスト名で表示されます。元のホスト名はデフォルトのサービス用に予約されています。
- 設定の「デフォルトのサービスを初期化」で、削除したデフォルトのサービスを復元し、名前・ホスト・パラメータ設定を初期状態に戻せます。追加したサービスの設定は保持されます。
- 削除するパラメータ名は改行、カンマ、空白で区切ります。正規表現は `/track_[0-9]{2,4}/` のように `/.../` で囲み、1行に1つ入力します。パラメータ名全体に一致すると削除されます。`utm_` で始まる名前をまとめて指定するには `/utm_.*/` を使います。保存済みの前方一致ルールは正規表現に変換されます。入力例はサービスの追加・編集画面から「正規表現のヘルプ」で確認できます。
- Amazon の商品・検索ページ、楽天市場、TikTok、Google マップ、Facebook の投稿・動画などで、指定した計測・共有項目を削除します。TikTok と Google マップの短縮URLは、短縮された形式で保持します。楽天アフィリエイトの中継リンクはそのまま使えます。
- 「他のパラメータ」を「削除するパラメータ」に移すと、そのサービスのリストにないパラメータも削除します。YouTube の動画IDとプレイリスト自体のIDは常に保持します。
- 「文章や複数行に含まれるURLも整理する」を ON にすると、共有文の中にある対応URLも処理します。
- 設定のエクスポートとインポートで、同じ JSON ファイルを Windows と Android で使えます。

## ビルド

配布ファイルを検証するには、Release の `SHA256SUMS.txt` を同じフォルダーに保存して `sha256sum -c SHA256SUMS.txt` を実行します。Windows PowerShell では `Get-FileHash` で各ファイルの SHA-256 を表示して照合できます。

Go 1.26 以降で共通処理をテストできます。

```powershell
go test ./...
```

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

### Go から利用する

`net.neomenia/clipclean/core` の `core.Clean(text, settings)` で、整理後の文字列、対応URLの有無、変更の有無を取得できます。`core.Settings{}` は初期設定です。`core.DecodeSettings` に既存の設定JSONを渡すと、保存済みの設定を使えます。
