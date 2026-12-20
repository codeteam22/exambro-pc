#ifndef UJIAN_JENDELA_LINUX_H
#define UJIAN_JENDELA_LINUX_H

#include <stdint.h>

int  ex_init(void);
void ex_buat(const char *judul, const char *ua_tambahan, int devtools, int zoom, int kamera, int mikrofon, int abaikan_tls, const char *folder_data, const char *skrip_awal);
void ex_bisukan(int bisu);
void ex_jalankan(void);
void ex_keluar(void);
void ex_navigasi(const char *uri);
void ex_eval(const char *js);
void ex_kirim(uintptr_t id);
void ex_kunci(int aktif, int izinkan_ss);
void ex_fokus(void);
int  ex_jumlah_monitor(void);
void ex_bersihkan_clipboard(void);
void ex_devtools(int aktif);
void ex_mikrofon(int izin);
char *ex_versi_webkit(void);

#endif
