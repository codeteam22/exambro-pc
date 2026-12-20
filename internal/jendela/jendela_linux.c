//go:build linux

// Lapisan GTK3 + WebKitGTK 4.1 untuk Linux. Semua fungsi dipanggil dari
// thread utama GTK; ex_kirim aman dari thread lain (g_idle_add).

#include <gtk/gtk.h>
#include <webkit2/webkit2.h>
#include <stdlib.h>
#include <string.h>
#include "jendela_linux.h"
#include "_cgo_export.h"

static GtkWidget *jendela = NULL;
static WebKitWebView *wv = NULL;
static WebKitUserContentManager *ucm = NULL;
static int terkunci = 0;
static int lepas_berturut = 0;
static int sudah_lapor = 0;
static int monitor_lapor = 0;
static guint timer_jaga = 0;
static int izin_kamera = 0;
static int izin_mikrofon = 0;
static int izin_ss = 0;

int ex_init(void) { return gtk_init_check(NULL, NULL) ? 1 : 0; }

char *ex_versi_webkit(void) {
    return g_strdup_printf("%u.%u.%u", webkit_get_major_version(), webkit_get_minor_version(), webkit_get_micro_version());
}

static gboolean on_tutup(GtkWidget *w, GdkEvent *e, gpointer d) {
    goMintaTutup();
    return TRUE; /* jangan tutup sendiri */
}

static void on_pesan(WebKitUserContentManager *m, WebKitJavascriptResult *r, gpointer d) {
    JSCValue *v = webkit_javascript_result_get_js_value(r);
    char *s = jsc_value_to_string(v);
    const char *uri = webkit_web_view_get_uri(wv);
    goPesan(s, (char *)(uri ? uri : ""));
    g_free(s);
}

static gboolean on_kebijakan(WebKitWebView *w, WebKitPolicyDecision *d, WebKitPolicyDecisionType t, gpointer u) {
    if (t == WEBKIT_POLICY_DECISION_TYPE_NAVIGATION_ACTION || t == WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION) {
        WebKitNavigationAction *a = webkit_navigation_policy_decision_get_navigation_action(WEBKIT_NAVIGATION_POLICY_DECISION(d));
        WebKitURIRequest *req = webkit_navigation_action_get_request(a);
        const char *uri = webkit_uri_request_get_uri(req);
        int baru = t == WEBKIT_POLICY_DECISION_TYPE_NEW_WINDOW_ACTION;
        if (!goIzinkanNavigasi((char *)(uri ? uri : ""), baru)) {
            webkit_policy_decision_ignore(d);
            return TRUE;
        }
        if (baru) { /* tidak pernah membuat jendela kedua */
            webkit_policy_decision_ignore(d);
            webkit_web_view_load_uri(w, uri);
            return TRUE;
        }
    } else if (t == WEBKIT_POLICY_DECISION_TYPE_RESPONSE) {
        WebKitResponsePolicyDecision *rd = WEBKIT_RESPONSE_POLICY_DECISION(d);
        if (!webkit_response_policy_decision_is_mime_type_supported(rd)) { /* unduhan */
            webkit_policy_decision_ignore(d);
            goInfo("Unduhan file diblokir selama ujian.");
            return TRUE;
        }
    }
    return FALSE;
}

static void on_muat(WebKitWebView *w, WebKitLoadEvent e, gpointer u) {
    if (e == WEBKIT_LOAD_FINISHED) {
        const char *uri = webkit_web_view_get_uri(w);
        goNavigasiSelesai((char *)(uri ? uri : ""), 1, 0);
    }
}

static gboolean on_muat_gagal(WebKitWebView *w, WebKitLoadEvent e, gchar *uri, GError *err, gpointer u) {
    int kode = 6; /* server tidak terjangkau */
    if (g_error_matches(err, WEBKIT_NETWORK_ERROR, WEBKIT_NETWORK_ERROR_CANCELLED) ||
        g_error_matches(err, WEBKIT_POLICY_ERROR, WEBKIT_POLICY_ERROR_FRAME_LOAD_INTERRUPTED_BY_POLICY_CHANGE)) {
        kode = 14; /* dibatalkan */
    } else if (err && err->domain == G_RESOLVER_ERROR) {
        kode = 13;
    }
    goNavigasiSelesai(uri ? uri : "", 0, kode);
    return TRUE; /* jangan tampilkan halaman galat bawaan */
}

static gboolean on_gagal_tls(WebKitWebView *w, gchar *uri, GTlsCertificate *c, GTlsCertificateFlags f, gpointer u) {
    goNavigasiSelesai(uri ? uri : "", 0, 5);
    return TRUE;
}

static void on_crash(WebKitWebView *w, WebKitWebProcessTerminationReason r, gpointer u) {
    const char *uri = webkit_web_view_get_uri(w);
    goNavigasiSelesai((char *)(uri ? uri : ""), 0, -1);
}

static gboolean on_menu(WebKitWebView *w, WebKitContextMenu *m, GdkEvent *e, WebKitHitTestResult *h, gpointer u) {
    return TRUE; /* menu klik kanan dimatikan */
}

static gboolean on_izin(WebKitWebView *w, WebKitPermissionRequest *r, gpointer u) {
    if (WEBKIT_IS_USER_MEDIA_PERMISSION_REQUEST(r)) {
        WebKitUserMediaPermissionRequest *m = WEBKIT_USER_MEDIA_PERMISSION_REQUEST(r);
        int video = webkit_user_media_permission_is_for_video_device(m);
        int audio = webkit_user_media_permission_is_for_audio_device(m);
        if ((video || audio) && (!video || izin_kamera) && (!audio || izin_mikrofon)) {
            webkit_permission_request_allow(r);
            return TRUE;
        }
    }
    webkit_permission_request_deny(r);
    return TRUE;
}

static gboolean on_tombol(GtkWidget *w, GdkEventKey *e, gpointer u) {
    if (!terkunci) return FALSE;
    guint k = e->keyval;
    GdkModifierType m = e->state & gtk_accelerator_get_default_mod_mask();
    if (k == GDK_KEY_Super_L || k == GDK_KEY_Super_R || k == GDK_KEY_Menu) return TRUE;
    if (k == GDK_KEY_Print && !izin_ss) return TRUE;
    if ((m & GDK_MOD1_MASK) && (k == GDK_KEY_Tab || k == GDK_KEY_F4 || k == GDK_KEY_Escape || k == GDK_KEY_space)) return TRUE;
    if ((m & GDK_CONTROL_MASK) && (k == GDK_KEY_p || k == GDK_KEY_s || k == GDK_KEY_u || k == GDK_KEY_o)) return TRUE;
    if (k == GDK_KEY_F12 || k == GDK_KEY_F11) return TRUE;
    return FALSE;
}

static void *jendela_baru(WebKitWebView *w, WebKitNavigationAction *a, gpointer u) { return NULL; }

void ex_buat(const char *judul, const char *ua_tambahan, int devtools, int zoom, int kamera, int mikrofon, int abaikan_tls, const char *folder_data, const char *skrip_awal) {
    izin_kamera = kamera;
    izin_mikrofon = mikrofon;
    jendela = gtk_window_new(GTK_WINDOW_TOPLEVEL);
    gtk_window_set_title(GTK_WINDOW(jendela), judul);
    gtk_window_set_decorated(GTK_WINDOW(jendela), FALSE);
    gtk_window_set_default_size(GTK_WINDOW(jendela), 1280, 800);
    g_signal_connect(jendela, "delete-event", G_CALLBACK(on_tutup), NULL);
    g_signal_connect(jendela, "key-press-event", G_CALLBACK(on_tombol), NULL);

    WebKitWebsiteDataManager *dm = webkit_website_data_manager_new(
        "base-data-directory", folder_data, "base-cache-directory", folder_data, NULL);
    webkit_website_data_manager_clear(dm, WEBKIT_WEBSITE_DATA_COOKIES, 0, NULL, NULL, NULL);
    if (abaikan_tls) webkit_website_data_manager_set_tls_errors_policy(dm, WEBKIT_TLS_ERRORS_POLICY_IGNORE);
    WebKitWebContext *ctx = webkit_web_context_new_with_website_data_manager(dm);

    ucm = webkit_user_content_manager_new();
    g_signal_connect(ucm, "script-message-received::exambro", G_CALLBACK(on_pesan), NULL);
    webkit_user_content_manager_register_script_message_handler(ucm, "exambro");
    if (skrip_awal && *skrip_awal) {
        WebKitUserScript *s = webkit_user_script_new(skrip_awal, WEBKIT_USER_CONTENT_INJECT_TOP_FRAME,
            WEBKIT_USER_SCRIPT_INJECT_AT_DOCUMENT_START, NULL, NULL);
        webkit_user_content_manager_add_script(ucm, s);
        webkit_user_script_unref(s);
    }

    wv = WEBKIT_WEB_VIEW(g_object_new(WEBKIT_TYPE_WEB_VIEW, "web-context", ctx, "user-content-manager", ucm, NULL));
    WebKitSettings *st = webkit_web_view_get_settings(wv);
    webkit_settings_set_enable_developer_extras(st, devtools);
    webkit_settings_set_javascript_can_open_windows_automatically(st, FALSE);
    webkit_settings_set_enable_write_console_messages_to_stdout(st, devtools);
    webkit_settings_set_media_playback_requires_user_gesture(st, FALSE);
    webkit_settings_set_enable_media_stream(st, (kamera || mikrofon) ? TRUE : FALSE);
    if (ua_tambahan && *ua_tambahan) {
        const char *ua = webkit_settings_get_user_agent(st);
        char *gabung = g_strdup_printf("%s %s", ua, ua_tambahan);
        webkit_settings_set_user_agent(st, gabung);
        g_free(gabung);
    }
    (void)zoom;

    g_signal_connect(wv, "decide-policy", G_CALLBACK(on_kebijakan), NULL);
    g_signal_connect(wv, "load-changed", G_CALLBACK(on_muat), NULL);
    g_signal_connect(wv, "load-failed", G_CALLBACK(on_muat_gagal), NULL);
    g_signal_connect(wv, "load-failed-with-tls-errors", G_CALLBACK(on_gagal_tls), NULL);
    g_signal_connect(wv, "web-process-terminated", G_CALLBACK(on_crash), NULL);
    g_signal_connect(wv, "permission-request", G_CALLBACK(on_izin), NULL);
    g_signal_connect(wv, "create", G_CALLBACK(jendela_baru), NULL);
    if (!devtools) g_signal_connect(wv, "context-menu", G_CALLBACK(on_menu), NULL);

    gtk_container_add(GTK_CONTAINER(jendela), GTK_WIDGET(wv));
    gtk_widget_show_all(jendela);
    gtk_window_fullscreen(GTK_WINDOW(jendela));
    gtk_widget_grab_focus(GTK_WIDGET(wv));
    goSiap();
}

void ex_jalankan(void) { gtk_main(); }

static gboolean keluar_idle(gpointer d) {
    ex_kunci(0, 0);
    if (jendela) gtk_widget_destroy(jendela);
    jendela = NULL;
    gtk_main_quit();
    return G_SOURCE_REMOVE;
}
void ex_keluar(void) { g_idle_add(keluar_idle, NULL); }

void ex_navigasi(const char *uri) { if (wv) webkit_web_view_load_uri(wv, uri); }

void ex_eval(const char *js) {
    if (!wv) return;
#if WEBKIT_CHECK_VERSION(2, 40, 0)
    webkit_web_view_evaluate_javascript(wv, js, -1, NULL, NULL, NULL, NULL, NULL);
#else
    webkit_web_view_run_javascript(wv, js, NULL, NULL, NULL);
#endif
}

static gboolean jalankan_idle(gpointer d) {
    goJalankan((uintptr_t)d);
    return G_SOURCE_REMOVE;
}
void ex_kirim(uintptr_t id) { g_idle_add(jalankan_idle, (gpointer)id); }

int ex_jumlah_monitor(void) {
    GdkDisplay *d = gdk_display_get_default();
    return d ? gdk_display_get_n_monitors(d) : 1;
}

void ex_bersihkan_clipboard(void) {
    gtk_clipboard_set_text(gtk_clipboard_get(GDK_SELECTION_CLIPBOARD), "", 0);
    gtk_clipboard_set_text(gtk_clipboard_get(GDK_SELECTION_PRIMARY), "", 0);
}

void ex_bisukan(int bisu) {
    if (wv) webkit_web_view_set_is_muted(wv, bisu ? TRUE : FALSE);
}

void ex_fokus(void) {
    if (!jendela) return;
    gtk_window_present(GTK_WINDOW(jendela));
    gtk_widget_grab_focus(GTK_WIDGET(wv));
}

static void tangkap(int ya) {
    GdkDisplay *d = gdk_display_get_default();
    if (!d || !jendela) return;
    GdkSeat *seat = gdk_display_get_default_seat(d);
    if (ya) {
        GdkWindow *gw = gtk_widget_get_window(jendela);
        if (gw) gdk_seat_grab(seat, gw, GDK_SEAT_CAPABILITY_KEYBOARD, TRUE, NULL, NULL, NULL, NULL);
    } else {
        gdk_seat_ungrab(seat);
    }
}

static gboolean jaga(gpointer u) {
    if (!terkunci || !jendela) { timer_jaga = 0; return G_SOURCE_REMOVE; }
    if (!gtk_window_is_active(GTK_WINDOW(jendela))) {
        lepas_berturut++;
        if (lepas_berturut >= 2 && !sudah_lapor) { sudah_lapor = 1; goPelanggaran("fokus", "jendela lain"); }
        gtk_window_set_keep_above(GTK_WINDOW(jendela), TRUE);
        gtk_window_fullscreen(GTK_WINDOW(jendela));
        gtk_window_present(GTK_WINDOW(jendela));
        tangkap(1);
    } else {
        lepas_berturut = 0;
        sudah_lapor = 0;
    }
    int lebih = ex_jumlah_monitor() > 1;
    if (lebih && !monitor_lapor) goPelanggaran("monitor", "monitor tambahan terpasang");
    monitor_lapor = lebih;
    return G_SOURCE_CONTINUE;
}

void ex_kunci(int aktif, int izinkan_ss) {
    if (!jendela) return;
    terkunci = aktif;
    izin_ss = izinkan_ss;
    gtk_window_set_keep_above(GTK_WINDOW(jendela), aktif);
    if (aktif) {
        gtk_window_fullscreen(GTK_WINDOW(jendela));
        gtk_window_present(GTK_WINDOW(jendela));
        tangkap(1);
        ex_bersihkan_clipboard();
        lepas_berturut = sudah_lapor = monitor_lapor = 0;
        if (!timer_jaga) timer_jaga = g_timeout_add(500, jaga, NULL);
    } else {
        tangkap(0);
        if (timer_jaga) { g_source_remove(timer_jaga); timer_jaga = 0; }
    }
}

void ex_mikrofon(int izin) {
    izin_mikrofon = izin;
    if (!wv) return;
    WebKitSettings *st = webkit_web_view_get_settings(wv);
    webkit_settings_set_enable_media_stream(st, (izin_kamera || izin_mikrofon) ? TRUE : FALSE);
}

void ex_devtools(int aktif) {
    if (!wv) return;
    WebKitSettings *st = webkit_web_view_get_settings(wv);
    webkit_settings_set_enable_developer_extras(st, aktif ? TRUE : FALSE);
}
