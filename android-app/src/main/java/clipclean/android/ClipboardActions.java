package clipclean.android;

import android.content.ClipData;
import android.content.ClipDescription;
import android.content.ClipboardManager;
import android.content.Context;
import android.os.Build;
import android.os.Handler;
import android.os.Looper;
import android.os.PersistableBundle;
import android.widget.Toast;

import java.util.concurrent.ExecutorService;
import java.util.concurrent.Executors;

import clipclean.bridge.mobile.Mobile;
import clipclean.bridge.mobile.Result;
import clipclean.bridge.mobile.Settings;

final class ClipboardActions {
    private static final String SENSITIVE = "android.content.extra.IS_SENSITIVE";
    private static final int MAX_CHARS = 256 * 1024;
    private static final ExecutorService CLEANER = Executors.newSingleThreadExecutor();
    private static final Handler MAIN = new Handler(Looper.getMainLooper());

    private ClipboardActions() { }

    static void cleanFromClipboard(Context context, Settings settings) {
        ClipboardManager clipboard = context.getSystemService(ClipboardManager.class);
        ClipData source = clipboard.getPrimaryClip();
        CharSequence text = plainText(source);
        if (source == null || text == null) {
            message(context, "クリップボードにテキストがありません");
            return;
        }
        PersistableBundle extras = source.getDescription().getExtras();
        if (extras != null && extras.getBoolean(SENSITIVE)) {
            message(context, "機密としてマークされたクリップボードです");
            return;
        }
        clean(context, clipboard, text, settings, source, null);
    }

    static void copySharedText(Context context, CharSequence text, Settings settings, Runnable onFinished) {
        clean(context, context.getSystemService(ClipboardManager.class), text, settings, null, onFinished);
    }

    static CharSequence plainText(ClipData clip) {
        if (clip == null || clip.getItemCount() != 1
                || !clip.getDescription().hasMimeType(ClipDescription.MIMETYPE_TEXT_PLAIN)) return null;
        ClipData.Item item = clip.getItemAt(0);
        return item.getUri() == null && item.getIntent() == null ? item.getText() : null;
    }

    private static void clean(Context context, ClipboardManager clipboard, CharSequence text,
                              Settings settings, ClipData source, Runnable onFinished) {
        if (text == null || text.length() > MAX_CHARS) {
            message(context, "整理できるテキストがありません");
            finish(onFinished);
            return;
        }
        String input = text.toString();
        CLEANER.execute(() -> {
            Result result = Mobile.clean(input, settings);
            MAIN.post(() -> {
                if (!result.supported()) {
                    message(context, "整理できるURLがありません");
                    finish(onFinished);
                    return;
                }
                if (source != null) {
                    if (!result.changed()) {
                        message(context, "クリップボードの内容を変更しませんでした");
                        finish(onFinished);
                        return;
                    }
                    ClipData latestClip = clipboard.getPrimaryClip();
                    ClipDescription latest = latestClip == null ? null : latestClip.getDescription();
                    CharSequence latestText = plainText(latestClip);
                    if (latest == null || latest.getTimestamp() != source.getDescription().getTimestamp()
                            || latestText == null || !input.contentEquals(latestText)) {
                        message(context, "クリップボードの内容が変わりました");
                        finish(onFinished);
                        return;
                    }
                }
                clipboard.setPrimaryClip(ClipData.newPlainText("ClipClean", result.text()));
                if (Build.VERSION.SDK_INT < 33) message(context, "クリップボードにコピーしました");
                finish(onFinished);
            });
        });
    }

    private static void finish(Runnable callback) {
        if (callback != null) callback.run();
    }

    private static void message(Context context, String text) {
        Toast.makeText(context, text, Toast.LENGTH_SHORT).show();
    }
}
