package clipclean.android;

import android.app.Activity;
import android.app.AlertDialog;
import android.content.ActivityNotFoundException;
import android.content.Intent;
import android.content.res.ColorStateList;
import android.content.res.TypedArray;
import android.graphics.Color;
import android.graphics.Typeface;
import android.graphics.drawable.GradientDrawable;
import android.graphics.drawable.RippleDrawable;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.text.InputType;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.AdapterView;
import android.widget.ArrayAdapter;
import android.widget.Button;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.ScrollView;
import android.widget.Spinner;
import android.widget.Switch;
import android.widget.TextView;
import android.widget.Toast;

import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.OutputStream;
import java.nio.ByteBuffer;
import java.nio.charset.StandardCharsets;

import clipclean.bridge.mobile.Mobile;
import clipclean.bridge.mobile.Settings;

public final class MainActivity extends Activity {
    private static final int EXPORT = 1;
    private static final int IMPORT = 2;

    private LocalSettings store;
    private Settings settings;
    private ScrollView scroll;
    private int selectedSite;

    @Override protected void onCreate(Bundle state) {
        super.onCreate(state);
        store = new LocalSettings(this);
        settings = store.load();
        selectedSite = state == null ? 0 : clampSite(state.getInt("selectedSite"), settings);
        render(state == null ? 0 : state.getInt("scrollPosition"));
    }

    @Override protected void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        state.putInt("scrollPosition", scroll.getScrollY());
        state.putInt("selectedSite", selectedSite);
    }

    @SuppressWarnings("deprecation")
    private void render(int scrollPosition) {
        scroll = new ScrollView(this);
        scroll.setFillViewport(true);
        LinearLayout content = new LinearLayout(this);
        content.setOrientation(LinearLayout.VERTICAL);
        content.setPadding(dp(20), dp(16), dp(20), dp(24));
        scroll.addView(content);
        scroll.setOnApplyWindowInsetsListener((view, insets) -> {
            int left = insets.getSystemWindowInsetLeft();
            int top = insets.getSystemWindowInsetTop();
            int right = insets.getSystemWindowInsetRight();
            int bottom = insets.getSystemWindowInsetBottom();
            view.setPadding(left, top, right, bottom);
            return insets;
        });
        setContentView(scroll);
        scroll.requestApplyInsets();

        TextView title = heading("ClipClean", 28);
        content.addView(title);
        Button clipboard = new Button(this);
        clipboard.setText("クリップボードを整理");
        clipboard.setOnClickListener(view -> ClipboardActions.cleanFromClipboard(this, settings));
        content.addView(clipboard);
        addSwitch(content, "文章や複数行に含まれるURLも整理する", settings.embeddedUrls(),
                Settings::withEmbeddedUrls);

        LinearLayout files = new LinearLayout(this);
        Button export = new Button(this);
        export.setText("エクスポート");
        export.setOnClickListener(view -> exportSettings());
        Button importFile = new Button(this);
        importFile.setText("インポート");
        importFile.setOnClickListener(view -> importSettings());
        files.addView(export, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        files.addView(importFile, new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        content.addView(files);

        TextView ruleHeading = heading("削除するパラメータ", 20);
        ruleHeading.setPadding(0, dp(16), 0, 0);
        content.addView(ruleHeading);
        String[] siteLabels = new String[siteCount(settings)];
        for (int i = 0; i < Mobile.siteCount(); i++) siteLabels[i] = Mobile.siteLabel(i);
        for (int i = 0; i < settings.customServiceCount(); i++) {
            siteLabels[(int) Mobile.siteCount() + i] = settings.customServiceName(i);
        }
        Spinner sites = new Spinner(this);
        sites.setId(View.generateViewId());
        TextView serviceLabel = new TextView(this);
        serviceLabel.setText("サービス");
        serviceLabel.setLabelFor(sites.getId());
        content.addView(serviceLabel);
        ArrayAdapter<String> siteAdapter = new ArrayAdapter<>(this,
                android.R.layout.simple_spinner_item, siteLabels);
        siteAdapter.setDropDownViewResource(android.R.layout.simple_spinner_dropdown_item);
        sites.setAdapter(siteAdapter);
        sites.setSelection(selectedSite, false);
        content.addView(sites, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));

        LinearLayout serviceActions = new LinearLayout(this);
        serviceActions.setOrientation(LinearLayout.VERTICAL);
        Button addService = new Button(this);
        addService.setText(R.string.add_custom_service);
        addService.setOnClickListener(view -> editCustomService(-1));
        serviceActions.addView(addService, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        LinearLayout customActions = new LinearLayout(this);
        Button editService = new Button(this);
        editService.setText(R.string.edit_service);
        Button deleteService = new Button(this);
        deleteService.setText(R.string.delete_service);
        boolean selectedCustomService = customServiceIndex(selectedSite) >= 0;
        customActions.setVisibility(selectedCustomService ? View.VISIBLE : View.GONE);
        editService.setOnClickListener(view -> editCustomService(customServiceIndex(selectedSite)));
        deleteService.setOnClickListener(view -> deleteCustomService(customServiceIndex(selectedSite)));
        customActions.addView(editService, new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        customActions.addView(deleteService, new LinearLayout.LayoutParams(0,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        serviceActions.addView(customActions);
        content.addView(serviceActions);

        LinearLayout rules = new LinearLayout(this);
        rules.setOrientation(LinearLayout.VERTICAL);
        content.addView(rules, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT, 1));
        renderRules(rules, selectedSite);
        sites.setOnItemSelectedListener(new AdapterView.OnItemSelectedListener() {
            @Override public void onItemSelected(AdapterView<?> parent, View view, int position, long id) {
                if (position == selectedSite) return;
                selectedSite = position;
                boolean custom = customServiceIndex(position) >= 0;
                customActions.setVisibility(custom ? View.VISIBLE : View.GONE);
                renderRules(rules, position);
            }

            @Override public void onNothingSelected(AdapterView<?> parent) {}
        });
        ScrollView current = scroll;
        current.post(() -> current.scrollTo(0, scrollPosition));
    }

    private void renderRules(LinearLayout content, int site) {
        content.removeAllViews();
        int customIndex = customServiceIndex(site);
        boolean removesUnknown;
        Toggle toggleUnknown;
        FlowLayout removeGroup = chipGroup(content, R.string.remove_parameters);
        FlowLayout keepGroup = chipGroup(content, R.string.keep_parameters);
        if (customIndex >= 0) {
            TextView hosts = new TextView(this);
            hosts.setText(getString(R.string.custom_service_hosts,
                    settings.customServiceHosts(customIndex)));
            content.addView(hosts, 0);
            String[] entries = settings.customServiceParameterEntries(customIndex).split("\\n");
            for (int j = 0; j < entries.length; j++) {
                int parameter = j;
                String name = entries[j];
                boolean removed = settings.customServiceParameterRemoved(customIndex, parameter);
                addChip(removed ? removeGroup : keepGroup, parameter, name, null, removed,
                        view -> moveChip(content, site, view, current ->
                                current.withCustomServiceParameterRemoved(customIndex, parameter, !removed)));
            }
            removesUnknown = settings.customServiceRemovesUnknown(customIndex);
            toggleUnknown = (current, checked) -> current.withCustomServiceRemovedUnknown(customIndex, checked);
        } else {
            for (int j = 0; j < Mobile.ruleCount(site); j++) {
                int rule = j;
                String detail = Mobile.ruleLabel(site, rule);
                String name = Mobile.ruleID(site, rule);
                boolean removed = settings.removes(site, rule);
                addChip(removed ? removeGroup : keepGroup, rule, name, detail, removed,
                        view -> moveChip(content, site, view, current -> current.withRemoved(site, rule, !removed)));
            }
            removesUnknown = settings.removesUnknown(site);
            toggleUnknown = (current, checked) -> current.withRemovedUnknown(site, checked);
        }
        addChip(removesUnknown ? removeGroup : keepGroup, -1, getString(R.string.other_parameters),
                getString(R.string.other_parameters_detail), removesUnknown,
                view -> moveChip(content, site, view, current -> toggleUnknown.apply(current, !removesUnknown)));
        if (site == Mobile.YouTubeSite) {
            TextView retained = new TextView(this);
            retained.setText(R.string.always_keep_youtube_ids);
            retained.setPadding(0, dp(12), 0, 0);
            content.addView(retained);
        }
        showEmptyGroup(removeGroup);
        showEmptyGroup(keepGroup);
    }

    private FlowLayout chipGroup(LinearLayout parent, int title) {
        LinearLayout section = new LinearLayout(this);
        section.setOrientation(LinearLayout.VERTICAL);
        LinearLayout.LayoutParams sectionParams = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        sectionParams.topMargin = dp(20);
        parent.addView(section, sectionParams);
        TextView heading = heading(getString(title), 16);
        section.addView(heading);
        FlowLayout chips = new FlowLayout();
        LinearLayout.LayoutParams chipParams = new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.MATCH_PARENT, ViewGroup.LayoutParams.WRAP_CONTENT);
        chipParams.topMargin = dp(8);
        section.addView(chips, chipParams);
        return chips;
    }

    private void addChip(FlowLayout chips, int parameter, String name, String detail, boolean removed,
                         View.OnClickListener onClick) {
        TextView chip = new TextView(this);
        chip.setTag(parameter);
        chip.setText(name);
        chip.setTextSize(14);
        chip.setGravity(Gravity.CENTER);
        chip.setMinWidth(dp(48));
        chip.setMinHeight(dp(48));
        chip.setPadding(dp(14), dp(8), dp(14), dp(8));
        chip.setClickable(true);
        chip.setFocusable(true);
        chip.setContentDescription(name + "、" + getString(removed
                ? R.string.move_to_keep : R.string.move_to_remove)
                + (detail == null ? "" : "。" + getString(R.string.long_press_for_details)));
        int accent = themeColor(android.R.attr.colorAccent, Color.rgb(28, 92, 106));
        int foreground = themeColor(android.R.attr.textColorPrimary, Color.BLACK);
        int selectedForeground = Color.luminance(accent) > 0.18 ? Color.BLACK : Color.WHITE;
        GradientDrawable background = new GradientDrawable();
        background.setCornerRadius(dp(20));
        background.setColor(removed ? accent : Color.TRANSPARENT);
        if (!removed) background.setStroke(dp(1), foreground);
        GradientDrawable mask = new GradientDrawable();
        mask.setCornerRadius(dp(20));
        mask.setColor(Color.WHITE);
        chip.setBackground(new RippleDrawable(ColorStateList.valueOf(removed
                ? (selectedForeground == Color.WHITE ? 0x66FFFFFF : 0x33000000)
                : (foreground == Color.WHITE ? 0x66FFFFFF : 0x22000000)), background, mask));
        chip.setTextColor(removed ? selectedForeground : foreground);
        chip.setOnClickListener(onClick);
        if (detail != null) {
            chip.setTooltipText(detail);
            chip.setOnLongClickListener(view -> {
                new AlertDialog.Builder(this)
                        .setTitle(name)
                        .setMessage(detail)
                        .setPositiveButton(R.string.close, null)
                        .show();
                return true;
            });
        }
        chips.addView(chip, new ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
    }

    private void showEmptyGroup(FlowLayout chips) {
        if (chips.getChildCount() > 0) return;
        TextView empty = new TextView(this);
        empty.setText(R.string.no_parameters);
        chips.addView(empty, new ViewGroup.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
    }

    private void moveChip(LinearLayout content, int site, View previous, SettingsChange change) {
        if (update(change)) {
            boolean focused = previous.isFocused();
            renderRules(content, site);
            View moved = content.findViewWithTag(previous.getTag());
            if (moved != null) {
                moved.post(() -> {
                    if (focused) moved.requestFocus();
                    moved.requestRectangleOnScreen(
                            new android.graphics.Rect(0, 0, moved.getWidth(), moved.getHeight()), false);
                });
            }
        }
    }

    private int themeColor(int attribute, int fallback) {
        TypedArray values = obtainStyledAttributes(new int[] {attribute});
        int result = values.getColor(0, fallback);
        values.recycle();
        return result;
    }

    private final class FlowLayout extends ViewGroup {
        FlowLayout() { super(MainActivity.this); }

        @Override protected void onMeasure(int widthMeasureSpec, int heightMeasureSpec) {
            int width = MeasureSpec.getSize(widthMeasureSpec);
            int available = Math.max(0, width - getPaddingLeft() - getPaddingRight());
            int rowWidth = 0;
            int rowHeight = 0;
            int height = getPaddingTop() + getPaddingBottom();
            for (int i = 0; i < getChildCount(); i++) {
                View child = getChildAt(i);
                measureChild(child, widthMeasureSpec, heightMeasureSpec);
                int childWidth = Math.min(child.getMeasuredWidth(), available);
                if (rowWidth > 0 && rowWidth + dp(8) + childWidth > available) {
                    height += rowHeight + dp(8);
                    rowWidth = 0;
                    rowHeight = 0;
                }
                rowWidth += (rowWidth == 0 ? 0 : dp(8)) + childWidth;
                rowHeight = Math.max(rowHeight, child.getMeasuredHeight());
            }
            if (rowWidth > 0) height += rowHeight;
            setMeasuredDimension(resolveSize(width, widthMeasureSpec),
                    resolveSize(height, heightMeasureSpec));
        }

        @Override protected void onLayout(boolean changed, int left, int top, int right, int bottom) {
            int available = right - left - getPaddingRight();
            int x = getPaddingLeft();
            int y = getPaddingTop();
            int rowHeight = 0;
            for (int i = 0; i < getChildCount(); i++) {
                View child = getChildAt(i);
                int width = Math.min(child.getMeasuredWidth(), available - getPaddingLeft());
                if (x > getPaddingLeft() && x + dp(8) + width > available) {
                    x = getPaddingLeft();
                    y += rowHeight + dp(8);
                    rowHeight = 0;
                } else if (x > getPaddingLeft()) {
                    x += dp(8);
                }
                child.layout(x, y, x + width, y + child.getMeasuredHeight());
                x += width;
                rowHeight = Math.max(rowHeight, child.getMeasuredHeight());
            }
        }
    }

    private interface Toggle {
        Settings apply(Settings previous, boolean checked) throws Exception;
    }

    private interface SettingsChange {
        Settings apply(Settings previous) throws Exception;
    }

    private void addSwitch(LinearLayout parent, String label, boolean selected, Toggle toggle) {
        Switch row = new Switch(this);
        row.setText(label);
        row.setMinHeight(dp(48));
        row.setSwitchPadding(dp(6));
        row.setChecked(selected);
        row.setOnCheckedChangeListener((button, checked) -> {
            if (!update(current -> toggle.apply(current, checked))) render(scroll.getScrollY());
        });
        parent.addView(row, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT,
                ViewGroup.LayoutParams.WRAP_CONTENT));
    }

    private TextView heading(String text, int size) {
        TextView label = new TextView(this);
        label.setText(text);
        label.setTextSize(size);
        label.setTypeface(null, Typeface.BOLD);
        if (Build.VERSION.SDK_INT >= 28) label.setAccessibilityHeading(true);
        return label;
    }

    private int dp(int value) {
        return Math.round(value * getResources().getDisplayMetrics().density);
    }

    private int siteCount(Settings value) {
        return (int) Mobile.siteCount() + value.customServiceCount();
    }

    private int clampSite(int site, Settings value) {
        return Math.max(0, Math.min(site, siteCount(value) - 1));
    }

    private int customServiceIndex(int site) {
        int index = site - (int) Mobile.siteCount();
        return index >= 0 && index < settings.customServiceCount() ? index : -1;
    }

    private void editCustomService(int index) {
        boolean editing = index >= 0 && index < settings.customServiceCount();
        LinearLayout fields = new LinearLayout(this);
        fields.setOrientation(LinearLayout.VERTICAL);
        fields.setPadding(dp(24), dp(8), dp(24), 0);
        TextView nameLabel = fieldLabel(R.string.service_name_label);
        EditText name = formField(false);
        nameLabel.setLabelFor(name.getId());
        fields.addView(nameLabel);
        fields.addView(name);
        TextView hostsLabel = fieldLabel(R.string.service_hosts_label);
        EditText hosts = formField(true);
        hostsLabel.setLabelFor(hosts.getId());
        fields.addView(hostsLabel);
        fields.addView(hosts);
        fields.addView(fieldLabel(R.string.service_hosts_help));
        TextView parametersLabel = fieldLabel(R.string.service_parameters_label);
        EditText parameters = formField(true);
        parametersLabel.setLabelFor(parameters.getId());
        fields.addView(parametersLabel);
        fields.addView(parameters);
        fields.addView(fieldLabel(R.string.service_parameters_help));
        Button regexHelp = new Button(this, null, android.R.attr.borderlessButtonStyle);
        regexHelp.setText(R.string.service_regex_help_title);
        regexHelp.setMinHeight(dp(48));
        regexHelp.setOnClickListener(view -> showRegexHelp());
        fields.addView(regexHelp, new LinearLayout.LayoutParams(
                ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT));
        TextView formError = new TextView(this);
        formError.setTextColor(getColor(android.R.color.holo_red_dark));
        fields.addView(formError);
        if (editing) {
            name.setText(settings.customServiceName(index));
            hosts.setText(settings.customServiceHosts(index));
            parameters.setText(settings.customServiceParameterEntries(index));
        }
        ScrollView formScroll = new ScrollView(this);
        formScroll.addView(fields);
        AlertDialog dialog = new AlertDialog.Builder(this)
                .setTitle(editing ? R.string.edit_service : R.string.add_custom_service)
                .setView(formScroll)
                .setNegativeButton(R.string.cancel, null)
                .setPositiveButton(editing ? R.string.save : R.string.add, null)
                .create();
        dialog.setOnShowListener(ignored -> dialog.getButton(AlertDialog.BUTTON_POSITIVE)
                .setOnClickListener(view -> {
                    String serviceName = name.getText().toString().trim();
                    String serviceHosts = hosts.getText().toString().trim();
                    String serviceParameters = parameters.getText().toString();
                    name.setError(null);
                    hosts.setError(null);
                    parameters.setError(null);
                    formError.setText("");
                    if (serviceName.isEmpty() || serviceHosts.isEmpty() || serviceParameters.trim().isEmpty()) {
                        showFormError(formError, formScroll, getString(R.string.required_field));
                        if (serviceName.isEmpty()) name.setError(getString(R.string.required_field));
                        if (serviceHosts.isEmpty()) hosts.setError(getString(R.string.required_field));
                        if (serviceParameters.trim().isEmpty()) {
                            parameters.setError(getString(R.string.required_field));
                        }
                        return;
                    }
                    int scrollPosition = scroll.getScrollY();
                    try {
                        Settings next = settings.withCustomService(index, serviceName,
                                serviceHosts, serviceParameters);
                        if (!store.save(next)) {
                            showFormError(formError, formScroll, getString(R.string.settings_save_failed));
                            return;
                        }
                        settings = next;
                        if (!editing) selectedSite = (int) Mobile.siteCount() + next.customServiceCount() - 1;
                        render(scrollPosition);
                        dialog.dismiss();
                    } catch (Exception e) {
                        showFormError(formError, formScroll,
                                getString(R.string.service_save_failed, e.getMessage()));
                    }
                }));
        dialog.show();
    }

    private void showRegexHelp() {
        new AlertDialog.Builder(this)
                .setTitle(R.string.service_regex_help_title)
                .setMessage(R.string.service_regex_help_body)
                .setPositiveButton(R.string.service_regex_help_back, null)
                .show();
    }

    private EditText formField(boolean multiline) {
        EditText field = new EditText(this);
        field.setId(View.generateViewId());
        if (multiline) {
            field.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE
                    | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
            field.setGravity(Gravity.TOP | Gravity.START);
            field.setMinLines(2);
            field.setMaxLines(5);
        } else {
            field.setInputType(InputType.TYPE_CLASS_TEXT);
            field.setSingleLine(true);
        }
        field.setMinHeight(dp(48));
        return field;
    }

    private TextView fieldLabel(int label) {
        TextView view = new TextView(this);
        view.setText(label);
        return view;
    }

    private void showFormError(TextView error, ScrollView form, String text) {
        error.setText(text);
        form.post(() -> form.fullScroll(View.FOCUS_DOWN));
    }

    private void deleteCustomService(int index) {
        if (index < 0 || index >= settings.customServiceCount()) return;
        new AlertDialog.Builder(this)
                .setTitle(R.string.delete_service)
                .setMessage(getString(R.string.delete_service_confirmation,
                        settings.customServiceName(index)))
                .setNegativeButton(R.string.cancel, null)
                .setPositiveButton(R.string.delete, (dialog, which) -> {
                    int scrollPosition = scroll.getScrollY();
                    Settings next = settings.withoutCustomService(index);
                    if (!store.save(next)) {
                        message("設定を保存できませんでした");
                        return;
                    }
                    settings = next;
                    selectedSite = Math.min(selectedSite, siteCount(next) - 1);
                    render(scrollPosition);
                })
                .show();
    }

    private boolean update(SettingsChange change) {
        Settings next;
        try {
            next = change.apply(settings);
        } catch (Exception e) {
            message(getString(R.string.settings_save_failed));
            return false;
        }
        if (!store.save(next)) {
            message(getString(R.string.settings_save_failed));
            return false;
        }
        settings = next;
        return true;
    }

    @SuppressWarnings("deprecation")
    private void exportSettings() {
        Intent intent = new Intent(Intent.ACTION_CREATE_DOCUMENT).setType("application/json")
                .addCategory(Intent.CATEGORY_OPENABLE)
                .putExtra(Intent.EXTRA_TITLE, "clipclean-settings.json");
        try {
            startActivityForResult(intent, EXPORT);
        } catch (ActivityNotFoundException e) {
            message("ファイルの保存先を選べません");
        }
    }

    @SuppressWarnings("deprecation")
    private void importSettings() {
        Intent intent = new Intent(Intent.ACTION_OPEN_DOCUMENT).setType("*/*")
                .addCategory(Intent.CATEGORY_OPENABLE);
        try {
            startActivityForResult(intent, IMPORT);
        } catch (ActivityNotFoundException e) {
            message("設定ファイルを選べません");
        }
    }

    @Override protected void onActivityResult(int request, int result, Intent data) {
        super.onActivityResult(request, result, data);
        if (result != RESULT_OK || data == null || data.getData() == null) return;
        Uri uri = data.getData();
        if (request == EXPORT) {
            try (OutputStream stream = getContentResolver().openOutputStream(uri, "wt")) {
                if (stream == null) throw new IOException("ファイルを開けません");
                stream.write(settings.encode().getBytes(StandardCharsets.UTF_8));
            } catch (IOException | SecurityException e) {
                message("設定をエクスポートできませんでした");
                return;
            }
            message("設定をエクスポートしました");
        } else if (request == IMPORT) {
            try {
                Settings imported = readSettings(uri);
                new AlertDialog.Builder(this)
                        .setTitle("設定をインポート")
                        .setMessage("現在のURL整理設定を置き換えますか？")
                        .setNegativeButton("キャンセル", null)
                        .setPositiveButton("置き換える", (dialog, which) -> {
                            int nextSelection = selectionAfterImport(settings, imported);
                            if (update(current -> imported)) {
                                selectedSite = nextSelection;
                                render(scroll.getScrollY());
                            }
                        })
                        .show();
            } catch (IOException | IllegalArgumentException | SecurityException e) {
                message("設定をインポートできませんでした");
            }
        }
    }

    private int selectionAfterImport(Settings current, Settings imported) {
        int customIndex = customServiceIndex(selectedSite);
        if (customIndex < 0) return clampSite(selectedSite, imported);
        String host = withoutWww(current.customServiceHost(customIndex));
        for (int i = 0; i < imported.customServiceCount(); i++) {
            for (String candidate : imported.customServiceHosts(i).split("\n")) {
                if (host.equals(withoutWww(candidate))) return (int) Mobile.siteCount() + i;
            }
        }
        return 0;
    }

    private static String withoutWww(String host) {
        return host.startsWith("www.") ? host.substring(4) : host;
    }

    private Settings readSettings(Uri uri) throws IOException {
        try (InputStream stream = getContentResolver().openInputStream(uri)) {
            if (stream == null) throw new IOException("ファイルを開けません");
            ByteArrayOutputStream data = new ByteArrayOutputStream();
            byte[] buffer = new byte[4096];
            int count;
            while ((count = stream.read(buffer)) != -1) {
                if (data.size() + count > Mobile.MaxSettingsBytes) {
                    throw new IOException("設定ファイルが大きすぎます");
                }
                data.write(buffer, 0, count);
            }
            String json = StandardCharsets.UTF_8.newDecoder()
                    .decode(ByteBuffer.wrap(data.toByteArray())).toString();
            try {
                return Mobile.decode(json);
            } catch (Exception e) {
                throw new IOException(e);
            }
        }
    }

    private void message(String text) {
        Toast.makeText(this, text, Toast.LENGTH_SHORT).show();
    }
}
